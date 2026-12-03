package user

import (
	"context"
	"path/filepath"
	"testing"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/events"
	"gtihub.com/mwildt/git-works/pkg/eventsource"
)

func newTestRepo(t *testing.T) *Repository {
	t.Helper()
	store, err := eventsource.NewRepository(filepath.Join(t.TempDir(), "events.log"), events.NewDispatcher())
	if err != nil {
		t.Fatal(err)
	}
	repo, err := NewRepository(store)
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

func TestUserAggregateGrantRevokeRoundtrip(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	wsId := uuid.New()

	u, err := repo.Ensure(ctx, "mallory")
	if err != nil {
		t.Fatal(err)
	}
	if u.Username != "mallory" || u.Id != UserId("mallory") {
		t.Fatalf("unexpected user: %+v", u)
	}

	if err := repo.GrantWorkspace(ctx, "mallory", wsId, "team-ws", "alice"); err != nil {
		t.Fatal(err)
	}
	// double grant is a no-op
	if err := repo.GrantWorkspace(ctx, "mallory", wsId, "team-ws", "alice"); err != nil {
		t.Fatal(err)
	}

	loaded, err := repo.LoadByUsername(ctx, "mallory")
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.SharedWorkspaces) != 1 {
		t.Fatalf("expected 1 shared workspace, got %+v", loaded.SharedWorkspaces)
	}
	shared := loaded.SharedWorkspaces[0]
	if shared.WorkspaceId != wsId || shared.Name != "team-ws" || shared.Owner != "alice" {
		t.Errorf("unexpected shared workspace: %+v", shared)
	}

	if err := repo.RevokeWorkspace(ctx, "mallory", wsId); err != nil {
		t.Fatal(err)
	}
	loaded, err = repo.LoadByUsername(ctx, "mallory")
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.SharedWorkspaces) != 0 {
		t.Errorf("expected no shared workspaces after revoke, got %+v", loaded.SharedWorkspaces)
	}

	// revoke of unknown workspace is a no-op, load of unknown user returns ErrNotFound
	if err := repo.RevokeWorkspace(ctx, "mallory", uuid.New()); err != nil {
		t.Errorf("revoke of unknown workspace should be no-op: %s", err)
	}
	if _, err := repo.LoadByUsername(ctx, "nobody"); err != ErrNotFound {
		t.Errorf("expected ErrNotFound for unknown user, got %v", err)
	}
}

func TestUserIdIsDeterministicAndDistinct(t *testing.T) {
	if UserId("alice") != UserId("alice") {
		t.Error("UserId must be deterministic")
	}
	if UserId("alice") == UserId("mallory") {
		t.Error("UserId must differ per username")
	}
	if UserId("alice") == uuid.Nil() {
		t.Error("UserId must not be nil")
	}
}
