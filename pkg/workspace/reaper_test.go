package workspace

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/runtime"
)

func TestWorkloadReaperStopsIdleWorkloads(t *testing.T) {
	now := time.Now()
	idleId := uuid.New()
	freshId := uuid.New()

	stopped := map[uuid.UUID]bool{}
	removed := map[uuid.UUID]bool{}

	source := IdleSource{
		Activities: func() []runtime.WorkloadActivity {
			return []runtime.WorkloadActivity{
				{WorkloadId: idleId, LastActivity: now.Add(-2 * time.Hour)},
				{WorkloadId: freshId, LastActivity: now.Add(-time.Minute)},
			}
		},
		Stop: func(_ context.Context, workloadId uuid.UUID) error {
			stopped[workloadId] = true
			return nil
		},
		Remove: func(workloadId uuid.UUID) {
			removed[workloadId] = true
		},
	}

	reaper := NewWorkloadReaper(90*time.Minute, time.Minute, source)
	reaper.now = func() time.Time { return now }

	reaper.Check(context.Background())

	if !stopped[idleId] {
		t.Error("expected idle workload to be stopped")
	}
	if !removed[idleId] {
		t.Error("expected idle workload to be removed after stop")
	}
	if stopped[freshId] {
		t.Error("expected fresh workload to keep running")
	}
	if removed[freshId] {
		t.Error("expected fresh workload to stay in source")
	}
}

func TestWorkloadReaperKeepsWorkloadWhenStopFails(t *testing.T) {
	now := time.Now()
	idleId := uuid.New()
	removed := false

	source := IdleSource{
		Activities: func() []runtime.WorkloadActivity {
			return []runtime.WorkloadActivity{{WorkloadId: idleId, LastActivity: now.Add(-2 * time.Hour)}}
		},
		Stop: func(_ context.Context, _ uuid.UUID) error {
			return errors.New("stop failed")
		},
		Remove: func(_ uuid.UUID) {
			removed = true
		},
	}

	reaper := NewWorkloadReaper(90*time.Minute, time.Minute, source)
	reaper.now = func() time.Time { return now }

	reaper.Check(context.Background())

	if removed {
		t.Error("expected workload to stay in source when stop fails")
	}
}

func TestWorkloadReaperBoundary(t *testing.T) {
	now := time.Now()
	boundaryId := uuid.New()
	stopped := false

	source := IdleSource{
		Activities: func() []runtime.WorkloadActivity {
			return []runtime.WorkloadActivity{{WorkloadId: boundaryId, LastActivity: now.Add(-90 * time.Minute)}}
		},
		Stop: func(_ context.Context, _ uuid.UUID) error {
			stopped = true
			return nil
		},
		Remove: func(_ uuid.UUID) {},
	}

	reaper := NewWorkloadReaper(90*time.Minute, time.Minute, source)
	reaper.now = func() time.Time { return now }

	reaper.Check(context.Background())

	if stopped {
		t.Error("expected workload at exactly the timeout to keep running")
	}
}
