package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/actions"
	"gtihub.com/mwildt/git-works/pkg/auth"
	"gtihub.com/mwildt/git-works/pkg/engine"
	"gtihub.com/mwildt/git-works/pkg/events"
	"gtihub.com/mwildt/git-works/pkg/git"
	"gtihub.com/mwildt/git-works/pkg/gitlab"
	"gtihub.com/mwildt/git-works/pkg/runtime"
	"gtihub.com/mwildt/git-works/pkg/user"
	"gtihub.com/mwildt/git-works/pkg/workspace/opencode"
	"gtihub.com/mwildt/git-works/pkg/workspace/vscode"
)

// foreignAccessFixture builds the same stack as cmd/web (sessions, event log,
// workload initializer, stores, proxies) with two users: alice owns a
// workspace with two projects and running workloads, mallory is the attacker.
type foreignAccessFixture struct {
	api         http.Handler
	vscodeProxy http.Handler
	sessions    *auth.Manager
	repo        *Repository
	userRepo    *user.Repository
	alice       auth.Session
	mallory     auth.Session
	dataDir     string
	workspaceId uuid.UUID
	projectId   uuid.UUID
	projectId2  uuid.UUID
	opencodeId  uuid.UUID
	vscodeId    uuid.UUID
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
}

func newForeignAccessFixture(t *testing.T) *foreignAccessFixture {
	t.Helper()

	dataDir := t.TempDir()
	t.Setenv("DATA_DIR", dataDir)
	t.Setenv("GIT_AUTHOR_NAME", "test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")

	templateFile := filepath.Join(dataDir, "opencode.json")
	if err := os.WriteFile(templateFile, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPENCODE_TEMPLATE_FILE", templateFile)

	// action endpoint (GitLab pipeline trigger in production) always answers 200
	actionServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(actionServer.Close)

	actionsYml := fmt.Sprintf(`
requests:
  "opencode.start": {method: POST, url: "%s/opencode.start"}
  "opencode.stop": {method: POST, url: "%s/opencode.stop"}
  "opencode.health": {method: GET, url: "%s/opencode.health"}
  "VSCODE_START": {method: POST, url: "%s/VSCODE_START"}
  "VSCODE_STOP": {method: POST, url: "%s/VSCODE_STOP"}
  "VSCODE_HEALTH": {method: GET, url: "%s/VSCODE_HEALTH"}
  "workload.sync": {method: POST, url: "%s/workload.sync"}
`, actionServer.URL, actionServer.URL, actionServer.URL, actionServer.URL, actionServer.URL, actionServer.URL, actionServer.URL)
	actionsFile := filepath.Join(dataDir, "actions.yml")
	if err := os.WriteFile(actionsFile, []byte(actionsYml), 0o644); err != nil {
		t.Fatal(err)
	}
	actionsClient, err := actions.NewHttpActions(actionsFile)
	if err != nil {
		t.Fatal(err)
	}

	workloadEngine := engine.NewGitLabEngine(actionsClient, "")
	ocStore := opencode.NewStore()
	ocService := opencode.NewService(ocStore, runtime.NewPortManager(19000), workloadEngine)
	vsStore := vscode.NewStore()
	vsService := vscode.NewService(vsStore, runtime.NewPortManager(19000), workloadEngine)

	sessions := auth.NewSessionManager()
	tokenProvider := gitlab.NewTokenProvider(sessions, auth.NewOIDCClient("https://gitlab.invalid", auth.OIDCConfig{}))

	dispatcher := events.NewDispatcher()
	view := NewUserWorkspacesView()
	dispatcher.RegisterFunc(view.Handle)
	repo, err := NewRepository(filepath.Join(dataDir, "workspace.v2.log"), dispatcher)
	if err != nil {
		t.Fatal(err)
	}
	dispatcher.RegisterFunc(NewWorkloadInitializer(repo).Handle)

	userRepo, err := user.NewRepository(repo.Store())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(repo, userRepo, git.NewGit(), tokenProvider, ocService, vsService)
	controller, err := NewController(repo, service, sessions, view)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := controller.SetUp(mux); err != nil {
		t.Fatal(err)
	}

	vsMux := http.NewServeMux()
	vscode.NewProxyManager(vsStore).SetUp(vsMux, repo)
	vsProxy := sessions.Authenticated(vsMux)

	alice, err := sessions.CreateSession("alice", auth.AuthMethodToken)
	if err != nil {
		t.Fatal(err)
	}
	mallory, err := sessions.CreateSession("mallory", auth.AuthMethodToken)
	if err != nil {
		t.Fatal(err)
	}
	sessions.PutValue(alice.Id, gitlab.TokenKey, gitlab.Token{Value: "alice-token", TokenType: "PRIVATE-TOKEN"})
	sessions.PutValue(mallory.Id, gitlab.TokenKey, gitlab.Token{Value: "mallory-token", TokenType: "PRIVATE-TOKEN"})

	fx := &foreignAccessFixture{
		api:         mux,
		vscodeProxy: vsProxy,
		sessions:    sessions,
		repo:        repo,
		userRepo:    userRepo,
		alice:       alice,
		mallory:     mallory,
		dataDir:     dataDir,
	}

	// alice creates a workspace (workload initializer adds opencode + vscode workloads)
	rec := fx.request(alice.Id, http.MethodPost, "/api/workspace", map[string]string{"name": "alice-ws"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("alice create workspace: got %d: %s", rec.Code, rec.Body.String())
	}
	var created WorkspaceResponse
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	fx.workspaceId = created.Id

	// local origin repo used as project git url
	originBase := t.TempDir()
	srcDir := filepath.Join(originBase, "src")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, srcDir, "init", "-b", "main")
	if err := os.WriteFile(filepath.Join(srcDir, "README.md"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, srcDir, "add", "-A")
	runGit(t, srcDir, "-c", "user.email=alice@example.com", "-c", "user.name=alice", "commit", "-m", "init")
	originGit := filepath.Join(originBase, "origin.git")
	runGit(t, originBase, "clone", "--bare", srcDir, originGit)

	// alice adds two projects: "proj" (cloned on disk) and "proj2" (not initialized)
	for _, p := range []string{"proj", "proj2"} {
		rec = fx.request(alice.Id, http.MethodPost, fmt.Sprintf("/api/workspace/%s/project", fx.workspaceId), map[string]any{
			"path":    p,
			"project": map[string]string{"http_url_to_repo": originGit},
			"branch":  map[string]string{"name": "main"},
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("alice add project %s: got %d: %s", p, rec.Code, rec.Body.String())
		}
	}

	// alice's checkout of "proj" on disk with an uncommitted change
	projDir := filepath.Join(dataDir, fx.workspaceId.String(), "workspace", "proj")
	runGit(t, dataDir, "clone", "--branch", "main", "--depth", "1", originGit, projDir)
	if err := os.WriteFile(filepath.Join(projDir, "dirty.txt"), []byte("uncommitted"), 0o644); err != nil {
		t.Fatal(err)
	}

	ws, err := repo.LoadById(context.Background(), fx.workspaceId)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ws.Projects {
		if p.Path == "proj" {
			fx.projectId = p.Id
		} else if p.Path == "proj2" {
			fx.projectId2 = p.Id
		}
	}
	for _, w := range ws.Workloads {
		switch w.Type {
		case "OpenCode":
			fx.opencodeId = w.Id
		case "VSCode":
			fx.vscodeId = w.Id
		}
	}
	if fx.projectId == uuid.Nil() || fx.projectId2 == uuid.Nil() || fx.opencodeId == uuid.Nil() || fx.vscodeId == uuid.Nil() {
		t.Fatalf("fixture incomplete: projectId=%v projectId2=%v opencodeId=%v vscodeId=%v", fx.projectId, fx.projectId2, fx.opencodeId, fx.vscodeId)
	}

	// alice's opencode workload is "up" (store entry + health action returns 200)
	ocStore.Put(&opencode.OpenCodeRuntimeConfig{
		Command:  opencode.StartOpencodeCommand{WorkloadId: fx.opencodeId, WorkspaceId: fx.workspaceId, Basedir: filepath.Join(dataDir, fx.workspaceId.String())},
		Host:     "127.0.0.1",
		Port:     19500,
		Username: "opencode",
		Password: "password",
	})

	// alice's vscode workload is running behind a local upstream
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("foreign-vscode-upstream"))
	}))
	t.Cleanup(upstream.Close)
	upstreamURL, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	upstreamPort, err := strconv.Atoi(upstreamURL.Port())
	if err != nil {
		t.Fatal(err)
	}
	vsStore.Put(&vscode.VsCodeRuntimeConfig{
		Command:  vscode.StartVscodeCommand{WorkloadId: fx.vscodeId, WorkspaceId: fx.workspaceId},
		Host:     "127.0.0.1",
		Port:     upstreamPort,
		Password: "pw",
	})

	return fx
}

func (fx *foreignAccessFixture) request(sessionId, method, target string, body any) *httptest.ResponseRecorder {
	return requestVia(fx.api, sessionId, method, target, body)
}

func requestVia(handler http.Handler, sessionId, method, target string, body any) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		reader = bytes.NewReader(data)
	}
	req := httptest.NewRequest(method, target, reader)
	if sessionId != "" {
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: sessionId})
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

// assertDenied fails the subtest when the endpoint did NOT deny the request.
// 401/403/404 count as denied, anything else means the foreign resource was touched.
func assertDenied(t *testing.T, method, target string, rec *httptest.ResponseRecorder) {
	t.Helper()
	switch rec.Code {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
		t.Logf("DENIED               %s %s -> %d", method, target, rec.Code)
	default:
		t.Errorf("FOREIGN ACCESS ALLOWED: %s %s -> %d, body: %s", method, target, rec.Code, strings.TrimSpace(rec.Body.String()))
	}
}

// TestForeignAccessIsDenied attempts, for every endpoint, to access alice's
// workspace/project/workloads as mallory. Every subtest that fails lists an
// endpoint that currently allows foreign access.
func TestForeignAccessIsDenied(t *testing.T) {
	fx := newForeignAccessFixture(t)

	ws := fx.workspaceId.String()
	pid := fx.projectId.String()
	pid2 := fx.projectId2.String()
	oc := fx.opencodeId.String()
	vs := fx.vscodeId.String()
	m := fx.mallory.Id

	t.Run("GET /api/workspace lists only own workspaces", func(t *testing.T) {
		rec := fx.request(m, http.MethodGet, "/api/workspace", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("unexpected status %d: %s", rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), ws) {
			t.Errorf("FOREIGN ACCESS ALLOWED: GET /api/workspace leaks foreign workspace id %s in %s", ws, rec.Body.String())
		} else {
			t.Logf("DENIED               GET /api/workspace -> 200, foreign id not listed (body=%s)", rec.Body.String())
		}
	})

	t.Run("GET /api/workspace/{workspaceId}", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s", ws)
		rec := fx.request(m, http.MethodGet, target, nil)
		assertDenied(t, http.MethodGet, target, rec)
		if rec.Code == http.StatusOK && strings.Contains(rec.Body.String(), "alice") {
			t.Errorf("DATA LEAK: response contains owner name of foreign workspace: %s", rec.Body.String())
		}
	})

	t.Run("DELETE /api/workspace/{workspaceId}", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s", ws)
		assertDenied(t, http.MethodDelete, target, fx.request(m, http.MethodDelete, target, nil))
	})

	t.Run("POST /api/workspace/{workspaceId}/project", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/project", ws)
		body := map[string]any{"path": "evil", "project": map[string]string{"http_url_to_repo": "https://example.invalid/x.git"}, "branch": map[string]string{"name": "main"}}
		assertDenied(t, http.MethodPost, target, fx.request(m, http.MethodPost, target, body))
	})

	t.Run("DELETE /api/workspace/{workspaceId}/project/{projectId}", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/project/%s", ws, pid)
		assertDenied(t, http.MethodDelete, target, fx.request(m, http.MethodDelete, target, nil))
	})

	t.Run("GET /api/workspace/{workspaceId}/project/{projectId}/status", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/project/%s/status", ws, pid)
		assertDenied(t, http.MethodGet, target, fx.request(m, http.MethodGet, target, nil))
	})

	t.Run("POST /api/workspace/{workspaceId}/project/{projectId}/init", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/project/%s/init", ws, pid2)
		assertDenied(t, http.MethodPost, target, fx.request(m, http.MethodPost, target, nil))
	})

	t.Run("POST /api/workspace/{workspaceId}/project/{projectId}/commit", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/project/%s/commit", ws, pid)
		assertDenied(t, http.MethodPost, target, fx.request(m, http.MethodPost, target, map[string]string{"message": "mallory was here"}))
	})

	t.Run("POST /api/workspace/{workspaceId}/project/{projectId}/push", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/project/%s/push", ws, pid)
		assertDenied(t, http.MethodPost, target, fx.request(m, http.MethodPost, target, map[string]string{"branch": "main"}))
	})

	t.Run("GET /api/workspace/{workspaceId}/project/{projectId}/download/zip", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/project/%s/download/zip", ws, pid)
		assertDenied(t, http.MethodGet, target, fx.request(m, http.MethodGet, target, nil))
	})

	t.Run("GET /api/workspace/{workspaceId}/project/{projectId}/download/patch", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/project/%s/download/patch", ws, pid)
		assertDenied(t, http.MethodGet, target, fx.request(m, http.MethodGet, target, nil))
	})

	t.Run("GET /api/workspace/{workspaceId}/download/zip", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/download/zip", ws)
		assertDenied(t, http.MethodGet, target, fx.request(m, http.MethodGet, target, nil))
	})

	t.Run("GET /api/workspace/{workspaceId}/workload/{workloadId}/status", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/workload/%s/status", ws, oc)
		assertDenied(t, http.MethodGet, target, fx.request(m, http.MethodGet, target, nil))
	})

	t.Run("POST /api/workspace/{workspaceId}/workload/{workloadId}/run", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/workload/%s/run", ws, oc)
		assertDenied(t, http.MethodPost, target, fx.request(m, http.MethodPost, target, nil))
	})

	t.Run("POST /api/workspace/{workspaceId}/workload/{workloadId}/stop", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/workload/%s/stop", ws, oc)
		assertDenied(t, http.MethodPost, target, fx.request(m, http.MethodPost, target, nil))
	})

	t.Run("POST /api/workspace/{workspaceId}/workload/{workloadId}/reset", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/workload/%s/reset", ws, oc)
		assertDenied(t, http.MethodPost, target, fx.request(m, http.MethodPost, target, nil))
	})

	t.Run("POST /api/workspace/{workspaceId}/workload/{workloadId}/activate", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/workload/%s/activate", ws, oc)
		rec := fx.request(m, http.MethodPost, target, map[string]string{"location": "/"})
		assertDenied(t, http.MethodPost, target, rec)
		if sess, err := fx.sessions.Validate(m); err == nil && sess.ActiveWorkload.WorkloadId == fx.opencodeId {
			t.Errorf("SESSION HIJACK: mallory's session ActiveWorkload now points to alice's workload %s", fx.opencodeId)
		}
	})

	t.Run("POST /api/workspace/{workspaceId}/vscode", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/vscode", ws)
		assertDenied(t, http.MethodPost, target, fx.request(m, http.MethodPost, target, nil))
	})

	t.Run("GET /api/workspace/{workspaceId}/vscode", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/vscode", ws)
		assertDenied(t, http.MethodGet, target, fx.request(m, http.MethodGet, target, nil))
	})

	t.Run("GET /-/workspace/{workspaceId}/workload/{workloadId}/vscode/ proxy", func(t *testing.T) {
		target := fmt.Sprintf("/-/workspace/%s/workload/%s/vscode/", ws, vs)
		rec := requestVia(fx.vscodeProxy, m, http.MethodGet, target, nil)
		assertDenied(t, http.MethodGet, target, rec)
		if strings.Contains(rec.Body.String(), "foreign-vscode-upstream") {
			t.Errorf("FOREIGN PROXY ACCESS: response contains upstream data of alice's vscode workload")
		}
	})

	t.Run("POST /api/workload/state without session cookie is intentionally open", func(t *testing.T) {
		rec := fx.request("", http.MethodPost, "/api/workload/state", []any{})
		if rec.Code != http.StatusOK {
			t.Errorf("expected 200 for the intentionally unauthenticated sync endpoint, got %d", rec.Code)
		} else {
			t.Logf("ACCEPTED BY DESIGN   POST /api/workload/state -> %d without cookie", rec.Code)
		}
	})
}
