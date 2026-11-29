package opencode

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path"
	"strconv"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/actions"
	"gtihub.com/mwildt/git-works/pkg/config"
	"gtihub.com/mwildt/git-works/pkg/runtime"
)

type PortManager interface {
	ReserveNextAvailablePort(id uuid.UUID, host string) (int, error)
	ReleaseAll(id uuid.UUID)
}

type Service struct {
	store       *runtime.Store
	portManager PortManager
	actions     *actions.Client
}

type StartOpencodeCommand struct {
	WorkloadId  uuid.UUID
	WorkspaceId uuid.UUID
	Basedir     string
}

type OpencodeCommand struct {
	WorkloadId uuid.UUID
}

type WorkloadState struct {
	Id    uuid.UUID
	State string
	Port  int
}

func NewService(store *runtime.Store, portManager PortManager, actions *actions.Client) *Service {
	return &Service{
		store:       store,
		portManager: portManager,
		actions:     actions,
	}
}

func (service *Service) StartWorkload(ctx context.Context, command StartOpencodeCommand) error {
	slog.Default().Info("starte workload", "workloadId", command.WorkloadId)

	def, ok := runtime.DefinitionByType("OpenCode")
	if !ok {
		return errors.New("opencode workload definition not found")
	}

	host := config.GetEnv("OPENCODE_REMOTE_HOST", "127.0.0.1")
	username := "opencode"
	password := "password"

	port, err := service.portManager.ReserveNextAvailablePort(command.WorkloadId, host)
	if err != nil {
		return err
	}

	templateFile := config.GetEnv(def.TemplateEnv, def.TemplateDefault)
	configFile := path.Join(command.Basedir, def.ConfigFileName(command.WorkloadId))
	if err := runtime.RenderConfigTemplate(templateFile, configFile, map[string]string{
		"workloadId":  command.WorkloadId.String(),
		"workspaceId": command.WorkspaceId.String(),
		"host":        host,
		"port":        strconv.Itoa(port),
		"username":    username,
		"password":    password,
	}); err != nil {
		slog.Default().Error("unable to render opencode config", "error", err)
		return err
	}

	params := map[string]string{
		"workload_id":         command.WorkloadId.String(),
		"workspace_id":        command.WorkspaceId.String(),
		"config_gitlab_token": config.GetEnv("GITLAB_TOKEN", ""),
		"oc_password":         password,
		"oc_host":             host,
		"oc_port":             strconv.Itoa(port),
	}

	res, err := service.actions.Send(ctx, def.StartAction, params)
	if err != nil {
		slog.Default().Error("failed to start workload", "workloadId", command.WorkloadId, "error", err)
		return err
	} else if res.StatusCode >= 300 {
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		slog.Default().Error("failed to start workload", "status_code", res.StatusCode, "body", string(body))
		return errors.New(res.Status)
	}

	service.store.Put(&runtime.RuntimeConfig{
		Type:        def.Type,
		WorkloadId:  command.WorkloadId,
		WorkspaceId: command.WorkspaceId,
		Basedir:     command.Basedir,
		Host:        host,
		Port:        port,
		Username:    username,
		Password:    password,
	})
	return nil
}

func (service *Service) GetWorkloadState(ctx context.Context, command OpencodeCommand) (WorkloadState, error) {
	cfg, ok := service.store.Get(command.WorkloadId)
	if !ok {
		return WorkloadState{command.WorkloadId, "absent", 0}, nil
	}
	def, _ := runtime.DefinitionByType("OpenCode")
	params := map[string]string{
		"workspace_id":     cfg.WorkspaceId.String(),
		"workload_id":      cfg.WorkloadId.String(),
		"oc_password":      cfg.Password,
		"oc_host":          cfg.Host,
		"oc_port":          strconv.Itoa(cfg.Port),
		"oc_authorization": fmt.Sprintf("Basic %s", cfg.BasicAuth()),
	}
	res, err := service.actions.Send(ctx, def.HealthAction, params)
	if err != nil {
		slog.Default().Warn("unable to run health check", "action", def.HealthAction, "error", err.Error())
		return WorkloadState{command.WorkloadId, "down", 0}, nil
	} else if res.StatusCode != 200 {
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		slog.Default().Warn("status != 200 on health check", "status", res.StatusCode, "body", string(body))
		return WorkloadState{command.WorkloadId, "failure", 0}, nil
	}
	return WorkloadState{command.WorkloadId, "up", cfg.Port}, nil
}

func (service *Service) StopWorkload(ctx context.Context, command OpencodeCommand) error {
	slog.Default().Info("stop workload", "workloadId", command.WorkloadId)
	def, ok := runtime.DefinitionByType("OpenCode")
	if !ok {
		return errors.New("opencode workload definition not found")
	}
	params := map[string]string{
		"workload_id": command.WorkloadId.String(),
	}
	res, err := service.actions.Send(ctx, def.StopAction, params)
	if err != nil {
		slog.Default().Error("failed to stop workload", "workloadId", command.WorkloadId, "error", err)
		return err
	} else if res.StatusCode >= 300 {
		slog.Default().Error("failed to stop workload", "status_code", res.StatusCode)
		return errors.New(res.Status)
	}
	service.portManager.ReleaseAll(command.WorkloadId)
	return nil
}

func (service *Service) KillUnknownWorkload(ctx context.Context, command OpencodeCommand) error {
	if _, ok := service.store.Get(command.WorkloadId); ok {
		return nil
	}
	slog.Default().Error("kill unknown workload", "workloadId", command.WorkloadId)
	return service.StopWorkload(ctx, command)
}
