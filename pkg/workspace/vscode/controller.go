package vscode

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"uuid"
)

type Controller struct {
	service *Service
}

func NewController(service *Service) *Controller {
	return &Controller{
		service: service,
	}
}

func (ctrl *Controller) SetUp(api *http.ServeMux) error {
	api.HandleFunc("POST /api/vscode/workload/state", ctrl.workloadState)
	return nil
}

type Container struct {
	Labels map[string]string `json:"Labels"`
	Ports  []struct {
		HostIP        string `json:"host_ip"`
		HostPort      int    `json:"host_port"`
		ContainerPort int    `json:"container_port"`
		Protocol      string `json:"protocol"`
	} `json:"Ports"`
}

func (ctrl *Controller) workloadState(writer http.ResponseWriter, request *http.Request) {
	var containers []Container

	if err := json.NewDecoder(request.Body).Decode(&containers); err != nil {
		http.Error(writer, err.Error(), http.StatusBadRequest)
		return
	}

	for _, container := range containers {
		if workloadId, ok := container.Labels["workload.id"]; !ok {
			continue
		} else if workloadType := container.Labels["workload.type"]; !ok {
			continue
		} else if workloadType != "vscode" {
			continue
		} else if wlUuid, err := uuid.Parse(workloadId); err != nil {
			slog.Default().Error("Failed to parse workload id from request", slog.String("workloadId", workloadId))
		} else if err := ctrl.service.KillUnknownWorkload(context.Background(), VscodeCommand{WorkloadId: wlUuid}); err != nil {
			slog.Default().Error("Failed to stop vscode workload", slog.String("workloadId", workloadId))
		}
	}
	writer.WriteHeader(http.StatusOK)
}
