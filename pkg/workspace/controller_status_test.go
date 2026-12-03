package workspace

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"testing"

	"gtihub.com/mwildt/git-works/pkg/git"
)

func TestProjectStatusWorktreeRelPath(t *testing.T) {
	fx := newForeignAccessFixture(t)

	projDir := filepath.Join(fx.dataDir, fx.workspaceId.String(), "workspace", "proj")
	linked := filepath.Join(t.TempDir(), "linked-wt")
	runGit(t, projDir, "worktree", "add", "-b", "wt-branch", linked)

	target := fmt.Sprintf("/api/workspace/%s/project/%s/status", fx.workspaceId, fx.projectId)
	rec := fx.request(fx.alice.Id, http.MethodGet, target, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var status ProjectStatus
	if err := json.NewDecoder(rec.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	if len(status.Worktrees) != 2 {
		t.Fatalf("expected 2 worktrees, got %d: %+v", len(status.Worktrees), status.Worktrees)
	}
	byPath := map[string]git.Worktree{}
	for _, wt := range status.Worktrees {
		byPath[wt.Path] = wt
	}
	mainWt, ok := byPath[projDir]
	if !ok {
		t.Fatalf("main worktree %q not in status: %+v", projDir, status.Worktrees)
	}
	if mainWt.RelPath != "proj" {
		t.Errorf("expected rel_path %q for main worktree, got %q", "proj", mainWt.RelPath)
	}
	linkedWt, ok := byPath[linked]
	if !ok {
		t.Fatalf("linked worktree %q not in status: %+v", linked, status.Worktrees)
	}
	if linkedWt.RelPath != linked {
		t.Errorf("expected absolute path as rel_path fallback for worktree outside the workspace, got %q", linkedWt.RelPath)
	}
	if linkedWt.Branch != "wt-branch" {
		t.Errorf("expected branch wt-branch for linked worktree, got %q", linkedWt.Branch)
	}
}
