package workspace

import (
	"context"
	"log/slog"
	"os"

	"gtihub.com/mwildt/git-works/pkg/events"
)

type WorkloadInitializer struct {
	repo *Repository
}

func NewWorkloadInitializer(repo *Repository) *WorkloadInitializer {
	return &WorkloadInitializer{repo}
}

func (wi *WorkloadInitializer) Handle(ctx context.Context, envelope events.Envelope) error {
	if envelope.IsReplay() {
		return nil
	}
	switch envelope.Event().(type) {
	case *WorkspaceCreated:
		if workspace, err := wi.repo.LoadById(ctx, envelope.AggregateId()); err == nil {
			if err := os.MkdirAll(workspace.WorkspaceDir(), os.ModePerm); err != nil {
				slog.Default().Error("failed to create workspace directory", "error", err)
				return err
			}
			if err := workspace.CreateOpencodeWorkload(); err != nil {
				return err
			} else if err = workspace.CreateVscodeWorkload(); err != nil {
				return err
			} else if err = wi.repo.Save(ctx, workspace); err != nil {
				return err
			}

		}
	}
	return nil
}
