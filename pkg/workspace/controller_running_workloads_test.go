package workspace

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runningWorkloadsCount(t *testing.T, fx *foreignAccessFixture, sessionId string) int {
	t.Helper()
	rec := fx.request(sessionId, http.MethodGet, "/api/workload/running", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", rec.Code, rec.Body.String())
	}
	var body RunningWorkloadsResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body.Count
}

func TestRunningWorkloadsCount(t *testing.T) {
	fx := newForeignAccessFixture(t)

	ws := fx.workspaceId.String()
	oc := fx.opencodeId.String()
	vs := fx.vscodeId.String()

	t.Run("initially no workload is running", func(t *testing.T) {
		if count := runningWorkloadsCount(t, fx, fx.alice.Id); count != 0 {
			t.Fatalf("expected 0 running workloads, got %d", count)
		}
	})

	t.Run("successful start is tracked via runtime event", func(t *testing.T) {
		for _, workloadId := range []string{oc, vs} {
			rec := fx.request(fx.alice.Id, http.MethodPost, fmt.Sprintf("/api/workspace/%s/workload/%s/run", ws, workloadId), nil)
			if rec.Code != http.StatusAccepted {
				t.Fatalf("run workload %s: got %d: %s", workloadId, rec.Code, rec.Body.String())
			}
		}
		if count := runningWorkloadsCount(t, fx, fx.alice.Id); count != 2 {
			t.Fatalf("expected 2 running workloads for alice, got %d", count)
		}
	})

	t.Run("successful stop is tracked via runtime event", func(t *testing.T) {
		rec := fx.request(fx.alice.Id, http.MethodPost, fmt.Sprintf("/api/workspace/%s/workload/%s/stop", ws, vs), nil)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("stop workload: got %d: %s", rec.Code, rec.Body.String())
		}
		if count := runningWorkloadsCount(t, fx, fx.alice.Id); count != 1 {
			t.Fatalf("expected 1 running workload for alice after stop, got %d", count)
		}
	})

	t.Run("other user sees zero running workloads", func(t *testing.T) {
		if count := runningWorkloadsCount(t, fx, fx.mallory.Id); count != 0 {
			t.Fatalf("expected 0 running workloads for mallory, got %d", count)
		}
	})

	t.Run("unauthenticated request is rejected", func(t *testing.T) {
		rec := fx.request("", http.MethodGet, "/api/workload/running", nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("runtime events are not persisted to the event log", func(t *testing.T) {
		logContent, err := os.ReadFile(filepath.Join(fx.dataDir, "workspace.v2.log"))
		if err != nil {
			t.Fatal(err)
		}
		for _, eventType := range []string{"workload.started", "workload.stopped"} {
			if strings.Contains(string(logContent), eventType) {
				t.Fatalf("runtime event %q must not be persisted, log contains it", eventType)
			}
		}
		if !strings.Contains(string(logContent), "opencode.created") {
			t.Fatalf("sanity check failed: persistent workload.created event missing from log")
		}
	})
}
