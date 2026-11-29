package runtime

import (
	"context"
)

type (
	Event any

	EventHandlerFunc func(ctx context.Context, event Event) error

	EventHandler interface {
		Handle(ctx context.Context, event Event) error
	}

	EventPublisher interface {
		Publish(ctx context.Context, event Event)
	}

	EventDispatcher struct {
		handlers []EventHandler
	}
)

func (handler EventHandlerFunc) Handle(ctx context.Context, event Event) error {
	return handler(ctx, event)
}

func NewDispatcher(handlers ...EventHandler) *EventDispatcher {
	return &EventDispatcher{handlers}
}

func (d *EventDispatcher) Publish(
	ctx context.Context,
	event Event,
) error {
	for _, handler := range d.handlers {
		if err := handler.Handle(ctx, event); err != nil {
			return err
		}
	}
	return nil
}

func (d *EventDispatcher) Register(handler EventHandler) {
	d.handlers = append(d.handlers, handler)
}

func (d *EventDispatcher) RegisterFunc(handler EventHandlerFunc) {
	d.handlers = append(d.handlers, handler)
}
