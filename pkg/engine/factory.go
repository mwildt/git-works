package engine

import (
	"fmt"

	"gtihub.com/mwildt/git-works/pkg/actions"
	"gtihub.com/mwildt/git-works/pkg/config"
)

// NewFromEnv waehlt die Engine ueber WORKLOAD_ENGINE (Default "gitlab").
func NewFromEnv(actionsClient *actions.Client) (Engine, error) {
	name := config.GetEnv("WORKLOAD_ENGINE", "gitlab")
	switch name {
	case "gitlab":
		return NewGitLabEngine(actionsClient), nil
	default:
		return nil, fmt.Errorf("unsupported WORKLOAD_ENGINE %q", name)
	}
}
