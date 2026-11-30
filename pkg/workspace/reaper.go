package workspace

import (
	"context"
	"log/slog"
	"time"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/config"
	"gtihub.com/mwildt/git-works/pkg/runtime"
)

// IdleTimeout liefert das konfigurierte Idle-Timeout fuer Workloads
// (WORKLOAD_IDLE_TIMEOUT, Default 90 Minuten) an einer zentralen Stelle.
func IdleTimeout() time.Duration {
	return config.GetEnvDuration("WORKLOAD_IDLE_TIMEOUT", 90*time.Minute)
}

type IdleSource struct {
	Activities func() []runtime.WorkloadActivity
	Stop       func(ctx context.Context, workloadId uuid.UUID) error
	Remove     func(workloadId uuid.UUID)
}

type WorkloadReaper struct {
	timeout  time.Duration
	interval time.Duration
	sources  []IdleSource
	now      func() time.Time
}

func NewWorkloadReaper(timeout time.Duration, interval time.Duration, sources ...IdleSource) *WorkloadReaper {
	return &WorkloadReaper{
		timeout:  timeout,
		interval: interval,
		sources:  sources,
		now:      time.Now,
	}
}

func (r *WorkloadReaper) Run(ctx context.Context) {
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.Check(ctx)
		}
	}
}

func (r *WorkloadReaper) Check(ctx context.Context) {
	now := r.now()
	for _, source := range r.sources {
		for _, activity := range source.Activities() {
			if now.Sub(activity.LastActivity) <= r.timeout {
				continue
			}
			slog.Default().Info("stop idle workload", "workloadId", activity.WorkloadId, "lastActivity", activity.LastActivity, "timeout", r.timeout)
			if err := source.Stop(ctx, activity.WorkloadId); err != nil {
				slog.Default().Error("unable to stop idle workload", "workloadId", activity.WorkloadId, "error", err)
				continue
			}
			source.Remove(activity.WorkloadId)
		}
	}
}
