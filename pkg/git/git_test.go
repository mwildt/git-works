package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gtihub.com/mwildt/git-works/pkg/gitlab"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %s (%s)", args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func setupRemoteAndClone(t *testing.T) (origin string, work string) {
	t.Helper()
	base := t.TempDir()
	src := filepath.Join(base, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, src, "init", "-b", "main", ".")
	runGit(t, src, "config", "user.email", "test@example.com")
	runGit(t, src, "config", "user.name", "test")
	if err := os.WriteFile(filepath.Join(src, "README.md"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, src, "add", ".")
	runGit(t, src, "commit", "-m", "init")

	origin = filepath.Join(base, "origin.git")
	runGit(t, base, "clone", "--bare", src, origin)

	work = filepath.Join(base, "work")
	runGit(t, base, "clone", origin, work)
	runGit(t, work, "config", "user.email", "test@example.com")
	runGit(t, work, "config", "user.name", "test")
	return origin, work
}

func commitFile(t *testing.T, dir string, name string, content string, message string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", message)
}

func TestPushEmptyBranchPushesHead(t *testing.T) {
	origin, work := setupRemoteAndClone(t)

	runGit(t, work, "checkout", "-b", "feature-work")
	commitFile(t, work, "a.txt", "a", "work commit")

	g := NewGit()
	if err := g.Push(gitlab.Token{}, work, ""); err != nil {
		t.Fatalf("push with empty branch (HEAD) failed: %s", err)
	}

	runGit(t, origin, "rev-parse", "--verify", "refs/heads/feature-work")
	upstream := runGit(t, work, "rev-parse", "--abbrev-ref", "@{u}")
	if upstream != "origin/feature-work" {
		t.Fatalf("expected upstream origin/feature-work, got %q", upstream)
	}
}

func TestWorktreesListsMainAndLinkedWorktree(t *testing.T) {
	_, work := setupRemoteAndClone(t)

	g := NewGit()
	worktrees, err := g.Worktrees(work)
	if err != nil {
		t.Fatalf("Worktrees failed: %s", err)
	}
	if len(worktrees) != 1 {
		t.Fatalf("expected 1 worktree (main repo only), got %d", len(worktrees))
	}
	if worktrees[0].Path != work {
		t.Fatalf("expected main worktree path %q, got %q", work, worktrees[0].Path)
	}
	if worktrees[0].Branch != "main" {
		t.Fatalf("expected branch main, got %q", worktrees[0].Branch)
	}
	if worktrees[0].Commit == "" {
		t.Fatal("expected HEAD commit to be set")
	}

	linked := filepath.Join(filepath.Dir(work), "linked")
	runGit(t, work, "worktree", "add", "-b", "feature", linked)

	worktrees, err = g.Worktrees(work)
	if err != nil {
		t.Fatalf("Worktrees after add failed: %s", err)
	}
	if len(worktrees) != 2 {
		t.Fatalf("expected 2 worktrees, got %d", len(worktrees))
	}
	var linkedEntry *Worktree
	for i := range worktrees {
		if worktrees[i].Path == linked {
			linkedEntry = &worktrees[i]
		}
	}
	if linkedEntry == nil {
		t.Fatalf("linked worktree %q not listed: %+v", linked, worktrees)
	}
	if linkedEntry.Branch != "feature" {
		t.Fatalf("expected branch feature for linked worktree, got %q", linkedEntry.Branch)
	}
}

// TestWorktreesRelativeWithRelativeDir stellt sicher, dass Relative auch gesetzt
// wird, wenn Worktrees() mit einem relativen dir aufgerufen wird (z.B.
// DATA_DIR=./data): git worktree list liefert absolute Pfade, filepath.Rel darf
// daran nicht scheitern.
func TestWorktreesRelativeWithRelativeDir(t *testing.T) {
	base := t.TempDir()
	repo := filepath.Join(base, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "init", "-b", "main", ".")
	runGit(t, repo, "config", "user.email", "test@example.com")
	runGit(t, repo, "config", "user.name", "test")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "init")
	runGit(t, repo, "worktree", "add", "-b", "feature", filepath.Join(base, "linked"))

	// ins base-Verzeichnis wechseln und mit relativem Pfad aufrufen
	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(base); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldWd)

	worktrees, err := NewGit().Worktrees("repo")
	if err != nil {
		t.Fatalf("Worktrees with relative dir failed: %s", err)
	}
	if len(worktrees) != 2 {
		t.Fatalf("expected 2 worktrees, got %d", len(worktrees))
	}
	for _, wt := range worktrees {
		if wt.Relative == "" {
			t.Errorf("Relative must be set for %q (branch %q), got empty", wt.Path, wt.Branch)
		}
	}
	var main, linked *Worktree
	for i := range worktrees {
		if worktrees[i].Branch == "main" {
			main = &worktrees[i]
		} else {
			linked = &worktrees[i]
		}
	}
	if main == nil || main.Relative != "." {
		t.Errorf("main worktree Relative should be \".\", got %+v", main)
	}
	if linked == nil || linked.Relative != "../linked" {
		t.Errorf("linked worktree Relative should be \"../linked\", got %+v", linked)
	}
}

func TestWorktreesNonRepoReturnsEmpty(t *testing.T) {
	g := NewGit()
	worktrees, err := g.Worktrees(t.TempDir())
	if err != nil {
		t.Fatalf("Worktrees on non-repo should not fail: %s", err)
	}
	if len(worktrees) != 0 {
		t.Fatalf("expected empty list for non-repo, got %+v", worktrees)
	}
}

func TestPushExplicitBranch(t *testing.T) {
	origin, work := setupRemoteAndClone(t)

	commitFile(t, work, "a.txt", "a", "work commit")

	g := NewGit()
	if err := g.Push(gitlab.Token{}, work, "custom-branch"); err != nil {
		t.Fatalf("push with explicit branch failed: %s", err)
	}

	runGit(t, origin, "rev-parse", "--verify", "refs/heads/custom-branch")
	if current := runGit(t, work, "rev-parse", "--abbrev-ref", "HEAD"); current != "custom-branch" {
		t.Fatalf("expected local branch custom-branch after push, got %q", current)
	}
}
