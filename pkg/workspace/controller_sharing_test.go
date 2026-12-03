package workspace

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// TestWorkspaceSharing prueft den kompletten Sharing-Flow ueber die HTTP-API:
// alice (Owner) fuegt mallory als weiteren Owner hinzu; mallory erhaelt danach
// Lese- und Schreibzugriff auf die Workspace.
func TestWorkspaceSharing(t *testing.T) {
	fx := newForeignAccessFixture(t)

	ws := fx.workspaceId.String()
	oc := fx.opencodeId.String()

	t.Run("mallory has no access before sharing", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s", ws)
		assertDenied(t, http.MethodGet, target, fx.request(fx.mallory.Id, http.MethodGet, target, nil))

		rec := fx.request(fx.mallory.Id, http.MethodGet, "/api/workspace", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("unexpected status %d", rec.Code)
		}
		if strings.Contains(rec.Body.String(), ws) {
			t.Errorf("mallory's workspace list must not contain %s before sharing", ws)
		}
	})

	t.Run("mallory cannot add owners to a foreign workspace", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/owner", ws)
		rec := fx.request(fx.mallory.Id, http.MethodPost, target, map[string]string{"owner": "mallory"})
		assertDenied(t, http.MethodPost, target, rec)
	})

	t.Run("alice adds mallory as owner", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/owner", ws)
		rec := fx.request(fx.alice.Id, http.MethodPost, target, map[string]string{"owner": "mallory"})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("adding the same owner twice fails", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/owner", ws)
		rec := fx.request(fx.alice.Id, http.MethodPost, target, map[string]string{"owner": "mallory"})
		if rec.Code == http.StatusCreated || rec.Code == http.StatusOK || rec.Code == http.StatusAccepted {
			t.Fatalf("duplicate owner add should fail, got %d", rec.Code)
		}
	})

	t.Run("mallory can now read the workspace", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s", ws)
		rec := fx.request(fx.mallory.Id, http.MethodGet, target, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 after sharing, got %d: %s", rec.Code, rec.Body.String())
		}
		var response WorkspaceResponse
		if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
			t.Fatal(err)
		}
		if response.Id != fx.workspaceId {
			t.Errorf("expected workspace id %s, got %s", fx.workspaceId, response.Id)
		}
		found := false
		for _, o := range response.Owners {
			if o == "mallory" {
				found = true
			}
		}
		if !found {
			t.Errorf("expected mallory in owners %v", response.Owners)
		}
	})

	t.Run("shared workspace appears in mallory's list", func(t *testing.T) {
		rec := fx.request(fx.mallory.Id, http.MethodGet, "/api/workspace", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("unexpected status %d", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), ws) {
			t.Errorf("mallory's workspace list should contain %s after sharing, body: %s", ws, rec.Body.String())
		}
	})

	t.Run("mallory can access workloads of the shared workspace", func(t *testing.T) {
		target := fmt.Sprintf("/api/workspace/%s/workload/%s/status", ws, oc)
		rec := fx.request(fx.mallory.Id, http.MethodGet, target, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for workload status, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}
