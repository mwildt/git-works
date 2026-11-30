package workload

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
)

type PortManager interface {
	ReserveNextAvailablePort(id uuid.UUID, host string) (int, error)
	ReleaseAll(id uuid.UUID)
}

type Service struct {
	store       *Store
	portManager PortManager
	actions     *actions.Client
}

type StartCommand struct {
	WorkloadId  uuid.UUID
	WorkspaceId uuid.UUID
	Basedir     string
	Username    string
	Password    string
}

type Command struct {
	WorkloadId uuid.UUID
}

type WorkloadState struct {
	Id    uuid.UUID
	State string
	Port  int
}

func NewService(store *Store, portManager PortManager, actions *actions.Client) *Service {
	return &Service{
		store:       store,
		portManager: portManager,
		actions:     actions,
	}
}

func (s *Service) StartWorkload(ctx context.Context, def WorkloadDefinition, command StartCommand) error {
	slog.Default().Info("starte workload", "type", def.Type, "workloadId", command.WorkloadId)

	host := config.GetEnv(def.HostEnv, config.GetEnv("OPENCODE_REMOTE_HOST", "127.0.0.1"))

	port, err := s.portManager.ReserveNextAvailablePort(command.WorkloadId, host)
	if err != nil {
		return err
	}

	configFile := ""
	if def.ConfigFilePattern != "" {
		templateFile := config.GetEnv(def.TemplateEnv, def.TemplateDefault)
		configFile = def.ConfigFileName(command.WorkloadId)
		if err := RenderConfigTemplate(templateFile, path.Join(command.Basedir, configFile), map[string]string{
			"workloadId":  command.WorkloadId.String(),
			"workspaceId": command.WorkspaceId.String(),
			"host":        host,
			"port":        strconv.Itoa(port),
			"username":    command.Username,
			"password":    command.Password,
		}); err != nil {
			slog.Default().Error("unable to render workload config", "type", def.Type, "error", err)
			return err
		}
	}

	params := map[string]string{
		"workload_id":         command.WorkloadId.String(),
		"workspace_id":        command.WorkspaceId.String(),
		"name":                def.ContainerName(command.WorkloadId),
		"host":                host,
		"port":                strconv.Itoa(port),
		"username":            command.Username,
		"password":            command.Password,
		"config_file":         configFile,
		"config_gitlab_token": config.GetEnv("GITLAB_TOKEN", ""),
	}

	res, err := s.actions.Send(ctx, def.StartAction, params)
	if err != nil {
		slog.Default().Error("failed to start workload", "type", def.Type, "workloadId", command.WorkloadId, "error", err)
		return err
	} else if res.StatusCode >= 300 {
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		slog.Default().Error("failed to start workload", "type", def.Type, "status_code", res.StatusCode, "body", string(body))
		return errors.New(res.Status)
	}

	s.store.Put(&RuntimeConfig{
		Type:        def.Type,
		WorkloadId:  command.WorkloadId,
		WorkspaceId: command.WorkspaceId,
		Basedir:     command.Basedir,
		Host:        host,
		Port:        port,
		Username:    command.Username,
		Password:    command.Password,
	})
	return nil
}

func (s *Service) WorkloadState(ctx context.Context, def WorkloadDefinition, command Command) (WorkloadState, error) {
	cfg, ok := s.store.Get(command.WorkloadId)
	if !ok {
		return WorkloadState{command.WorkloadId, "absent", 0}, nil
	}
	if def.HealthAction != "" {
		res, err := s.actions.Send(ctx, def.HealthAction, map[string]string{
			"host":          cfg.Host,
			"port":          strconv.Itoa(cfg.Port),
			"authorization": fmt.Sprintf("Basic %s", cfg.BasicAuth()),
			"cookie":        cfg.Cookie(),
		})
		if err != nil {
			slog.Default().Warn("unable to run health check", "action", def.HealthAction, "error", err.Error())
			return WorkloadState{command.WorkloadId, "down", 0}, nil
		}
		res.Body.Close()
		if res.StatusCode != 200 {
			slog.Default().Warn("status != 200 on health check", "action", def.HealthAction, "status", res.StatusCode)
			return WorkloadState{command.WorkloadId, "failure", 0}, nil
		}
	}
	return WorkloadState{command.WorkloadId, "up", cfg.Port}, nil
}

func (s *Service) StopWorkload(ctx context.Context, def WorkloadDefinition, command Command) error {
	slog.Default().Info("stop workload", "type", def.Type, "workloadId", command.WorkloadId)
	params := map[string]string{
		"workload_id": command.WorkloadId.String(),
		"name":        def.ContainerName(command.WorkloadId),
	}
	if cfg, ok := s.store.Get(command.WorkloadId); ok {
		params["workspace_id"] = cfg.WorkspaceId.String()
		params["port"] = strconv.Itoa(cfg.Port)
	}
	res, err := s.actions.Send(ctx, def.StopAction, params)
	if err != nil {
		slog.Default().Error("failed to stop workload", "type", def.Type, "workloadId", command.WorkloadId, "error", err)
		return err
	} else if res.StatusCode >= 300 {
		slog.Default().Error("failed to stop workload", "type", def.Type, "status_code", res.StatusCode)
		return errors.New(res.Status)
	}
	s.store.Delete(command.WorkloadId)
	s.portManager.ReleaseAll(command.WorkloadId)
	return nil
}

func (s *Service) KillUnknownWorkload(ctx context.Context, def WorkloadDefinition, command Command) error {
	if _, ok := s.store.Get(command.WorkloadId); ok {
		return nil
	}
	slog.Default().Error("kill unknown workload", "type", def.Type, "workloadId", command.WorkloadId)
	return s.StopWorkload(ctx, def, command)
}
