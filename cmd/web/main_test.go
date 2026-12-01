package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAssetVersionFromEnv(t *testing.T) {
	t.Setenv("APP_VERSION", "abc1234")
	if got := assetVersion(); got != "abc1234" {
		t.Fatalf("assetVersion() = %q, want %q", got, "abc1234")
	}
}

func TestAssetVersionFromGit(t *testing.T) {
	t.Setenv("APP_VERSION", "")
	got := assetVersion()
	if got == "" || got == "dev" {
		t.Skipf("no git commit available in test environment, got %q", got)
	}
}

func TestWebUIRoutes(t *testing.T) {
	t.Chdir("../..")
	mux := http.NewServeMux()
	registerWebUIRoutes(mux, "testv1")
	srv := httptest.NewServer(mux)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if cc := resp.Header.Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("GET / Cache-Control = %q, want no-cache", cc)
	}
	if !strings.Contains(string(body), `src="/static/index.js?v=testv1"`) {
		t.Errorf("GET / body does not contain versioned script URL:\n%s", body)
	}

	resp, err = http.Get(srv.URL + "/static/index.js?v=testv1")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	t.Logf("status %d for versioned asset", resp.StatusCode)
	if cc := resp.Header.Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Errorf("GET /static/index.js?v=testv1 Cache-Control = %q, want immutable", cc)
	}

	resp, err = http.Get(srv.URL + "/static/index.js")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if cc := resp.Header.Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("GET /static/index.js Cache-Control = %q, want no-cache", cc)
	}

	resp, err = http.Get(srv.URL + "/static/index.js?v=stale")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if cc := resp.Header.Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("GET /static/index.js?v=stale Cache-Control = %q, want no-cache", cc)
	}
}
