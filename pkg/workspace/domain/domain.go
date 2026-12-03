package domain

import (
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"time"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/config"
	"gtihub.com/mwildt/git-works/pkg/git"
	"gtihub.com/mwildt/git-works/pkg/gitlab"
	"gtihub.com/mwildt/git-works/pkg/misc"
)

type (
	Workspace struct {
		Id        uuid.UUID
		Name      string
		Owner     string
		Flavour   string
		Projects  []Project
		Workloads []Workload
		Readers   []string
		Created   time.Time
		events    []DomainEvent
		deleted   bool
	}

	Workload struct {
		Id          uuid.UUID
		WorkspaceId uuid.UUID
		Type        string
		Data        any
		StartAction string
		StopAction  string
	}

	SSHWorkloadConfiguration struct {
		Key  string
		Host string
		Port int
	}

	OpencodeWorkloadConfiguration struct {
		Key          string
		AuthUsername string
		AuthPassword string
		Host         string
		Port         int
		Flavour      string `json:"flavour,omitempty"`
	}

	VscodeWorkloadConfiguration struct {
		Key      string
		Password string
		Host     string
		Port     int
	}

	Project struct {
		Id         uuid.UUID `json:"id"`
		Path       string    `json:"path,omitempty"`
		GitUrl     string    `json:"git_url,omitempty"`
		Branch     string    `json:"branch,omitempty"`
		WorkBranch string    `json:"work_branch,omitempty"`
		Status     string    `json:"status,omitempty"`
	}
)

func (c VscodeWorkloadConfiguration) TargetUrl() (*url.URL, error) {
	return url.Parse(fmt.Sprintf("http://%s:%d", c.Host, c.Port))
}

func NewWorkspace(owner string, name string, flavour string) *Workspace {
	id := uuid.New()
	name = strings.TrimSpace(name)
	if name == "" {
		name = misc.RandomName()
	}
	return &Workspace{
		Id:        id,
		Owner:     owner,
		Name:      name,
		Flavour:   flavour,
		Created:   time.Now(),
		Projects:  []Project{},
		Workloads: []Workload{},
		Readers:   []string{},
		events: []DomainEvent{
			&WorkspaceCreated{
				Id:      id,
				Name:    name,
				Owner:   owner,
				Flavour: flavour,
				Created: time.Now(),
			},
		},
	}
}

func (workload Workload) WorkloadType() string {
	return workload.Type
}

func (p Project) Init(token gitlab.Token, client *git.Git, workspace string) error {
	dir := path.Join(workspace, p.Path)
	if err := client.Clone(token, p.GitUrl, dir, p.Branch); err != nil {
		return err
	}
	if p.WorkBranch != "" && p.WorkBranch != p.Branch {
		return client.CheckoutNewBranch(dir, p.WorkBranch)
	}
	return nil
}

func (workspace *Workspace) AddProject(path string, gitUrl string, branch string, workBranch string) error {

	for _, project := range workspace.Projects {
		if project.Path == path {
			return fmt.Errorf("cannot add project with same path")
		}
		if IsSubPath(path, project.Path) {
			return fmt.Errorf("cannot add project with same path")
		}
		if IsSubPath(project.Path, path) {
			return fmt.Errorf("cannot add project with same path")
		}
	}

	event := &ProjectCreated{
		Id:         uuid.New(),
		Path:       path,
		GitUrl:     gitUrl,
		Branch:     branch,
		WorkBranch: workBranch,
	}
	workspace.apply(event)
	workspace.events = append(workspace.events, event)
	return nil
}

func (workspace *Workspace) DeleteProjectById(value uuid.UUID) bool {
	event := &ProjectDeleted{Id: value}
	workspace.apply(event)
	workspace.events = append(workspace.events, event)
	return true
}

func (workspace *Workspace) ProjectInitializedById(value uuid.UUID) bool {
	if _, ok := workspace.ProjectById(value); !ok {
		return false
	}
	event := &ProjectInitialized{Id: value}
	workspace.apply(event)
	workspace.events = append(workspace.events, event)
	return true
}

func (workspace *Workspace) ProjectInitFailedById(value uuid.UUID, reason string) bool {
	if _, ok := workspace.ProjectById(value); !ok {
		return false
	}
	event := &ProjectInitFailed{Id: value, Error: reason}
	workspace.apply(event)
	workspace.events = append(workspace.events, event)
	return true
}

func (workspace *Workspace) deleteWorkloadById(value uuid.UUID) bool {
	// Find the workload to determine its type
	for _, workload := range workspace.Workloads {
		if workload.Id == value {
			var event DomainEvent
			switch workload.Type {
			case "OpenCode":
				event = &OpencodeWorkloadDeleted{Id: value}
			case "VSCode":
				event = &VscodeWorkloadDeleted{Id: value}
			case "SSH":
				event = &SSHWorkloadDeleted{Id: value}
			default:
				// Default to opencode for backwards compatibility
				event = &OpencodeWorkloadDeleted{Id: value}
			}
			workspace.apply(event)
			workspace.events = append(workspace.events, event)
			return true
		}
	}
	// If workload not found, default to opencode for backwards compatibility
	event := &OpencodeWorkloadDeleted{Id: value}
	workspace.apply(event)
	workspace.events = append(workspace.events, event)
	return true
}

func (workspace *Workspace) BaseDir() string {
	return path.Join(
		config.GetEnv("DATA_DIR", "./data"),
		workspace.Id.String(),
	)
}

func (workspace *Workspace) WorkspaceDir() string {
	return path.Join(
		workspace.BaseDir(),
		"workspace",
	)
}

func (workspace *Workspace) ProjectById(id uuid.UUID) (Project, bool) {
	for _, project := range workspace.Projects {
		if project.Id == id {
			return project, true
		}
	}
	return Project{}, false
}

func (workspace *Workspace) WorkloadById(id uuid.UUID) (Workload, bool) {
	for _, workload := range workspace.Workloads {
		if workload.Id == id {
			return workload, true
		}
	}
	return Workload{}, false
}

func (workspace *Workspace) HasOwner(owner string) bool {
	return workspace.Owner == owner
}

// HasReader prueft, ob der User Lesezugriff (read-only) auf den Workspace hat.
func (workspace *Workspace) HasReader(username string) bool {
	for _, reader := range workspace.Readers {
		if reader == username {
			return true
		}
	}
	return false
}

// HasAccess prueft, ob der User den Workspace sehen darf (Owner oder Reader).
func (workspace *Workspace) HasAccess(username string) bool {
	return workspace.HasOwner(username) || workspace.HasReader(username)
}

// AddReader gewaehrt einem User Lesezugriff (read-only) auf den Workspace.
func (workspace *Workspace) AddReader(username string) error {
	username = strings.TrimSpace(username)
	if username == "" {
		return fmt.Errorf("username is required")
	}
	if workspace.HasOwner(username) {
		return fmt.Errorf("owner already has full access")
	}
	if workspace.HasReader(username) {
		return fmt.Errorf("user already has read access")
	}
	event := &WorkspaceReaderAdded{
		WorkspaceId: workspace.Id,
		Username:    username,
		Name:        workspace.Name,
		Owner:       workspace.Owner,
	}
	workspace.apply(event)
	workspace.events = append(workspace.events, event)
	return nil
}

// RemoveReader entzieht einem User den Lesezugriff. Liefert false, wenn der
// User kein Reader war.
func (workspace *Workspace) RemoveReader(username string) bool {
	if !workspace.HasReader(username) {
		return false
	}
	event := &WorkspaceReaderRemoved{
		WorkspaceId: workspace.Id,
		Username:    username,
	}
	workspace.apply(event)
	workspace.events = append(workspace.events, event)
	return true
}

func (workspace *Workspace) apply(event DomainEvent) {
	switch e := event.(type) {
	case *WorkspaceCreated:
		workspace.Id = e.Id
		workspace.Owner = e.Owner
		workspace.Name = e.Name
		workspace.Flavour = e.Flavour
		workspace.Created = e.Created

	case *ProjectCreated:
		workspace.Projects = append(workspace.Projects, Project{
			Id:         e.Id,
			Path:       e.Path,
			GitUrl:     e.GitUrl,
			Branch:     e.Branch,
			WorkBranch: e.WorkBranch,
			Status:     ProjectStatusInitializing,
		})

	case *ProjectInitialized:
		for i := range workspace.Projects {
			if workspace.Projects[i].Id == e.Id {
				workspace.Projects[i].Status = ProjectStatusReady
			}
		}

	case *ProjectInitFailed:
		for i := range workspace.Projects {
			if workspace.Projects[i].Id == e.Id {
				workspace.Projects[i].Status = ProjectStatusError
			}
		}

	case *ProjectDeleted:
		projects := make([]Project, 0, len(workspace.Projects))
		for _, project := range workspace.Projects {
			if project.Id != e.Id {
				projects = append(projects, project)
			}
		}
		workspace.Projects = projects

	case *OpencodeWorkloadCreated:
		workspace.Workloads = append(workspace.Workloads, Workload{
			Id:          e.Id,
			WorkspaceId: workspace.Id,
			Type:        e.Type,
			Data:        e.Data,
			StartAction: "OPENCODE_START",
			StopAction:  "OPENCODE_STOP",
		})

	case *OpencodeWorkloadDeleted:
		workloads := make([]Workload, 0, len(workspace.Workloads))
		for _, workload := range workspace.Workloads {
			if workload.Id != e.Id {
				workloads = append(workloads, workload)
			}
		}
		workspace.Workloads = workloads

	case *SSHWorkloadCreated:
		workspace.Workloads = append(workspace.Workloads, Workload{
			Id:          e.Id,
			WorkspaceId: workspace.Id,
			Type:        e.Type,
			Data:        e.Data,
			StartAction: "SSH_START",
			StopAction:  "SSH_STOP",
		})

	case *SSHWorkloadDeleted:
		workloads := make([]Workload, 0, len(workspace.Workloads))
		for _, workload := range workspace.Workloads {
			if workload.Id != e.Id {
				workloads = append(workloads, workload)
			}
		}
		workspace.Workloads = workloads

	case *VscodeWorkloadCreated:
		workspace.Workloads = append(workspace.Workloads, Workload{
			Id:          e.Id,
			WorkspaceId: workspace.Id,
			Type:        e.Type,
			Data:        e.Data,
			StartAction: "VSCODE_START",
			StopAction:  "VSCODE_STOP",
		})

	case *VscodeWorkloadDeleted:
		workloads := make([]Workload, 0, len(workspace.Workloads))
		for _, workload := range workspace.Workloads {
			if workload.Id != e.Id {
				workloads = append(workloads, workload)
			}
		}
		workspace.Workloads = workloads

	case *WorkspaceDeleted:
		workspace.deleted = true

	case *WorkspaceReaderAdded:
		if !workspace.HasReader(e.Username) {
			workspace.Readers = append(workspace.Readers, e.Username)
		}

	case *WorkspaceReaderRemoved:
		readers := make([]string, 0, len(workspace.Readers))
		for _, reader := range workspace.Readers {
			if reader != e.Username {
				readers = append(readers, reader)
			}
		}
		workspace.Readers = readers
	}
}

func (workspace *Workspace) PendingEvents() []DomainEvent {
	return workspace.events
}

func (workspace *Workspace) ClearPendingEvents() {
	workspace.events = make([]DomainEvent, 0)
}

func (workspace *Workspace) Deleted() bool {
	return workspace.deleted
}

func (workspace *Workspace) CreateOpencodeWorkload() error {
	id := uuid.New()
	event := &OpencodeWorkloadCreated{
		Id:          id,
		WorkspaceId: workspace.Id,
		Type:        "OpenCode",
		Data: OpencodeWorkloadConfiguration{
			Key:          "workspaces_opencode_" + id.String()[0:10],
			AuthUsername: "opencode",
			AuthPassword: "password",
			Flavour:      workspace.Flavour,
		},
	}
	workspace.apply(event)
	workspace.events = append(workspace.events, event)
	return nil
}

func (workspace *Workspace) CreateSshWorkload() error {
	id := uuid.New()
	event := &SSHWorkloadCreated{
		Id:          id,
		WorkspaceId: workspace.Id,
		Type:        "SSH",
		Data: SSHWorkloadConfiguration{
			Key: "workspaces_ssh_" + id.String()[0:10],
		},
	}
	workspace.apply(event)
	workspace.events = append(workspace.events, event)
	return nil

}

func (workspace *Workspace) CreateVscodeWorkload() error {
	id := uuid.New()

	event := &VscodeWorkloadCreated{
		Id:          id,
		WorkspaceId: workspace.Id,
		Type:        "VSCode",
		Data: VscodeWorkloadConfiguration{
			Key:      "workspaces_vscode_" + id.String()[0:10],
			Password: "change-me-in-production",
		},
	}
	workspace.apply(event)
	workspace.events = append(workspace.events, event)
	return nil
}

func IsSubPath(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}

	return rel != ".." &&
		!strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
