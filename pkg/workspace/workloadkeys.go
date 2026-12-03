package workspace

import (
	"context"
	"sync"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/events"
)

// WorkloadKeyView bildet den Key eines OpenCode-Workloads (Bearer-Token fuer
// den MCP-Endpunkt) auf Workspace und Workload ab. Wird ueber den Dispatcher
// aus den persistenten Events aufgebaut.
type WorkloadKeyView struct {
	mu    sync.RWMutex
	byKey map[string]WorkloadKeyRef
	byId  map[uuid.UUID]string
}

type WorkloadKeyRef struct {
	Key         string
	WorkspaceId uuid.UUID
	WorkloadId  uuid.UUID
}

func NewWorkloadKeyView() *WorkloadKeyView {
	return &WorkloadKeyView{
		byKey: map[string]WorkloadKeyRef{},
		byId:  map[uuid.UUID]string{},
	}
}

func (v *WorkloadKeyView) Lookup(key string) (WorkloadKeyRef, bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	ref, ok := v.byKey[key]
	return ref, ok
}

func (v *WorkloadKeyView) Handle(_ context.Context, envelope events.Envelope) error {
	switch e := envelope.Event().(type) {
	case *OpencodeWorkloadCreated:
		if e.Data.Key == "" {
			return nil
		}
		v.mu.Lock()
		v.byKey[e.Data.Key] = WorkloadKeyRef{Key: e.Data.Key, WorkspaceId: e.WorkspaceId, WorkloadId: e.Id}
		v.byId[e.Id] = e.Data.Key
		v.mu.Unlock()
	case *OpencodeWorkloadDeleted:
		v.mu.Lock()
		if key, ok := v.byId[e.Id]; ok {
			delete(v.byKey, key)
			delete(v.byId, e.Id)
		}
		v.mu.Unlock()
	}
	return nil
}
