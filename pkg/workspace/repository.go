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
		EventTypeOwnerAdded:              func() events.DomainEvent { return &WorkspaceOwnerAdded{} },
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

func (repo *Repository) LoadById(ctx context.Context, aggregateId uuid.UUID) (*Workspace, error) {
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
	if owner, ok := auth.Owner(ctx); ok && !workspace.HasOwner(owner) {
		return nil, NotFound
	}
	return workspace, nil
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
		Owner:  workspace.Owner,
		Owners: append([]string{workspace.Owner}, workspace.Owners...),
		Id:     workspace.Id,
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

func (repo *Repository) ProjectById(ctx context.Context, workspaceId uuid.UUID, pid uuid.UUID) (_ *Workspace, _ Project, err error) {
	if workspace, err := repo.LoadById(ctx, workspaceId); err != nil {
		return nil, Project{}, err
	} else if project, ok := workspace.ProjectById(pid); !ok {
		return nil, Project{}, NotFound
	} else {
		return workspace, project, nil
	}
}

func (repo *Repository) WorkloadById(ctx context.Context, workspaceId uuid.UUID, pid uuid.UUID) (_ *Workspace, _ Workload, err error) {
	if workspace, err := repo.LoadById(ctx, workspaceId); err != nil {
		return nil, Workload{}, err
	} else if workload, ok := workspace.WorkloadById(pid); !ok {
		return nil, Workload{}, NotFound
	} else {
		return workspace, workload, nil
	}
}

func (repo *Repository) byId(ctx context.Context, workspaceId uuid.UUID) (workspace Workspace, err error) {
	if owner, ok := auth.Owner(ctx); !ok {
		return Workspace{}, Forbidden
	} else if workspace, err := repo.LoadById(ctx, workspaceId); err != nil {
		return Workspace{}, NotFound
	} else if workspace.Owner != owner {
		return Workspace{}, NotFound
	} else {
		return *workspace, nil
	}
}
