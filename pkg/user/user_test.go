package user

import (
	"context"
	"os"
	"path"
	"testing"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/auth"
	"gtihub.com/mwildt/git-works/pkg/events"
	"gtihub.com/mwildt/git-works/pkg/user/domain"
	"gtihub.com/mwildt/git-works/pkg/workspace"
	workspacedomain "gtihub.com/mwildt/git-works/pkg/workspace/domain"
)

func TestUserAggregate(t *testing.T) {
	t.Run("id is derived from username", func(t *testing.T) {
		user := domain.NewUser("alice")
		if user.Id != domain.UserIdFor("alice") {
			t.Fatalf("expected deterministic id, got %s", user.Id)
		}
		if domain.UserIdFor("alice") == domain.UserIdFor("mallory") {
			t.Fatal("different usernames must produce different ids")
		}
	})

	t.Run("create emits user.created", func(t *testing.T) {
		user := domain.NewUser("alice")
		pending := user.PendingEvents()
		if len(pending) != 1 {
			t.Fatalf("expected 1 pending event, got %d", len(pending))
		}
		if pending[0].EventType() != EventTypeCreated {
			t.Fatalf("expected %q, got %q", EventTypeCreated, pending[0].EventType())
		}
	})

	t.Run("add and remove workspace", func(t *testing.T) {
		user := domain.NewUser("alice")
		workspaceId := uuid.New()
		if user.HasWorkspace(workspaceId) {
			t.Fatal("workspace should not be shared yet")
		}
		if !user.AddWorkspace(workspaceId) {
			t.Fatal("AddWorkspace should return true for a new workspace")
		}
		if !user.HasWorkspace(workspaceId) {
			t.Fatal("workspace should be shared now")
		}
		if user.AddWorkspace(workspaceId) {
			t.Fatal("AddWorkspace should return false for an already shared workspace")
		}
		if !user.RemoveWorkspace(workspaceId) {
			t.Fatal("RemoveWorkspace should return true")
		}
		if user.HasWorkspace(workspaceId) {
			t.Fatal("workspace should be unshared now")
		}
		if user.RemoveWorkspace(workspaceId) {
			t.Fatal("RemoveWorkspace should return false for an unknown workspace")
		}
	})
}

func TestRepositoryRoundtrip(t *testing.T) {
	dir := t.TempDir()
	file := path.Join(dir, "user.log")
	dispatcher := events.NewDispatcher()
	repo, err := NewRepository(file, dispatcher)
	if err != nil {
		t.Fatalf("Error creating repository: %s", err)
	}

	workspaceId := uuid.New()
	user := domain.NewUser("alice")
	user.AddWorkspace(workspaceId)
	if err := repo.Save(context.Background(), user); err != nil {
		t.Fatalf("Error saving user: %s", err)
	}

	loaded, err := repo.LoadByUsername(context.Background(), "alice")
	if err != nil {
		t.Fatalf("Error loading user by username: %s", err)
	}
	if loaded.Username != "alice" {
		t.Errorf("Expected username alice, got %s", loaded.Username)
	}
	if !loaded.HasWorkspace(workspaceId) {
		t.Errorf("Expected workspace %s to be shared with alice", workspaceId)
	}

	if _, err := repo.LoadByUsername(context.Background(), "mallory"); err != NotFound {
		t.Errorf("Expected NotFound for unknown user, got %v", err)
	}
}

func TestWorkspaceListener(t *testing.T) {
	dir := t.TempDir()
	userFile := path.Join(dir, "user.log")
	workspaceFile := path.Join(dir, "workspace.log")

	dispatcher := events.NewDispatcher()
	userRepo, err := NewRepository(userFile, dispatcher)
	if err != nil {
		t.Fatal(err)
	}
	dispatcher.RegisterFunc(NewWorkspaceListener(userRepo).Handle)
	workspaceRepo, err := workspace.NewRepository(workspaceFile, dispatcher)
	if err != nil {
		t.Fatal(err)
	}

	ctx := auth.WithSession(context.Background(), auth.Session{
		Id:       "alice-session",
		Username: "alice",
	})

	ws := workspacedomain.NewWorkspace("alice", "shared-ws", "node")
	if err := workspaceRepo.Save(ctx, ws); err != nil {
		t.Fatalf("Error saving workspace: %s", err)
	}

	alice, err := userRepo.LoadByUsername(context.Background(), "alice")
	if err != nil {
		t.Fatalf("listener should have created user alice: %s", err)
	}
	if !alice.HasWorkspace(ws.Id) {
		t.Errorf("alice should have workspace %s after WorkspaceCreated", ws.Id)
	}

	if err := ws.AddOwner("mallory"); err != nil {
		t.Fatalf("Error adding owner: %s", err)
	}
	if err := workspaceRepo.Save(ctx, ws); err != nil {
		t.Fatalf("Error saving workspace: %s", err)
	}

	mallory, err := userRepo.LoadByUsername(context.Background(), "mallory")
	if err != nil {
		t.Fatalf("listener should have created user mallory: %s", err)
	}
	if !mallory.HasWorkspace(ws.Id) {
		t.Errorf("mallory should have workspace %s after WorkspaceOwnerAdded", ws.Id)
	}

	if err := workspaceRepo.Delete(ctx, ws.Id); err != nil {
		t.Fatalf("Error deleting workspace: %s", err)
	}

	reloaded, err := userRepo.LoadByUsername(context.Background(), "mallory")
	if err != nil {
		t.Fatalf("Error reloading mallory: %s", err)
	}
	if reloaded.HasWorkspace(ws.Id) {
		t.Errorf("mallory should no longer have workspace %s after WorkspaceDeleted", ws.Id)
	}
}

func TestReplayDoesNotAppendEvents(t *testing.T) {
	dir := t.TempDir()
	userFile := path.Join(dir, "user.log")
	workspaceFile := path.Join(dir, "workspace.log")

	dispatcher := events.NewDispatcher()
	userRepo, err := NewRepository(userFile, dispatcher)
	if err != nil {
		t.Fatal(err)
	}
	dispatcher.RegisterFunc(NewWorkspaceListener(userRepo).Handle)
	workspaceRepo, err := workspace.NewRepository(workspaceFile, dispatcher)
	if err != nil {
		t.Fatal(err)
	}

	ctx := auth.WithSession(context.Background(), auth.Session{
		Id:       "alice-session",
		Username: "alice",
	})
	ws := workspacedomain.NewWorkspace("alice", "ws", "node")
	if err := workspaceRepo.Save(ctx, ws); err != nil {
		t.Fatal(err)
	}
	if err := ws.AddOwner("mallory"); err != nil {
		t.Fatal(err)
	}
	if err := workspaceRepo.Save(ctx, ws); err != nil {
		t.Fatal(err)
	}

	sizeBefore := func() int64 {
		info, err := os.Stat(userFile)
		if err != nil {
			t.Fatal(err)
		}
		return info.Size()
	}

	// Replay auf frischen Repositories: Listener darf dabei nichts persistieren
	replayDispatcher := events.NewDispatcher()
	replayUserRepo, err := NewRepository(userFile, replayDispatcher)
	if err != nil {
		t.Fatal(err)
	}
	replayDispatcher.RegisterFunc(NewWorkspaceListener(replayUserRepo).Handle)
	replayWorkspaceRepo, err := workspace.NewRepository(workspaceFile, replayDispatcher)
	if err != nil {
		t.Fatal(err)
	}

	before := sizeBefore()
	if err := replayWorkspaceRepo.Replay(); err != nil {
		t.Fatal(err)
	}
	if err := replayUserRepo.Replay(); err != nil {
		t.Fatal(err)
	}
	if after := sizeBefore(); after != before {
		t.Fatalf("replay must not append events to the user log: size before=%d after=%d", before, after)
	}

	mallory, err := replayUserRepo.LoadByUsername(context.Background(), "mallory")
	if err != nil {
		t.Fatalf("Error loading mallory after replay: %s", err)
	}
	if !mallory.HasWorkspace(ws.Id) {
		t.Errorf("mallory should have workspace %s after replay", ws.Id)
	}
}
