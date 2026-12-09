package engine

import (
	"fmt"

	"gtihub.com/mwildt/git-works/pkg/actions"
	"gtihub.com/mwildt/git-works/pkg/config"
)

// NewFromEnv waehlt die Engine ueber WORKLOAD_ENGINE (Default "gitlab").
// "podman" (Alias "socket") startet die Workloads als lokale Container
// ueber den Podman-Socket (PODMAN_SOCKET).
func NewFromEnv(actionsClient *actions.Client) (Engine, error) {
	name := config.GetEnv("WORKLOAD_ENGINE", "gitlab")
	switch name {
	case "gitlab":
		return NewGitLabEngine(actionsClient, config.GetEnv("GITLAB_TOKEN", "")), nil
	case "podman", "socket":
		return NewPodmanEngine()
	default:
		return nil, fmt.Errorf("unsupported WORKLOAD_ENGINE %q", name)
	}
}
