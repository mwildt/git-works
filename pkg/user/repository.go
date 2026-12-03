package user

import (
	"context"
	"errors"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/events"
	"gtihub.com/mwildt/git-works/pkg/eventsource"
	"gtihub.com/mwildt/git-works/pkg/user/domain"
)

const AggregateType = "user"

var NotFound = errors.New("user not found")

type Repository struct {
	store *eventsource.Repository
}

func NewRepository(file string, dispatcher *events.Dispatcher) (*Repository, error) {
	store, err := eventsource.NewRepository(file, dispatcher)
	if err != nil {
		return nil, err
	}
	if err := store.RegisterAggregateType(AggregateType, domain.NewBuilder); err != nil {
		return nil, err
	}
	eventTypes := map[string]eventsource.EventFactory{
		EventTypeCreated:           func() events.DomainEvent { return &UserCreated{} },
		EventTypeDeleted:           func() events.DomainEvent { return &UserDeleted{} },
		EventTypeWorkspaceShared:   func() events.DomainEvent { return &WorkspaceShared{} },
		EventTypeWorkspaceUnshared: func() events.DomainEvent { return &WorkspaceUnshared{} },
	}
	for eventType, factory := range eventTypes {
		if err := store.RegisterEventType(eventType, factory); err != nil {
			return nil, err
		}
	}
	return &Repository{store: store}, nil
}

func (repo *Repository) Replay() error {
	return repo.store.Replay()
}

func (repo *Repository) LoadById(ctx context.Context, aggregateId uuid.UUID) (*User, error) {
	aggregate, err := repo.store.Load(ctx, AggregateType, aggregateId)
	if err != nil {
		if errors.Is(err, eventsource.ErrNotFound) {
			return nil, NotFound
		}
		return nil, err
	}
	user, ok := aggregate.(*User)
	if !ok {
		return nil, errors.New("unexpected aggregate type")
	}
	return user, nil
}

// LoadByUsername laedt das User-Aggregat ueber den Benutzernamen (die
// Aggregate-ID wird deterministisch aus dem Namen abgeleitet).
func (repo *Repository) LoadByUsername(ctx context.Context, username string) (*User, error) {
	return repo.LoadById(ctx, domain.UserIdFor(username))
}

func (repo *Repository) Save(ctx context.Context, user *User) error {
	return repo.store.Save(ctx, AggregateType, user.Id, user)
}
