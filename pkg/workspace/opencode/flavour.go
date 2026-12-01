package opencode

import (
	"fmt"
	"strings"

	"gtihub.com/mwildt/git-works/pkg/config"
)

const DefaultFlavour = "node"

// AllowedFlavours liefert die konfigurierbaren Opencode-Flavours
// (Env OPENCODE_FLAVOURS, kommasepariert, Default "node,go,python,java").
func AllowedFlavours() []string {
	raw := config.GetEnv("OPENCODE_FLAVOURS", "node,go,python,java")
	seen := map[string]bool{}
	flavours := []string{}
	for _, flavour := range strings.Split(raw, ",") {
		flavour = strings.TrimSpace(flavour)
		if flavour == "" || seen[flavour] {
			continue
		}
		seen[flavour] = true
		flavours = append(flavours, flavour)
	}
	if len(flavours) == 0 {
		flavours = []string{DefaultFlavour}
	}
	return flavours
}

// NormalizeFlavour mappt einen leeren Wert auf den Default-Flavour und
// prueft sonst gegen die erlaubten Flavours.
func NormalizeFlavour(flavour string) (string, error) {
	flavour = strings.TrimSpace(flavour)
	if flavour == "" {
		return DefaultFlavour, nil
	}
	for _, allowed := range AllowedFlavours() {
		if flavour == allowed {
			return flavour, nil
		}
	}
	return "", fmt.Errorf("unbekannter flavour %q (erlaubt: %s)", flavour, strings.Join(AllowedFlavours(), ", "))
}
