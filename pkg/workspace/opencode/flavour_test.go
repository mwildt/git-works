package opencode

import (
	"strings"
	"testing"
)

func TestNormalizeFlavour(t *testing.T) {
	t.Run("empty defaults to node", func(t *testing.T) {
		flavour, err := NormalizeFlavour("")
		if err != nil {
			t.Fatalf("unexpected error: %s", err)
		}
		if flavour != DefaultFlavour {
			t.Errorf("expected %q, got %q", DefaultFlavour, flavour)
		}
	})

	t.Run("allowed flavour is kept", func(t *testing.T) {
		t.Setenv("OPENCODE_FLAVOURS", "node,go,python,java")
		flavour, err := NormalizeFlavour(" go ")
		if err != nil {
			t.Fatalf("unexpected error: %s", err)
		}
		if flavour != "go" {
			t.Errorf("expected go, got %q", flavour)
		}
	})

	t.Run("unknown flavour is rejected", func(t *testing.T) {
		t.Setenv("OPENCODE_FLAVOURS", "node,go")
		if _, err := NormalizeFlavour("rust"); err == nil {
			t.Fatal("expected error for unknown flavour")
		}
	})
}

func TestAllowedFlavours(t *testing.T) {
	t.Run("default list", func(t *testing.T) {
		flavours := AllowedFlavours()
		joined := strings.Join(flavours, ",")
		if joined != "node,go,python,java" {
			t.Errorf("expected default flavours, got %q", joined)
		}
	})

	t.Run("configured list is trimmed and deduplicated", func(t *testing.T) {
		t.Setenv("OPENCODE_FLAVOURS", " node , go ,node,,")
		flavours := AllowedFlavours()
		if len(flavours) != 2 || flavours[0] != "node" || flavours[1] != "go" {
			t.Errorf("expected [node go], got %v", flavours)
		}
	})
}
