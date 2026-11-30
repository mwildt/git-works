package vscode

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"time"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/actions"
	"gtihub.com/mwildt/git-works/pkg/config"
)

type PortManager interface {
	ReserveNextAvailablePort(id uuid.UUID, host string) (int, error)
	ReleaseAll(id uuid.UUID)
}

type Service struct {
	portManager PortManager
	actions     *actions.Client
	store       *Store
}

type VsCodeRuntimeConfig struct {
	Command      StartVscodeCommand
	Name         string
	Host         string
	Port         int
	Password     string
	LastActivity time.Time
}

func (c VsCodeRuntimeConfig) UpstreamUrl() string {
	return fmt.Sprintf("http://%s:%d", c.Host, c.Port)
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

func NewService(store *Store, portManager PortManager, actions *actions.Client) *Service {
	return &Service{
		portManager: portManager,
		actions:     actions,
		store:       store,
	}
}

func workloadName(workloadId uuid.UUID) string {
	return "VSCODE_" + workloadId.String()
}

func (service *Service) StartWorkload(ctx context.Context, command StartVscodeCommand) error {

	slog.Default().Info("starte vscode workload", "command", command)

	host := config.GetEnv("WORKLOAD_HOST", "127.0.0.1")
	vsConfig := VsCodeRuntimeConfig{
		Command:  command,
		Name:     workloadName(command.WorkloadId),
		Host:     host,
		Port:     0,
		Password: command.Password,
	}

	port, err := service.portManager.ReserveNextAvailablePort(command.WorkloadId, host)
	if err != nil {
		return err
	}
	vsConfig.Port = port

	parameter := map[string]string{
		"workspaceId":         command.WorkspaceId.String(),
		"workloadId":          command.WorkloadId.String(),
		"name":                vsConfig.Name,
		"port":                strconv.Itoa(vsConfig.Port),
		"vscode_password":     vsConfig.Password,
		"config_gitlab_token": config.GetEnv("GITLAB_TOKEN", ""),
	}

	res, err := service.actions.Send(context.Background(), "VSCODE_START", parameter)

	if err != nil {
		slog.Default().Error("Failed to start vscode workload", "command", command, "error", err)
		service.portManager.ReleaseAll(command.WorkloadId)
		return err
	} else if res.StatusCode >= 300 {
		slog.Default().Error("Failed to start vscode workload", "command", command, "status_code", res.StatusCode)
		service.portManager.ReleaseAll(command.WorkloadId)
		return errors.New(res.Status)
	}

	service.store.Put(&vsConfig)
	return nil
}

type WorkloadState struct {
	Id           uuid.UUID
	State        string
	Port         int
	LastActivity time.Time
}

func (service *Service) GetWorkloadState(ctx context.Context, command VscodeCommand) (WorkloadState, error) {
	vsWorkloadConfig, ok := service.store.Get(ctx, command.WorkloadId)
	if !ok {
		return WorkloadState{Id: command.WorkloadId, State: "absent", Port: 0}, nil
	}
	params := map[string]string{
		"workspaceId": vsWorkloadConfig.Command.WorkspaceId.String(),
		"workloadId":  vsWorkloadConfig.Command.WorkloadId.String(),
		"vs_host":     vsWorkloadConfig.Host,
		"vs_port":     strconv.Itoa(vsWorkloadConfig.Port),
	}
	res, err := service.actions.Send(context.Background(), "VSCODE_HEALTH", params)
	if err != nil {
		slog.Default().Warn("unable to run VSCODE_HEALTH", "error", err.Error())
		return WorkloadState{Id: command.WorkloadId, State: "down", Port: 0, LastActivity: vsWorkloadConfig.LastActivity}, nil
	} else if res.StatusCode != 200 {
		body, _ := io.ReadAll(res.Body)
		slog.Default().Warn("status != 200 when running VSCODE_HEALTH", "status", res.StatusCode, "body", string(body))
		return WorkloadState{Id: command.WorkloadId, State: "failure", Port: 0, LastActivity: vsWorkloadConfig.LastActivity}, nil
	}
	return WorkloadState{Id: command.WorkloadId, State: "up", Port: vsWorkloadConfig.Port, LastActivity: vsWorkloadConfig.LastActivity}, nil
}

func (service *Service) TouchWorkload(ctx context.Context, command VscodeCommand) {
	service.store.Touch(ctx, command.WorkloadId)
}

func (service *Service) StopWorkload(ctx context.Context, command VscodeCommand) error {
	slog.Default().Info("stop vscode workload", "command", command)
	parameter := map[string]string{
		"workspaceId": "",
		"workloadId":  command.WorkloadId.String(),
		"name":        workloadName(command.WorkloadId),
		"port":        "",
	}
	if vsWorkloadConfig, ok := service.store.Get(ctx, command.WorkloadId); ok {
		parameter["workspaceId"] = vsWorkloadConfig.Command.WorkspaceId.String()
		parameter["name"] = vsWorkloadConfig.Name
		parameter["port"] = strconv.Itoa(vsWorkloadConfig.Port)
	}
	res, err := service.actions.Send(context.Background(), "VSCODE_STOP", parameter)
	if err != nil {
		slog.Default().Error("Failed to stop vscode workload", "command", command, "error", err)
		return err
	} else if res.StatusCode >= 300 {
		slog.Default().Error("Failed to stop vscode workload", "command", command, "status_code", res.StatusCode)
		return errors.New(res.Status)
	}
	service.portManager.ReleaseAll(command.WorkloadId)
	return nil
}

func (service *Service) KillUnknownWorkload(ctx context.Context, command VscodeCommand) error {
	_, ok := service.store.Get(ctx, command.WorkloadId)
	if ok {
		return nil
	}
	slog.Default().Error("kill unknown vscode workload", "command", command)
	return service.StopWorkload(ctx, command)
}
