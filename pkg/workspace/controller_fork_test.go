package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gtihub.com/mwildt/git-works/pkg/auth"
)

func TestWorkspaceFork(t *testing.T) {
	fx := newForeignAccessFixture(t)

	ws := fx.workspaceId.String()
	a := fx.alice.Id
	m := fx.mallory.Id

	t.Run("foreign user cannot fork", func(t *testing.T) {
		rec := fx.request(m, http.MethodPost, fmt.Sprintf("/api/workspace/%s/fork", ws), map[string]string{"name": "evil-fork"})
		if rec.Code != http.StatusNotFound {
			t.Errorf("expected 404 for foreign fork, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	var forked WorkspaceResponse
	t.Run("owner can fork with default name", func(t *testing.T) {
		rec := fx.request(a, http.MethodPost, fmt.Sprintf("/api/workspace/%s/fork", ws), map[string]string{})
		if rec.Code != http.StatusCreated {
			t.Fatalf("fork failed: got %d: %s", rec.Code, rec.Body.String())
		}
		if err := json.NewDecoder(rec.Body).Decode(&forked); err != nil {
			t.Fatal(err)
		}
		if forked.Name != "alice-ws-fork" {
			t.Errorf("expected default name alice-ws-fork, got %q", forked.Name)
		}
		if forked.Owner != "alice" || forked.Access != AccessOwner {
			t.Errorf("expected owner alice with access owner, got %q/%q", forked.Owner, forked.Access)
		}
		if len(forked.Projects) != 2 {
			t.Errorf("expected 2 copied projects, got %d", len(forked.Projects))
		}
		if forked.Id == fx.workspaceId {
			t.Errorf("fork must create a new workspace id")
		}
	})

	t.Run("forked workspace contains copied project events", func(t *testing.T) {
		ctx := auth.WithSession(context.Background(), auth.Session{Username: "alice"})
		forkedWs, err := fx.repo.LoadById(ctx, forked.Id)
		if err != nil {
			t.Fatal(err)
		}
		if len(forkedWs.Projects) != 2 {
			t.Fatalf("expected 2 projects in forked workspace, got %d", len(forkedWs.Projects))
		}
		paths := map[string]bool{}
		for _, p := range forkedWs.Projects {
			paths[p.Path] = true
		}
		if !paths["proj"] || !paths["proj2"] {
			t.Errorf("expected projects proj and proj2, got %v", paths)
		}
	})

	t.Run("fork copies workspace files to disk", func(t *testing.T) {
		dirty := filepath.Join(fx.dataDir, forked.Id.String(), "workspace", "proj", "dirty.txt")
		content, err := os.ReadFile(dirty)
		if err != nil {
			t.Fatalf("expected copied file %s: %s", dirty, err)
		}
		if strings.TrimSpace(string(content)) != "uncommitted" {
			t.Errorf("unexpected content of copied file: %q", content)
		}
	})

	t.Run("forked workspace is listed for the owner", func(t *testing.T) {
		rec := fx.request(a, http.MethodGet, "/api/workspace", nil)
		if !strings.Contains(rec.Body.String(), forked.Id.String()) {
			t.Errorf("forked workspace not listed for alice: %s", rec.Body.String())
		}
	})

	t.Run("reader can fork a shared workspace", func(t *testing.T) {
		rec := fx.request(a, http.MethodPost, fmt.Sprintf("/api/workspace/%s/reader", ws), map[string]string{"username": "mallory"})
		if rec.Code != http.StatusCreated {
			t.Fatalf("share failed: %d", rec.Code)
		}
		rec = fx.request(m, http.MethodPost, fmt.Sprintf("/api/workspace/%s/fork", ws), map[string]string{"name": "mallory-fork"})
		if rec.Code != http.StatusCreated {
			t.Fatalf("reader fork failed: got %d: %s", rec.Code, rec.Body.String())
		}
		var readerFork WorkspaceResponse
		if err := json.NewDecoder(rec.Body).Decode(&readerFork); err != nil {
			t.Fatal(err)
		}
		if readerFork.Owner != "mallory" {
			t.Errorf("reader fork must be owned by mallory, got %q", readerFork.Owner)
		}
		if len(readerFork.Projects) != 2 {
			t.Errorf("expected 2 copied projects in reader fork, got %d", len(readerFork.Projects))
		}
	})
}
