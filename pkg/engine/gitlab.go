package engine

import (
	"context"
	"errors"
	"fmt"

	"gtihub.com/mwildt/git-works/pkg/actions"
)

// GitLabEngine implementiert Engine ueber die bestehenden HTTP-Aktionen
// (GitLab-CI-Pipelines), das bisherige Verhalten bleibt unveraendert.
type GitLabEngine struct {
	actions *actions.Client
	token   string
}

func NewGitLabEngine(actionsClient *actions.Client, token string) *GitLabEngine {
	return &GitLabEngine{actions: actionsClient, token: token}
}

func actionNames(workloadType string) (start, stop, health string, err error) {
	switch workloadType {
	case "opencode":
		return "opencode.start", "opencode.stop", "opencode.health", nil
	case "vscode":
		return "VSCODE_START", "VSCODE_STOP", "VSCODE_HEALTH", nil
	}
	return "", "", "", fmt.Errorf("unknown workload type %q", workloadType)
}

func (e *GitLabEngine) withToken(params map[string]string) map[string]string {
	merged := make(map[string]string, len(params)+1)
	for k, v := range params {
		merged[k] = v
	}
	merged["config_gitlab_token"] = e.token
	return merged
}

func (e *GitLabEngine) send(ctx context.Context, action string, params map[string]string) error {
	res, err := e.actions.Send(ctx, action, e.withToken(params))
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		return errors.New(res.Status)
	}
	return nil
}

func (e *GitLabEngine) Start(ctx context.Context, workload Workload) error {
	start, _, _, err := actionNames(workload.Type)
	if err != nil {
		return err
	}
	return e.send(ctx, start, workload.Params)
}

func (e *GitLabEngine) Stop(ctx context.Context, workload Workload) error {
	_, stop, _, err := actionNames(workload.Type)
	if err != nil {
		return err
	}
	return e.send(ctx, stop, workload.Params)
}

func (e *GitLabEngine) Health(ctx context.Context, workload Workload) (bool, error) {
	_, _, health, err := actionNames(workload.Type)
	if err != nil {
		return false, err
	}
	res, err := e.actions.Send(ctx, health, e.withToken(workload.Params))
	if err != nil {
		return false, err
	}
	return res.StatusCode == 200, nil
}

// List stoesst die workload.sync-Pipeline an. Das Ergebnis kommt asynchron
// ueber den HTTP-Callback (POST /api/workload/state) zurueck und wird dort
// serverseitig abgeglichen, daher wird onListed hier nicht aufgerufen.
func (e *GitLabEngine) List(ctx context.Context, onListed func([]Workload)) error {
	return e.send(ctx, "workload.sync", nil)
}
