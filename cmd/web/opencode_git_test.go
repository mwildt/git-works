package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/auth"
)

func opencodeGitRequest(handler http.Handler, sessionId, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if sessionId != "" {
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: sessionId})
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestOpencodeContext(t *testing.T) {
	sessions := auth.NewSessionManager()
	session, err := sessions.CreateSession("alice", auth.AuthMethodToken)
	if err != nil {
		t.Fatal(err)
	}
	workspaceId := uuid.New()
	workloadId := uuid.New()
	if err := sessions.ActivateWorkspace(session.Id, auth.WorkloadReference{WorkspaceId: workspaceId, WorkloadId: workloadId}); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	registerOpencodeGitRoutes(mux, http.NotFoundHandler(), sessions, t.TempDir())
	rec := opencodeGitRequest(mux, session.Id, "/.git-works/context")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var body struct {
		WorkspaceId uuid.UUID `json:"workspaceId"`
		WorkloadId  uuid.UUID `json:"workloadId"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.WorkspaceId != workspaceId || body.WorkloadId != workloadId {
		t.Fatalf("context = %+v, want workspace %s and workload %s", body, workspaceId, workloadId)
	}
}

func TestOpencodeContextRequiresAuthenticationAndActiveWorkload(t *testing.T) {
	sessions := auth.NewSessionManager()
	session, err := sessions.CreateSession("alice", auth.AuthMethodToken)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	registerOpencodeGitRoutes(mux, http.NotFoundHandler(), sessions, t.TempDir())

	if rec := opencodeGitRequest(mux, "", "/.git-works/context"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if rec := opencodeGitRequest(mux, session.Id, "/.git-works/context"); rec.Code != http.StatusConflict {
		t.Fatalf("inactive status = %d, want %d", rec.Code, http.StatusConflict)
	}
}

func TestOpencodeAPIPrefixStripsOnlyGitWorksPrefix(t *testing.T) {
	sessions := auth.NewSessionManager()
	session, err := sessions.CreateSession("alice", auth.AuthMethodToken)
	if err != nil {
		t.Fatal(err)
	}
	called := false
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.URL.Path != "/api/workspace/123" {
			t.Errorf("forwarded path = %q, want /api/workspace/123", r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux := http.NewServeMux()
	registerOpencodeGitRoutes(mux, api, sessions, t.TempDir())

	rec := opencodeGitRequest(mux, session.Id, "/.git-works/api/workspace/123")
	if rec.Code != http.StatusNoContent || !called {
		t.Fatalf("status = %d, called = %v, want 204 and true", rec.Code, called)
	}

	called = false
	if rec := opencodeGitRequest(mux, "", "/.git-works/api/workspace/123"); rec.Code != http.StatusUnauthorized || called {
		t.Fatalf("unauthenticated status = %d, called = %v", rec.Code, called)
	}
	if rec := opencodeGitRequest(mux, session.Id, "/api/workspace/123"); rec.Code != http.StatusNotFound {
		t.Fatalf("unprefixed path status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestOpencodeUIServesSharedGitDialog(t *testing.T) {
	sessions := auth.NewSessionManager()
	session, err := sessions.CreateSession("alice", auth.AuthMethodToken)
	if err != nil {
		t.Fatal(err)
	}
	uiDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(uiDir, "components"), 0o755); err != nil {
		t.Fatal(err)
	}
	const component = "export const gitDialog = true;\n"
	if err := os.WriteFile(filepath.Join(uiDir, "components", "project-git.js"), []byte(component), 0o644); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	registerOpencodeGitRoutes(mux, http.NotFoundHandler(), sessions, uiDir)

	rec := opencodeGitRequest(mux, session.Id, "/.git-works/ui/components/project-git.js")
	if rec.Code != http.StatusOK || rec.Body.String() != component {
		t.Fatalf("status = %d, body = %q", rec.Code, rec.Body.String())
	}
	if rec := opencodeGitRequest(mux, "", "/.git-works/ui/components/project-git.js"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}
