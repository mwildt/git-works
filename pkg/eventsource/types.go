package eventsource

import (
	"encoding/json"
	"errors"
	"time"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/events"
)

var ErrNotFound = errors.New("aggregate not found")

type (
	// Aggregate is an event-sourced aggregate root. Its state is rebuilt by
	// a Builder; the aggregate itself only exposes its uncommitted events.
	Aggregate interface {
		PendingEvents() []events.DomainEvent
		ClearPendingEvents()
	}

	// Builder rebuilds an aggregate from the events stored in the log.
	Builder interface {
		Apply(event events.DomainEvent)
		Build() Aggregate
	}

	// BuilderFactory creates a new Builder for an aggregate type.
	BuilderFactory func() Builder

	// Deleted is implemented by aggregates that support deletion. Load
	// returns ErrNotFound once the aggregate was deleted.
	Deleted interface {
		Deleted() bool
	}

	// EventFactory creates a new, empty event instance for deserialization.
	EventFactory func() events.DomainEvent

	PersistentEvent struct {
		AggregateId   uuid.UUID       `json:"aggregate_id"`
		AggregateType string          `json:"aggregate_type,omitempty"`
		EventType     string          `json:"type"`
		Timestamp     int64           `json:"time"`
		Data          json.RawMessage `json:"data"`
	}

	envelope struct {
		isReplay      bool
		aggregateType string
		aggregateId   uuid.UUID
		time          time.Time
		event         events.DomainEvent
	}
)

func (e envelope) IsReplay() bool {
	return e.isReplay
}

func (e envelope) AggregateId() uuid.UUID {
	return e.aggregateId
}

func (e envelope) AggregateType() string {
	return e.aggregateType
}

func (e envelope) EventType() string {
	return e.event.EventType()
}

func (e envelope) Event() events.DomainEvent {
	return e.event
}

func (e envelope) Time() time.Time {
	return e.time
}
