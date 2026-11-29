package events

import (
	"context"
	"encoding/json/v2"
	"log/slog"
)

type Dispatcher struct {
	handlers []EventHandler
}

func NewDispatcher(handlers ...EventHandler) *Dispatcher {
	return &Dispatcher{handlers}
}

func (d *Dispatcher) Dispatch(
	ctx context.Context,
	envelope Envelope,
) error {
	event, _ := json.Marshal(envelope.Event())
	slog.Default().Debug("dispatch event", "type", envelope.EventType(), "event", event)
	for _, handler := range d.handlers {
		if err := handler.Handle(ctx, envelope); err != nil {
			return err
		}
	}
	return nil
}

func (d *Dispatcher) Register(handler EventHandler) {
	d.handlers = append(d.handlers, handler)
}

func (d *Dispatcher) RegisterFunc(handler EventHandlerFunc) {
	d.handlers = append(d.handlers, handler)
}
