package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gtihub.com/mwildt/git-works/pkg/auth"
	"gtihub.com/mwildt/git-works/pkg/events"
	"gtihub.com/mwildt/git-works/pkg/git"
	"gtihub.com/mwildt/git-works/pkg/gitlab"
	workspaces "gtihub.com/mwildt/git-works/pkg/workspace"
	"gtihub.com/mwildt/git-works/pkg/workspace/domain"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v (%s)", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// setupWorkspace builds a workspace with an opencode workload and a real git
// project cloned from a local bare "remote". Returns the MCP controller,
// the workload key and the project dir.
func setupWorkspace(t *testing.T) (*Controller, string, string, string) {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("DATA_DIR", tmp)

	dispatcher := events.NewDispatcher()
	repo, err := workspaces.NewRepository(filepath.Join(tmp, "events.log"), dispatcher)
	if err != nil {
		t.Fatal(err)
	}
	keys := workspaces.NewWorkloadKeyView()
	dispatcher.RegisterFunc(keys.Handle)

	manager := auth.NewSessionManager()
	session, err := manager.CreateSession("alice", auth.AuthMethodToken)
	if err != nil {
		t.Fatal(err)
	}
	manager.PutValue(session.Id, gitlab.TokenKey, gitlab.Token{Value: "test-token", TokenType: "PRIVATE-TOKEN"})
	ctx := auth.WithSession(context.Background(), session)

	workspace := domain.NewWorkspace("alice", "test-ws", "node")
	if err := repo.Save(ctx, workspace); err != nil {
		t.Fatal(err)
	}
	if err := workspace.CreateOpencodeWorkload(); err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(ctx, workspace); err != nil {
		t.Fatal(err)
	}
	workload := workspace.Workloads[0]
	config := workload.Data.(workspaces.OpencodeWorkloadConfiguration)
	if err := manager.ActivateWorkspace(session.Id, auth.WorkloadReference{WorkspaceId: workspace.Id, WorkloadId: workload.Id}); err != nil {
		t.Fatal(err)
	}

	// lokales bare "Remote" + Seed-Clone
	remote := filepath.Join(tmp, "remote.git")
	runGit(t, tmp, "init", "--bare", "-b", "main", remote)
	seed := filepath.Join(tmp, "seed")
	runGit(t, tmp, "clone", remote, seed)
	if err := os.WriteFile(filepath.Join(seed, "README.md"), []byte("v1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	runGit(t, seed, "add", "-A")
	runGit(t, seed, "commit", "-m", "initial")
	runGit(t, seed, "push", "origin", "main")

	// Projekt im Workspace (entspricht dem bind-mount im Container)
	projectDir := filepath.Join(workspace.WorkspaceDir(), "project")
	if err := os.MkdirAll(filepath.Dir(projectDir), 0755); err != nil {
		t.Fatal(err)
	}
	runGit(t, workspace.WorkspaceDir(), "clone", remote, projectDir)

	tokenProvider := gitlab.NewTokenProvider(manager, nil)
	controller := NewController(repo, keys, manager, tokenProvider, git.NewGit())
	return controller, config.Key, projectDir, seed
}

func callMCP(t *testing.T, controller *Controller, key string, body string) (int, map[string]any) {
	t.Helper()
	mux := http.NewServeMux()
	controller.SetUp(mux)
	req := httptest.NewRequest(http.MethodPost, "/api/mcp", strings.NewReader(body))
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	return rec.Code, resp
}

func TestGitFetchEndToEnd(t *testing.T) {
	controller, key, projectDir, seed := setupWorkspace(t)

	// neue Änderung nur im Remote (Seed-Clone pusht)
	if err := os.WriteFile(filepath.Join(seed, "README.md"), []byte("v2\n"), 0644); err != nil {
		t.Fatal(err)
	}
	runGit(t, seed, "add", "-A")
	runGit(t, seed, "commit", "-m", "update")
	runGit(t, seed, "push", "origin", "main")
	remoteHead := runGit(t, seed, "rev-parse", "HEAD")

	before := runGit(t, projectDir, "rev-parse", "origin/main")
	if before == remoteHead {
		t.Fatal("test setup broken: origin/main already up to date")
	}

	code, resp := callMCP(t, controller, key, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"git-fetch","arguments":{"path":"project"}}}`)
	if code != http.StatusOK {
		t.Fatalf("status = %d, resp = %v", code, resp)
	}
	result, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("no result in response: %v", resp)
	}
	if isError, _ := result["isError"].(bool); isError {
		t.Fatalf("tool returned error: %v", result)
	}
	after := runGit(t, projectDir, "rev-parse", "origin/main")
	if after != remoteHead {
		t.Errorf("origin/main = %s, want %s (fetch did not update remote-tracking branch)", after, remoteHead)
	}
}

func TestGitFetchPathOutsideWorkspace(t *testing.T) {
	controller, key, _, _ := setupWorkspace(t)
	code, resp := callMCP(t, controller, key, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"git-fetch","arguments":{"path":"../../etc"}}}`)
	if code != http.StatusOK {
		t.Fatalf("status = %d", code)
	}
	result := resp["result"].(map[string]any)
	if isError, _ := result["isError"].(bool); !isError {
		t.Errorf("expected isError for path outside workspace: %v", result)
	}
}

func TestAuthFailures(t *testing.T) {
	controller, _, _, _ := setupWorkspace(t)

	mux := http.NewServeMux()
	controller.SetUp(mux)
	do := func(key string) int {
		req := httptest.NewRequest(http.MethodPost, "/api/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := do(""); code != http.StatusUnauthorized {
		t.Errorf("no token: status = %d, want 401", code)
	}
	if code := do("bogus-key"); code != http.StatusUnauthorized {
		t.Errorf("invalid key: status = %d, want 401", code)
	}
}
