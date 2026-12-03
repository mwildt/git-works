package workspace

import (
	"testing"
	"time"
)

func TestRelPathWithin(t *testing.T) {
	base := "/data/ws-id/workspace"
	cases := []struct {
		target string
		want   string
	}{
		{"/data/ws-id/workspace", "."},
		{"/data/ws-id/workspace/proj", "proj"},
		{"/data/ws-id/workspace/proj/sub", "proj/sub"},
		{"/data/ws-id/other", "/data/ws-id/other"},
		{"/workspace/ohrenpirat1/test-wt-01", "/workspace/ohrenpirat1/test-wt-01"},
	}
	for _, c := range cases {
		if got := relPathWithin(base, c.target); got != c.want {
			t.Errorf("relPathWithin(%q, %q) = %q, want %q", base, c.target, got, c.want)
		}
	}
}

func TestWithIdleTimeout(t *testing.T) {
	t.Setenv("WORKLOAD_IDLE_TIMEOUT", "90m")

	t.Run("remaining time is reported", func(t *testing.T) {
		status := withIdleTimeout(WorkloadState{State: "up"}, time.Now().Add(-30*time.Minute))
		if status.IdleTimeoutSeconds != 5400 {
			t.Errorf("expected idle timeout 5400s, got %d", status.IdleTimeoutSeconds)
		}
		if status.IdleRemainingSeconds < 3540 || status.IdleRemainingSeconds > 3600 {
			t.Errorf("expected remaining around 3600s, got %d", status.IdleRemainingSeconds)
		}
	})

	t.Run("expired workload clamps to zero", func(t *testing.T) {
		status := withIdleTimeout(WorkloadState{State: "up"}, time.Now().Add(-2*time.Hour))
		if status.IdleRemainingSeconds != 0 {
			t.Errorf("expected remaining 0, got %d", status.IdleRemainingSeconds)
		}
		if status.IdleTimeoutSeconds != 5400 {
			t.Errorf("expected idle timeout 5400s, got %d", status.IdleTimeoutSeconds)
		}
	})

	t.Run("unknown activity leaves fields empty", func(t *testing.T) {
		status := withIdleTimeout(WorkloadState{State: "absent"}, time.Time{})
		if status.IdleTimeoutSeconds != 0 || status.IdleRemainingSeconds != 0 {
			t.Errorf("expected no idle fields, got timeout=%d remaining=%d", status.IdleTimeoutSeconds, status.IdleRemainingSeconds)
		}
	})
}
