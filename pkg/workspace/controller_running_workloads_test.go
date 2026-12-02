package workspace

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestRunningWorkloadsCount(t *testing.T) {
	fx := newForeignAccessFixture(t)

	t.Run("counts running workloads of the current user", func(t *testing.T) {
		rec := fx.request(fx.alice.Id, http.MethodGet, "/api/workload/running", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("unexpected status %d: %s", rec.Code, rec.Body.String())
		}
		var body RunningWorkloadsResponse
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		// fixture: alice's opencode and vscode workloads are both "up"
		if body.Count != 2 {
			t.Fatalf("expected 2 running workloads for alice, got %d", body.Count)
		}
	})

	t.Run("other user sees zero running workloads", func(t *testing.T) {
		rec := fx.request(fx.mallory.Id, http.MethodGet, "/api/workload/running", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("unexpected status %d: %s", rec.Code, rec.Body.String())
		}
		var body RunningWorkloadsResponse
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Count != 0 {
			t.Fatalf("expected 0 running workloads for mallory, got %d", body.Count)
		}
	})

	t.Run("unauthenticated request is rejected", func(t *testing.T) {
		rec := fx.request("", http.MethodGet, "/api/workload/running", nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})
}
