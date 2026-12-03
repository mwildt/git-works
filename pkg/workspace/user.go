package workspace

import (
	"context"
	"time"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/events"
)

const (
	WorkloadStateUp   = "up"
	WorkloadStateDown = "down"
)

type UserWorkspace struct {
	Id      uuid.UUID `json:"id,omitempty"`
	Name    string    `json:"name,omitempty"`
	Owner   string    `json:"owner,omitempty"`
	Created time.Time `json:"created"`
}

// UserWorkload ist der aus Runtime-Events abgeleitete Status eines Workloads
// in der User View.
type UserWorkload struct {
	Id    uuid.UUID
	Type  string
	State string
}

type UserWorkspacesView struct {
	data map[string][]UserWorkspace
	// byId: workspaceId -> UserWorkspace (zum Nachschlagen beim Teilen)
	byId map[uuid.UUID]UserWorkspace
	// workloads: workspaceId -> workloadId -> UserWorkload
	workloads map[uuid.UUID]map[uuid.UUID]UserWorkload
}

func NewUserWorkspacesView() *UserWorkspacesView {
	return &UserWorkspacesView{
		data:      make(map[string][]UserWorkspace),
		byId:      make(map[uuid.UUID]UserWorkspace),
		workloads: make(map[uuid.UUID]map[uuid.UUID]UserWorkload),
	}
}

func (uw *UserWorkspacesView) ByOwner(owner string) []UserWorkspace {
	user, ok := uw.data[owner]
	if !ok {
		return []UserWorkspace{}
	}
	return user
}

// RunningWorkloadCount liefert die Anzahl der Workloads des Nutzers, die laut
// Runtime-Events gerade laufen (State "up").
func (uw *UserWorkspacesView) RunningWorkloadCount(owner string) int {
	count := 0
	for _, workspace := range uw.data[owner] {
		for _, workload := range uw.workloads[workspace.Id] {
			if workload.State == WorkloadStateUp {
				count++
			}
		}
	}
	return count
}

func (uw *UserWorkspacesView) addWorkload(workspaceId, workloadId uuid.UUID, workloadType string) {
	ws, ok := uw.workloads[workspaceId]
	if !ok {
		ws = make(map[uuid.UUID]UserWorkload)
		uw.workloads[workspaceId] = ws
	}
	ws[workloadId] = UserWorkload{Id: workloadId, Type: workloadType, State: WorkloadStateDown}
}

func (uw *UserWorkspacesView) setWorkloadState(workspaceId, workloadId uuid.UUID, state string) {
	ws, ok := uw.workloads[workspaceId]
	if !ok {
		return
	}
	workload, ok := ws[workloadId]
	if !ok {
		return
	}
	workload.State = state
	ws[workloadId] = workload
}

func (uw *UserWorkspacesView) removeWorkload(workloadId uuid.UUID) {
	for workspaceId, ws := range uw.workloads {
		if _, ok := ws[workloadId]; ok {
			delete(ws, workloadId)
			if len(ws) == 0 {
				delete(uw.workloads, workspaceId)
			}
			return
		}
	}
}

func (uw *UserWorkspacesView) Handle(_ context.Context, envelope events.Envelope) error {
	switch e := envelope.Event().(type) {
	case *WorkspaceCreated:
		user, ok := uw.data[e.Owner]
		if !ok {
			user = make([]UserWorkspace, 0)
		}
		entry := UserWorkspace{
			Id:      e.Id,
			Name:    e.Name,
			Created: e.Created,
			Owner:   e.Owner,
		}
		user = append(user, entry)
		uw.data[e.Owner] = user
		uw.byId[e.Id] = entry

	case *WorkspaceOwnerAdded:
		entry, ok := uw.byId[e.Id]
		if !ok {
			return nil
		}
		user, ok := uw.data[e.Owner]
		if !ok {
			user = make([]UserWorkspace, 0)
		}
		for _, item := range user {
			if item.Id == e.Id {
				return nil
			}
		}
		uw.data[e.Owner] = append(user, entry)

	case *WorkspaceDeleted:
		for owner, user := range uw.data {
			newUser := make([]UserWorkspace, 0, len(user))
			for _, item := range user {
				if item.Id != e.Id {
					newUser = append(newUser, item)
				}
			}
			uw.data[owner] = newUser
		}
		delete(uw.byId, e.Id)
		delete(uw.workloads, e.Id)

	case *OpencodeWorkloadCreated:
		uw.addWorkload(e.WorkspaceId, e.Id, e.Type)
	case *VscodeWorkloadCreated:
		uw.addWorkload(e.WorkspaceId, e.Id, e.Type)
	case *SSHWorkloadCreated:
		uw.addWorkload(e.WorkspaceId, e.Id, e.Type)

	case *OpencodeWorkloadDeleted:
		uw.removeWorkload(e.Id)
	case *VscodeWorkloadDeleted:
		uw.removeWorkload(e.Id)
	case *SSHWorkloadDeleted:
		uw.removeWorkload(e.Id)

	case *WorkloadStarted:
		uw.setWorkloadState(e.WorkspaceId, e.Id, WorkloadStateUp)
	case *WorkloadStopped:
		uw.setWorkloadState(e.WorkspaceId, e.Id, WorkloadStateDown)
	}
	return nil
}
