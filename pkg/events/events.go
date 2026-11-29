package events

import (
	"context"
	"time"
	"uuid"
)

type (
	DomainEvent interface {
		EventType() string
	}

	Envelope interface {
		IsReplay() bool
		AggregateId() uuid.UUID
		EventType() string
		Event() DomainEvent
		Time() time.Time
	}
)

type EventHandlerFunc func(ctx context.Context, envelope Envelope) error

type EventHandler interface {
	Handle(ctx context.Context, envelope Envelope) error
}

func (handler EventHandlerFunc) Handle(ctx context.Context, envelope Envelope) error {
	return handler(ctx, envelope)
}

func FilterName(eventType string, handler EventHandler) EventHandlerFunc {
	return func(ctx context.Context, envelope Envelope) error {
		if eventType == envelope.EventType() {
			return handler.Handle(ctx, envelope)
		}
		return nil
	}
}
