package domain

import (
	"time"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/events"
)

type DomainEvent = events.DomainEvent

const (
	EventTypeCreated           = "user.created"
	EventTypeDeleted           = "user.deleted"
	EventTypeWorkspaceShared   = "user.workspace.shared"
	EventTypeWorkspaceUnshared = "user.workspace.unshared"
)

type UserCreated struct {
	Id       uuid.UUID `json:"id"`
	Username string    `json:"username"`
	Created  time.Time `json:"created"`
}

func (e UserCreated) EventType() string {
	return EventTypeCreated
}

type UserDeleted struct {
	Id uuid.UUID `json:"id"`
}

func (e UserDeleted) EventType() string {
	return EventTypeDeleted
}

type WorkspaceShared struct {
	UserId      uuid.UUID `json:"user_id"`
	WorkspaceId uuid.UUID `json:"workspace_id"`
}

func (e WorkspaceShared) EventType() string {
	return EventTypeWorkspaceShared
}

type WorkspaceUnshared struct {
	UserId      uuid.UUID `json:"user_id"`
	WorkspaceId uuid.UUID `json:"workspace_id"`
}

func (e WorkspaceUnshared) EventType() string {
	return EventTypeWorkspaceUnshared
}
