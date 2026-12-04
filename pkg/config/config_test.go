package config

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func resetAndPointTo(t *testing.T, content string) string {
	t.Helper()
	once = sync.Once{}
	fileValues = nil
	loadErr = nil
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	if content != "" {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("CONFIG_FILE", path)
	return path
}

func TestDefaultWhenNoFileNoEnv(t *testing.T) {
	resetAndPointTo(t, "")
	if got := GetEnv("UNBEKANNT", "fallback"); got != "fallback" {
		t.Fatalf("GetEnv = %q, want %q", got, "fallback")
	}
	if got := GetEnvInt("UNBEKANNT_PORT", 9000); got != 9000 {
		t.Fatalf("GetEnvInt = %d, want 9000", got)
	}
	if got := GetEnvDuration("UNBEKANNT_TIMEOUT", time.Minute); got != time.Minute {
		t.Fatalf("GetEnvDuration = %v, want 1m0s", got)
	}
}

func TestFileValueUsedWhenEnvUnset(t *testing.T) {
	resetAndPointTo(t, "SERVER_ADDRESS: \"0.0.0.0:9999\"\nWORKSPACE_START_PORT: 9100\nWORKLOAD_IDLE_TIMEOUT: 45m\n")
	if got := GetEnv("SERVER_ADDRESS", "0.0.0.0:8080"); got != "0.0.0.0:9999" {
		t.Fatalf("GetEnv = %q, want config-file value", got)
	}
	if got := GetEnvInt("WORKSPACE_START_PORT", 9000); got != 9100 {
		t.Fatalf("GetEnvInt = %d, want 9100", got)
	}
	if got := GetEnvDuration("WORKLOAD_IDLE_TIMEOUT", 90*time.Minute); got != 45*time.Minute {
		t.Fatalf("GetEnvDuration = %v, want 45m", got)
	}
}

func TestEnvTakesPrecedenceOverFile(t *testing.T) {
	resetAndPointTo(t, "SERVER_ADDRESS: \"0.0.0.0:9999\"\nWORKSPACE_START_PORT: 9100\n")
	t.Setenv("SERVER_ADDRESS", "127.0.0.1:1234")
	if got := GetEnv("SERVER_ADDRESS", "0.0.0.0:8080"); got != "127.0.0.1:1234" {
		t.Fatalf("GetEnv = %q, want env value", got)
	}
	if got := GetEnvInt("WORKSPACE_START_PORT", 9000); got != 9100 {
		t.Fatalf("GetEnvInt = %d, want config-file value 9100 (env unset)", got)
	}
}

func TestEmptyEnvFallsBackToFile(t *testing.T) {
	resetAndPointTo(t, "SERVER_ADDRESS: \"0.0.0.0:9999\"\n")
	t.Setenv("SERVER_ADDRESS", "")
	if got := GetEnv("SERVER_ADDRESS", "0.0.0.0:8080"); got != "0.0.0.0:9999" {
		t.Fatalf("GetEnv = %q, want config-file value for empty env", got)
	}
}

func TestExpansionInEnvValue(t *testing.T) {
	resetAndPointTo(t, "")
	t.Setenv("PUBLIC_BASE_URL", "https://works.example.com")
	t.Setenv("OIDC_REDIRECT_URI", "${PUBLIC_BASE_URL}/api/auth/oidc/callback")
	want := "https://works.example.com/api/auth/oidc/callback"
	if got := GetEnv("OIDC_REDIRECT_URI", ""); got != want {
		t.Fatalf("GetEnv = %q, want %q", got, want)
	}
}

func TestExpansionInFileValueFromEnv(t *testing.T) {
	resetAndPointTo(t, "OIDC_REDIRECT_URI: \"${PUBLIC_BASE_URL}/api/auth/oidc/callback\"\n")
	t.Setenv("PUBLIC_BASE_URL", "https://works.example.com")
	want := "https://works.example.com/api/auth/oidc/callback"
	if got := GetEnv("OIDC_REDIRECT_URI", ""); got != want {
		t.Fatalf("GetEnv = %q, want %q", got, want)
	}
}

func TestExpansionInFileValueFromFileValue(t *testing.T) {
	resetAndPointTo(t, "PUBLIC_BASE_URL: \"https://works.example.com\"\nOIDC_REDIRECT_URI: \"$PUBLIC_BASE_URL/api/auth/oidc/callback\"\n")
	want := "https://works.example.com/api/auth/oidc/callback"
	if got := GetEnv("OIDC_REDIRECT_URI", ""); got != want {
		t.Fatalf("GetEnv = %q, want %q", got, want)
	}
}

func TestExpansionEnvWinsOverFileInLookup(t *testing.T) {
	resetAndPointTo(t, "BASE: \"from-file\"\nCOMBINED: \"${BASE}-suffix\"\n")
	t.Setenv("BASE", "from-env")
	if got := GetEnv("COMBINED", ""); got != "from-env-suffix" {
		t.Fatalf("GetEnv = %q, want %q", got, "from-env-suffix")
	}
}

func TestUnknownVariableExpandsToEmpty(t *testing.T) {
	resetAndPointTo(t, "")
	t.Setenv("X", "a${DEFINITIV_NICHT_GESETZT}b")
	if got := GetEnv("X", ""); got != "ab" {
		t.Fatalf("GetEnv = %q, want %q", got, "ab")
	}
}

func TestInvalidYamlReturnsLoadError(t *testing.T) {
	path := resetAndPointTo(t, "SERVER_ADDRESS: [ungeschlossen\n")
	if err := LoadError(); err == nil {
		t.Fatalf("LoadError() = nil, want parse error for %s", path)
	}
	if got := GetEnv("SERVER_ADDRESS", "0.0.0.0:8080"); got != "0.0.0.0:8080" {
		t.Fatalf("GetEnv = %q, want default despite broken file", got)
	}
}

func TestBoolFromFile(t *testing.T) {
	resetAndPointTo(t, "SOME_FLAG: true\n")
	if got := GetEnvBool("SOME_FLAG", false); !got {
		t.Fatalf("GetEnvBool = false, want true from file")
	}
}
