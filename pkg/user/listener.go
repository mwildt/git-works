package user

import (
	"context"
	"errors"
	"log/slog"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/events"
	"gtihub.com/mwildt/git-works/pkg/user/domain"
	"gtihub.com/mwildt/git-works/pkg/workspace"
)

// WorkspaceListener ueberfuehrt Workspace-Events in User-Aggregate: beim
// Anlegen einer Workspace wird ein User-Aggregat fuer den Owner sichergestellt,
// beim Hinzufuegen eines weiteren Owners wird die Workspace im User-Aggregat
// des neuen Owners verknuepft. Beim Loeschen der Workspace wird die Verknuepfung
// bei allen Ownern entfernt.
type WorkspaceListener struct {
	repo *Repository
}

func NewWorkspaceListener(repo *Repository) *WorkspaceListener {
	return &WorkspaceListener{repo: repo}
}

func (l *WorkspaceListener) Handle(ctx context.Context, envelope events.Envelope) error {
	// Beim Replay wird der User-Bestand aus dem eigenen User-Log rekonstruiert;
	// hier darf nichts neu persistiert werden.
	if envelope.IsReplay() {
		return nil
	}
	switch e := envelope.Event().(type) {
	case *workspace.WorkspaceCreated:
		l.shareWorkspace(ctx, e.Owner, e.Id)
	case *workspace.WorkspaceOwnerAdded:
		l.shareWorkspace(ctx, e.Owner, e.Id)
	case *workspace.WorkspaceDeleted:
		owners := append([]string{e.Owner}, e.Owners...)
		for _, owner := range owners {
			l.unshareWorkspace(ctx, owner, e.Id)
		}
	}
	return nil
}

func (l *WorkspaceListener) shareWorkspace(ctx context.Context, username string, workspaceId uuid.UUID) {
	user, err := l.repo.LoadByUsername(ctx, username)
	if err != nil {
		if !errors.Is(err, NotFound) {
			slog.Default().Error("unable to load user", "username", username, "error", err)
			return
		}
		user = domain.NewUser(username)
	}
	if !user.AddWorkspace(workspaceId) {
		return
	}
	if err := l.repo.Save(ctx, user); err != nil {
		slog.Default().Error("unable to save user", "username", username, "workspaceId", workspaceId, "error", err)
	}
}

func (l *WorkspaceListener) unshareWorkspace(ctx context.Context, username string, workspaceId uuid.UUID) {
	user, err := l.repo.LoadByUsername(ctx, username)
	if err != nil {
		if !errors.Is(err, NotFound) {
			slog.Default().Error("unable to load user", "username", username, "error", err)
		}
		return
	}
	if !user.RemoveWorkspace(workspaceId) {
		return
	}
	if err := l.repo.Save(ctx, user); err != nil {
		slog.Default().Error("unable to save user", "username", username, "workspaceId", workspaceId, "error", err)
	}
}
