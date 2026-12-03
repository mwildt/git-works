package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// TestWorkspaceSharingReadOnly verifies that a reader can see the workspace,
// its projects and workload status, but cannot perform any write operation
// (especially not start workloads).
func TestWorkspaceSharingReadOnly(t *testing.T) {
	fx := newForeignAccessFixture(t)

	ws := fx.workspaceId.String()
	pid := fx.projectId.String()
	oc := fx.opencodeId.String()
	a := fx.alice.Id
	m := fx.mallory.Id

	// alice shares the workspace read-only with mallory
	rec := fx.request(a, http.MethodPost, fmt.Sprintf("/api/workspace/%s/reader", ws), map[string]string{"username": "mallory"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("alice share with mallory: got %d: %s", rec.Code, rec.Body.String())
	}

	t.Run("GET /api/workspace lists shared workspace with access=read", func(t *testing.T) {
		rec := fx.request(m, http.MethodGet, "/api/workspace", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("unexpected status %d: %s", rec.Code, rec.Body.String())
		}
		var list []UserWorkspace
		if err := json.NewDecoder(rec.Body).Decode(&list); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, item := range list {
			if item.Id == fx.workspaceId {
				found = true
				if item.Access != AccessRead {
					t.Errorf("expected access=%q for shared workspace, got %q", AccessRead, item.Access)
				}
			}
		}
		if !found {
			t.Errorf("shared workspace %s not listed for reader, body: %s", ws, rec.Body.String())
		}
	})

	t.Run("GET /api/workspace/{id} allowed for reader with access=read", func(t *testing.T) {
		rec := fx.request(m, http.MethodGet, fmt.Sprintf("/api/workspace/%s", ws), nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("reader got %d: %s", rec.Code, rec.Body.String())
		}
		var body WorkspaceResponse
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Access != AccessRead {
			t.Errorf("expected access=%q, got %q", AccessRead, body.Access)
		}
		if len(body.Projects) != 2 {
			t.Errorf("expected 2 projects visible for reader, got %d", len(body.Projects))
		}
		foundReader := false
		for _, r := range body.Readers {
			if r == "mallory" {
				foundReader = true
			}
		}
		if !foundReader {
			t.Errorf("readers list does not contain mallory: %v", body.Readers)
		}
	})

	t.Run("GET readers list allowed for reader", func(t *testing.T) {
		rec := fx.request(m, http.MethodGet, fmt.Sprintf("/api/workspace/%s/readers", ws), nil)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "mallory") {
			t.Errorf("expected 200 with mallory in readers, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("GET project status allowed for reader", func(t *testing.T) {
		rec := fx.request(m, http.MethodGet, fmt.Sprintf("/api/workspace/%s/project/%s/status", ws, pid), nil)
		if rec.Code != http.StatusOK {
			t.Errorf("reader project status: got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("GET workload status allowed for reader", func(t *testing.T) {
		rec := fx.request(m, http.MethodGet, fmt.Sprintf("/api/workspace/%s/workload/%s/status", ws, oc), nil)
		if rec.Code != http.StatusOK {
			t.Errorf("reader workload status: got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("reader cannot start workloads", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/workload/%s/run", ws, oc)
		rec := fx.request(m, http.MethodPost, target, nil)
		if rec.Code != http.StatusForbidden {
			t.Errorf("reader run: expected 403, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("reader cannot stop/reset/activate workloads", func(t *testing.T) {
		for _, suffix := range []string{"stop", "reset", "activate"} {
			target := fmt.Sprintf("/api/workspace/%s/workload/%s/%s", ws, oc, suffix)
			body := any(nil)
			if suffix == "activate" {
				body = map[string]string{"location": "/"}
			}
			rec := fx.request(m, http.MethodPost, target, body)
			if rec.Code != http.StatusForbidden {
				t.Errorf("reader %s: expected 403, got %d: %s", suffix, rec.Code, rec.Body.String())
			}
		}
	})

	t.Run("reader cannot mutate projects", func(t *testing.T) {
		rec := fx.request(m, http.MethodPost, fmt.Sprintf("/api/workspace/%s/project", ws), map[string]any{
			"path": "evil", "project": map[string]string{"http_url_to_repo": "https://example.invalid/x.git"}, "branch": map[string]string{"name": "main"},
		})
		if rec.Code != http.StatusForbidden {
			t.Errorf("reader add project: expected 403, got %d", rec.Code)
		}
		rec = fx.request(m, http.MethodDelete, fmt.Sprintf("/api/workspace/%s/project/%s", ws, pid), nil)
		if rec.Code != http.StatusForbidden {
			t.Errorf("reader delete project: expected 403, got %d", rec.Code)
		}
		rec = fx.request(m, http.MethodPost, fmt.Sprintf("/api/workspace/%s/project/%s/init", ws, pid), nil)
		if rec.Code != http.StatusForbidden {
			t.Errorf("reader init: expected 403, got %d", rec.Code)
		}
		rec = fx.request(m, http.MethodPost, fmt.Sprintf("/api/workspace/%s/project/%s/commit", ws, pid), map[string]string{"message": "x"})
		if rec.Code != http.StatusForbidden {
			t.Errorf("reader commit: expected 403, got %d", rec.Code)
		}
		rec = fx.request(m, http.MethodPost, fmt.Sprintf("/api/workspace/%s/project/%s/push", ws, pid), map[string]string{"branch": "main"})
		if rec.Code != http.StatusForbidden {
			t.Errorf("reader push: expected 403, got %d", rec.Code)
		}
	})

	t.Run("reader cannot delete workspace or manage readers", func(t *testing.T) {
		rec := fx.request(m, http.MethodDelete, fmt.Sprintf("/api/workspace/%s", ws), nil)
		if rec.Code != http.StatusForbidden {
			t.Errorf("reader delete workspace: expected 403, got %d", rec.Code)
		}
		rec = fx.request(m, http.MethodPost, fmt.Sprintf("/api/workspace/%s/reader", ws), map[string]string{"username": "eve"})
		if rec.Code != http.StatusForbidden {
			t.Errorf("reader add reader: expected 403, got %d", rec.Code)
		}
		rec = fx.request(m, http.MethodDelete, fmt.Sprintf("/api/workspace/%s/reader/mallory", ws), nil)
		if rec.Code != http.StatusForbidden {
			t.Errorf("reader remove reader: expected 403, got %d", rec.Code)
		}
		rec = fx.request(m, http.MethodPost, fmt.Sprintf("/api/workspace/%s/vscode", ws), nil)
		if rec.Code != http.StatusForbidden {
			t.Errorf("reader create vscode: expected 403, got %d", rec.Code)
		}
	})

	t.Run("user aggregate tracks the grant", func(t *testing.T) {
		u, err := fx.userRepo.LoadByUsername(context.Background(), "mallory")
		if err != nil {
			t.Fatalf("user aggregate for mallory not found: %s", err)
		}
		if len(u.SharedWorkspaces) != 1 || u.SharedWorkspaces[0].WorkspaceId != fx.workspaceId {
			t.Errorf("expected shared workspace %s on user aggregate, got %+v", ws, u.SharedWorkspaces)
		}
	})

	// alice revokes the access again
	rec = fx.request(a, http.MethodDelete, fmt.Sprintf("/api/workspace/%s/reader/mallory", ws), nil)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("alice revoke: got %d: %s", rec.Code, rec.Body.String())
	}

	t.Run("after revoke reader gets 404 again", func(t *testing.T) {
		rec := fx.request(m, http.MethodGet, fmt.Sprintf("/api/workspace/%s", ws), nil)
		if rec.Code != http.StatusNotFound {
			t.Errorf("expected 404 after revoke, got %d", rec.Code)
		}
		rec = fx.request(m, http.MethodGet, "/api/workspace", nil)
		if strings.Contains(rec.Body.String(), ws) {
			t.Errorf("shared workspace still listed after revoke: %s", rec.Body.String())
		}
	})

	t.Run("user aggregate no longer has the workspace", func(t *testing.T) {
		u, err := fx.userRepo.LoadByUsername(context.Background(), "mallory")
		if err != nil {
			t.Fatalf("user aggregate for mallory not found: %s", err)
		}
		if len(u.SharedWorkspaces) != 0 {
			t.Errorf("expected no shared workspaces after revoke, got %+v", u.SharedWorkspaces)
		}
	})

	t.Run("owner cannot share with self or twice", func(t *testing.T) {
		rec := fx.request(a, http.MethodPost, fmt.Sprintf("/api/workspace/%s/reader", ws), map[string]string{"username": "alice"})
		if rec.Code == http.StatusCreated {
			t.Errorf("sharing with owner should fail")
		}
		rec = fx.request(a, http.MethodPost, fmt.Sprintf("/api/workspace/%s/reader", ws), map[string]string{"username": "mallory"})
		if rec.Code != http.StatusCreated {
			t.Fatalf("re-grant: got %d: %s", rec.Code, rec.Body.String())
		}
		rec = fx.request(a, http.MethodPost, fmt.Sprintf("/api/workspace/%s/reader", ws), map[string]string{"username": "mallory"})
		if rec.Code == http.StatusCreated {
			t.Errorf("sharing twice should fail")
		}
	})
}
