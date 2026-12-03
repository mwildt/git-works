package user

import (
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/events"
)

type DomainEvent = events.DomainEvent

const (
	EventTypeUserCreated      = "user.created"
	EventTypeWorkspaceGranted = "user.workspace.granted"
	EventTypeWorkspaceRevoked = "user.workspace.revoked"
)

type UserCreated struct {
	Username string `json:"username"`
}

func (e UserCreated) EventType() string {
	return EventTypeUserCreated
}

// WorkspaceGranted wird am User-Aggregat persistiert, wenn dem User ein
// Workspace zum Lesen (read-only) freigegeben wurde.
type WorkspaceGranted struct {
	WorkspaceId uuid.UUID `json:"workspace_id"`
	Name        string    `json:"name,omitempty"`
	Owner       string    `json:"owner,omitempty"`
}

func (e WorkspaceGranted) EventType() string {
	return EventTypeWorkspaceGranted
}

// WorkspaceRevoked wird am User-Aggregat persistiert, wenn die Freigabe eines
// Workspaces fuer den User entzogen wurde (oder der Workspace geloescht wurde).
type WorkspaceRevoked struct {
	WorkspaceId uuid.UUID `json:"workspace_id"`
}

func (e WorkspaceRevoked) EventType() string {
	return EventTypeWorkspaceRevoked
}
