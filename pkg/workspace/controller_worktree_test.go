package workspace

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runGitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// setupWorktree legt im geklonten Projekt "proj" von alice einen zusaetzlichen
// Worktree an und liefert seinen relativen Pfad zum Projektverzeichnis.
func setupWorktree(t *testing.T, fx *foreignAccessFixture) (wtDir string, wtRel string) {
	t.Helper()
	projDir := filepath.Join(fx.dataDir, fx.workspaceId.String(), "workspace", "proj")
	wtDir = filepath.Join(fx.dataDir, fx.workspaceId.String(), "wt-feature")
	runGit(t, projDir, "worktree", "add", wtDir, "-b", "feature-wt")
	rel, err := filepath.Rel(projDir, wtDir)
	if err != nil {
		t.Fatal(err)
	}
	return wtDir, filepath.ToSlash(rel)
}

func TestProjectWorktreeActions(t *testing.T) {
	fx := newForeignAccessFixture(t)
	wtDir, wtRel := setupWorktree(t, fx)

	ws := fx.workspaceId.String()
	pid := fx.projectId.String()
	a := fx.alice.Id
	m := fx.mallory.Id

	t.Run("status lists worktree with relative path", func(t *testing.T) {
		rec := fx.request(a, http.MethodGet, fmt.Sprintf("/api/workspace/%s/project/%s/status", ws, pid), nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("status: %d %s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), wtRel) {
			t.Errorf("status does not contain relative worktree path %q: %s", wtRel, rec.Body.String())
		}
	})

	t.Run("status for worktree returns its branch", func(t *testing.T) {
		rec := fx.request(a, http.MethodGet, fmt.Sprintf("/api/workspace/%s/project/%s/status?worktree=%s", ws, pid, wtRel), nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("worktree status: %d %s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "feature-wt") {
			t.Errorf("worktree status should report branch feature-wt: %s", rec.Body.String())
		}
	})

	t.Run("unknown worktree is 404", func(t *testing.T) {
		rec := fx.request(a, http.MethodGet, fmt.Sprintf("/api/workspace/%s/project/%s/status?worktree=../evil", ws, pid), nil)
		if rec.Code != http.StatusNotFound {
			t.Errorf("expected 404 for unknown worktree, got %d", rec.Code)
		}
	})

	t.Run("foreign user cannot use worktree endpoints", func(t *testing.T) {
		rec := fx.request(m, http.MethodGet, fmt.Sprintf("/api/workspace/%s/project/%s/status?worktree=%s", ws, pid, wtRel), nil)
		if rec.Code != http.StatusNotFound {
			t.Errorf("expected 404 for foreign user, got %d", rec.Code)
		}
	})

	t.Run("commit in worktree", func(t *testing.T) {
		if err := os.WriteFile(filepath.Join(wtDir, "wt-file.txt"), []byte("worktree change"), 0o644); err != nil {
			t.Fatal(err)
		}
		rec := fx.request(a, http.MethodPost, fmt.Sprintf("/api/workspace/%s/project/%s/commit", ws, pid), map[string]string{
			"message":  "wt commit",
			"worktree": wtRel,
		})
		if rec.Code != http.StatusAccepted {
			t.Fatalf("worktree commit: got %d: %s", rec.Code, rec.Body.String())
		}
		log := runGitOut(t, wtDir, "log", "-1", "--pretty=format:%s")
		if log != "wt commit" {
			t.Errorf("expected commit 'wt commit' in worktree, got %q", log)
		}
		// Haupt-Worktree bleibt unberuehrt
		status := runGitOut(t, filepath.Join(fx.dataDir, ws, "workspace", "proj"), "status", "--porcelain")
		if !strings.Contains(status, "dirty.txt") {
			t.Errorf("main worktree should still have dirty.txt uncommitted: %q", status)
		}
	})

	t.Run("push from worktree", func(t *testing.T) {
		rec := fx.request(a, http.MethodPost, fmt.Sprintf("/api/workspace/%s/project/%s/push", ws, pid), map[string]string{
			"branch":   "feature-wt",
			"worktree": wtRel,
		})
		if rec.Code != http.StatusAccepted {
			t.Fatalf("worktree push: got %d: %s", rec.Code, rec.Body.String())
		}
		// Shallow-Clone des Fixtures legt keinen remote-tracking ref an; daher
		// die Upstream-Konfiguration direkt pruefen.
		merge := runGitOut(t, wtDir, "config", "branch.feature-wt.merge")
		remote := runGitOut(t, wtDir, "config", "branch.feature-wt.remote")
		if merge != "refs/heads/feature-wt" || remote != "origin" {
			t.Errorf("expected upstream origin/feature-wt, got %s/%s", remote, merge)
		}
	})

	t.Run("download zip of worktree contains its files but no .git", func(t *testing.T) {
		rec := fx.request(a, http.MethodGet, fmt.Sprintf("/api/workspace/%s/project/%s/download/zip?worktree=%s", ws, pid, wtRel), nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("worktree zip: got %d: %s", rec.Code, rec.Body.String())
		}
		if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "feature-wt") {
			t.Errorf("expected filename to contain worktree label, got %q", cd)
		}
		zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
		if err != nil {
			t.Fatal(err)
		}
		names := map[string]bool{}
		for _, f := range zr.File {
			names[f.Name] = true
		}
		if !names["wt-file.txt"] {
			t.Errorf("worktree zip should contain wt-file.txt, files: %v", names)
		}
		if names[".git"] || names[".git/"] {
			t.Errorf("worktree zip must not contain .git")
		}
		for n := range names {
			if strings.HasPrefix(n, ".git") {
				t.Errorf("worktree zip must not contain .git entries, found %q", n)
			}
		}
	})

	t.Run("download patch of worktree", func(t *testing.T) {
		// uncommitted change im Worktree erzeugen
		if err := os.WriteFile(filepath.Join(wtDir, "wt-uncommitted.txt"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		rec := fx.request(a, http.MethodGet, fmt.Sprintf("/api/workspace/%s/project/%s/download/patch?worktree=%s", ws, pid, wtRel), nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("worktree patch: got %d: %s", rec.Code, rec.Body.String())
		}
		body, _ := io.ReadAll(rec.Body)
		if !strings.Contains(string(body), "wt-uncommitted.txt") {
			t.Errorf("worktree patch should contain wt-uncommitted.txt")
		}
	})
}
