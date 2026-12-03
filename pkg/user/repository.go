package user

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/events"
	"gtihub.com/mwildt/git-works/pkg/eventsource"
)

const AggregateType = "user"

var ErrNotFound = errors.New("user not found")

// Repository persistiert User-Aggregate im selben Event-Log wie die
// Workspace-Aggregate (eigener Aggregate-Typ "user").
type Repository struct {
	store *eventsource.Repository
}

func NewRepository(store *eventsource.Repository) (*Repository, error) {
	if err := store.RegisterAggregateType(AggregateType, NewBuilder); err != nil {
		return nil, err
	}
	eventTypes := map[string]eventsource.EventFactory{
		EventTypeUserCreated:      func() events.DomainEvent { return &UserCreated{} },
		EventTypeWorkspaceGranted: func() events.DomainEvent { return &WorkspaceGranted{} },
		EventTypeWorkspaceRevoked: func() events.DomainEvent { return &WorkspaceRevoked{} },
	}
	for eventType, factory := range eventTypes {
		if err := store.RegisterEventType(eventType, factory); err != nil {
			return nil, err
		}
	}
	return &Repository{store: store}, nil
}

func (repo *Repository) LoadByUsername(ctx context.Context, username string) (*User, error) {
	aggregate, err := repo.store.Load(ctx, AggregateType, UserId(username))
	if err != nil {
		if errors.Is(err, eventsource.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	user, ok := aggregate.(*User)
	if !ok {
		return nil, fmt.Errorf("unexpected aggregate type %T", aggregate)
	}
	return user, nil
}

// Ensure liefert das User-Aggregat und legt es an, falls es noch nicht
// existiert.
func (repo *Repository) Ensure(ctx context.Context, username string) (*User, error) {
	user, err := repo.LoadByUsername(ctx, username)
	if err == nil {
		return user, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	user = NewUser(username)
	if err := repo.store.Save(ctx, AggregateType, user.Id, user); err != nil {
		return nil, err
	}
	return user, nil
}

// GrantWorkspace gibt einen Workspace (read-only) fuer den User frei und
// persistiert das am User-Aggregat.
func (repo *Repository) GrantWorkspace(ctx context.Context, username string, workspaceId uuid.UUID, name string, owner string) error {
	user, err := repo.Ensure(ctx, username)
	if err != nil {
		return err
	}
	if !user.GrantWorkspace(workspaceId, name, owner) {
		return nil
	}
	return repo.store.Save(ctx, AggregateType, user.Id, user)
}

// RevokeWorkspace entzieht dem User die Freigabe eines Workspaces und
// persistiert das am User-Aggregat.
func (repo *Repository) RevokeWorkspace(ctx context.Context, username string, workspaceId uuid.UUID) error {
	user, err := repo.LoadByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		return err
	}
	if !user.RevokeWorkspace(workspaceId) {
		return nil
	}
	return repo.store.Save(ctx, AggregateType, user.Id, user)
}
