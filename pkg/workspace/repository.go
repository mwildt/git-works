package workspace

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/auth"
	"gtihub.com/mwildt/git-works/pkg/events"
	"gtihub.com/mwildt/git-works/pkg/eventsource"
	"gtihub.com/mwildt/git-works/pkg/workspace/domain"
)

const AggregateType = "workspace"

type Repository struct {
	store *eventsource.Repository
}

func NewRepository(file string, dispatcher *events.Dispatcher) (*Repository, error) {
	store, err := eventsource.NewRepository(file, dispatcher)
	if err != nil {
		return nil, err
	}
	if err := store.RegisterAggregateType(AggregateType, domain.NewBuilder); err != nil {
		return nil, err
	}
	eventTypes := map[string]eventsource.EventFactory{
		EventTypeCreated:                 func() events.DomainEvent { return &WorkspaceCreated{} },
		EventTypeDeleted:                 func() events.DomainEvent { return &WorkspaceDeleted{} },
		ProjectEventTypeCreated:          func() events.DomainEvent { return &ProjectCreated{} },
		ProjectEventTypeDeleted:          func() events.DomainEvent { return &ProjectDeleted{} },
		ProjectEventTypeInitialized:      func() events.DomainEvent { return &ProjectInitialized{} },
		ProjectEventTypeInitFailed:       func() events.DomainEvent { return &ProjectInitFailed{} },
		OpencodeWorkloadEventTypeCreated: func() events.DomainEvent { return &OpencodeWorkloadCreated{} },
		OpencodeWorkloadEventTypeDeleted: func() events.DomainEvent { return &OpencodeWorkloadDeleted{} },
		SSHWorkloadEventTypeCreated:      func() events.DomainEvent { return &SSHWorkloadCreated{} },
		SSHWorkloadEventTypeDeleted:      func() events.DomainEvent { return &SSHWorkloadDeleted{} },
		VscodeWorkloadEventTypeCreated:   func() events.DomainEvent { return &VscodeWorkloadCreated{} },
		VscodeWorkloadEventTypeDeleted:   func() events.DomainEvent { return &VscodeWorkloadDeleted{} },
		ReaderEventTypeAdded:             func() events.DomainEvent { return &WorkspaceReaderAdded{} },
		ReaderEventTypeRemoved:           func() events.DomainEvent { return &WorkspaceReaderRemoved{} },
	}
	for eventType, factory := range eventTypes {
		if err := store.RegisterEventType(eventType, factory); err != nil {
			return nil, err
		}
	}
	return &Repository{store: store}, nil
}

func (repo *Repository) Store() *eventsource.Repository {
	return repo.store
}

func (repo *Repository) Replay() error {
	return repo.store.Replay()
}

// load laedt den Workspace und prueft den Zugriff des Users im Context.
// Ohne User im Context (z.B. internes Replay) wird der Zugriff gewaehrt.
// requireOwner=true erlaubt nur dem Owner den Zugriff (Schreibzugriff);
// Lesezugriff (Owner oder Reader) genuegt sonst.
func (repo *Repository) load(ctx context.Context, aggregateId uuid.UUID, requireOwner bool) (*Workspace, error) {
	aggregate, err := repo.store.Load(ctx, AggregateType, aggregateId)
	if err != nil {
		if errors.Is(err, eventsource.ErrNotFound) {
			return nil, NotFound
		}
		return nil, err
	}
	workspace, ok := aggregate.(*Workspace)
	if !ok {
		return nil, fmt.Errorf("unexpected aggregate type %T", aggregate)
	}
	owner, ok := auth.Owner(ctx)
	if !ok {
		return workspace, nil
	}
	if requireOwner {
		if !workspace.HasOwner(owner) {
			if workspace.HasReader(owner) {
				return nil, Forbidden
			}
			return nil, NotFound
		}
		return workspace, nil
	}
	if !workspace.HasAccess(owner) {
		return nil, NotFound
	}
	return workspace, nil
}

// LoadById laedt einen Workspace, auf den der aktuelle User Lesezugriff hat
// (Owner oder Reader).
func (repo *Repository) LoadById(ctx context.Context, aggregateId uuid.UUID) (*Workspace, error) {
	return repo.load(ctx, aggregateId, false)
}

// LoadByIdForWrite laedt einen Workspace nur, wenn der aktuelle User der
// Owner ist. Reader erhalten Forbidden, fremde User NotFound.
func (repo *Repository) LoadByIdForWrite(ctx context.Context, aggregateId uuid.UUID) (*Workspace, error) {
	return repo.load(ctx, aggregateId, true)
}

func (repo *Repository) Save(ctx context.Context, workspace *Workspace) error {
	owner, ok := auth.Owner(ctx)
	if !ok {
		return Forbidden
	}
	if !workspace.HasOwner(owner) {
		return Forbidden
	}
	return repo.store.Save(ctx, AggregateType, workspace.Id, workspace)
}

func (repo *Repository) Delete(ctx context.Context, workspaceId uuid.UUID) error {
	workspace, err := repo.LoadById(ctx, workspaceId)
	if err != nil {
		return err
	}
	event := &WorkspaceDeleted{
		Owner: workspace.Owner,
		Id:    workspace.Id,
	}

	return repo.Append(ctx, workspace.Id, event)
}

func (repo *Repository) Append(ctx context.Context, aggregateId uuid.UUID, event events.DomainEvent) error {
	return repo.store.Append(ctx, AggregateType, aggregateId, event)
}

// DispatchRuntimeEvent dispatcht ein reines Laufzeit-Event (z.B.
// workload.started/workload.stopped) an die registrierten Views, ohne es im
// Event-Log zu persistieren.
func (repo *Repository) DispatchRuntimeEvent(ctx context.Context, aggregateId uuid.UUID, event events.DomainEvent) error {
	return repo.store.Dispatch(ctx, AggregateType, aggregateId, event)
}

func (repo *Repository) projectById(ctx context.Context, workspaceId uuid.UUID, pid uuid.UUID, requireOwner bool) (_ *Workspace, _ Project, err error) {
	load := repo.LoadById
	if requireOwner {
		load = repo.LoadByIdForWrite
	}
	if workspace, err := load(ctx, workspaceId); err != nil {
		return nil, Project{}, err
	} else if project, ok := workspace.ProjectById(pid); !ok {
		return nil, Project{}, NotFound
	} else {
		return workspace, project, nil
	}
}

// ProjectById laedt Projekt und Workspace mit Lesezugriff (Owner oder Reader).
func (repo *Repository) ProjectById(ctx context.Context, workspaceId uuid.UUID, pid uuid.UUID) (_ *Workspace, _ Project, err error) {
	return repo.projectById(ctx, workspaceId, pid, false)
}

// ProjectByIdForWrite laedt Projekt und Workspace nur fuer den Owner.
func (repo *Repository) ProjectByIdForWrite(ctx context.Context, workspaceId uuid.UUID, pid uuid.UUID) (_ *Workspace, _ Project, err error) {
	return repo.projectById(ctx, workspaceId, pid, true)
}

func (repo *Repository) workloadById(ctx context.Context, workspaceId uuid.UUID, pid uuid.UUID, requireOwner bool) (_ *Workspace, _ Workload, err error) {
	load := repo.LoadById
	if requireOwner {
		load = repo.LoadByIdForWrite
	}
	if workspace, err := load(ctx, workspaceId); err != nil {
		return nil, Workload{}, err
	} else if workload, ok := workspace.WorkloadById(pid); !ok {
		return nil, Workload{}, NotFound
	} else {
		return workspace, workload, nil
	}
}

// WorkloadById laedt Workload und Workspace mit Lesezugriff (Owner oder Reader).
func (repo *Repository) WorkloadById(ctx context.Context, workspaceId uuid.UUID, pid uuid.UUID) (_ *Workspace, _ Workload, err error) {
	return repo.workloadById(ctx, workspaceId, pid, false)
}

// WorkloadByIdForWrite laedt Workload und Workspace nur fuer den Owner.
func (repo *Repository) WorkloadByIdForWrite(ctx context.Context, workspaceId uuid.UUID, pid uuid.UUID) (_ *Workspace, _ Workload, err error) {
	return repo.workloadById(ctx, workspaceId, pid, true)
}

func (repo *Repository) byId(ctx context.Context, workspaceId uuid.UUID) (workspace Workspace, err error) {
	if _, ok := auth.Owner(ctx); !ok {
		return Workspace{}, Forbidden
	} else if loaded, err := repo.LoadByIdForWrite(ctx, workspaceId); err != nil {
		return Workspace{}, err
	} else {
		return *loaded, nil
	}
}
