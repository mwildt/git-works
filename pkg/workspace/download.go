package workspace

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"gtihub.com/mwildt/git-works/pkg/workspace/domain"
)

// resolveProjectDir liefert das Projektverzeichnis innerhalb des Workspace und
// stellt sicher, dass project.Path nicht aus dem Workspace-Verzeichnis ausbricht.
func resolveProjectDir(workspace *Workspace, project Project) (string, error) {
	base := workspace.WorkspaceDir()
	dir := filepath.Join(base, project.Path)
	if !domain.IsSubPath(base, dir) {
		return "", Forbidden
	}
	return dir, nil
}

// checkProjectDir prueft vor dem Schreiben der Response-Header, ob das
// Projektverzeichnis existiert, damit Fehlerseiten mit korrektem Status
// geliefert werden koennen.
func checkProjectDir(workspace *Workspace, project Project) (string, error) {
	dir, err := resolveProjectDir(workspace, project)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return "", NotFound
	}
	return dir, nil
}

// ProjectZip schreibt den aktuellen Arbeitsstand des Projekts bzw. des
// angegebenen Worktrees (ohne .git) als ZIP-Archiv nach w.
func (s *Service) ProjectZip(ctx context.Context, workspace *Workspace, project Project, w io.Writer, worktree string) error {
	dir, _, err := s.worktreeDir(workspace, project, worktree)
	if err != nil {
		return err
	}
	return writeDirZip(dir, w)
}

// WorkspaceZip schreibt das gesamte Workspace-Verzeichnis (alle Projekte,
// jeweils ohne .git) als ZIP-Archiv nach w.
func (s *Service) WorkspaceZip(ctx context.Context, workspace *Workspace, w io.Writer) error {
	return writeDirZip(workspace.WorkspaceDir(), w)
}

// writeDirZip zippt das Verzeichnis dir rekursiv nach w, ohne .git-Verzeichnisse
// und nicht-regulaere Dateien (z.B. Symlinks).
func writeDirZip(dir string, w io.Writer) error {
	zw := zip.NewWriter(w)
	walkErr := filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if info.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		// in Worktrees ist .git eine Datei (gitdir: ...), die nicht mitgezippt wird
		if info.Name() == ".git" {
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(rel)
		header.Method = zip.Deflate
		fw, err := zw.CreateHeader(header)
		if err != nil {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(fw, f)
		closeErr := f.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
	if walkErr != nil {
		_ = zw.Close()
		return walkErr
	}
	return zw.Close()
}

// ProjectPatch schreibt alle lokalen Aenderungen des Projekts bzw. des
// angegebenen Worktrees gegen origin/<branch> als git-Patch nach w: die
// Commits (origin/<branch>..HEAD) als format-patch plus den kompletten
// Arbeitsstand inklusive untracked files als Diff gegen HEAD.
func (s *Service) ProjectPatch(ctx context.Context, workspace *Workspace, project Project, w io.Writer, worktree string) error {
	dir, _, err := s.worktreeDir(workspace, project, worktree)
	if err != nil {
		return err
	}
	if !isGitRepo(dir) {
		return NotFound
	}
	return s.gitClient.Patch(dir, upstreamRef(dir, project), w)
}

func projectBaseName(project Project) string {
	name := lastPathSegment(project.Path)
	if name == "" {
		name = lastPathSegment(strings.TrimSuffix(project.GitUrl, ".git"))
	}
	if name == "" {
		name = project.Id.String()
	}
	return name
}

func projectDownloadName(project Project, extension string) string {
	name := projectBaseName(project)
	if project.Branch != "" {
		name = name + "-" + project.Branch
	}
	return name + extension
}

func lastPathSegment(p string) string {
	parts := strings.Split(strings.Trim(p, "/"), "/")
	if len(parts) == 0 {
		return ""
	}
	return parts[len(parts)-1]
}

func contentDisposition(filename string) string {
	return fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s", sanitizeFilename(filename), url.PathEscape(filename))
}

func sanitizeFilename(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '_' || r == '-') {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	out := b.String()
	if out == "" || out == "." || out == ".." {
		out = "download"
	}
	return out
}
