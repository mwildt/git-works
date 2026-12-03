package workspace

import (
	"context"
	"path"
	"testing"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/auth"
	"gtihub.com/mwildt/git-works/pkg/events"
	"gtihub.com/mwildt/git-works/pkg/workspace/domain"
)

func sessionCtx(username string) context.Context {
	return auth.WithSession(context.Background(), auth.Session{
		Id:       username + "-session",
		Username: username,
	})
}

func TestAddOwner(t *testing.T) {
	ws := domain.NewWorkspace("alice", "ws", "node")

	if !ws.HasOwner("alice") {
		t.Fatal("primary owner should be recognized")
	}
	if ws.HasOwner("mallory") {
		t.Fatal("mallory should not be an owner yet")
	}

	if err := ws.AddOwner("mallory"); err != nil {
		t.Fatalf("AddOwner failed: %s", err)
	}
	if !ws.HasOwner("mallory") {
		t.Fatal("mallory should be an owner after AddOwner")
	}
	if len(ws.Owners) != 1 || ws.Owners[0] != "mallory" {
		t.Fatalf("expected owners [mallory], got %v", ws.Owners)
	}

	pending := ws.PendingEvents()
	found := false
	for _, e := range pending {
		if e.EventType() == EventTypeOwnerAdded {
			found = true
		}
	}
	if !found {
		t.Fatal("expected a pending owner.added event")
	}

	if err := ws.AddOwner("mallory"); err == nil {
		t.Fatal("adding the same owner twice should fail")
	}
	if err := ws.AddOwner("alice"); err == nil {
		t.Fatal("adding the primary owner again should fail")
	}
	if err := ws.AddOwner("   "); err == nil {
		t.Fatal("adding an empty owner should fail")
	}
}

func TestSharedOwnerCanLoadWorkspace(t *testing.T) {
	dir := t.TempDir()
	dispatcher := events.NewDispatcher()
	view := NewUserWorkspacesView()
	dispatcher.RegisterFunc(view.Handle)
	repo, err := NewRepository(path.Join(dir, "log.file"), dispatcher)
	if err != nil {
		t.Fatalf("Error creating repository: %s", err)
	}

	aliceCtx := sessionCtx("alice")
	ws := domain.NewWorkspace("alice", "shared-ws", "node")
	if err := repo.Save(aliceCtx, ws); err != nil {
		t.Fatalf("Error saving workspace: %s", err)
	}

	if err := ws.AddOwner("mallory"); err != nil {
		t.Fatalf("Error adding owner: %s", err)
	}
	if err := repo.Save(aliceCtx, ws); err != nil {
		t.Fatalf("Error saving workspace: %s", err)
	}

	t.Run("shared owner can load", func(t *testing.T) {
		if _, err := repo.LoadById(sessionCtx("mallory"), ws.Id); err != nil {
			t.Fatalf("mallory should be able to load the shared workspace: %s", err)
		}
	})

	t.Run("foreign user gets NotFound", func(t *testing.T) {
		if _, err := repo.LoadById(sessionCtx("eve"), ws.Id); err != NotFound {
			t.Fatalf("expected NotFound for eve, got %v", err)
		}
	})

	t.Run("shared owner can save", func(t *testing.T) {
		loaded, err := repo.LoadById(sessionCtx("mallory"), ws.Id)
		if err != nil {
			t.Fatal(err)
		}
		if err := loaded.AddOwner("bob"); err != nil {
			t.Fatal(err)
		}
		if err := repo.Save(sessionCtx("mallory"), loaded); err != nil {
			t.Fatalf("mallory should be able to save the shared workspace: %s", err)
		}
		if _, err := repo.LoadById(sessionCtx("bob"), ws.Id); err != nil {
			t.Fatalf("bob should be able to load the workspace shared by mallory: %s", err)
		}
	})

	t.Run("view lists workspace for both owners", func(t *testing.T) {
		if got := view.ByOwner("mallory"); len(got) != 1 || got[0].Id != ws.Id {
			t.Errorf("mallory's view should contain the shared workspace, got %v", got)
		}
		if got := view.ByOwner("bob"); len(got) != 1 || got[0].Id != ws.Id {
			t.Errorf("bob's view should contain the shared workspace, got %v", got)
		}
		if got := view.ByOwner("alice"); len(got) != 1 || got[0].Id != ws.Id {
			t.Errorf("alice's view should contain the workspace, got %v", got)
		}
		if got := view.ByOwner("eve"); len(got) != 0 {
			t.Errorf("eve's view should be empty, got %v", got)
		}
	})

	t.Run("delete removes workspace from all owners views", func(t *testing.T) {
		if err := repo.Delete(aliceCtx, ws.Id); err != nil {
			t.Fatal(err)
		}
		for _, owner := range []string{"alice", "mallory", "bob"} {
			if got := view.ByOwner(owner); len(got) != 0 {
				t.Errorf("%s's view should be empty after delete, got %v", owner, got)
			}
		}
	})
}

func TestWorkspaceResponseContainsOwners(t *testing.T) {
	ws := domain.NewWorkspace("alice", "ws", "node")
	if err := ws.AddOwner("mallory"); err != nil {
		t.Fatal(err)
	}
	response := ToWorkspaceResponse(ws)
	if len(response.Owners) != 1 || response.Owners[0] != "mallory" {
		t.Fatalf("expected owners [mallory] in response, got %v", response.Owners)
	}
	if response.Owner != "alice" {
		t.Fatalf("expected primary owner alice, got %s", response.Owner)
	}
	if response.Id == uuid.Nil() {
		t.Fatal("expected id in response")
	}
}
