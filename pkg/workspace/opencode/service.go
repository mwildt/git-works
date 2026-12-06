package opencode

import (
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"os"
	"path"
	"strconv"
	"time"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/config"
	"gtihub.com/mwildt/git-works/pkg/engine"
)

type PortManager interface {
	ReserveNextAvailablePort(id uuid.UUID, host string) (int, error)
	ReleaseAll(id uuid.UUID)
}

type Service struct {
	portManager PortManager
	engine      engine.Engine
	store       *Store
}

type OpenCodeRuntimeConfig struct {
	Command      StartOpencodeCommand
	Host         string
	Port         int
	Password     string
	Username     string
	LastActivity time.Time
}

func (c OpenCodeRuntimeConfig) BasicAuth() string {
	return base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", c.Username, c.Password)))
}

func (c OpenCodeRuntimeConfig) UpstreamUrl() string {
	return fmt.Sprintf("http://%s:%d", c.Host, c.Port)
}

type StartOpencodeCommand struct {
	WorkloadId  uuid.UUID
	WorkspaceId uuid.UUID
	Basedir     string
	Flavour     string
	// Key ist der Workload-Key; wird als gw_mcp_key an den Container gegeben,
	// damit opencode den MCP-Endpunkt (/api/mcp) ohne Git-Credentials nutzen kann.
	Key string
}

type OpencodeCommand struct {
	WorkloadId uuid.UUID
}

func NewService(store *Store, portManager PortManager, eng engine.Engine) *Service {
	return &Service{
		portManager: portManager,
		engine:      eng,
		store:       store,
	}
}

func (service *Service) StartWorkload(ctx context.Context, command StartOpencodeCommand) error {

	slog.Default().Info("starte workload", "command", command)

	source := config.GetEnv("OPENCODE_TEMPLATE_FILE", "opencode.json")
	opencodeConfig, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	opencodeFile := path.Join(command.Basedir, fmt.Sprintf("opencode.%s.json", command.WorkloadId.String()))
	if err := os.WriteFile(opencodeFile, opencodeConfig, 0644); err != nil {
		slog.Default().Error("Error creating opencode file", "error", err)
		return err
	}

	flavour := command.Flavour
	if flavour == "" {
		flavour = DefaultFlavour
	}

	host := config.GetEnv("WORKLOAD_HOST", "127.0.0.1")
	ocConfig := OpenCodeRuntimeConfig{
		Command:  command,
		Host:     host,
		Port:     0,
		Password: "password",
		Username: "opencode",
	}

	ocConfig.Port, err = service.portManager.ReserveNextAvailablePort(command.WorkloadId, host)
	if err != nil {
		return err
	}

	parameter := map[string]string{
		"workload_id":         command.WorkloadId.String(),
		"workspace_id":        command.WorkspaceId.String(),
		"config_gitlab_token": config.GetEnv("GITLAB_TOKEN", ""),
		"oc_password":         ocConfig.Password,
		"oc_host":             ocConfig.Host,
		"oc_port":             strconv.Itoa(ocConfig.Port),
		"oc_flavour":          flavour,
		"gw_mcp_key":          command.Key,
	}

	err = service.engine.Start(context.Background(), engine.Workload{
		Id:          command.WorkloadId,
		WorkspaceId: command.WorkspaceId,
		Type:        "opencode",
		Params:      parameter,
	})
	if err != nil {
		slog.Default().Error("Failed to start workload", "command", command, "error", err)
		return err
	}

	service.store.Put(&ocConfig)
	return nil
}

type WorkloadState struct {
	Id           uuid.UUID
	State        string
	Port         int
	LastActivity time.Time
}

func (service *Service) GetWorkloadState(ctx context.Context, command OpencodeCommand) (WorkloadState, error) {
	// hier müssen wir jetzt erstmal schauen, ob es den workload gibt...
	ocWorkloadConfig, ok := service.store.Get(ctx, command.WorkloadId)
	if !ok {
		return WorkloadState{Id: command.WorkloadId, State: "absent", Port: 0}, nil
	}
	params := map[string]string{
		"workspace_id":     ocWorkloadConfig.Command.WorkspaceId.String(),
		"workload_id":      ocWorkloadConfig.Command.WorkspaceId.String(),
		"oc_password":      ocWorkloadConfig.Password,
		"oc_host":          ocWorkloadConfig.Host,
		"oc_port":          strconv.Itoa(ocWorkloadConfig.Port),
		"oc_authorization": fmt.Sprintf("Basic %s", ocWorkloadConfig.BasicAuth()),
	}
	up, err := service.engine.Health(context.Background(), engine.Workload{
		Id:          command.WorkloadId,
		WorkspaceId: ocWorkloadConfig.Command.WorkspaceId,
		Type:        "opencode",
		Params:      params,
	})
	if err != nil {
		slog.Default().Warn("unable to run opencode.health", "error", err.Error())
		return WorkloadState{Id: command.WorkloadId, State: "down", Port: 0, LastActivity: ocWorkloadConfig.LastActivity}, nil
	} else if !up {
		slog.Default().Warn("status != 200 when running opencode.health")
		return WorkloadState{Id: command.WorkloadId, State: "failure", Port: 0, LastActivity: ocWorkloadConfig.LastActivity}, nil
	}
	return WorkloadState{Id: command.WorkloadId, State: "up", Port: ocWorkloadConfig.Port, LastActivity: ocWorkloadConfig.LastActivity}, nil
}

func (service *Service) TouchWorkload(ctx context.Context, command OpencodeCommand) {
	service.store.Touch(ctx, command.WorkloadId)
}

func (service *Service) StopWorkload(ctx context.Context, command OpencodeCommand) error {
	slog.Default().Info("stop workload", "command", command)
	err := service.engine.Stop(context.Background(), engine.Workload{
		Id:     command.WorkloadId,
		Type:   "opencode",
		Params: map[string]string{"workload_id": command.WorkloadId.String()},
	})
	if err != nil {
		slog.Default().Error("Failed to stop workload", "command", command, "error", err)
		return err
	}
	service.portManager.ReleaseAll(command.WorkloadId)
	return nil
}

func (service *Service) KillUnknownWorkload(ctx context.Context, command OpencodeCommand) error {
	_, ok := service.store.Get(ctx, command.WorkloadId)
	if ok {
		return nil
	}
	slog.Default().Error("kill unknown workload", "command", command)
	return service.StopWorkload(ctx, command)
}
