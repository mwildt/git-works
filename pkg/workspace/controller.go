package workspace

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/auth"
	"gtihub.com/mwildt/git-works/pkg/misc"
	workloadpkg "gtihub.com/mwildt/git-works/pkg/workload"
)

type Controller struct {
	repo            *Repository
	service         *Service
	sessionManager  *auth.Manager
	workspaceView   *UserWorkspacesView
	proxyManager    *workloadpkg.ProxyManager
	workloadService *workloadpkg.Service
}

type CommitRequest struct {
	Message string `json:"message"`
}

type PushRequest struct {
	Branch string `json:"branch"`
}

func NewController(repo *Repository, service *Service, sessionManager *auth.Manager, workspaceView *UserWorkspacesView, proxyManager *workloadpkg.ProxyManager, workloadService *workloadpkg.Service) (*Controller, error) {
	return &Controller{
		repo:            repo,
		service:         service,
		sessionManager:  sessionManager,
		workspaceView:   workspaceView,
		proxyManager:    proxyManager,
		workloadService: workloadService,
	}, nil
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

func (ctrl *Controller) SetUp(api *http.ServeMux) error {

	service := ctrl.service

	api.HandleFunc("GET /api/workspace", ctrl.sessionManager.Authenticated(http.HandlerFunc(ctrl.getWorksspace)))

	api.HandleFunc("POST /api/workspace", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		workspace, err := service.Create(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		sendJson(w, http.StatusCreated, ToWorkspaceResponse(workspace))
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
		sendJson(w, http.StatusOK, ToWorkspaceResponse(workspace))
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
			Path    string `json:"path"`
			Project struct {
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

		workspace, err := ctrl.repo.LoadById(request.Context(), workspaceId)
		if err != nil {
			slog.Default().Warn("workspace not found")
			sendError(writer, err)
			return
		}
		if err := workspace.AddProject(project.Path, project.Project.GitUrl, project.Branch.Name); err != nil {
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

		status, err := service.ProjectStatus(request.Context(), workspace, project)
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

		workspace, project, err := ctrl.repo.ProjectById(request.Context(), workspaceId, projectId)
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
		workspace, workload, err := ctrl.repo.WorkloadById(request.Context(), workspaceId, workloadId)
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
		workspace, workload, err := ctrl.repo.WorkloadById(request.Context(), workspaceId, workloadId)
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
		workspace, workload, err := ctrl.repo.WorkloadById(request.Context(), workspaceId, workloadId)
		if err != nil {
			http.Error(writer, "invalid workloadId", http.StatusBadRequest)
			return
		}

		def, ok := workloadpkg.DefinitionByType(workload.Type)
		if !ok || def.Mode != workloadpkg.ProxyModeRoot {
			http.Error(writer, "workload cannot be activated, use its subpath instead", http.StatusBadRequest)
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

	for _, def := range workloadpkg.Definitions() {
		api.HandleFunc("POST /api/workspace/{workspaceId}/"+def.Label, ctrl.sessionManager.Authenticated(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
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

			if err := ctrl.service.CreateWorkload(request.Context(), workspace, def.Type); err != nil {
				sendError(writer, err)
				return
			}

			writer.WriteHeader(http.StatusCreated)
		})))

		api.HandleFunc("GET /api/workspace/{workspaceId}/"+def.Label, ctrl.sessionManager.Authenticated(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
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

			var found *Workload
			for _, workload := range workspace.Workloads {
				if workload.Type == def.Type {
					found = &workload
					break
				}
			}
			if found == nil {
				http.Error(writer, def.Type+" workload not found", http.StatusNotFound)
				return
			}

			host, port := "", 0
			if cfg, ok := ctrl.proxyManager.Config(found.Id); ok {
				host, port = cfg.Host, cfg.Port
			}
			sendJson(writer, http.StatusOK, WorkloadResponse{
				Id:   found.Id,
				Name: found.Type + "_workload_" + found.Id.String()[0:10],
				Type: found.Type,
				Host: host,
				Port: port,
			})
		})))

		if def.Mode == workloadpkg.ProxyModeSubPath {
			api.HandleFunc(def.ProxyPath+"/", ctrl.sessionManager.Authenticated(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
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

				_, workload, err := ctrl.repo.WorkloadById(request.Context(), workspaceId, workloadId)
				if err != nil || workload.Type != def.Type {
					http.Error(writer, "invalid workloadId", http.StatusBadRequest)
					return
				}

				handler, ok := ctrl.proxyManager.Handler(request.Context(), workloadId)
				if !ok {
					http.Error(writer, "workload is down", http.StatusBadGateway)
					return
				}
				slog.Default().Debug("proxy request", "path", request.URL.Path, "workloadId", workloadId)
				handler.ServeHTTP(writer, request)
			})))
		}
	}

	api.HandleFunc("POST /api/workload/state", func(writer http.ResponseWriter, request *http.Request) {
		var containers []struct {
			Labels map[string]string `json:"Labels"`
		}
		if err := json.NewDecoder(request.Body).Decode(&containers); err != nil {
			http.Error(writer, err.Error(), http.StatusBadRequest)
			return
		}
		for _, container := range containers {
			def, ok := workloadpkg.DefinitionByLabel(container.Labels["workload.type"])
			if !ok {
				continue
			}
			workloadId, err := uuid.Parse(container.Labels["workload.id"])
			if err != nil {
				slog.Default().Error("failed to parse workload id from request", "workloadId", container.Labels["workload.id"])
				continue
			}
			if err := ctrl.workloadService.KillUnknownWorkload(request.Context(), def, workloadpkg.Command{WorkloadId: workloadId}); err != nil {
				slog.Default().Error("failed to kill unknown workload", "workloadId", workloadId, "error", err)
			}
		}
		writer.WriteHeader(http.StatusOK)
	})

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
	slog.Default().Warn(err.Error())
	misc.SendErrorMessage(w, http.StatusInternalServerError, "ein fehler ist aufgetrten")
}

func sendJson(w http.ResponseWriter, statusCode int, payload any) {
	misc.SendJson(w, statusCode, payload)
}

type WorkloadResponse struct {
	Id   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Type string    `json:"type"`
	Host string    `json:"host,omitempty"`
	Port int       `json:"port,omitempty"`
}

type ProjectResponse struct {
	Id     uuid.UUID `json:"id"`
	Path   string    `json:"path,omitempty"`
	GitUrl string    `json:"git_url,omitempty"`
	Branch string    `json:"branch,omitempty"`
}

type WorkspaceResponse struct {
	Id        uuid.UUID          `json:"id"`
	Owner     string             `json:"owner"`
	Name      string             `json:"name"`
	Created   string             `json:"created"`
	Projects  []ProjectResponse  `json:"projects"`
	Workloads []WorkloadResponse `json:"workloads"`
}

func ToWorkspaceResponse(workspace *Workspace) WorkspaceResponse {
	response := WorkspaceResponse{
		Id:        workspace.Id,
		Name:      workspace.Name,
		Owner:     workspace.Owner,
		Created:   workspace.Created.Format(time.RFC3339),
		Projects:  make([]ProjectResponse, 0),
		Workloads: make([]WorkloadResponse, 0),
	}
	for _, project := range workspace.Projects {
		response.Projects = append(response.Projects, ProjectResponse{
			Id:     project.Id,
			Path:   project.Path,
			GitUrl: project.GitUrl,
			Branch: project.Branch,
		})
	}
	for _, workload := range workspace.Workloads {
		response.Workloads = append(response.Workloads, WorkloadResponse{
			Id:   workload.Id,
			Name: workload.Type + "_workload_" + workload.Id.String()[0:10],
			Type: workload.Type,
		})
	}
	return response
}
