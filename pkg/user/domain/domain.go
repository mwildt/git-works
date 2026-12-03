package domain

import (
	"crypto/sha1"
	"time"
	"uuid"
)

type User struct {
	Id         uuid.UUID
	Username   string
	Created    time.Time
	Workspaces []uuid.UUID
	events     []DomainEvent
	deleted    bool
}

// UserIdFor leitet die Aggregate-ID deterministisch aus dem Benutzernamen ab,
// damit ein User-Aggregat ohne zusaetzlichen Index direkt ueber den Namen
// geladen werden kann.
func UserIdFor(username string) uuid.UUID {
	sum := sha1.Sum([]byte("git-works/user/" + username))
	var id uuid.UUID
	copy(id[:], sum[:])
	id[6] = (id[6] & 0x0f) | 0x50
	id[8] = (id[8] & 0x3f) | 0x80
	return id
}

func NewUser(username string) *User {
	id := UserIdFor(username)
	return &User{
		Id:         id,
		Username:   username,
		Created:    time.Now(),
		Workspaces: []uuid.UUID{},
		events: []DomainEvent{
			&UserCreated{
				Id:       id,
				Username: username,
				Created:  time.Now(),
			},
		},
	}
}

// AddWorkspace verknuepft eine Workspace mit dem User (z.B. als weiterer
// Owner). Liefert false, wenn die Workspace bereits verknuepft ist.
func (user *User) AddWorkspace(workspaceId uuid.UUID) bool {
	if user.HasWorkspace(workspaceId) {
		return false
	}
	event := &WorkspaceShared{UserId: user.Id, WorkspaceId: workspaceId}
	user.apply(event)
	user.events = append(user.events, event)
	return true
}

// RemoveWorkspace entfernt die Verknuepfung einer Workspace. Liefert false,
// wenn die Workspace nicht verknuepft war.
func (user *User) RemoveWorkspace(workspaceId uuid.UUID) bool {
	if !user.HasWorkspace(workspaceId) {
		return false
	}
	event := &WorkspaceUnshared{UserId: user.Id, WorkspaceId: workspaceId}
	user.apply(event)
	user.events = append(user.events, event)
	return true
}

func (user *User) HasWorkspace(workspaceId uuid.UUID) bool {
	for _, id := range user.Workspaces {
		if id == workspaceId {
			return true
		}
	}
	return false
}

func (user *User) apply(event DomainEvent) {
	switch e := event.(type) {
	case *UserCreated:
		user.Id = e.Id
		user.Username = e.Username
		user.Created = e.Created
		user.Workspaces = []uuid.UUID{}

	case *WorkspaceShared:
		if !user.HasWorkspace(e.WorkspaceId) {
			user.Workspaces = append(user.Workspaces, e.WorkspaceId)
		}

	case *WorkspaceUnshared:
		workspaces := make([]uuid.UUID, 0, len(user.Workspaces))
		for _, id := range user.Workspaces {
			if id != e.WorkspaceId {
				workspaces = append(workspaces, id)
			}
		}
		user.Workspaces = workspaces

	case *UserDeleted:
		user.deleted = true
	}
}

func (user *User) PendingEvents() []DomainEvent {
	return user.events
}

func (user *User) ClearPendingEvents() {
	user.events = make([]DomainEvent, 0)
}

func (user *User) Deleted() bool {
	return user.deleted
}
