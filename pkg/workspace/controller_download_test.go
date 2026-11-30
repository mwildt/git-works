package workspace

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectDownload(t *testing.T) {
	fx := newForeignAccessFixture(t)

	ws := fx.workspaceId.String()
	zipTarget := fmt.Sprintf("/api/workspace/%s/project/%s/download/zip", ws, fx.projectId)
	patchTarget := fmt.Sprintf("/api/workspace/%s/project/%s/download/patch", ws, fx.projectId)

	t.Run("zip enthaelt Arbeitsstand ohne .git", func(t *testing.T) {
		rec := fx.request(fx.alice.Id, http.MethodGet, zipTarget, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/zip" {
			t.Errorf("unexpected Content-Type %q", ct)
		}
		cd := rec.Header().Get("Content-Disposition")
		if !strings.Contains(cd, "attachment") || !strings.Contains(cd, "proj-main.zip") {
			t.Errorf("unexpected Content-Disposition %q", cd)
		}
		zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
		if err != nil {
			t.Fatalf("response is not a valid zip: %v", err)
		}
		names := map[string]bool{}
		for _, f := range zr.File {
			names[f.Name] = true
			if strings.HasPrefix(f.Name, ".git") || strings.Contains(f.Name, "/.git") {
				t.Errorf("zip enthaelt .git-Eintrag %q", f.Name)
			}
		}
		if !names["README.md"] {
			t.Errorf("zip enthaelt README.md nicht, Eintraege: %v", names)
		}
		if !names["dirty.txt"] {
			t.Errorf("zip enthaelt uncommittete Datei dirty.txt nicht, Eintraege: %v", names)
		}
	})

	t.Run("patch mit nur untracked Aenderungen enthaelt new-file-diff", func(t *testing.T) {
		rec := fx.request(fx.alice.Id, http.MethodGet, patchTarget, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		cd := rec.Header().Get("Content-Disposition")
		if !strings.Contains(cd, "attachment") || !strings.Contains(cd, "proj-main.patch") {
			t.Errorf("unexpected Content-Disposition %q", cd)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "diff --git a/dirty.txt b/dirty.txt") || !strings.Contains(body, "new file mode") {
			t.Errorf("patch enthaelt dirty.txt nicht als new-file-diff, body:\n%s", body)
		}
		if strings.Contains(body, "Subject: [PATCH]") {
			t.Errorf("patch enthaelt unerwartet einen format-patch Subject, body:\n%s", body)
		}
	})

	t.Run("patch enthaelt getrackte Arbeitsstand-Aenderungen als git diff", func(t *testing.T) {
		projDir := filepath.Join(fx.dataDir, fx.workspaceId.String(), "workspace", "proj")
		if err := os.WriteFile(filepath.Join(projDir, "README.md"), []byte("hello changed"), 0o644); err != nil {
			t.Fatal(err)
		}
		rec := fx.request(fx.alice.Id, http.MethodGet, patchTarget, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if !strings.Contains(body, "diff --git a/README.md") {
			t.Errorf("patch enthaelt kein diff --git a/README.md, body:\n%s", body)
		}
		if strings.Contains(body, "Subject: [PATCH]") {
			t.Errorf("patch enthaelt unerwartet einen format-patch Subject, body:\n%s", body)
		}
	})

	t.Run("patch enthaelt Commits und Arbeitsstand", func(t *testing.T) {
		projDir := filepath.Join(fx.dataDir, fx.workspaceId.String(), "workspace", "proj")
		runGit(t, projDir, "add", "-A")
		runGit(t, projDir, "commit", "-m", "lokale Aenderung")
		if err := os.WriteFile(filepath.Join(projDir, "README.md"), []byte("hello changed again"), 0o644); err != nil {
			t.Fatal(err)
		}

		rec := fx.request(fx.alice.Id, http.MethodGet, patchTarget, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if !strings.Contains(body, "Subject: [PATCH] lokale Aenderung") {
			t.Errorf("patch enthaelt keinen format-patch Subject, body:\n%s", body)
		}
		if strings.Count(body, "diff --git a/README.md") < 2 {
			t.Errorf("patch enthaelt README.md nicht in Commit- und Worktree-Diff, body:\n%s", body)
		}
	})

	t.Run("patch ohne jegliche Aenderungen ist 404", func(t *testing.T) {
		fxClean := newForeignAccessFixture(t)
		projDir := filepath.Join(fxClean.dataDir, fxClean.workspaceId.String(), "workspace", "proj")
		if err := os.Remove(filepath.Join(projDir, "dirty.txt")); err != nil {
			t.Fatal(err)
		}
		target := fmt.Sprintf("/api/workspace/%s/project/%s/download/patch", fxClean.workspaceId, fxClean.projectId)
		rec := fxClean.request(fxClean.alice.Id, http.MethodGet, target, nil)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("zip fuer nicht initialisiertes Projekt ist 404", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/project/%s/download/zip", ws, fx.projectId2)
		rec := fx.request(fx.alice.Id, http.MethodGet, target, nil)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("patch fuer nicht initialisiertes Projekt ist 404", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/project/%s/download/patch", ws, fx.projectId2)
		rec := fx.request(fx.alice.Id, http.MethodGet, target, nil)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("ungueltiges Format ist 400", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/project/%s/download/tar", ws, fx.projectId)
		rec := fx.request(fx.alice.Id, http.MethodGet, target, nil)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("unbekanntes Projekt ist 404", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/project/%s/download/zip", ws, "00000000-0000-0000-0000-000000000000")
		rec := fx.request(fx.alice.Id, http.MethodGet, target, nil)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestWorkspaceDownloadZip(t *testing.T) {
	fx := newForeignAccessFixture(t)

	target := fmt.Sprintf("/api/workspace/%s/download/zip", fx.workspaceId)

	t.Run("zip enthaelt alle Projekte ohne .git", func(t *testing.T) {
		rec := fx.request(fx.alice.Id, http.MethodGet, target, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/zip" {
			t.Errorf("unexpected Content-Type %q", ct)
		}
		cd := rec.Header().Get("Content-Disposition")
		if !strings.Contains(cd, "attachment") || !strings.Contains(cd, "alice-ws.zip") {
			t.Errorf("unexpected Content-Disposition %q", cd)
		}
		zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
		if err != nil {
			t.Fatalf("response is not a valid zip: %v", err)
		}
		names := map[string]bool{}
		for _, f := range zr.File {
			names[f.Name] = true
			if strings.Contains(f.Name, ".git") {
				t.Errorf("zip enthaelt .git-Eintrag %q", f.Name)
			}
		}
		if !names["proj/README.md"] {
			t.Errorf("zip enthaelt proj/README.md nicht, Eintraege: %v", names)
		}
		if !names["proj/dirty.txt"] {
			t.Errorf("zip enthaelt proj/dirty.txt nicht, Eintraege: %v", names)
		}
	})

	t.Run("unbekannter Workspace ist 404", func(t *testing.T) {
		rec := fx.request(fx.alice.Id, http.MethodGet, "/api/workspace/00000000-0000-0000-0000-000000000000/download/zip", nil)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}
