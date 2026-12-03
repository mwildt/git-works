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
