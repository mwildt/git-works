package user

import (
	"gtihub.com/mwildt/git-works/pkg/user/domain"
)

type (
	User              = domain.User
	UserCreated       = domain.UserCreated
	UserDeleted       = domain.UserDeleted
	WorkspaceShared   = domain.WorkspaceShared
	WorkspaceUnshared = domain.WorkspaceUnshared
)

const (
	EventTypeCreated           = domain.EventTypeCreated
	EventTypeDeleted           = domain.EventTypeDeleted
	EventTypeWorkspaceShared   = domain.EventTypeWorkspaceShared
	EventTypeWorkspaceUnshared = domain.EventTypeWorkspaceUnshared
)
