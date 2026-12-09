package engine

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/actions"
)

func newGitLabTestEngine(t *testing.T, token string, handler http.HandlerFunc) *GitLabEngine {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	actionsYml := `
requests:
  "workload.sync":
    method: POST
    url: "` + server.URL + `"
    headers:
      X-Custom: "{{.config_gitlab_token}}"
  "opencode.health":
    method: GET
    url: "` + server.URL + `"
    headers:
      X-Custom: "{{.config_gitlab_token}}"
`
	actionsFile := filepath.Join(t.TempDir(), "actions.yml")
	if err := os.WriteFile(actionsFile, []byte(actionsYml), 0o600); err != nil {
		t.Fatal(err)
	}
	client, err := actions.NewHttpActions(actionsFile)
	if err != nil {
		t.Fatal(err)
	}
	return NewGitLabEngine(client, token)
}

func TestGitLabEngineInjectsTokenOnList(t *testing.T) {
	var gotHeader string
	eng := newGitLabTestEngine(t, "secret-token", func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get("X-Custom")
		w.WriteHeader(http.StatusOK)
	})
	if err := eng.List(context.Background(), func([]Workload) {}); err != nil {
		t.Fatal(err)
	}
	if gotHeader != "secret-token" {
		t.Fatalf("expected X-Custom header %q, got %q", "secret-token", gotHeader)
	}
}

func TestGitLabEngineInjectsTokenOnHealth(t *testing.T) {
	var gotHeader string
	eng := newGitLabTestEngine(t, "secret-token", func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get("X-Custom")
		w.WriteHeader(http.StatusOK)
	})
	workload := Workload{
		Id:          uuid.New(),
		WorkspaceId: uuid.New(),
		Type:        "opencode",
		Params:      map[string]string{},
	}
	healthy, err := eng.Health(context.Background(), workload)
	if err != nil {
		t.Fatal(err)
	}
	if !healthy {
		t.Fatal("expected healthy")
	}
	if gotHeader != "secret-token" {
		t.Fatalf("expected X-Custom header %q, got %q", "secret-token", gotHeader)
	}
}
