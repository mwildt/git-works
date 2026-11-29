package vscode

import (
	"context"
	"errors"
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

type StartVscodeCommand struct {
	WorkloadId  uuid.UUID
	WorkspaceId uuid.UUID
	Basedir     string
	Password    string
}

type VscodeCommand struct {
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

func (s *Service) StartWorkload(ctx context.Context, command StartVscodeCommand) error {
	slog.Default().Info("starte vscode workload", "workloadId", command.WorkloadId)

	def, ok := runtime.DefinitionByType("VSCode")
	if !ok {
		return errors.New("vscode workload definition not found")
	}

	host := config.GetEnv("VSCODE_REMOTE_HOST", config.GetEnv("OPENCODE_REMOTE_HOST", "127.0.0.1"))
	password := command.Password
	if password == "" {
		password = "change-me-in-production"
	}

	port, err := s.portManager.ReserveNextAvailablePort(command.WorkloadId, host)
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
		"password":    password,
	}); err != nil {
		slog.Default().Error("unable to render vscode config", "error", err)
		return err
	}

	params := map[string]string{
		"workspaceId":     command.WorkspaceId.String(),
		"workloadId":      command.WorkloadId.String(),
		"name":            "VSCODE_" + command.WorkloadId.String(),
		"port":            strconv.Itoa(port),
		"vscode_password": password,
		"config_file":     def.ConfigFileName(command.WorkloadId),
	}

	res, err := s.actions.Send(ctx, def.StartAction, params)
	if err != nil {
		slog.Default().Error("failed to start vscode workload", "workloadId", command.WorkloadId, "error", err)
		return err
	} else if res.StatusCode >= 300 {
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		slog.Default().Error("failed to start vscode workload", "status_code", res.StatusCode, "body", string(body))
		return errors.New(res.Status)
	}

	s.store.Put(&runtime.RuntimeConfig{
		Type:        def.Type,
		WorkloadId:  command.WorkloadId,
		WorkspaceId: command.WorkspaceId,
		Basedir:     command.Basedir,
		Host:        host,
		Port:        port,
		Password:    password,
	})
	return nil
}

func (s *Service) GetWorkloadState(ctx context.Context, command VscodeCommand) (WorkloadState, error) {
	cfg, ok := s.store.Get(command.WorkloadId)
	if !ok {
		return WorkloadState{command.WorkloadId, "absent", 0}, nil
	}
	def, _ := runtime.DefinitionByType("VSCode")
	if def.HealthAction != "" {
		res, err := s.actions.Send(ctx, def.HealthAction, map[string]string{
			"vscode_host": cfg.Host,
			"vscode_port": strconv.Itoa(cfg.Port),
		})
		if err != nil {
			slog.Default().Warn("unable to run health check", "action", def.HealthAction, "error", err.Error())
			return WorkloadState{command.WorkloadId, "down", 0}, nil
		}
		res.Body.Close()
		if res.StatusCode != 200 {
			slog.Default().Warn("status != 200 on health check", "status", res.StatusCode)
			return WorkloadState{command.WorkloadId, "failure", 0}, nil
		}
	}
	return WorkloadState{command.WorkloadId, "up", cfg.Port}, nil
}

func (s *Service) StopWorkload(ctx context.Context, command VscodeCommand) error {
	slog.Default().Info("stop vscode workload", "workloadId", command.WorkloadId)
	def, ok := runtime.DefinitionByType("VSCode")
	if !ok {
		return errors.New("vscode workload definition not found")
	}
	params := map[string]string{
		"workloadId": command.WorkloadId.String(),
		"name":       "VSCODE_" + command.WorkloadId.String(),
	}
	if cfg, ok := s.store.Get(command.WorkloadId); ok {
		params["workspaceId"] = cfg.WorkspaceId.String()
		params["port"] = strconv.Itoa(cfg.Port)
	}
	res, err := s.actions.Send(ctx, def.StopAction, params)
	if err != nil {
		slog.Default().Error("failed to stop vscode workload", "workloadId", command.WorkloadId, "error", err)
		return err
	} else if res.StatusCode >= 300 {
		slog.Default().Error("failed to stop vscode workload", "status_code", res.StatusCode)
		return errors.New(res.Status)
	}
	s.portManager.ReleaseAll(command.WorkloadId)
	return nil
}

func (s *Service) KillUnknownWorkload(ctx context.Context, command VscodeCommand) error {
	if _, ok := s.store.Get(command.WorkloadId); ok {
		return nil
	}
	slog.Default().Error("kill unknown vscode workload", "workloadId", command.WorkloadId)
	return s.StopWorkload(ctx, command)
}
