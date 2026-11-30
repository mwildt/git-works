package domain

import (
	"gtihub.com/mwildt/git-works/pkg/events"
	"gtihub.com/mwildt/git-works/pkg/eventsource"
)

var (
	_ eventsource.Aggregate = (*Workspace)(nil)
	_ eventsource.Builder   = (*builder)(nil)
)

type builder struct {
	workspace *Workspace
}

func NewBuilder() eventsource.Builder {
	return &builder{workspace: &Workspace{}}
}

func (b *builder) Apply(event events.DomainEvent) {
	b.workspace.apply(event)
}

func (b *builder) Build() eventsource.Aggregate {
	return b.workspace
}
