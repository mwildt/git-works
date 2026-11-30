package eventsource

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/events"
)

type (
	alphaCreated struct {
		Id   uuid.UUID `json:"id"`
		Name string    `json:"name"`
	}
	alphaDeleted struct {
		Id uuid.UUID `json:"id"`
	}
	betaCreated struct {
		Id    uuid.UUID `json:"id"`
		Title string    `json:"title"`
	}

	alpha struct {
		id      uuid.UUID
		name    string
		deleted bool
		pending []events.DomainEvent
	}
	beta struct {
		id      uuid.UUID
		title   string
		pending []events.DomainEvent
	}

	alphaBuilder struct {
		aggregate *alpha
	}
	betaBuilder struct {
		aggregate *beta
	}

	collector struct {
		envelopes []events.Envelope
	}
)

func (e *alphaCreated) EventType() string { return "alpha.created" }
func (e *alphaDeleted) EventType() string { return "alpha.deleted" }
func (e *betaCreated) EventType() string  { return "beta.created" }

func newAlphaBuilder() Builder { return &alphaBuilder{aggregate: &alpha{}} }

func (b *alphaBuilder) Apply(event events.DomainEvent) {
	switch e := event.(type) {
	case *alphaCreated:
		b.aggregate.id = e.Id
		b.aggregate.name = e.Name
	case *alphaDeleted:
		b.aggregate.deleted = true
	}
}

func (b *alphaBuilder) Build() Aggregate { return b.aggregate }

func (a *alpha) PendingEvents() []events.DomainEvent { return a.pending }
func (a *alpha) ClearPendingEvents()                 { a.pending = nil }
func (a *alpha) Deleted() bool                       { return a.deleted }

func newBetaBuilder() Builder { return &betaBuilder{aggregate: &beta{}} }

func (b *betaBuilder) Apply(event events.DomainEvent) {
	if e, ok := event.(*betaCreated); ok {
		b.aggregate.id = e.Id
		b.aggregate.title = e.Title
	}
}

func (b *betaBuilder) Build() Aggregate { return b.aggregate }

func (b *beta) PendingEvents() []events.DomainEvent { return b.pending }
func (b *beta) ClearPendingEvents()                 { b.pending = nil }

func (c *collector) Handle(_ context.Context, envelope events.Envelope) error {
	c.envelopes = append(c.envelopes, envelope)
	return nil
}

func newTestRepository(t *testing.T, file string, dispatcher *events.Dispatcher) *Repository {
	t.Helper()
	repo, err := NewRepository(file, dispatcher)
	if err != nil {
		t.Fatalf("Error creating repository: %s", err)
	}
	if err := repo.RegisterAggregateType("alpha", newAlphaBuilder); err != nil {
		t.Fatalf("Error registering aggregate type: %s", err)
	}
	if err := repo.RegisterAggregateType("beta", newBetaBuilder); err != nil {
		t.Fatalf("Error registering aggregate type: %s", err)
	}
	eventTypes := map[string]EventFactory{
		"alpha.created": func() events.DomainEvent { return &alphaCreated{} },
		"alpha.deleted": func() events.DomainEvent { return &alphaDeleted{} },
		"beta.created":  func() events.DomainEvent { return &betaCreated{} },
	}
	for eventType, factory := range eventTypes {
		if err := repo.RegisterEventType(eventType, factory); err != nil {
			t.Fatalf("Error registering event type: %s", err)
		}
	}
	return repo
}

func TestMultipleAggregateTypes(t *testing.T) {
	file := filepath.Join(t.TempDir(), "events.log")
	c := &collector{}
	repo := newTestRepository(t, file, events.NewDispatcher(c))
	ctx := context.Background()

	alphaId := uuid.New()
	a := &alpha{pending: []events.DomainEvent{&alphaCreated{Id: alphaId, Name: "first"}}}
	if err := repo.Save(ctx, "alpha", alphaId, a); err != nil {
		t.Fatalf("Error saving alpha: %s", err)
	}
	if len(a.PendingEvents()) != 0 {
		t.Error("Expected pending events to be cleared after save")
	}

	betaId := uuid.New()
	b := &beta{pending: []events.DomainEvent{&betaCreated{Id: betaId, Title: "second"}}}
	if err := repo.Save(ctx, "beta", betaId, b); err != nil {
		t.Fatalf("Error saving beta: %s", err)
	}

	t.Run("load alpha", func(t *testing.T) {
		loaded, err := repo.Load(ctx, "alpha", alphaId)
		if err != nil {
			t.Fatalf("Error loading alpha: %s", err)
		}
		alpha, ok := loaded.(*alpha)
		if !ok {
			t.Fatalf("Expected *alpha, got %T", loaded)
		}
		if alpha.name != "first" {
			t.Errorf("Expected name first, got %s", alpha.name)
		}
	})

	t.Run("load beta", func(t *testing.T) {
		loaded, err := repo.Load(ctx, "beta", betaId)
		if err != nil {
			t.Fatalf("Error loading beta: %s", err)
		}
		beta, ok := loaded.(*beta)
		if !ok {
			t.Fatalf("Expected *beta, got %T", loaded)
		}
		if beta.title != "second" {
			t.Errorf("Expected title second, got %s", beta.title)
		}
	})

	t.Run("aggregate types are isolated", func(t *testing.T) {
		if _, err := repo.Load(ctx, "beta", alphaId); !errors.Is(err, ErrNotFound) {
			t.Errorf("Expected ErrNotFound loading alpha id as beta, got %v", err)
		}
		if _, err := repo.Load(ctx, "alpha", uuid.New()); !errors.Is(err, ErrNotFound) {
			t.Errorf("Expected ErrNotFound for unknown id, got %v", err)
		}
	})

	t.Run("deleted aggregate is not found", func(t *testing.T) {
		if err := repo.Append(ctx, "alpha", alphaId, &alphaDeleted{Id: alphaId}); err != nil {
			t.Fatalf("Error appending delete event: %s", err)
		}
		if _, err := repo.Load(ctx, "alpha", alphaId); !errors.Is(err, ErrNotFound) {
			t.Errorf("Expected ErrNotFound after delete, got %v", err)
		}
		if _, err := repo.Load(ctx, "beta", betaId); err != nil {
			t.Errorf("Expected beta to still be loadable, got %v", err)
		}
	})

	t.Run("replay dispatches all events", func(t *testing.T) {
		if err := repo.Replay(); err != nil {
			t.Fatalf("Error replaying: %s", err)
		}
		live, replay := 0, 0
		for _, envelope := range c.envelopes {
			if envelope.IsReplay() {
				replay++
			} else {
				live++
			}
		}
		if live != 3 {
			t.Errorf("Expected 3 live events, got %d", live)
		}
		if replay != 3 {
			t.Errorf("Expected 3 replay events, got %d", replay)
		}
	})
}

func TestDuplicateRegistration(t *testing.T) {
	file := filepath.Join(t.TempDir(), "events.log")
	repo := newTestRepository(t, file, events.NewDispatcher())
	if err := repo.RegisterAggregateType("alpha", newAlphaBuilder); err == nil {
		t.Error("Expected error registering duplicate aggregate type")
	}
	if err := repo.RegisterEventType("alpha.created", func() events.DomainEvent { return &alphaCreated{} }); err == nil {
		t.Error("Expected error registering duplicate event type")
	}
	if _, err := repo.Load(context.Background(), "unknown", uuid.New()); err == nil {
		t.Error("Expected error loading unknown aggregate type")
	}
}
