package git

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"gtihub.com/mwildt/git-works/pkg/config"
	"gtihub.com/mwildt/git-works/pkg/gitlab"
)

type Git struct {
	maxRetries     int
	retryDelay     time.Duration
	cloneTimeout   time.Duration
	commandTimeout time.Duration
}

type Commit struct {
	Hash    string `json:"hash"`
	Short   string `json:"short"`
	Author  string `json:"author"`
	Message string `json:"message"`
}

type Worktree struct {
	Path     string `json:"path"`
	Relative string `json:"relative,omitempty"`
	Commit   string `json:"commit"`
	Branch   string `json:"branch,omitempty"`
	Bare     bool   `json:"bare,omitempty"`
}

type CommandError struct {
	Command string
	Output  string
	Err     error
}

func (e *CommandError) Error() string {
	detail := strings.TrimSpace(e.Output)
	if detail == "" && e.Err != nil {
		detail = e.Err.Error()
	}
	if detail == "" {
		return fmt.Sprintf("git %s failed", e.Command)
	}
	return fmt.Sprintf("git %s failed: %s", e.Command, detail)
}

func (e *CommandError) Unwrap() error {
	return e.Err
}

func NewGit() *Git {
	return &Git{
		maxRetries:     3,
		retryDelay:     5 * time.Second,
		cloneTimeout:   30 * time.Second,
		commandTimeout: 60 * time.Second,
	}
}

func (g *Git) Clone(token gitlab.Token, url string, path string, branch string) error {
	slog.Info("cloning", "url", url, "to", path, "branch", branch)

	var lastErr error
	for i := 0; i <= g.maxRetries; i++ {
		if i > 0 {
			slog.Info("retrying clone", "attempt", i+1, "url", url)
			time.Sleep(g.retryDelay)
		}

		ctx, cancel := context.WithTimeout(context.Background(), g.cloneTimeout)
		defer cancel()

		cmd := exec.CommandContext(ctx, "git", "clone", "--branch", branch, "--depth", "1", url, path)
		cmd.Env = askpassEnv(token)
		output, err := cmd.CombinedOutput()

		if err == nil {
			slog.Info("project cloned success", "url", url, "to", path, "branch", branch)
			return nil
		}

		lastErr = err
		slog.Warn("clone attempt failed", "attempt", i+1, "error", err, "output", string(output))

		if ctx.Err() == context.DeadlineExceeded {
			break
		}
	}

	outputStr := strings.TrimSpace(string([]byte{}))
	if lastErr != nil {
		if outputStr != "" {
			return fmt.Errorf("git clone failed after %d attempts: %s (output: %s)", g.maxRetries+1, lastErr.Error(), outputStr)
		}
		return fmt.Errorf("git clone failed after %d attempts: %s", g.maxRetries+1, lastErr.Error())
	}
	return nil
}

// CheckoutNewBranch legt im Repo dir einen neuen lokalen Branch an und
// checkt ihn aus (Basis ist der aktuelle Stand von HEAD).
func (g *Git) CheckoutNewBranch(dir string, branch string) error {
	if !isGitRepo(dir) {
		return fmt.Errorf("unable to create branch, %s is not a git repo", dir)
	}
	cmd := exec.Command("git", "-C", dir, "checkout", "-b", branch)
	cmd.Env = os.Environ()
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git checkout -b %s failed: %s (%s)", branch, err.Error(), strings.TrimSpace(string(output)))
	}
	slog.Info("work branch created", "dir", dir, "branch", branch)
	return nil
}

func (g *Git) CommitAndPush(token gitlab.Token, dir string, message string, branch string) error {
	if err := g.Commit(dir, message); err != nil {
		return err
	}
	return g.Push(token, dir, branch)
}

func (g *Git) Commit(dir string, message string) error {
	if !isGitRepo(dir) {
		return fmt.Errorf("unable to commit, %s is not a git repo", dir)
	}

	steps := [][]string{
		{"add", "-A"},
		{"commit", "-m", message},
	}
	for _, args := range steps {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = os.Environ()
		if output, err := cmd.CombinedOutput(); err != nil {
			return commandError(args[0], output, err)
		}
	}
	return nil
}

func (g *Git) Push(token gitlab.Token, dir string, branch string) error {
	if !isGitRepo(dir) {
		return fmt.Errorf("unable to push, %s is not a git repo", dir)
	}

	if branch == "" {
		branch = "HEAD"
	} else if current, err := currentBranch(dir); err == nil && branch != current {
		cmd := exec.Command("git", "-C", dir, "checkout", "-B", branch)
		cmd.Env = askpassEnv(token)
		if output, err := cmd.CombinedOutput(); err != nil {
			return commandError(fmt.Sprintf("checkout -B %s", branch), output, err, token.Value)
		}
	}

	slog.Info("pushing", "dir", dir, "branch", branch)
	cmd := exec.Command("git", "-C", dir, "push", "-u", "origin", branch)
	cmd.Env = askpassEnv(token)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return commandError(fmt.Sprintf("push -u origin %s", branch), output, err, token.Value)
	}
	return nil
}

func (g *Git) Fetch(token gitlab.Token, dir string) error {
	if !isGitRepo(dir) {
		return fmt.Errorf("unable to fetch, %s is not a git repo", dir)
	}
	return g.runWithToken(token, dir, "fetch", "origin")
}

func (g *Git) PullRebase(token gitlab.Token, dir string) error {
	if !isGitRepo(dir) {
		return fmt.Errorf("unable to pull, %s is not a git repo", dir)
	}
	return g.runWithToken(token, dir, "pull", "--rebase")
}

func (g *Git) runWithToken(token gitlab.Token, dir string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), g.commandTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = askpassEnv(token)
	output, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return commandError(strings.Join(args, " "), output, ctx.Err(), token.Value)
	}
	return commandError(strings.Join(args, " "), output, err, token.Value)
}

func commandError(command string, output []byte, err error, secrets ...string) *CommandError {
	text := strings.TrimSpace(string(output))
	for _, secret := range secrets {
		if secret != "" {
			text = strings.ReplaceAll(text, secret, "***")
		}
	}
	return &CommandError{Command: command, Output: text, Err: err}
}

func askpassEnv(token gitlab.Token) []string {
	return append(os.Environ(),
		"SSH_ASKPASS_REQUIRE=force",
		"GIT_TERMINAL_PROMPT=0",
		fmt.Sprintf("SSH_ASKPASS=%s", config.GetEnv("SSH_ASKPASS", "/usr/local/bin/git-askpass")),
		fmt.Sprintf("GIT_TOKEN=%s", token.Value),
		fmt.Sprintf("GIT_TOKEN_TYPE=%s", token.TokenType),
	)
}

func (g *Git) CommitsAhead(dir string, branch string) ([]Commit, error) {
	if !isGitRepo(dir) {
		return []Commit{}, nil
	}
	if branch == "" {
		branch = "HEAD"
	}
	rangeRef := fmt.Sprintf("%s..HEAD", branch)
	cmd := exec.Command("git", "-C", dir, "log", "--pretty=format:%H%x1f%h%x1f%an%x1f%s", rangeRef)
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git log %s failed: %s", rangeRef, err.Error())
	}
	commits := []Commit{}
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\x1f")
		if len(parts) != 4 {
			continue
		}
		commits = append(commits, Commit{
			Hash:    parts[0],
			Short:   parts[1],
			Author:  parts[2],
			Message: parts[3],
		})
	}
	return commits, nil
}

func (g *Git) FormatPatch(dir string, branch string, w io.Writer) error {
	if !isGitRepo(dir) {
		return fmt.Errorf("unable to create patch, %s is not a git repo", dir)
	}
	if branch == "" {
		branch = "HEAD"
	}
	rangeRef := fmt.Sprintf("%s..HEAD", branch)
	cmd := exec.Command("git", "-C", dir, "format-patch", "--stdout", rangeRef)
	var stderr bytes.Buffer
	cmd.Stdout = w
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git format-patch %s failed: %s (%s)", rangeRef, err.Error(), strings.TrimSpace(stderr.String()))
	}
	return nil
}

// Patch schreibt alle lokalen Aenderungen gegen branch nach w: die Commits
// (branch..HEAD) als format-patch und zusaetzlich den kompletten Arbeitsstand
// inklusive untracked files als Diff gegen HEAD.
func (g *Git) Patch(dir string, branch string, w io.Writer) error {
	if err := g.FormatPatch(dir, branch, w); err != nil {
		return err
	}
	return g.DiffWorktree(dir, w)
}

// DiffWorktree schreibt den kompletten Arbeitsstand des Repos (inkl. untracked
// files) als Diff gegen HEAD nach w. Ueber einen temporaeren Index bleibt der
// reale Index des Repos unberuehrt.
func (g *Git) DiffWorktree(dir string, w io.Writer) error {
	if !isGitRepo(dir) {
		return fmt.Errorf("unable to create diff, %s is not a git repo", dir)
	}
	tmpDir, err := os.MkdirTemp("", "git-works-diff-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)
	env := append(os.Environ(), "GIT_INDEX_FILE="+filepath.Join(tmpDir, "index"))
	run := func(stdout io.Writer, args ...string) error {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = env
		var stderr bytes.Buffer
		cmd.Stdout = stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("git %s failed: %s (%s)", strings.Join(args, " "), err.Error(), strings.TrimSpace(stderr.String()))
		}
		return nil
	}
	if err := run(io.Discard, "read-tree", "HEAD"); err != nil {
		return err
	}
	if err := run(io.Discard, "add", "-A", "--", "."); err != nil {
		return err
	}
	return run(w, "-c", "core.quotepath=false", "diff", "--cached", "HEAD")
}

// Worktrees listet alle registrierten Worktrees des Repos in dir
// (git worktree list --porcelain). Bei einem Nicht-Repo kommt eine leere
// Liste zurueck.
func (g *Git) Worktrees(dir string) ([]Worktree, error) {
	if !isGitRepo(dir) {
		return []Worktree{}, nil
	}
	// git worktree list liefert absolute Pfade; bei relativem dir wuerde
	// filepath.Rel sonst einen Fehler liefern und Relative leer bleiben.
	absDir, err := filepath.Abs(dir)
	if err != nil {
		absDir = dir
	}
	cmd := exec.Command("git", "-C", dir, "worktree", "list", "--porcelain")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git worktree list failed: %s", err.Error())
	}
	worktrees := []Worktree{}
	var current *Worktree
	flush := func() {
		if current != nil {
			worktrees = append(worktrees, *current)
			current = nil
		}
	}
	for _, line := range strings.Split(string(output), "\n") {
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		if current == nil {
			current = &Worktree{}
		}
		switch {
		case strings.HasPrefix(line, "worktree "):
			current.Path = strings.TrimSpace(strings.TrimPrefix(line, "worktree "))
			wtPath := current.Path
			if !filepath.IsAbs(wtPath) {
				wtPath = filepath.Join(absDir, wtPath)
			}
			if rel, err := filepath.Rel(absDir, wtPath); err == nil {
				current.Relative = filepath.ToSlash(rel)
			}
		case strings.HasPrefix(line, "HEAD "):
			current.Commit = strings.TrimSpace(strings.TrimPrefix(line, "HEAD "))
		case strings.HasPrefix(line, "branch refs/heads/"):
			current.Branch = strings.TrimPrefix(line, "branch refs/heads/")
		case line == "bare":
			current.Bare = true
		}
	}
	flush()
	return worktrees, nil
}

func currentBranch(dir string) (string, error) {
	output, err := exec.Command("git", "-C", dir, "rev-parse", "--abbrev-ref", "HEAD").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

// isGitRepo akzeptiert .git als Verzeichnis (Haupt-Worktree) und als Datei
// (gitdir-Verweis in geklinkten Worktrees).
func isGitRepo(dir string) bool {
	_, err := os.Stat(path.Join(dir, ".git"))
	return err == nil
}
