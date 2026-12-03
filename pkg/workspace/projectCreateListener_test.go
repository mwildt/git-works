package workspace

import (
	"context"
	"os"
	"os/exec"
	"path"
	"strings"
	"testing"
	"time"

	"gtihub.com/mwildt/git-works/pkg/auth"
	"gtihub.com/mwildt/git-works/pkg/events"
	"gtihub.com/mwildt/git-works/pkg/git"
	"gtihub.com/mwildt/git-works/pkg/gitlab"
	"gtihub.com/mwildt/git-works/pkg/workspace/domain"
)

func TestProjectStatusTransitions(t *testing.T) {
	ws := domain.NewWorkspace("malte", "test", "")
	if err := ws.AddProject("project", "https://example.com/repo.git", "main", "main-work"); err != nil {
		t.Fatalf("unable to add project: %s", err)
	}
	if len(ws.Projects) != 1 {
		t.Fatalf("expected 1 project, found %d", len(ws.Projects))
	}
	project := ws.Projects[0]
	if project.Status != domain.ProjectStatusInitializing {
		t.Fatalf("expected status %q after creation, got %q", domain.ProjectStatusInitializing, project.Status)
	}

	if !ws.ProjectInitializedById(project.Id) {
		t.Fatal("expected ProjectInitializedById to succeed")
	}
	if ws.Projects[0].Status != domain.ProjectStatusReady {
		t.Fatalf("expected status %q after init, got %q", domain.ProjectStatusReady, ws.Projects[0].Status)
	}

	if !ws.ProjectInitFailedById(project.Id, "boom") {
		t.Fatal("expected ProjectInitFailedById to succeed")
	}
	if ws.Projects[0].Status != domain.ProjectStatusError {
		t.Fatalf("expected status %q after failed init, got %q", domain.ProjectStatusError, ws.Projects[0].Status)
	}
}

func initSourceRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("unable to create source dir: %s", err)
	}
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %s (%s)", args, err, string(out))
		}
	}
	run("init", "-b", "main", ".")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "test")
	if err := os.WriteFile(path.Join(dir, "README.md"), []byte("hello"), 0o644); err != nil {
		t.Fatalf("unable to write file: %s", err)
	}
	run("add", ".")
	run("commit", "-m", "init")
}

func TestProjectCreateListenerInitializesProject(t *testing.T) {
	base := t.TempDir()
	t.Setenv("DATA_DIR", path.Join(base, "data"))
	source := path.Join(base, "source")
	initSourceRepo(t, source)

	file := path.Join(base, "log.file")
	collected := make(EventCollector, 0)
	dispatcher := events.NewDispatcher(&collected)
	repo, err := NewRepository(file, dispatcher)
	if err != nil {
		t.Fatalf("Error creating repository: %s", err)
	}

	sessionManager := auth.NewSessionManager()
	tokenProvider := gitlab.NewTokenProvider(sessionManager, nil)
	gitClient := git.NewGit()
	dispatcher.RegisterFunc(NewProjectCreateListener(repo, gitClient, tokenProvider).Handle)

	session, err := sessionManager.CreateSession("malte", auth.AuthMethodToken)
	if err != nil {
		t.Fatalf("unable to create session: %s", err)
	}
	sessionManager.PutValue(session.Id, gitlab.TokenKey, gitlab.Token{Value: "test-token", TokenType: "PRIVATE-TOKEN"})
	ctx := auth.WithSession(context.Background(), session)

	service := NewService(repo, nil, gitClient, tokenProvider, nil, nil)
	ws, err := service.Create(ctx, CreateRequest{Name: "test"})
	if err != nil {
		t.Fatalf("Error creating workspace: %s", err)
	}

	loaded, err := repo.LoadById(ctx, ws.Id)
	if err != nil {
		t.Fatalf("Error loading workspace: %s", err)
	}
	if err := loaded.AddProject("project", "file://"+source, "main", "feature-work"); err != nil {
		t.Fatalf("Error adding project: %s", err)
	}
	if err := repo.Save(ctx, loaded); err != nil {
		t.Fatalf("Error saving workspace: %s", err)
	}
	projectId := loaded.Projects[0].Id

	deadline := time.Now().Add(30 * time.Second)
	for {
		current, err := repo.LoadById(ctx, ws.Id)
		if err != nil {
			t.Fatalf("Error loading workspace: %s", err)
		}
		project, ok := current.ProjectById(projectId)
		if !ok {
			t.Fatal("project not found after save")
		}
		if project.Status == domain.ProjectStatusReady {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("project was not initialized in time, status is %q", project.Status)
		}
		time.Sleep(200 * time.Millisecond)
	}

	if !isGitRepo(path.Join(ws.WorkspaceDir(), "project")) {
		t.Fatal("expected project directory to be a git repo after auto init")
	}

	branchOut, err := exec.Command("git", "-C", path.Join(ws.WorkspaceDir(), "project"), "rev-parse", "--abbrev-ref", "HEAD").Output()
	if err != nil {
		t.Fatalf("unable to determine current branch after init: %s", err)
	}
	if branch := strings.TrimSpace(string(branchOut)); branch != "feature-work" {
		t.Fatalf("expected work branch %q to be checked out after init, got %q", "feature-work", branch)
	}

	eventTypes := map[string]int{}
	for _, envelope := range collected {
		eventTypes[envelope.EventType()]++
	}
	if eventTypes[ProjectEventTypeCreated] != 1 {
		t.Errorf("expected 1 %q event, got %d", ProjectEventTypeCreated, eventTypes[ProjectEventTypeCreated])
	}
	if eventTypes[ProjectEventTypeInitialized] != 1 {
		t.Errorf("expected 1 %q event, got %d", ProjectEventTypeInitialized, eventTypes[ProjectEventTypeInitialized])
	}

	replayRepo, err := NewRepository(file, events.NewDispatcher())
	if err != nil {
		t.Fatalf("Error creating replay repository: %s", err)
	}
	if err := replayRepo.Replay(); err != nil {
		t.Fatalf("Error replaying: %s", err)
	}
	replayed, err := replayRepo.LoadById(context.Background(), ws.Id)
	if err != nil {
		t.Fatalf("Error loading workspace after replay: %s", err)
	}
	project, ok := replayed.ProjectById(projectId)
	if !ok {
		t.Fatal("project not found after replay")
	}
	if project.Status != domain.ProjectStatusReady {
		t.Fatalf("expected status %q after replay, got %q", domain.ProjectStatusReady, project.Status)
	}
	if project.WorkBranch != "feature-work" {
		t.Fatalf("expected work branch %q after replay, got %q", "feature-work", project.WorkBranch)
	}
}
