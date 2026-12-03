package workspace

import (
	"gtihub.com/mwildt/git-works/pkg/workspace/domain"
)

type (
	Workspace                     = domain.Workspace
	Project                       = domain.Project
	Workload                      = domain.Workload
	SSHWorkloadConfiguration      = domain.SSHWorkloadConfiguration
	OpencodeWorkloadConfiguration = domain.OpencodeWorkloadConfiguration
	VscodeWorkloadConfiguration   = domain.VscodeWorkloadConfiguration

	WorkspaceCreated        = domain.WorkspaceCreated
	WorkspaceDeleted        = domain.WorkspaceDeleted
	ProjectCreated          = domain.ProjectCreated
	ProjectDeleted          = domain.ProjectDeleted
	ProjectInitialized      = domain.ProjectInitialized
	ProjectInitFailed       = domain.ProjectInitFailed
	OpencodeWorkloadCreated = domain.OpencodeWorkloadCreated
	OpencodeWorkloadDeleted = domain.OpencodeWorkloadDeleted
	SSHWorkloadCreated      = domain.SSHWorkloadCreated
	SSHWorkloadDeleted      = domain.SSHWorkloadDeleted
	VscodeWorkloadCreated   = domain.VscodeWorkloadCreated
	VscodeWorkloadDeleted   = domain.VscodeWorkloadDeleted
	WorkloadStarted         = domain.WorkloadStarted
	WorkloadStopped         = domain.WorkloadStopped
	WorkspaceReaderAdded    = domain.WorkspaceReaderAdded
	WorkspaceReaderRemoved  = domain.WorkspaceReaderRemoved
)

const (
	EventTypeCreated                 = domain.EventTypeCreated
	EventTypeDeleted                 = domain.EventTypeDeleted
	ProjectEventTypeCreated          = domain.ProjectEventTypeCreated
	ProjectEventTypeDeleted          = domain.ProjectEventTypeDeleted
	ProjectEventTypeInitialized      = domain.ProjectEventTypeInitialized
	ProjectEventTypeInitFailed       = domain.ProjectEventTypeInitFailed
	ProjectStatusInitializing        = domain.ProjectStatusInitializing
	ProjectStatusReady               = domain.ProjectStatusReady
	ProjectStatusError               = domain.ProjectStatusError
	OpencodeWorkloadEventTypeCreated = domain.OpencodeWorkloadEventTypeCreated
	OpencodeWorkloadEventTypeDeleted = domain.OpencodeWorkloadEventTypeDeleted
	SSHWorkloadEventTypeCreated      = domain.SSHWorkloadEventTypeCreated
	SSHWorkloadEventTypeDeleted      = domain.SSHWorkloadEventTypeDeleted
	VscodeWorkloadEventTypeCreated   = domain.VscodeWorkloadEventTypeCreated
	VscodeWorkloadEventTypeDeleted   = domain.VscodeWorkloadEventTypeDeleted
	WorkloadEventTypeStarted         = domain.WorkloadEventTypeStarted
	WorkloadEventTypeStopped         = domain.WorkloadEventTypeStopped
	ReaderEventTypeAdded             = domain.ReaderEventTypeAdded
	ReaderEventTypeRemoved           = domain.ReaderEventTypeRemoved
)
