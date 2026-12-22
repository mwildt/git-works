package workspace

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/auth"
	"gtihub.com/mwildt/git-works/pkg/engine"
	"gtihub.com/mwildt/git-works/pkg/git"
	"gtihub.com/mwildt/git-works/pkg/gitlab"
	"gtihub.com/mwildt/git-works/pkg/user"
	"gtihub.com/mwildt/git-works/pkg/workspace/domain"
	"gtihub.com/mwildt/git-works/pkg/workspace/opencode"
	"gtihub.com/mwildt/git-works/pkg/workspace/vscode"
)

type ProjectStatus struct {
	ProjectId     uuid.UUID      `json:"project_id"`
	Status        string         `json:"status"`
	Initialized   bool           `json:"initialized"`
	HasChanges    bool           `json:"has_changes"`
	CurrentBranch string         `json:"current_branch"`
	Upstream      string         `json:"upstream,omitempty"`
	Commits       []git.Commit   `json:"commits"`
	Worktrees     []git.Worktree `json:"worktrees"`
}

type Service struct {
	repo            *Repository
	userRepo        *user.Repository
	gitClient       *git.Git
	tokenProvider   *gitlab.TokenProvider
	opencodeService *opencode.Service
	vscodeService   *vscode.Service
}

type WorkloadState struct {
	Id                   uuid.UUID `json:"id,omitempty"`
	State                string    `json:"state,omitempty"`
	Port                 int       `json:"port,omitempty"`
	IdleTimeoutSeconds   int64     `json:"idle_timeout_seconds,omitempty"`
	IdleRemainingSeconds int64     `json:"idle_remaining_seconds,omitempty"`
}

func NewService(
	repo *Repository,
	userRepo *user.Repository,
	gitClient *git.Git,
	tokenProvider *gitlab.TokenProvider,
	opencodeService *opencode.Service,
	vscodeService *vscode.Service,
) *Service {
	return &Service{
		repo:            repo,
		userRepo:        userRepo,
		gitClient:       gitClient,
		tokenProvider:   tokenProvider,
		opencodeService: opencodeService,
		vscodeService:   vscodeService,
	}
}

func (s *Service) Create(ctx context.Context, request CreateRequest) (*Workspace, error) {
	owner, ok := auth.Owner(ctx)
	if !ok {
		return nil, Forbidden
	}

	flavour, err := opencode.NormalizeFlavour(request.Flavour)
	if err != nil {
		return nil, err
	}

	workspace := domain.NewWorkspace(owner, request.Name, flavour)
	if err := os.MkdirAll(workspace.WorkspaceDir(), os.ModePerm); err != nil {
		slog.Default().Error("failed to create workspace directory", "error", err)
	}

	if err := s.repo.Save(ctx, workspace); err != nil {
		return nil, err
	}

	return workspace, nil
}

// Fork legt einen neuen Workspace des aktuellen Users an und kopiert die
// Projekte des Quell-Workspaces (als Events) sowie die Workspace-Dateien auf
// Platte in den neuen Workspace. Lesezugriff auf den Quell-Workspace genuegt.
func (s *Service) Fork(ctx context.Context, sourceId uuid.UUID, request CreateRequest) (*Workspace, error) {
	owner, ok := auth.Owner(ctx)
	if !ok {
		return nil, Forbidden
	}

	source, err := s.repo.LoadById(ctx, sourceId)
	if err != nil {
		return nil, err
	}

	flavour := request.Flavour
	if flavour == "" {
		flavour = source.Flavour
	}
	flavour, err = opencode.NormalizeFlavour(flavour)
	if err != nil {
		return nil, err
	}

	name := request.Name
	if name == "" {
		name = source.Name + "-fork"
	}

	workspace := domain.NewWorkspace(owner, name, flavour)

	// Workspace-Dateien zuerst kopieren, damit der ProjectCreateListener die
	// kopierten Repos nicht erneut clonen muss (erkennt er am vorhandenen .git).
	if err := os.MkdirAll(workspace.WorkspaceDir(), os.ModePerm); err != nil {
		slog.Default().Error("failed to create fork workspace directory", "error", err)
	}
	if err := copyDir(source.WorkspaceDir(), workspace.WorkspaceDir()); err != nil {
		slog.Default().Error("failed to copy workspace files", "source", sourceId, "error", err)
	}

	for _, project := range source.Projects {
		if err := workspace.AddProject(project.Path, project.GitUrl, project.Branch, project.WorkBranch); err != nil {
			slog.Default().Warn("unable to copy project on fork", "path", project.Path, "error", err)
		}
	}

	if err := s.repo.Save(ctx, workspace); err != nil {
		return nil, err
	}

	return workspace, nil
}

// worktreeDir loest einen Worktree (relativer Pfad zum Projektverzeichnis, z.B.
// "../feature-wt") auf sein Verzeichnis auf. Leer oder "." bedeutet der
// Haupt-Worktree (das Projektverzeichnis selbst). Nicht registrierte Worktrees
// liefern NotFound. Zurueckgegeben wird auch ein Label (Branch bzw. relativer
// Pfad) fuer Download-Dateinamen.
func (s *Service) worktreeDir(workspace *Workspace, project Project, worktree string) (string, string, error) {
	projectDir, err := resolveProjectDir(workspace, project)
	if err != nil {
		return "", "", err
	}
	worktree = filepath.ToSlash(path.Clean(strings.TrimSpace(worktree)))
	if worktree == "" || worktree == "." {
		return projectDir, "", nil
	}
	worktrees, err := s.gitClient.Worktrees(projectDir)
	if err != nil {
		return "", "", err
	}
	// Nur registrierte Worktrees des Projekts sind zulaessig; darueber ist
	// sichergestellt, dass das aufgeloeste Verzeichnis zum Projekt gehoert.
	for _, wt := range worktrees {
		if wt.Relative == worktree {
			dir := filepath.Join(projectDir, filepath.FromSlash(worktree))
			label := wt.Branch
			if label == "" {
				label = worktree
			}
			return dir, label, nil
		}
	}
	return "", "", NotFound
}

// WorktreeLabel liefert das Label (Branch oder relativer Pfad) eines Worktrees.
func (s *Service) WorktreeLabel(workspace *Workspace, project Project, worktree string) string {
	_, label, err := s.worktreeDir(workspace, project, worktree)
	if err != nil {
		return strings.TrimPrefix(filepath.ToSlash(path.Clean(worktree)), "./")
	}
	return label
}

func (s *Service) ProjectStatus(_ context.Context, workspace *Workspace, project Project, worktree string) (ProjectStatus, error) {
	projectDir, _, err := s.worktreeDir(workspace, project, worktree)
	if err != nil {
		return ProjectStatus{}, err
	}
	// den branch zu bestimmenen ist eigentlich deutlich komplizietrer....
	commits, err := s.gitClient.CommitsAhead(projectDir, upstreamRef(projectDir, project))
	if err != nil {
		slog.Default().Warn("unable to determine commits ahead", "error", err)
		commits = []git.Commit{}
	}
	worktrees, err := s.gitClient.Worktrees(projectDir)
	if err != nil {
		slog.Default().Warn("unable to list worktrees", "error", err)
		worktrees = []git.Worktree{}
	}
	return ProjectStatus{
		ProjectId:     project.Id,
		Status:        project.Status,
		Initialized:   isGitRepo(projectDir),
		CurrentBranch: currentBranch(projectDir),
		Upstream:      currentUpstream(projectDir),
		HasChanges:    hasGitChanges(projectDir),
		Commits:       commits,
		Worktrees:     worktrees,
	}, nil

}

func (s *Service) WorkloadStatus(ctx context.Context, workload Workload) (WorkloadState, error) {
	switch workload.Data.(type) {
	case OpencodeWorkloadConfiguration:
		state, err := s.opencodeService.GetWorkloadState(ctx, opencode.OpencodeCommand{
			WorkloadId: workload.Id,
		})
		if err != nil {
			return WorkloadState{}, err
		}
		return withIdleTimeout(WorkloadState{
			Id:    state.Id,
			State: state.State,
			Port:  state.Port,
		}, state.LastActivity), nil
	case VscodeWorkloadConfiguration:
		state, err := s.vscodeService.GetWorkloadState(ctx, vscode.VscodeCommand{
			WorkloadId: workload.Id,
		})
		if err != nil {
			return WorkloadState{}, err
		}
		return withIdleTimeout(WorkloadState{
			Id:    state.Id,
			State: state.State,
			Port:  state.Port,
		}, state.LastActivity), nil
	}
	return WorkloadState{}, NotFound
}

// withIdleTimeout ergaenzt den Status um das Idle-Timeout und die verbleibende
// Zeit bis zum Timeout, sofern die letzte Aktivitaet bekannt ist.
func withIdleTimeout(status WorkloadState, lastActivity time.Time) WorkloadState {
	if lastActivity.IsZero() {
		return status
	}
	timeout := IdleTimeout()
	remaining := timeout - time.Since(lastActivity)
	if remaining < 0 {
		remaining = 0
	}
	status.IdleTimeoutSeconds = int64(timeout.Seconds())
	status.IdleRemainingSeconds = int64(remaining.Seconds())
	return status
}

// WorkloadReset setzt den Idle-Timer des Workloads zurueck (letzte Aktivitaet = jetzt).
func (s *Service) WorkloadReset(ctx context.Context, workload Workload) error {
	switch workload.Data.(type) {
	case OpencodeWorkloadConfiguration:
		s.opencodeService.TouchWorkload(ctx, opencode.OpencodeCommand{
			WorkloadId: workload.Id,
		})
		return nil
	case VscodeWorkloadConfiguration:
		s.vscodeService.TouchWorkload(ctx, vscode.VscodeCommand{
			WorkloadId: workload.Id,
		})
		return nil
	}
	return NotFound
}

func (s *Service) ProjectInit(ctx context.Context, workspace *Workspace, project Project) error {
	if owner, ok := auth.Owner(ctx); !ok || !workspace.HasOwner(owner) {
		return Forbidden
	}
	token, err := s.tokenProvider.TokenFor(ctx)
	if err != nil {
		return Forbidden
	}
	if err := project.Init(token, s.gitClient, workspace.WorkspaceDir()); err != nil {
		workspace.ProjectInitFailedById(project.Id, err.Error())
		if saveErr := s.repo.Save(ctx, workspace); saveErr != nil {
			slog.Default().Error("unable to save project init failed", "projectId", project.Id, "error", saveErr)
		}
		return err
	}
	if !workspace.ProjectInitializedById(project.Id) {
		return NotFound
	}
	return s.repo.Save(ctx, workspace)
}

func (s *Service) WorkloadStart(ctx context.Context, workspace *Workspace, workload Workload) error {
	var err error
	switch config := workload.Data.(type) {
	case OpencodeWorkloadConfiguration:
		err = s.opencodeService.StartWorkload(ctx, opencode.StartOpencodeCommand{
			WorkloadId:  workload.Id,
			WorkspaceId: workload.WorkspaceId,
			Basedir:     workspace.BaseDir(),
			Flavour:     config.Flavour,
		})
	case VscodeWorkloadConfiguration:
		err = s.vscodeService.StartWorkload(ctx, vscode.StartVscodeCommand{
			WorkloadId:  workload.Id,
			WorkspaceId: workload.WorkspaceId,
			Basedir:     workspace.BaseDir(),
			Password:    config.Password,
		})
	default:
		return errors.New("workload cnnot be started")
	}
	if err != nil {
		return err
	}
	return s.repo.DispatchRuntimeEvent(ctx, workspace.Id, &WorkloadStarted{
		Id:          workload.Id,
		WorkspaceId: workspace.Id,
		Type:        workload.Type,
	})
}

// ReconcileListedWorkloads gleicht eine vom Engine-Backend gemeldete Liste
// laufender Workloads mit dem Store ab: unbekannte Workloads werden beendet.
func (s *Service) ReconcileListedWorkloads(ctx context.Context, workloads []engine.Workload) {
	for _, workload := range workloads {
		if err := s.KillUnknownWorkload(ctx, workload.Type, workload.Id); err != nil {
			slog.Default().Error("failed to kill unknown workload", slog.String("workloadId", workload.Id.String()), slog.String("workloadType", workload.Type), "error", err)
		}
	}
}

func (s *Service) KillUnknownWorkload(ctx context.Context, workloadType string, workloadId uuid.UUID) error {
	switch workloadType {
	case "opencode":
		return s.opencodeService.KillUnknownWorkload(ctx, opencode.OpencodeCommand{
			WorkloadId: workloadId,
		})
	case "vscode":
		return s.vscodeService.KillUnknownWorkload(ctx, vscode.VscodeCommand{
			WorkloadId: workloadId,
		})
	}
	return nil
}

func (s *Service) WorkloadStop(ctx context.Context, workspace *Workspace, workload Workload) error {
	var err error
	switch workload.Data.(type) {
	case OpencodeWorkloadConfiguration:
		err = s.opencodeService.StopWorkload(ctx, opencode.OpencodeCommand{
			WorkloadId: workload.Id,
		})
	case VscodeWorkloadConfiguration:
		err = s.vscodeService.StopWorkload(ctx, vscode.VscodeCommand{
			WorkloadId: workload.Id,
		})
	default:
		return errors.New("workload cnnot be stopped")
	}
	if err != nil {
		return err
	}
	return s.repo.DispatchRuntimeEvent(ctx, workspace.Id, &WorkloadStopped{
		Id:          workload.Id,
		WorkspaceId: workspace.Id,
		Type:        workload.Type,
	})
}

// AddReader gibt einem User Lesezugriff (read-only) auf den Workspace. Nur
// der Owner darf Reader pflegen. Die Freigabe wird zusaetzlich am User-Aggregat
// persistiert.
func (s *Service) AddReader(ctx context.Context, workspaceId uuid.UUID, username string) error {
	workspace, err := s.repo.LoadByIdForWrite(ctx, workspaceId)
	if err != nil {
		return err
	}
	if err := workspace.AddReader(username); err != nil {
		return err
	}
	if err := s.repo.Save(ctx, workspace); err != nil {
		return err
	}
	if s.userRepo != nil {
		if err := s.userRepo.GrantWorkspace(ctx, username, workspace.Id, workspace.Name, workspace.Owner); err != nil {
			slog.Default().Error("unable to persist workspace grant on user aggregate", "username", username, "workspaceId", workspaceId, "error", err)
		}
	}
	return nil
}

// RemoveReader entzieht einem User den Lesezugriff auf den Workspace. Nur der
// Owner darf Reader pflegen.
func (s *Service) RemoveReader(ctx context.Context, workspaceId uuid.UUID, username string) error {
	workspace, err := s.repo.LoadByIdForWrite(ctx, workspaceId)
	if err != nil {
		return err
	}
	if !workspace.RemoveReader(username) {
		return NotFound
	}
	if err := s.repo.Save(ctx, workspace); err != nil {
		return err
	}
	if s.userRepo != nil {
		if err := s.userRepo.RevokeWorkspace(ctx, username, workspace.Id); err != nil {
			slog.Default().Error("unable to persist workspace revoke on user aggregate", "username", username, "workspaceId", workspaceId, "error", err)
		}
	}
	return nil
}

func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	workspace, err := s.repo.byId(ctx, id)
	if err != nil {
		return err
	}

	// Save the workspace with workload delete events
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}

	if s.userRepo != nil {
		for _, reader := range workspace.Readers {
			if err := s.userRepo.RevokeWorkspace(ctx, reader, id); err != nil {
				slog.Default().Error("unable to revoke workspace on user aggregate", "username", reader, "workspaceId", id, "error", err)
			}
		}
	}

	go func() {
		workspacePath := workspace.BaseDir()
		err := os.RemoveAll(workspacePath)
		if err != nil {
			slog.Default().Error("unable to remove workspace directory", "error", err)
		}
	}()
	return nil
}

func (s *Service) DeleteProject(ctx context.Context, workspaceId uuid.UUID, projectId uuid.UUID) error {
	workspace, project, err := s.repo.ProjectByIdForWrite(ctx, workspaceId, projectId)
	if err != nil {
		return err
	}

	if ok := workspace.DeleteProjectById(projectId); !ok {
		return err
	}
	if err := s.repo.Save(ctx, workspace); err != nil {
		return err
	}
	go func() {
		workspacePath := workspace.WorkspaceDir()
		dataPath := path.Join(workspacePath, project.Path)
		err := os.RemoveAll(dataPath)
		if err != nil {
			slog.Default().Error("unable to remove workspace directory", "error", err)
		}
	}()
	return nil
}

func (s *Service) ProjectCommit(ctx context.Context, workspaceId uuid.UUID, projectId uuid.UUID, request CommitRequest) error {
	workspace, project, err := s.repo.ProjectByIdForWrite(ctx, workspaceId, projectId)
	if err != nil {
		return err
	}
	dir, _, err := s.worktreeDir(workspace, project, request.Worktree)
	if err != nil {
		return err
	}
	slog.Default().Info("commit", "workspaceId", workspaceId, "projectId", projectId, "worktree", request.Worktree)
	return s.gitClient.Commit(dir, request.Message)
}

func (s *Service) ProjectPush(ctx context.Context, workspaceId uuid.UUID, projectId uuid.UUID, request PushRequest) error {
	dir, token, err := s.projectWriteDir(ctx, workspaceId, projectId, request.Worktree)
	if err != nil {
		return err
	}
	slog.Default().Info("push", "workspaceId", workspaceId, "projectId", projectId, "branch", request.Branch, "worktree", request.Worktree)
	return s.gitClient.Push(token, dir, request.Branch)
}

func (s *Service) ProjectFetch(ctx context.Context, workspaceId uuid.UUID, projectId uuid.UUID, request WorktreeRequest) error {
	dir, token, err := s.projectWriteDir(ctx, workspaceId, projectId, request.Worktree)
	if err != nil {
		return err
	}
	slog.Default().Info("fetch", "workspaceId", workspaceId, "projectId", projectId, "worktree", request.Worktree)
	return s.gitClient.Fetch(token, dir)
}

func (s *Service) ProjectPullRebase(ctx context.Context, workspaceId uuid.UUID, projectId uuid.UUID, request WorktreeRequest) error {
	dir, token, err := s.projectWriteDir(ctx, workspaceId, projectId, request.Worktree)
	if err != nil {
		return err
	}
	slog.Default().Info("pull rebase", "workspaceId", workspaceId, "projectId", projectId, "worktree", request.Worktree)
	return s.gitClient.PullRebase(token, dir)
}

func (s *Service) projectWriteDir(ctx context.Context, workspaceId uuid.UUID, projectId uuid.UUID, worktree string) (string, gitlab.Token, error) {
	workspace, project, err := s.repo.ProjectByIdForWrite(ctx, workspaceId, projectId)
	if err != nil {
		return "", gitlab.Token{}, err
	}
	dir, _, err := s.worktreeDir(workspace, project, worktree)
	if err != nil {
		return "", gitlab.Token{}, err
	}
	token, err := s.tokenProvider.TokenFor(ctx)
	if err != nil {
		return "", gitlab.Token{}, Forbidden
	}
	return dir, token, nil
}

func (s *Service) ProjectCommitPush(ctx context.Context, workspaceId uuid.UUID, projectId uuid.UUID, request CommitRequest) error {
	workspace, project, err := s.repo.ProjectByIdForWrite(ctx, workspaceId, projectId)
	if err != nil {
		return err
	}
	token, err := s.tokenProvider.TokenFor(ctx)
	if err != nil {
		return Forbidden
	}
	slog.Default().Info("commit push", "workspaceId", workspaceId, "projectId", projectId)
	return s.gitClient.CommitAndPush(token, path.Join(workspace.WorkspaceDir(), project.Path), request.Message, "HEAD")
}

// upstreamRef bestimmt den Remote-Ref, gegen den lokale Aenderungen gemessen
// werden: der Work-Branch (falls gesetzt und remote vorhanden), sonst der
// Source-Branch.
func upstreamRef(dir string, project Project) string {
	candidates := make([]string, 0, 2)
	if project.WorkBranch != "" {
		candidates = append(candidates, "origin/"+project.WorkBranch)
	}
	if project.Branch != "" {
		candidates = append(candidates, "origin/"+project.Branch)
	}
	for _, ref := range candidates {
		if gitRefExists(dir, ref) {
			return ref
		}
	}
	if len(candidates) > 0 {
		return candidates[0]
	}
	return "HEAD"
}

func gitRefExists(dir string, ref string) bool {
	if !isGitRepo(dir) {
		return false
	}
	cmd := exec.Command("git", "-C", dir, "rev-parse", "--verify", "--quiet", ref)
	return cmd.Run() == nil
}

// isGitRepo akzeptiert .git als Verzeichnis (Haupt-Worktree) und als Datei
// (gitdir-Verweis in geklinkten Worktrees).
func isGitRepo(dir string) bool {
	_, err := os.Stat(path.Join(dir, ".git"))
	return err == nil
}

func hasGitChanges(dir string) bool {
	if !isGitRepo(dir) {
		return false
	}
	cmd := exec.Command("git", "-C", dir, "status", "--porcelain")
	output, err := cmd.Output()
	if err != nil {
		slog.Warn("failed to check git status", "dir", dir, "error", err)
		return false
	}
	return len(strings.TrimSpace(string(output))) > 0
}

func currentBranch(dir string) string {
	if !isGitRepo(dir) {
		return ""
	}

	cmd := exec.Command("git", "-C", dir, "rev-parse", "--abbrev-ref", "HEAD")
	output, err := cmd.Output()
	if err != nil {
		slog.Warn("failed to get current branch", "dir", dir, "error", err)
		return ""
	}

	return strings.TrimSpace(string(output))

}

func currentUpstream(dir string) string {
	if !isGitRepo(dir) {
		return ""
	}
	cmd := exec.Command("git", "-C", dir, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
	output, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}

func (s *Service) CreateVscodeWorkload(ctx context.Context, workspace *Workspace) error {
	if owner, ok := auth.Owner(ctx); !ok || !workspace.HasOwner(owner) {
		return Forbidden
	}
	if err := workspace.CreateVscodeWorkload(); err != nil {
		return err
	}
	return s.repo.Save(ctx, workspace)
}
