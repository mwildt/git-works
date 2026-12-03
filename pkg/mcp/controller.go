package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"

	"gtihub.com/mwildt/git-works/pkg/auth"
	"gtihub.com/mwildt/git-works/pkg/git"
	"gtihub.com/mwildt/git-works/pkg/gitlab"
	workspaces "gtihub.com/mwildt/git-works/pkg/workspace"
	"gtihub.com/mwildt/git-works/pkg/workspace/domain"
)

type workspaceContextKey struct{}

// Controller stellt den git-works MCP-Endpunkt (POST /api/mcp) bereit.
// Authentifizierung erfolgt per "Authorization: Bearer <workload-key>"; der
// Key identifiziert den OpenCode-Workload, darueber wird die aktive Session
// des Nutzers (und damit das serverseitige GitLab-Token) aufgeloest. So
// benoetigt opencode keine Git-Credentials.
type Controller struct {
	repo           *workspaces.Repository
	keys           *workspaces.WorkloadKeyView
	sessionManager *auth.Manager
	tokenProvider  *gitlab.TokenProvider
	gitClient      *git.Git
	server         *Server
}

func NewController(
	repo *workspaces.Repository,
	keys *workspaces.WorkloadKeyView,
	sessionManager *auth.Manager,
	tokenProvider *gitlab.TokenProvider,
	gitClient *git.Git,
) *Controller {
	c := &Controller{
		repo:           repo,
		keys:           keys,
		sessionManager: sessionManager,
		tokenProvider:  tokenProvider,
		gitClient:      gitClient,
	}
	c.server = NewServer(Tool{
		Name: "git-fetch",
		Description: "Lädt neue Änderungen vom Git-Remote in das lokale Repository des Workspaces " +
			"(git fetch, ohne Merge). Die Authentifizierung am Remote übernimmt git-works serverseitig " +
			"mit dem Token der aktiven Session.",
		InputSchema: json.RawMessage(`{
			"type": "object",
			"properties": {
				"path": {"type": "string", "description": "Relativer Pfad des Projekts innerhalb des Workspaces (Default: \".\")"},
				"remote": {"type": "string", "description": "Name des Remotes (Default: \"origin\")"},
				"branch": {"type": "string", "description": "Optionaler Branch; ohne Angabe werden alle Refs des Remotes gefetcht"}
			}
		}`),
		Handler: c.gitFetch,
	})
	return c
}

func (c *Controller) SetUp(mux *http.ServeMux) {
	mux.Handle("POST /api/mcp", http.HandlerFunc(c.handle))
}

func (c *Controller) handle(w http.ResponseWriter, r *http.Request) {
	key := bearerToken(r)
	if key == "" {
		http.Error(w, "missing bearer token", http.StatusUnauthorized)
		return
	}
	ref, ok := c.keys.Lookup(key)
	if !ok {
		http.Error(w, "invalid workload key", http.StatusUnauthorized)
		return
	}
	session, ok := c.sessionManager.SessionByActiveWorkload(ref.WorkloadId)
	if !ok {
		http.Error(w, "no active session for workload", http.StatusUnauthorized)
		return
	}
	ctx := auth.WithSession(r.Context(), session)
	workspace, err := c.repo.LoadById(ctx, ref.WorkspaceId)
	if err != nil {
		http.Error(w, "workspace not found", http.StatusForbidden)
		return
	}
	ctx = context.WithValue(ctx, workspaceContextKey{}, workspace)
	c.server.ServeHTTP(w, r.WithContext(ctx))
}

func bearerToken(r *http.Request) string {
	header := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(header, prefix))
}

type gitFetchArgs struct {
	Path   string `json:"path"`
	Remote string `json:"remote"`
	Branch string `json:"branch"`
}

func (c *Controller) gitFetch(ctx context.Context, raw json.RawMessage) ToolResult {
	var args gitFetchArgs
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return ErrorResult("ungültige Argumente: " + err.Error())
		}
	}
	workspace, ok := ctx.Value(workspaceContextKey{}).(*workspaces.Workspace)
	if !ok || workspace == nil {
		return ErrorResult("kein Workspace im Kontext")
	}
	base := workspace.WorkspaceDir()
	dir := filepath.Join(base, args.Path)
	if !domain.IsSubPath(base, dir) {
		return ErrorResult("path liegt außerhalb des Workspaces: " + args.Path)
	}
	token, err := c.tokenProvider.TokenFor(ctx)
	if err != nil {
		return ErrorResult("kein GitLab-Token verfügbar: " + err.Error())
	}
	output, err := c.gitClient.Fetch(token, dir, args.Remote, args.Branch)
	if err != nil {
		return ErrorResult(err.Error())
	}
	if output == "" {
		output = "ok"
	}
	return TextResult("git fetch erfolgreich: " + output)
}
