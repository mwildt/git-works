package gitlab

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSearchUsers(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v4/users" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("search"); got != "bob" {
			t.Errorf("expected search=bob, got %q", got)
		}
		if r.Header.Get("PRIVATE-TOKEN") != "secret" {
			t.Errorf("expected private token auth header")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]UserResponse{
			{ID: 7, Username: "bob", Name: "Bob Example", Email: "bob@example.com"},
		})
	}))
	t.Cleanup(server.Close)

	client := NewClient(server.URL)
	users, err := client.SearchUsers(Token{Value: "secret", TokenType: "PRIVATE-TOKEN"}, "bob")
	if err != nil {
		t.Fatalf("SearchUsers failed: %s", err)
	}
	if len(users) != 1 || users[0].Username != "bob" || users[0].Name != "Bob Example" {
		t.Fatalf("unexpected users: %+v", users)
	}
}
