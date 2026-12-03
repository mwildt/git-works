package domain

import (
	"time"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/events"
)

type DomainEvent = events.DomainEvent

const (
	EventTypeCreated                 = "created"
	EventTypeDeleted                 = "deleted"
	ProjectEventTypeCreated          = "project.created"
	ProjectEventTypeDeleted          = "project.deleted"
	ProjectEventTypeInitialized      = "project.initialized"
	ProjectEventTypeInitFailed       = "project.init_failed"
	OpencodeWorkloadEventTypeCreated = "opencode.created"
	OpencodeWorkloadEventTypeDeleted = "opencode.deleted"
	SSHWorkloadEventTypeCreated      = "ssh.created"
	SSHWorkloadEventTypeDeleted      = "ssh.deleted"
	VscodeWorkloadEventTypeCreated   = "vscode.created"
	VscodeWorkloadEventTypeDeleted   = "vscode.deleted"
	WorkloadEventTypeStarted         = "workload.started"
	WorkloadEventTypeStopped         = "workload.stopped"
	ReaderEventTypeAdded             = "reader.added"
	ReaderEventTypeRemoved           = "reader.removed"
)

const (
	ProjectStatusInitializing = "initializing"
	ProjectStatusReady        = "ready"
	ProjectStatusError        = "error"
)

type WorkspaceCreated struct {
	Id      uuid.UUID
	Name    string
	Owner   string
	Flavour string `json:"flavour,omitempty"`
	Created time.Time
}

func (e WorkspaceCreated) EventType() string {
	return EventTypeCreated
}

type WorkspaceDeleted struct {
	Owner string
	Id    uuid.UUID
}

func (e WorkspaceDeleted) EventType() string {
	return EventTypeDeleted
}

type ProjectCreated struct {
	Id         uuid.UUID `json:"id"`
	Path       string    `json:"path,omitempty"`
	GitUrl     string    `json:"git_url,omitempty"`
	Branch     string    `json:"branch,omitempty"`
	WorkBranch string    `json:"work_branch,omitempty"`
}

func (e ProjectCreated) EventType() string {
	return ProjectEventTypeCreated
}

type ProjectDeleted struct {
	Id uuid.UUID `json:"id"`
}

func (e ProjectDeleted) EventType() string {
	return ProjectEventTypeDeleted
}

type ProjectInitialized struct {
	Id uuid.UUID `json:"id"`
}

func (e ProjectInitialized) EventType() string {
	return ProjectEventTypeInitialized
}

type ProjectInitFailed struct {
	Id    uuid.UUID `json:"id"`
	Error string    `json:"error,omitempty"`
}

func (e ProjectInitFailed) EventType() string {
	return ProjectEventTypeInitFailed
}

type OpencodeWorkloadCreated struct {
	Id          uuid.UUID                     `json:"id"`
	WorkspaceId uuid.UUID                     `json:"workspace_id"`
	Type        string                        `json:"type"`
	Data        OpencodeWorkloadConfiguration `json:"data"`
}

func (e OpencodeWorkloadCreated) EventType() string {
	return OpencodeWorkloadEventTypeCreated
}

type OpencodeWorkloadDeleted struct {
	Id uuid.UUID `json:"id"`
}

func (e OpencodeWorkloadDeleted) EventType() string {
	return OpencodeWorkloadEventTypeDeleted
}

type SSHWorkloadCreated struct {
	Id          uuid.UUID                `json:"id"`
	WorkspaceId uuid.UUID                `json:"workspace_id"`
	Type        string                   `json:"type"`
	Data        SSHWorkloadConfiguration `json:"data"`
}

func (e SSHWorkloadCreated) EventType() string {
	return SSHWorkloadEventTypeCreated
}

type SSHWorkloadDeleted struct {
	Id uuid.UUID `json:"id"`
}

func (e SSHWorkloadDeleted) EventType() string {
	return SSHWorkloadEventTypeDeleted
}

type VscodeWorkloadCreated struct {
	Id          uuid.UUID                   `json:"id"`
	WorkspaceId uuid.UUID                   `json:"workspace_id"`
	Type        string                      `json:"type"`
	Data        VscodeWorkloadConfiguration `json:"data"`
}

func (e VscodeWorkloadCreated) EventType() string {
	return VscodeWorkloadEventTypeCreated
}

type VscodeWorkloadDeleted struct {
	Id uuid.UUID `json:"id"`
}

func (e VscodeWorkloadDeleted) EventType() string {
	return VscodeWorkloadEventTypeDeleted
}

type WorkloadStarted struct {
	Id          uuid.UUID `json:"id"`
	WorkspaceId uuid.UUID `json:"workspace_id"`
	Type        string    `json:"type"`
}

func (e WorkloadStarted) EventType() string {
	return WorkloadEventTypeStarted
}

type WorkloadStopped struct {
	Id          uuid.UUID `json:"id"`
	WorkspaceId uuid.UUID `json:"workspace_id"`
	Type        string    `json:"type"`
}

func (e WorkloadStopped) EventType() string {
	return WorkloadEventTypeStopped
}

// WorkspaceReaderAdded wird ausgeloest, wenn ein User Lesezugriff (read-only)
// auf den Workspace erhaelt. Name und Owner des Workspaces sind mit im Event,
// damit Views den Workspace im User direkt einblenden koennen.
type WorkspaceReaderAdded struct {
	WorkspaceId uuid.UUID `json:"workspace_id"`
	Username    string    `json:"username"`
	Name        string    `json:"name,omitempty"`
	Owner       string    `json:"owner,omitempty"`
}

func (e WorkspaceReaderAdded) EventType() string {
	return ReaderEventTypeAdded
}

type WorkspaceReaderRemoved struct {
	WorkspaceId uuid.UUID `json:"workspace_id"`
	Username    string    `json:"username"`
}

func (e WorkspaceReaderRemoved) EventType() string {
	return ReaderEventTypeRemoved
}
