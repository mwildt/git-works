package workspace

import (
	"context"
	"testing"
	"time"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/events"
)

type testEnvelope struct {
	event events.DomainEvent
}

func (e testEnvelope) IsReplay() bool            { return false }
func (e testEnvelope) AggregateId() uuid.UUID    { return uuid.Nil() }
func (e testEnvelope) EventType() string         { return e.event.EventType() }
func (e testEnvelope) Event() events.DomainEvent { return e.event }
func (e testEnvelope) Time() time.Time           { return time.Now() }

func dispatch(t *testing.T, view *UserWorkspacesView, event events.DomainEvent) {
	t.Helper()
	if err := view.Handle(context.Background(), testEnvelope{event: event}); err != nil {
		t.Fatalf("handle %s: %s", event.EventType(), err)
	}
}

func TestUserWorkspacesViewIncludesSharedWorkspaces(t *testing.T) {
	view := NewUserWorkspacesView()
	wsId := uuid.New()

	dispatch(t, view, &WorkspaceCreated{Id: wsId, Name: "team-ws", Owner: "alice", Created: time.Now()})
	dispatch(t, view, &WorkspaceReaderAdded{WorkspaceId: wsId, Username: "mallory", Name: "team-ws", Owner: "alice"})

	alice := view.ByOwner("alice")
	if len(alice) != 1 || alice[0].Access != AccessOwner {
		t.Fatalf("alice should own the workspace, got %+v", alice)
	}

	mallory := view.ByOwner("mallory")
	if len(mallory) != 1 {
		t.Fatalf("mallory should see the shared workspace, got %+v", mallory)
	}
	if mallory[0].Id != wsId || mallory[0].Access != AccessRead || mallory[0].Owner != "alice" {
		t.Errorf("unexpected shared workspace entry: %+v", mallory[0])
	}

	// duplicate grant must not duplicate the entry
	dispatch(t, view, &WorkspaceReaderAdded{WorkspaceId: wsId, Username: "mallory", Name: "team-ws", Owner: "alice"})
	if got := view.ByOwner("mallory"); len(got) != 1 {
		t.Errorf("duplicate grant duplicated entry: %+v", got)
	}

	dispatch(t, view, &WorkspaceReaderRemoved{WorkspaceId: wsId, Username: "mallory"})
	if got := view.ByOwner("mallory"); len(got) != 0 {
		t.Errorf("after revoke mallory should see no workspaces, got %+v", got)
	}
	if got := view.ByOwner("alice"); len(got) != 1 {
		t.Errorf("owner list must be unaffected by revoke, got %+v", got)
	}

	// workspace deletion removes it from every user's view
	dispatch(t, view, &WorkspaceReaderAdded{WorkspaceId: wsId, Username: "mallory", Name: "team-ws", Owner: "alice"})
	dispatch(t, view, &WorkspaceDeleted{Id: wsId, Owner: "alice"})
	if got := view.ByOwner("mallory"); len(got) != 0 {
		t.Errorf("after delete mallory should see no workspaces, got %+v", got)
	}
	if got := view.ByOwner("alice"); len(got) != 0 {
		t.Errorf("after delete alice should see no workspaces, got %+v", got)
	}
}
