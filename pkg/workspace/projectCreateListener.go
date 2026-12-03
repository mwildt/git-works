package workspace

import (
	"context"
	"log/slog"
	"path"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/auth"
	"gtihub.com/mwildt/git-works/pkg/events"
	"gtihub.com/mwildt/git-works/pkg/git"
	"gtihub.com/mwildt/git-works/pkg/gitlab"
)

type ProjectCreateListener struct {
	repo          *Repository
	gitClient     *git.Git
	tokenProvider *gitlab.TokenProvider
}

func NewProjectCreateListener(repo *Repository, gitClient *git.Git, tokenProvider *gitlab.TokenProvider) *ProjectCreateListener {
	return &ProjectCreateListener{repo: repo, gitClient: gitClient, tokenProvider: tokenProvider}
}

// Handle reagiert auf das Domain-Event ProjectCreated und stoesst die
// Initialisierung (Clone) des Projekts asynchron an. Dadurch bleibt der Status
// des Projekts solange "initializing", bis die Initialisierung abgeschlossen
// (oder fehlgeschlagen) ist.
func (l *ProjectCreateListener) Handle(ctx context.Context, envelope events.Envelope) error {
	if envelope.IsReplay() {
		return nil
	}
	event, ok := envelope.Event().(*ProjectCreated)
	if !ok {
		return nil
	}
	session, ok := auth.ReadSession(ctx)
	if !ok {
		slog.Default().Error("project created without session in context", "projectId", event.Id)
		return nil
	}
	go l.initialize(auth.WithSession(context.Background(), session), envelope.AggregateId(), event.Id)
	return nil
}

func (l *ProjectCreateListener) initialize(ctx context.Context, workspaceId uuid.UUID, projectId uuid.UUID) {
	workspace, err := l.repo.LoadById(ctx, workspaceId)
	if err != nil {
		slog.Default().Error("unable to load workspace for project init", "workspaceId", workspaceId, "projectId", projectId, "error", err)
		return
	}
	project, ok := workspace.ProjectById(projectId)
	if !ok {
		slog.Default().Error("project not found for init", "workspaceId", workspaceId, "projectId", projectId)
		return
	}
	if project.Status != ProjectStatusInitializing {
		return
	}
	// Beim Fork liegen die Projekt-Dateien bereits auf Platte: nicht erneut
	// clonen, sondern direkt als initialisiert markieren.
	if isGitRepo(path.Join(workspace.WorkspaceDir(), project.Path)) {
		if !workspace.ProjectInitializedById(project.Id) {
			return
		}
		if err := l.repo.Save(ctx, workspace); err != nil {
			slog.Default().Error("unable to save project initialized", "workspaceId", workspaceId, "projectId", projectId, "error", err)
		}
		return
	}
	token, err := l.tokenProvider.TokenFor(ctx)
	if err != nil {
		slog.Default().Error("unable to get token for project init", "workspaceId", workspaceId, "projectId", projectId, "error", err)
		l.markInitFailed(ctx, workspace, project, err)
		return
	}
	if err := project.Init(token, l.gitClient, workspace.WorkspaceDir()); err != nil {
		slog.Default().Error("project init failed", "workspaceId", workspaceId, "projectId", projectId, "error", err)
		l.markInitFailed(ctx, workspace, project, err)
		return
	}
	if !workspace.ProjectInitializedById(project.Id) {
		return
	}
	if err := l.repo.Save(ctx, workspace); err != nil {
		slog.Default().Error("unable to save project initialized", "workspaceId", workspaceId, "projectId", projectId, "error", err)
	}
}

func (l *ProjectCreateListener) markInitFailed(ctx context.Context, workspace *Workspace, project Project, cause error) {
	if !workspace.ProjectInitFailedById(project.Id, cause.Error()) {
		return
	}
	if err := l.repo.Save(ctx, workspace); err != nil {
		slog.Default().Error("unable to save project init failed", "workspaceId", workspace.Id, "projectId", project.Id, "error", err)
	}
}
