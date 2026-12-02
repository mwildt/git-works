package eventsource

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/events"
	"gtihub.com/mwildt/git-works/pkg/storage"
)

type (
	eventlog struct {
		file     string
		appender storage.Appender
	}

	// Repository is a generic event-sourcing repository backed by an
	// append-only log file. Multiple aggregate types can be registered on
	// the same repository; each aggregate type is loaded via its own
	// Builder.
	Repository struct {
		log        *eventlog
		dispatcher *events.Dispatcher
		builders   map[string]BuilderFactory
		eventTypes map[string]EventFactory
	}
)

func NewRepository(file string, dispatcher *events.Dispatcher) (*Repository, error) {
	appender, err := storage.NewFileAppender(file)
	if err != nil {
		return nil, err
	}
	return &Repository{
		log: &eventlog{
			file:     file,
			appender: appender,
		},
		dispatcher: dispatcher,
		builders:   map[string]BuilderFactory{},
		eventTypes: map[string]EventFactory{},
	}, nil
}

// RegisterAggregateType registers an aggregate type name together with the
// BuilderFactory used to rebuild aggregates of that type during Load.
func (repo *Repository) RegisterAggregateType(aggregateType string, factory BuilderFactory) error {
	if _, ok := repo.builders[aggregateType]; ok {
		return fmt.Errorf("aggregate type %q already registered", aggregateType)
	}
	repo.builders[aggregateType] = factory
	return nil
}

// RegisterEventType registers the factory used to deserialize events of the
// given event type. Event type names must be unique across all registered
// aggregate types sharing this repository.
func (repo *Repository) RegisterEventType(eventType string, factory EventFactory) error {
	if _, ok := repo.eventTypes[eventType]; ok {
		return fmt.Errorf("event type %q already registered", eventType)
	}
	repo.eventTypes[eventType] = factory
	return nil
}

// Replay reads the whole log and dispatches every stored event as a replay
// event through the dispatcher.
func (repo *Repository) Replay() error {
	scan, err := storage.NewFileScanner(repo.log.file)
	if err != nil {
		return err
	}
	defer scan.Close()
	if err = scan.Replay(storage.Consuming(func(record storage.OffsetRecord) error {
		event, err := repo.deserialize(record)
		if err != nil {
			return err
		}
		return repo.dispatcher.Dispatch(context.Background(), event)
	})); err != nil && err != io.EOF {
		return err
	}
	return nil
}

// Load rebuilds the aggregate of the given type and id from all events
// stored in the log. It returns ErrNotFound if no events exist for the id or
// if the aggregate was deleted.
func (repo *Repository) Load(_ context.Context, aggregateType string, aggregateId uuid.UUID) (Aggregate, error) {
	factory, ok := repo.builders[aggregateType]
	if !ok {
		return nil, fmt.Errorf("unknown aggregate type %q", aggregateType)
	}
	builder := factory()
	found := false
	scan, err := storage.NewFileScanner(repo.log.file)
	if err != nil {
		return nil, err
	}
	defer scan.Close()
	if err = scan.Replay(storage.Consuming(func(record storage.OffsetRecord) error {
		envelope, err := repo.deserialize(record)
		if err != nil {
			return err
		}
		if envelope.aggregateId != aggregateId {
			return nil
		}
		if envelope.aggregateType != "" && envelope.aggregateType != aggregateType {
			return nil
		}
		builder.Apply(envelope.event)
		found = true
		return nil
	})); err != nil && err != io.EOF {
		return nil, err
	}
	if !found {
		return nil, ErrNotFound
	}
	aggregate := builder.Build()
	if deleted, ok := aggregate.(Deleted); ok && deleted.Deleted() {
		return nil, ErrNotFound
	}
	return aggregate, nil
}

// Save persists all pending events of the aggregate and clears them
// afterwards.
func (repo *Repository) Save(ctx context.Context, aggregateType string, aggregateId uuid.UUID, aggregate Aggregate) error {
	for _, event := range aggregate.PendingEvents() {
		if err := repo.Append(ctx, aggregateType, aggregateId, event); err != nil {
			return err
		}
	}
	aggregate.ClearPendingEvents()
	return nil
}

// Append serializes and persists a single event and dispatches it to the
// dispatcher as a live (non-replay) event.
func (repo *Repository) Append(ctx context.Context, aggregateType string, aggregateId uuid.UUID, event events.DomainEvent) error {
	persistentEvent, err := repo.serialize(aggregateType, aggregateId, event)
	if err != nil {
		return err
	}
	if err = repo.write(persistentEvent); err != nil {
		return err
	}
	return repo.dispatcher.Dispatch(ctx, envelope{
		isReplay:      false,
		aggregateType: aggregateType,
		aggregateId:   persistentEvent.AggregateId,
		time:          time.UnixMilli(persistentEvent.Timestamp),
		event:         event,
	})
}

// Dispatch sends a runtime-only event to the dispatcher without persisting it
// to the log. Used for events whose state is only relevant during the lifetime
// of the process (e.g. workload started/stopped).
func (repo *Repository) Dispatch(ctx context.Context, aggregateType string, aggregateId uuid.UUID, event events.DomainEvent) error {
	return repo.dispatcher.Dispatch(ctx, envelope{
		isReplay:      false,
		aggregateType: aggregateType,
		aggregateId:   aggregateId,
		time:          time.Now(),
		event:         event,
	})
}

func (repo *Repository) deserialize(record storage.OffsetRecord) (envelope, error) {
	var persistentEvent PersistentEvent
	if err := json.Unmarshal(record.Record, &persistentEvent); err != nil {
		return envelope{}, err
	}
	factory, ok := repo.eventTypes[persistentEvent.EventType]
	if !ok {
		return envelope{}, fmt.Errorf("invalid event type %s", persistentEvent.EventType)
	}
	event := factory()
	if err := json.Unmarshal(persistentEvent.Data, event); err != nil {
		return envelope{}, err
	}
	return envelope{
		isReplay:      true,
		aggregateType: persistentEvent.AggregateType,
		aggregateId:   persistentEvent.AggregateId,
		time:          time.UnixMilli(persistentEvent.Timestamp),
		event:         event,
	}, nil
}

func (repo *Repository) serialize(aggregateType string, aggregateId uuid.UUID, event events.DomainEvent) (PersistentEvent, error) {
	payload, err := json.Marshal(event)
	if err != nil {
		return PersistentEvent{}, err
	}
	return PersistentEvent{
		AggregateId:   aggregateId,
		AggregateType: aggregateType,
		EventType:     event.EventType(),
		Timestamp:     time.Now().UnixMilli(),
		Data:          payload,
	}, nil
}

func (repo *Repository) write(event PersistentEvent) error {
	if repo.log != nil {
		rawEvent, err := json.Marshal(event)
		if err != nil {
			return err
		}
		_, _, err = repo.log.appender.Append(rawEvent)
		return err
	}
	return nil
}
