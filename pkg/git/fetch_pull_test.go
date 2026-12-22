package git

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gtihub.com/mwildt/git-works/pkg/gitlab"
)

func cloneOther(t *testing.T, origin string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "other")
	runGit(t, filepath.Dir(dir), "clone", origin, dir)
	runGit(t, dir, "config", "user.email", "other@example.com")
	runGit(t, dir, "config", "user.name", "other")
	return dir
}

func TestFetchUpdatesRemoteRefWithoutChangingHead(t *testing.T) {
	origin, work := setupRemoteAndClone(t)
	other := cloneOther(t, origin)
	commitFile(t, other, "remote.txt", "remote", "remote commit")
	runGit(t, other, "push", "origin", "main")

	localHead := runGit(t, work, "rev-parse", "HEAD")
	remoteHead := runGit(t, other, "rev-parse", "HEAD")
	if err := NewGit().Fetch(gitlab.Token{}, work); err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}

	if got := runGit(t, work, "rev-parse", "HEAD"); got != localHead {
		t.Fatalf("Fetch changed HEAD from %s to %s", localHead, got)
	}
	if got := runGit(t, work, "rev-parse", "origin/main"); got != remoteHead {
		t.Fatalf("origin/main = %s, want %s", got, remoteHead)
	}
}

func TestPullRebaseReplaysLocalCommit(t *testing.T) {
	origin, work := setupRemoteAndClone(t)
	other := cloneOther(t, origin)
	commitFile(t, other, "remote.txt", "remote", "remote commit")
	runGit(t, other, "push", "origin", "main")
	remoteHead := runGit(t, other, "rev-parse", "HEAD")
	commitFile(t, work, "local.txt", "local", "local commit")

	if err := NewGit().PullRebase(gitlab.Token{}, work); err != nil {
		t.Fatalf("PullRebase failed: %v", err)
	}

	if got := runGit(t, work, "rev-parse", "HEAD^"); got != remoteHead {
		t.Fatalf("local commit parent = %s, want remote head %s", got, remoteHead)
	}
	parents := strings.Fields(runGit(t, work, "rev-list", "--parents", "-n", "1", "HEAD"))
	if len(parents) != 2 {
		t.Fatalf("rebased commit has parents %v, want exactly one", parents)
	}
	for _, name := range []string{"remote.txt", "local.txt"} {
		if _, err := os.Stat(filepath.Join(work, name)); err != nil {
			t.Errorf("expected %s after rebase: %v", name, err)
		}
	}
}

func TestPullRebaseConflictReturnsCommandError(t *testing.T) {
	origin, work := setupRemoteAndClone(t)
	other := cloneOther(t, origin)
	commitFile(t, other, "README.md", "remote", "remote change")
	runGit(t, other, "push", "origin", "main")
	commitFile(t, work, "README.md", "local", "local change")

	err := NewGit().PullRebase(gitlab.Token{}, work)
	if err == nil {
		t.Fatal("PullRebase succeeded, want conflict")
	}
	var commandErr *CommandError
	if !errors.As(err, &commandErr) {
		t.Fatalf("error type = %T, want *CommandError", err)
	}
	if !strings.Contains(commandErr.Output, "CONFLICT") {
		t.Fatalf("error output %q does not contain conflict details", commandErr.Output)
	}
	runGit(t, work, "rebase", "--abort")
}

func TestPullRebaseWithoutUpstreamReturnsCommandError(t *testing.T) {
	_, work := setupRemoteAndClone(t)
	runGit(t, work, "checkout", "-b", "feature")

	err := NewGit().PullRebase(gitlab.Token{}, work)
	if err == nil {
		t.Fatal("PullRebase succeeded without upstream")
	}
	var commandErr *CommandError
	if !errors.As(err, &commandErr) {
		t.Fatalf("error type = %T, want *CommandError", err)
	}
}

func TestCommandErrorRedactsToken(t *testing.T) {
	err := commandError("fetch origin", []byte("authentication for secret-token failed"), errors.New("exit status 128"), "secret-token")
	if strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("error contains token: %s", err.Error())
	}
	if !strings.Contains(err.Error(), "***") {
		t.Fatalf("error does not contain redaction: %s", err.Error())
	}
}
