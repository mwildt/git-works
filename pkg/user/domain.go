package user

import (
	"crypto/sha1"
	"strings"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/events"
)

type (
	// SharedWorkspace ist ein Workspace, der dem User zum Lesen (read-only)
	// freigegeben wurde.
	SharedWorkspace struct {
		WorkspaceId uuid.UUID `json:"workspace_id"`
		Name        string    `json:"name,omitempty"`
		Owner       string    `json:"owner,omitempty"`
	}

	// User ist das User-Aggregat. Aggregat-ID ist eine aus dem Username
	// abgeleitete deterministische UUID.
	User struct {
		Id               uuid.UUID
		Username         string
		SharedWorkspaces []SharedWorkspace
		events           []DomainEvent
	}
)

// UserId leitet die Aggregat-ID deterministisch aus dem Username ab
// (UUID v5-aehnlich ueber SHA-1).
func UserId(username string) uuid.UUID {
	sum := sha1.Sum([]byte("git-works/user:" + username))
	var id uuid.UUID
	copy(id[:], sum[:16])
	id[6] = (id[6] & 0x0f) | 0x50 // version 5
	id[8] = (id[8] & 0x3f) | 0x80 // variant RFC 4122
	return id
}

func NewUser(username string) *User {
	username = strings.TrimSpace(username)
	id := UserId(username)
	user := &User{
		Id:               id,
		Username:         username,
		SharedWorkspaces: []SharedWorkspace{},
	}
	event := &UserCreated{Username: username}
	user.apply(event)
	user.events = append(user.events, event)
	return user
}

// GrantWorkspace vermerkt einen freigegebenen (read-only) Workspace am User.
// Liefert false, wenn der Workspace bereits eingetragen ist.
func (user *User) GrantWorkspace(workspaceId uuid.UUID, name string, owner string) bool {
	for _, shared := range user.SharedWorkspaces {
		if shared.WorkspaceId == workspaceId {
			return false
		}
	}
	event := &WorkspaceGranted{
		WorkspaceId: workspaceId,
		Name:        name,
		Owner:       owner,
	}
	user.apply(event)
	user.events = append(user.events, event)
	return true
}

// RevokeWorkspace entfernt einen freigegebenen Workspace vom User. Liefert
// false, wenn der Workspace nicht eingetragen war.
func (user *User) RevokeWorkspace(workspaceId uuid.UUID) bool {
	found := false
	for _, shared := range user.SharedWorkspaces {
		if shared.WorkspaceId == workspaceId {
			found = true
			break
		}
	}
	if !found {
		return false
	}
	event := &WorkspaceRevoked{WorkspaceId: workspaceId}
	user.apply(event)
	user.events = append(user.events, event)
	return true
}

func (user *User) apply(event DomainEvent) {
	switch e := event.(type) {
	case *UserCreated:
		user.Id = UserId(e.Username)
		user.Username = e.Username
	case *WorkspaceGranted:
		user.SharedWorkspaces = append(user.SharedWorkspaces, SharedWorkspace{
			WorkspaceId: e.WorkspaceId,
			Name:        e.Name,
			Owner:       e.Owner,
		})
	case *WorkspaceRevoked:
		shared := make([]SharedWorkspace, 0, len(user.SharedWorkspaces))
		for _, item := range user.SharedWorkspaces {
			if item.WorkspaceId != e.WorkspaceId {
				shared = append(shared, item)
			}
		}
		user.SharedWorkspaces = shared
	}
}

func (user *User) PendingEvents() []events.DomainEvent {
	return user.events
}

func (user *User) ClearPendingEvents() {
	user.events = make([]events.DomainEvent, 0)
}
