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
	if !strings.Contains(string(body), `src="/static/testv1/index.js"`) {
		t.Errorf("GET / body does not contain versioned script URL:\n%s", body)
	}

	get := func(path string) (string, int) {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, resp.Body)
		return resp.Header.Get("Cache-Control"), resp.StatusCode
	}

	if cc, code := get("/static/testv1/index.js"); code != 200 || cc != "public, max-age=31536000, immutable" {
		t.Errorf("versioned asset: code=%d Cache-Control=%q, want 200 + immutable", code, cc)
	}
	if cc, code := get("/static/testv1/components/app.js"); code != 200 || cc != "public, max-age=31536000, immutable" {
		t.Errorf("versioned module: code=%d Cache-Control=%q, want 200 + immutable", code, cc)
	}
	if cc, code := get("/static/stale/index.js"); code != 200 || cc != "no-cache" {
		t.Errorf("stale version: code=%d Cache-Control=%q, want 200 + no-cache", code, cc)
	}
	if cc, code := get("/static/index.js"); code != 200 || cc != "no-cache" {
		t.Errorf("unversioned asset: code=%d Cache-Control=%q, want 200 + no-cache", code, cc)
	}
}
