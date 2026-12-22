package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gtihub.com/mwildt/git-works/pkg/git"
)

func TestProjectGitActionEndpoints(t *testing.T) {
	fx := newForeignAccessFixture(t)

	for _, action := range []string{"fetch", "pull-rebase"} {
		t.Run(action+" owner", func(t *testing.T) {
			target := fmt.Sprintf("/api/workspace/%s/project/%s/%s", fx.workspaceId, fx.projectId, action)
			rec := fx.request(fx.alice.Id, http.MethodPost, target, map[string]string{})
			if rec.Code != http.StatusAccepted {
				t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusAccepted, rec.Body.String())
			}
		})

		t.Run(action+" rejects unknown worktree", func(t *testing.T) {
			target := fmt.Sprintf("/api/workspace/%s/project/%s/%s", fx.workspaceId, fx.projectId, action)
			rec := fx.request(fx.alice.Id, http.MethodPost, target, map[string]string{"worktree": "../unknown"})
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusNotFound, rec.Body.String())
			}
		})

		t.Run(action+" denies foreign user", func(t *testing.T) {
			target := fmt.Sprintf("/api/workspace/%s/project/%s/%s", fx.workspaceId, fx.projectId, action)
			rec := fx.request(fx.mallory.Id, http.MethodPost, target, map[string]string{})
			assertDenied(t, http.MethodPost, target, rec)
		})
	}
}

func TestProjectStatusIncludesUpstream(t *testing.T) {
	fx := newForeignAccessFixture(t)
	target := fmt.Sprintf("/api/workspace/%s/project/%s/status", fx.workspaceId, fx.projectId)
	rec := fx.request(fx.alice.Id, http.MethodGet, target, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var status ProjectStatus
	if err := json.NewDecoder(rec.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	if status.Upstream != "origin/main" {
		t.Fatalf("upstream = %q, want origin/main", status.Upstream)
	}
}

func TestPullRebaseEndpointReturnsGitError(t *testing.T) {
	fx := newForeignAccessFixture(t)
	workspace, err := fx.repo.LoadById(context.Background(), fx.workspaceId)
	if err != nil {
		t.Fatal(err)
	}
	project, ok := workspace.ProjectById(fx.projectId)
	if !ok {
		t.Fatal("project not found")
	}

	other := filepath.Join(t.TempDir(), "other")
	runGit(t, filepath.Dir(other), "clone", project.GitUrl, other)
	if err := os.WriteFile(filepath.Join(other, "README.md"), []byte("remote"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, other, "add", "README.md")
	runGit(t, other, "-c", "user.email=other@example.com", "-c", "user.name=other", "commit", "-m", "remote")
	runGit(t, other, "push", "origin", "main")

	projectDir := filepath.Join(fx.dataDir, fx.workspaceId.String(), "workspace", "proj")
	if err := os.WriteFile(filepath.Join(projectDir, "README.md"), []byte("local"), 0o644); err != nil {
		t.Fatal(err)
	}
	target := fmt.Sprintf("/api/workspace/%s/project/%s/pull-rebase", fx.workspaceId, fx.projectId)
	rec := fx.request(fx.alice.Id, http.MethodPost, target, map[string]string{})
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusConflict, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "git pull --rebase failed") {
		t.Fatalf("response %q does not contain git command error", rec.Body.String())
	}
}

func TestSendErrorIncludesGitCommandOutput(t *testing.T) {
	rec := httptest.NewRecorder()
	sendError(rec, &git.CommandError{
		Command: "pull --rebase",
		Output:  "CONFLICT (content): Merge conflict in README.md",
		Err:     errors.New("exit status 1"),
	})

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusConflict)
	}
	if !strings.Contains(rec.Body.String(), "CONFLICT (content)") {
		t.Fatalf("response %q does not contain git output", rec.Body.String())
	}
}
