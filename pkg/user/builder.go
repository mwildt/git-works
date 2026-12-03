package user

import (
	"gtihub.com/mwildt/git-works/pkg/events"
	"gtihub.com/mwildt/git-works/pkg/eventsource"
)

var (
	_ eventsource.Aggregate = (*User)(nil)
	_ eventsource.Builder   = (*builder)(nil)
)

type builder struct {
	user *User
}

func NewBuilder() eventsource.Builder {
	return &builder{user: &User{SharedWorkspaces: []SharedWorkspace{}}}
}

func (b *builder) Apply(event events.DomainEvent) {
	b.user.apply(event)
}

func (b *builder) Build() eventsource.Aggregate {
	return b.user
}
