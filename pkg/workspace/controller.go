package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/auth"
	"gtihub.com/mwildt/git-works/pkg/engine"
	"gtihub.com/mwildt/git-works/pkg/git"
	"gtihub.com/mwildt/git-works/pkg/misc"
	"gtihub.com/mwildt/git-works/pkg/workspace/opencode"
)

type Controller struct {
	repo           *Repository
	service        *Service
	sessionManager *auth.Manager
	workspaceView  *UserWorkspacesView
}

type CreateRequest struct {
	Name    string `json:"name"`
	Flavour string `json:"flavour"`
}

type CommitRequest struct {
	Message  string `json:"message"`
	Worktree string `json:"worktree,omitempty"`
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

type PushRequest struct {
	Branch   string `json:"branch"`
	Worktree string `json:"worktree,omitempty"`
}

type WorktreeRequest struct {
	Worktree string `json:"worktree,omitempty"`
}

func NewController(repo *Repository, service *Service, sessionManager *auth.Manager, workspaceView *UserWorkspacesView) (*Controller, error) {
	return &Controller{
		repo:           repo,
		service:        service,
		sessionManager: sessionManager,
		workspaceView:  workspaceView,
	}, nil
}

func (ctrl *Controller) workloadState(writer http.ResponseWriter, request *http.Request) {
	var containers []Container

	if err := json.NewDecoder(request.Body).Decode(&containers); err != nil {
		http.Error(writer, err.Error(), http.StatusBadRequest)
		return
	}

	workloads := make([]engine.Workload, 0, len(containers))
	for _, container := range containers {
		workloadId, ok := container.Labels["workload.id"]
		if !ok {
			continue
		}
		workloadType := container.Labels["workload.type"]
		wlUuid, err := uuid.Parse(workloadId)
		if err != nil {
			slog.Default().Error("failed to parse workload id from request", slog.String("workloadId", workloadId))
			continue
		}
		workloads = append(workloads, engine.Workload{Id: wlUuid, Type: workloadType})
	}
	ctrl.service.ReconcileListedWorkloads(request.Context(), workloads)
	writer.WriteHeader(http.StatusOK)
}

func (ctrl *Controller) getWorksspace(w http.ResponseWriter, r *http.Request) {
	owner, ok := auth.Owner(r.Context())
	if !ok {
		slog.Default().Warn("no owner")
		sendErrorMessage(w, http.StatusBadRequest, "no owner")
		return
	}
	workspaces := ctrl.workspaceView.ByOwner(owner)
	sendJson(w, http.StatusOK, workspaces)
}

type RunningWorkloadsResponse struct {
	Count int `json:"count"`
}

// getRunningWorkloads liest die Anzahl laufender Workloads aus der User View
// (Runtime-Events workload.started/workload.stopped), ohne den Engine-Status
// explizit abzufragen.
func (ctrl *Controller) getRunningWorkloads(w http.ResponseWriter, r *http.Request) {
	owner, ok := auth.Owner(r.Context())
	if !ok {
		slog.Default().Warn("no owner")
		sendErrorMessage(w, http.StatusBadRequest, "no owner")
		return
	}
	sendJson(w, http.StatusOK, RunningWorkloadsResponse{Count: ctrl.workspaceView.RunningWorkloadCount(owner)})
}

func (ctrl *Controller) SetUp(api *http.ServeMux) error {

	service := ctrl.service
	handleGitAction := func(execute func(context.Context, uuid.UUID, uuid.UUID, WorktreeRequest) error) http.HandlerFunc {
		return func(writer http.ResponseWriter, request *http.Request) {
			workspaceId, err := uuid.Parse(request.PathValue("workspaceId"))
			if err != nil {
				sendErrorMessage(writer, http.StatusBadRequest, "invalid field: workspaceId")
				return
			}
			projectId, err := uuid.Parse(request.PathValue("projectId"))
			if err != nil {
				sendErrorMessage(writer, http.StatusBadRequest, "invalid field: projectId")
				return
			}
			var gitRequest WorktreeRequest
			if err := json.NewDecoder(request.Body).Decode(&gitRequest); err != nil && !errors.Is(err, io.EOF) {
				sendErrorMessage(writer, http.StatusBadRequest, "invalid JSON")
				return
			}
			if err := execute(request.Context(), workspaceId, projectId, gitRequest); err != nil {
				sendError(writer, err)
				return
			}
			writer.WriteHeader(http.StatusAccepted)
		}
	}

	// gemeinsamer Sync-Endpunkt fuer alle Workload-Typen (opencode, vscode):
	// Container, die nicht mehr im Store sind, werden beendet
	api.HandleFunc("POST /api/workload/state", ctrl.workloadState)

	api.HandleFunc("GET /api/workspace", ctrl.sessionManager.Authenticated(http.HandlerFunc(ctrl.getWorksspace)))

	api.HandleFunc("GET /api/workload/running", ctrl.sessionManager.Authenticated(http.HandlerFunc(ctrl.getRunningWorkloads)))

	api.HandleFunc("GET /api/opencode/flavours", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sendJson(w, http.StatusOK, map[string][]string{"flavours": opencode.AllowedFlavours()})
	})))

	api.HandleFunc("POST /api/workspace", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request CreateRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil && !errors.Is(err, io.EOF) {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		flavour, err := opencode.NormalizeFlavour(request.Flavour)
		if err != nil {
			sendErrorMessage(w, http.StatusBadRequest, err.Error())
			return
		}
		request.Flavour = flavour
		workspace, err := service.Create(r.Context(), request)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		sendJson(w, http.StatusCreated, ToWorkspaceResponse(workspace))
	})))

	// Fork: neuen Workspace anlegen und Projekte + Workspace-Dateien des
	// Quell-Workspaces kopieren. Lesezugriff auf den Quell-Workspace genuegt.
	api.HandleFunc("POST /api/workspace/{workspaceId}/fork", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		workspaceId, err := uuid.Parse(r.PathValue("workspaceId"))
		if err != nil {
			slog.Default().Warn("invalid ws id")
			sendErrorMessage(w, http.StatusBadRequest, "invalid workspace id")
			return
		}
		var request CreateRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil && !errors.Is(err, io.EOF) {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		workspace, err := service.Fork(r.Context(), workspaceId, request)
		if err != nil {
			sendError(w, err)
			return
		}
		response := ToWorkspaceResponse(workspace)
		response.Access = AccessOwner
		sendJson(w, http.StatusCreated, response)
	})))

	api.HandleFunc("GET /api/workspace/{workspaceId}", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		workspaceId, err := uuid.Parse(r.PathValue("workspaceId"))
		if err != nil {
			slog.Default().Warn("invalid ws id")
			sendErrorMessage(w, http.StatusBadRequest, "invalid workspace id")
			return
		}

		workspace, err := ctrl.repo.LoadById(r.Context(), workspaceId)
		if err != nil {
			slog.Default().Warn("workspace not found")
			sendError(w, err)
			return
		}
		response := ToWorkspaceResponse(workspace)
		if owner, ok := auth.Owner(r.Context()); ok {
			if workspace.HasOwner(owner) {
				response.Access = AccessOwner
			} else {
				response.Access = AccessRead
			}
		}
		sendJson(w, http.StatusOK, response)
	})))

	api.HandleFunc("DELETE /api/workspace/{workspaceId}", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		workspaceId, err := uuid.Parse(r.PathValue("workspaceId"))
		if err != nil {
			slog.Default().Warn("invalid ws id")
			sendErrorMessage(w, http.StatusBadRequest, "invalid workspace id")
			return
		}
		err = service.Delete(r.Context(), workspaceId)
		if err != nil {
			sendError(w, err)
			return
		}

		w.WriteHeader(http.StatusAccepted)
	})))

	api.HandleFunc("POST /api/workspace/{workspaceId}/project", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var project struct {
			Path       string `json:"path"`
			WorkBranch string `json:"work_branch"`
			Project    struct {
				GitUrl string `json:"http_url_to_repo"`
			} `json:"project"`
			Branch struct {
				Name string `json:"name"`
			} `json:"branch"`
		}

		err := json.NewDecoder(request.Body).Decode(&project)
		if err != nil {
			http.Error(writer, "invalid JSON", http.StatusBadRequest)
			return
		}
		workspaceId, err := uuid.Parse(request.PathValue("workspaceId"))
		if err != nil {
			slog.Default().Warn("invalid ws id")
			http.Error(writer, "invalid ws id", http.StatusBadRequest)
			return
		}

		workspace, err := ctrl.repo.LoadByIdForWrite(request.Context(), workspaceId)
		if err != nil {
			slog.Default().Warn("workspace not found")
			sendError(writer, err)
			return
		}
		if err := workspace.AddProject(project.Path, project.Project.GitUrl, project.Branch.Name, project.WorkBranch); err != nil {
			sendError(writer, err)
			return
		}
		if err = ctrl.repo.Save(request.Context(), workspace); err != nil {
			sendError(writer, err)
			return
		}

		writer.WriteHeader(http.StatusCreated)
	})))

	api.HandleFunc("DELETE /api/workspace/{workspaceId}/project/{projectId}", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		workspaceId, err := uuid.Parse(request.PathValue("workspaceId"))
		if err != nil {
			sendError(writer, err)
			return
		}
		projectId, err := uuid.Parse(request.PathValue("projectId"))
		if err != nil {
			sendError(writer, err)
			return
		}

		err = ctrl.service.DeleteProject(request.Context(), workspaceId, projectId)
		if err != nil {
			sendError(writer, err)
			return
		}
		writer.WriteHeader(http.StatusAccepted)
	})))

	api.HandleFunc("GET /api/workspace/{workspaceId}/project/{projectId}/status", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		workspaceId, err := uuid.Parse(request.PathValue("workspaceId"))
		if err != nil {
			slog.Default().Warn("invalid ws id")
			sendErrorMessage(writer, http.StatusBadRequest, "invalid field: workspaceId")
			return
		}
		projectId, err := uuid.Parse(request.PathValue("projectId"))
		if err != nil {
			slog.Default().Warn("invalid projectId")
			sendErrorMessage(writer, http.StatusBadRequest, "invalid field: projectId")
			return
		}

		workspace, project, err := ctrl.repo.ProjectById(request.Context(), workspaceId, projectId)
		if err != nil {
			sendError(writer, err)
			return
		}

		status, err := service.ProjectStatus(request.Context(), workspace, project, request.URL.Query().Get("worktree"))
		if err != nil {
			sendError(writer, err)
			return
		}
		sendJson(writer, http.StatusOK, status)
	})))

	api.HandleFunc("POST /api/workspace/{workspaceId}/project/{projectId}/init", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		workspaceId, err := uuid.Parse(request.PathValue("workspaceId"))
		if err != nil {
			slog.Default().Warn("invalid ws id")
			http.Error(writer, "invalid ws id", http.StatusBadRequest)
			return
		}
		projectId, err := uuid.Parse(request.PathValue("projectId"))
		if err != nil {
			slog.Default().Warn("invalid projectId")
			http.Error(writer, "invalid projectId", http.StatusBadRequest)
			return
		}

		workspace, project, err := ctrl.repo.ProjectByIdForWrite(request.Context(), workspaceId, projectId)
		if err != nil {
			sendError(writer, err)
			return
		}

		if err := service.ProjectInit(request.Context(), workspace, project); err != nil {
			sendError(writer, err)
			return
		}
		writer.WriteHeader(http.StatusAccepted)
	})))

	api.HandleFunc("POST /api/workspace/{workspaceId}/project/{projectId}/commit", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		workspaceId, err := uuid.Parse(request.PathValue("workspaceId"))
		if err != nil {
			http.Error(writer, "invalid ws id", http.StatusBadRequest)
			return
		}
		projectId, err := uuid.Parse(request.PathValue("projectId"))
		if err != nil {
			http.Error(writer, "invalid projectId", http.StatusBadRequest)
			return
		}
		var commitRequest CommitRequest
		if err := json.NewDecoder(request.Body).Decode(&commitRequest); err != nil {
			http.Error(writer, "invalid JSON", http.StatusBadRequest)
			return
		}
		if strings.TrimSpace(commitRequest.Message) == "" {
			http.Error(writer, "message is required", http.StatusBadRequest)
			return
		}

		if err := service.ProjectCommit(request.Context(), workspaceId, projectId, commitRequest); err != nil {
			slog.Default().Error("failed to commit", "error", err)
			sendError(writer, err)
			return
		}
		writer.WriteHeader(http.StatusAccepted)
	})))

	api.HandleFunc("POST /api/workspace/{workspaceId}/project/{projectId}/push", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		workspaceId, err := uuid.Parse(request.PathValue("workspaceId"))
		if err != nil {
			http.Error(writer, "invalid ws id", http.StatusBadRequest)
			return
		}
		projectId, err := uuid.Parse(request.PathValue("projectId"))
		if err != nil {
			http.Error(writer, "invalid projectId", http.StatusBadRequest)
			return
		}
		var pushRequest PushRequest
		if err := json.NewDecoder(request.Body).Decode(&pushRequest); err != nil {
			http.Error(writer, "invalid JSON", http.StatusBadRequest)
			return
		}

		if err := service.ProjectPush(request.Context(), workspaceId, projectId, pushRequest); err != nil {
			slog.Default().Error("failed to push", "error", err)
			sendError(writer, err)
			return
		}
		writer.WriteHeader(http.StatusAccepted)
	})))

	api.HandleFunc("POST /api/workspace/{workspaceId}/project/{projectId}/fetch", ctrl.sessionManager.Authenticated(handleGitAction(service.ProjectFetch)))
	api.HandleFunc("POST /api/workspace/{workspaceId}/project/{projectId}/pull-rebase", ctrl.sessionManager.Authenticated(handleGitAction(service.ProjectPullRebase)))

	api.HandleFunc("GET /api/workspace/{workspaceId}/project/{projectId}/download/{format}", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		workspaceId, err := uuid.Parse(request.PathValue("workspaceId"))
		if err != nil {
			slog.Default().Warn("invalid ws id")
			sendErrorMessage(writer, http.StatusBadRequest, "invalid field: workspaceId")
			return
		}
		projectId, err := uuid.Parse(request.PathValue("projectId"))
		if err != nil {
			slog.Default().Warn("invalid projectId")
			sendErrorMessage(writer, http.StatusBadRequest, "invalid field: projectId")
			return
		}
		format := request.PathValue("format")
		if format != "zip" && format != "patch" {
			sendErrorMessage(writer, http.StatusBadRequest, "invalid field: format (zip|patch)")
			return
		}
		worktree := request.URL.Query().Get("worktree")

		workspace, project, err := ctrl.repo.ProjectById(request.Context(), workspaceId, projectId)
		if err != nil {
			sendError(writer, err)
			return
		}

		ext := "." + format
		downloadName := projectDownloadName(project, ext)
		if worktree != "" && worktree != "." {
			downloadName = strings.TrimSuffix(downloadName, ext) + "-" + sanitizeFilename(service.WorktreeLabel(workspace, project, worktree)) + ext
		}

		switch format {
		case "zip":
			if _, err := checkProjectDir(workspace, project); err != nil {
				sendError(writer, err)
				return
			}
			writer.Header().Set("Content-Type", "application/zip")
			writer.Header().Set("Content-Disposition", contentDisposition(downloadName))
			writer.WriteHeader(http.StatusOK)
			if err := service.ProjectZip(request.Context(), workspace, project, writer, worktree); err != nil {
				slog.Default().Error("failed to stream project zip", "projectId", projectId, "worktree", worktree, "error", err)
			}
		case "patch":
			var buf bytes.Buffer
			if err := service.ProjectPatch(request.Context(), workspace, project, &buf, worktree); err != nil {
				sendError(writer, err)
				return
			}
			if buf.Len() == 0 {
				sendErrorMessage(writer, http.StatusNotFound, "keine lokalen Änderungen zum Patchen vorhanden")
				return
			}
			writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
			writer.Header().Set("Content-Disposition", contentDisposition(downloadName))
			writer.WriteHeader(http.StatusOK)
			_, _ = writer.Write(buf.Bytes())
		}
	})))

	api.HandleFunc("GET /api/workspace/{workspaceId}/download/zip", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		workspaceId, err := uuid.Parse(request.PathValue("workspaceId"))
		if err != nil {
			slog.Default().Warn("invalid ws id")
			sendErrorMessage(writer, http.StatusBadRequest, "invalid field: workspaceId")
			return
		}

		workspace, err := ctrl.repo.LoadById(request.Context(), workspaceId)
		if err != nil {
			sendError(writer, err)
			return
		}

		if info, err := os.Stat(workspace.WorkspaceDir()); err != nil || !info.IsDir() {
			sendError(writer, NotFound)
			return
		}
		writer.Header().Set("Content-Type", "application/zip")
		writer.Header().Set("Content-Disposition", contentDisposition(workspace.Name+".zip"))
		writer.WriteHeader(http.StatusOK)
		if err := service.WorkspaceZip(request.Context(), workspace, writer); err != nil {
			slog.Default().Error("failed to stream workspace zip", "workspaceId", workspaceId, "error", err)
		}
	})))

	api.HandleFunc("GET /api/workspace/{workspaceId}/workload/{workloadId}/status", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		workspaceId, err := uuid.Parse(request.PathValue("workspaceId"))
		if err != nil {
			slog.Default().Warn("invalid ws id")
			http.Error(writer, "invalid ws id", http.StatusBadRequest)
			return
		}
		workloadId, err := uuid.Parse(request.PathValue("workloadId"))
		if err != nil {
			slog.Default().Warn("invalid workloadId")
			http.Error(writer, "invalid workloadId", http.StatusBadRequest)
			return
		}

		_, workload, err := ctrl.repo.WorkloadById(request.Context(), workspaceId, workloadId)
		if err != nil {
			sendError(writer, err)
			return
		}

		if status, err := service.WorkloadStatus(request.Context(), workload); err != nil {
			sendError(writer, err)
			return
		} else {
			sendJson(writer, http.StatusOK, status)
		}

	})))

	api.HandleFunc("POST /api/workspace/{workspaceId}/workload/{workloadId}/run", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		workspaceId, err := uuid.Parse(request.PathValue("workspaceId"))
		if err != nil {
			slog.Default().Warn("invalid ws id")
			http.Error(writer, "invalid ws id", http.StatusBadRequest)
			return
		}
		workloadId, err := uuid.Parse(request.PathValue("workloadId"))
		if err != nil {
			slog.Default().Warn("invalid workloadId")
			http.Error(writer, "invalid workloadId", http.StatusBadRequest)
			return
		}
		workspace, workload, err := ctrl.repo.WorkloadByIdForWrite(request.Context(), workspaceId, workloadId)
		if err != nil {
			sendError(writer, err)
			return
		}
		if err := service.WorkloadStart(request.Context(), workspace, workload); err != nil {
			sendError(writer, err)
			return
		}
		writer.WriteHeader(http.StatusAccepted)
	})))

	api.HandleFunc("POST /api/workspace/{workspaceId}/workload/{workloadId}/stop", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		workspaceId, err := uuid.Parse(request.PathValue("workspaceId"))
		if err != nil {
			slog.Default().Warn("invalid ws id")
			http.Error(writer, "invalid ws id", http.StatusBadRequest)
			return
		}
		workloadId, err := uuid.Parse(request.PathValue("workloadId"))
		if err != nil {
			slog.Default().Warn("invalid workloadId")
			http.Error(writer, "invalid workloadId", http.StatusBadRequest)
			return
		}
		workspace, workload, err := ctrl.repo.WorkloadByIdForWrite(request.Context(), workspaceId, workloadId)
		if err != nil {
			sendError(writer, err)
			return
		}
		if err := service.WorkloadStop(request.Context(), workspace, workload); err != nil {
			sendError(writer, err)
			return
		}
		writer.WriteHeader(http.StatusAccepted)
	})))

	api.HandleFunc("POST /api/workspace/{workspaceId}/workload/{workloadId}/reset", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		workspaceId, err := uuid.Parse(request.PathValue("workspaceId"))
		if err != nil {
			slog.Default().Warn("invalid ws id")
			http.Error(writer, "invalid ws id", http.StatusBadRequest)
			return
		}
		workloadId, err := uuid.Parse(request.PathValue("workloadId"))
		if err != nil {
			slog.Default().Warn("invalid workloadId")
			http.Error(writer, "invalid workloadId", http.StatusBadRequest)
			return
		}
		_, workload, err := ctrl.repo.WorkloadByIdForWrite(request.Context(), workspaceId, workloadId)
		if err != nil {
			sendError(writer, err)
			return
		}
		if err := service.WorkloadReset(request.Context(), workload); err != nil {
			sendError(writer, err)
			return
		}
		writer.WriteHeader(http.StatusAccepted)
	})))

	api.HandleFunc("POST /api/workspace/{workspaceId}/workload/{workloadId}/activate", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		workspaceId, err := uuid.Parse(request.PathValue("workspaceId"))
		if err != nil {
			http.Error(writer, "invalid workspaceId", http.StatusBadRequest)
			return
		}

		workloadId, err := uuid.Parse(request.PathValue("workloadId"))
		if err != nil {
			http.Error(writer, "invalid workloadId", http.StatusBadRequest)
			return
		}

		session, ok := auth.ReadSession(request.Context())
		if !ok {
			http.Error(writer, "not found", http.StatusForbidden)
		}
		var location struct {
			Location string `json:"location"`
		}
		if err := json.NewDecoder(request.Body).Decode(&location); err != nil {
			http.Error(writer, "invalid JSON", http.StatusBadRequest)
			return
		}
		workspace, workload, err := ctrl.repo.WorkloadByIdForWrite(request.Context(), workspaceId, workloadId)
		if err != nil {
			sendError(writer, err)
			return
		}

		// Nur OpenCode-Workloads koennen als aktiver Workload aktiviert werden.
		// VSCode laeuft stattdessen auf einem Proxy im Sub-Path "/-/...".
		if workload.Type != "OpenCode" {
			http.Error(writer, "only opencode workloads can be activated", http.StatusBadRequest)
			return
		}

		status, err := ctrl.service.WorkloadStatus(request.Context(), workload)
		if err != nil {
			http.Error(writer, "invalid workload status", http.StatusBadRequest)
			return
		}
		if status.State != "up" {
			http.Error(writer, "workspace is down", http.StatusBadGateway)
			return
		}
		if err := ctrl.sessionManager.ActivateWorkspace(session.Id, auth.WorkloadReference{
			Location:    location.Location,
			WorkspaceId: workspace.Id,
			WorkloadId:  workload.Id,
		}); err != nil {
			slog.Default().Warn("unable to activate workspace", "workspaceId", workspaceId.String(), "err", err)
			http.Error(writer, "invalid cookie", http.StatusInternalServerError)
			return
		}
		writer.WriteHeader(http.StatusAccepted)
	})))

	api.HandleFunc("POST /api/workspace/{workspaceId}/vscode", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		workspaceId, err := uuid.Parse(request.PathValue("workspaceId"))
		if err != nil {
			http.Error(writer, "invalid workspaceId", http.StatusBadRequest)
			return
		}

		workspace, err := ctrl.repo.LoadByIdForWrite(request.Context(), workspaceId)
		if err != nil {
			sendError(writer, err)
			return
		}

		if err := ctrl.service.CreateVscodeWorkload(request.Context(), workspace); err != nil {
			sendError(writer, err)
			return
		}

		writer.WriteHeader(http.StatusCreated)
	})))

	api.HandleFunc("GET /api/workspace/{workspaceId}/vscode", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		workspaceId, err := uuid.Parse(request.PathValue("workspaceId"))
		if err != nil {
			http.Error(writer, "invalid workspaceId", http.StatusBadRequest)
			return
		}

		workspace, err := ctrl.repo.LoadById(request.Context(), workspaceId)
		if err != nil {
			sendError(writer, err)
			return
		}

		// Find the VSCode workload
		var vscodeWorkload *Workload
		var vscodeConfig *VscodeWorkloadConfiguration
		for _, workload := range workspace.Workloads {
			if workload.Type == "VSCode" {
				vscodeWorkload = &workload
				if config, ok := workload.Data.(VscodeWorkloadConfiguration); ok {
					vscodeConfig = &config
				}
				break
			}
		}

		if vscodeWorkload == nil || vscodeConfig == nil {
			http.Error(writer, "VSCode workload not found", http.StatusNotFound)
			return
		}

		sendJson(writer, http.StatusOK, VscodeWorkloadResponse{
			Id:       vscodeWorkload.Id,
			Type:     "VSCode",
			Host:     vscodeConfig.Host,
			Port:     vscodeConfig.Port,
			Password: "", // Don't return password in response
		})
	})))

	// Leser-Verwaltung: Liste der User mit Lesezugriff (read-only) am Workspace.
	api.HandleFunc("GET /api/workspace/{workspaceId}/readers", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		workspaceId, err := uuid.Parse(r.PathValue("workspaceId"))
		if err != nil {
			sendErrorMessage(w, http.StatusBadRequest, "invalid workspace id")
			return
		}
		workspace, err := ctrl.repo.LoadById(r.Context(), workspaceId)
		if err != nil {
			sendError(w, err)
			return
		}
		sendJson(w, http.StatusOK, ReadersResponse{Readers: workspace.Readers})
	})))

	// User Lesezugriff (read-only) gewaehren. Nur der Owner darf pflegen.
	api.HandleFunc("POST /api/workspace/{workspaceId}/reader", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		workspaceId, err := uuid.Parse(r.PathValue("workspaceId"))
		if err != nil {
			sendErrorMessage(w, http.StatusBadRequest, "invalid workspace id")
			return
		}
		var request struct {
			Username string `json:"username"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil && !errors.Is(err, io.EOF) {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		if err := service.AddReader(r.Context(), workspaceId, request.Username); err != nil {
			sendError(w, err)
			return
		}
		w.WriteHeader(http.StatusCreated)
	})))

	// User Lesezugriff entziehen. Nur der Owner darf pflegen.
	api.HandleFunc("DELETE /api/workspace/{workspaceId}/reader/{username}", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		workspaceId, err := uuid.Parse(r.PathValue("workspaceId"))
		if err != nil {
			sendErrorMessage(w, http.StatusBadRequest, "invalid workspace id")
			return
		}
		username := r.PathValue("username")
		if err := service.RemoveReader(r.Context(), workspaceId, username); err != nil {
			sendError(w, err)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	})))

	return nil
}

func sendErrorMessage(w http.ResponseWriter, status int, message string) {
	misc.SendErrorMessage(w, status, message)
}

func sendError(w http.ResponseWriter, err error) {
	if errors.Is(err, NotFound) {
		misc.SendErrorMessage(w, http.StatusNotFound, "not found")
		return
	}
	if errors.Is(err, Forbidden) {
		misc.SendErrorMessage(w, http.StatusForbidden, "das ist nicht erlaubt")
		return
	}
	var commandErr *git.CommandError
	if errors.As(err, &commandErr) {
		misc.SendErrorMessage(w, http.StatusConflict, commandErr.Error())
		return
	}
	slog.Default().Warn(err.Error())
	misc.SendErrorMessage(w, http.StatusInternalServerError, "ein fehler ist aufgetrten")
}

func sendJson(w http.ResponseWriter, statusCode int, payload any) {
	misc.SendJson(w, statusCode, payload)
}

type WorkloadResponse struct {
	Id      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Type    string    `json:"type"`
	Host    string    `json:"host,omitempty"`
	Port    int       `json:"port,omitempty"`
	Flavour string    `json:"flavour,omitempty"`
}

type VscodeWorkloadResponse struct {
	Id       uuid.UUID `json:"id"`
	Type     string    `json:"type"`
	Host     string    `json:"host"`
	Port     int       `json:"port"`
	Password string    `json:"password,omitempty"`
}

type ProjectResponse struct {
	Id         uuid.UUID `json:"id"`
	Path       string    `json:"path,omitempty"`
	GitUrl     string    `json:"git_url,omitempty"`
	Branch     string    `json:"branch,omitempty"`
	WorkBranch string    `json:"work_branch,omitempty"`
	Status     string    `json:"status,omitempty"`
}

type ReadersResponse struct {
	Readers []string `json:"readers"`
}

type WorkspaceResponse struct {
	Id        uuid.UUID          `json:"id"`
	Owner     string             `json:"owner"`
	Name      string             `json:"name"`
	Created   string             `json:"created"`
	Access    string             `json:"access,omitempty"`
	Readers   []string           `json:"readers,omitempty"`
	Projects  []ProjectResponse  `json:"projects"`
	Workloads []WorkloadResponse `json:"workloads"`
}

func ToWorkspaceResponse(workspace *Workspace) WorkspaceResponse {
	response := WorkspaceResponse{
		Id:        workspace.Id,
		Name:      workspace.Name,
		Owner:     workspace.Owner,
		Created:   workspace.Created.Format(time.RFC3339),
		Readers:   workspace.Readers,
		Projects:  make([]ProjectResponse, 0),
		Workloads: make([]WorkloadResponse, 0),
	}
	for _, project := range workspace.Projects {
		response.Projects = append(response.Projects, ProjectResponse{
			Id:         project.Id,
			Path:       project.Path,
			GitUrl:     project.GitUrl,
			Branch:     project.Branch,
			WorkBranch: project.WorkBranch,
			Status:     project.Status,
		})
	}
	for _, workload := range workspace.Workloads {
		workloadResponse := WorkloadResponse{
			Id:   workload.Id,
			Name: workload.Type + "_workload_" + workload.Id.String()[0:10],
			Type: workload.Type,
		}
		if config, ok := workload.Data.(OpencodeWorkloadConfiguration); ok {
			workloadResponse.Flavour = config.Flavour
		}
		response.Workloads = append(response.Workloads, workloadResponse)
	}
	return response
}
