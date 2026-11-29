package workspace

import (
	"context"
	"sync"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/workspace/opencode"
	"gtihub.com/mwildt/git-works/pkg/workspace/vscode"
)

type WorkloadHandler interface {
	Start(ctx context.Context, workspace *Workspace, workload Workload) error
	Stop(ctx context.Context, workload Workload) error
	Status(ctx context.Context, workload Workload) (WorkloadState, error)
	KillUnknown(ctx context.Context, workloadId uuid.UUID) error
}

type HandlerRegistry struct {
	mu       sync.RWMutex
	handlers map[string]WorkloadHandler
}

func NewHandlerRegistry() *HandlerRegistry {
	return &HandlerRegistry{handlers: make(map[string]WorkloadHandler)}
}

func (r *HandlerRegistry) Register(workloadType string, handler WorkloadHandler) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers[workloadType] = handler
}

func (r *HandlerRegistry) For(workloadType string) (WorkloadHandler, bool) {
	if r == nil {
		return nil, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	handler, ok := r.handlers[workloadType]
	return handler, ok
}

type opencodeHandler struct {
	service *opencode.Service
}

func NewOpencodeHandler(service *opencode.Service) WorkloadHandler {
	return &opencodeHandler{service: service}
}

func (h *opencodeHandler) Start(ctx context.Context, workspace *Workspace, workload Workload) error {
	return h.service.StartWorkload(ctx, opencode.StartOpencodeCommand{
		WorkloadId:  workload.Id,
		WorkspaceId: workload.WorkspaceId,
		Basedir:     workspace.BaseDir(),
	})
}

func (h *opencodeHandler) Stop(ctx context.Context, workload Workload) error {
	return h.service.StopWorkload(ctx, opencode.OpencodeCommand{WorkloadId: workload.Id})
}

func (h *opencodeHandler) Status(ctx context.Context, workload Workload) (WorkloadState, error) {
	state, err := h.service.GetWorkloadState(ctx, opencode.OpencodeCommand{WorkloadId: workload.Id})
	if err != nil {
		return WorkloadState{}, err
	}
	return WorkloadState{Id: state.Id, State: state.State, Port: state.Port}, nil
}

func (h *opencodeHandler) KillUnknown(ctx context.Context, workloadId uuid.UUID) error {
	return h.service.KillUnknownWorkload(ctx, opencode.OpencodeCommand{WorkloadId: workloadId})
}

type vscodeHandler struct {
	service *vscode.Service
}

func NewVscodeHandler(service *vscode.Service) WorkloadHandler {
	return &vscodeHandler{service: service}
}

func (h *vscodeHandler) Start(ctx context.Context, workspace *Workspace, workload Workload) error {
	command := vscode.StartVscodeCommand{
		WorkloadId:  workload.Id,
		WorkspaceId: workload.WorkspaceId,
		Basedir:     workspace.BaseDir(),
	}
	if config, ok := workload.Data.(VscodeWorkloadConfiguration); ok {
		command.Password = config.Password
	}
	return h.service.StartWorkload(ctx, command)
}

func (h *vscodeHandler) Stop(ctx context.Context, workload Workload) error {
	return h.service.StopWorkload(ctx, vscode.VscodeCommand{WorkloadId: workload.Id})
}

func (h *vscodeHandler) Status(ctx context.Context, workload Workload) (WorkloadState, error) {
	state, err := h.service.GetWorkloadState(ctx, vscode.VscodeCommand{WorkloadId: workload.Id})
	if err != nil {
		return WorkloadState{}, err
	}
	return WorkloadState{Id: state.Id, State: state.State, Port: state.Port}, nil
}

func (h *vscodeHandler) KillUnknown(ctx context.Context, workloadId uuid.UUID) error {
	return h.service.KillUnknownWorkload(ctx, vscode.VscodeCommand{WorkloadId: workloadId})
}
