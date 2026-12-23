package main

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestTheServerLinksNothingTheShellServes(t *testing.T) {
	deps := testbuild.Dependencies(t, ".")
	for _, pkg := range []string{"shell/service/launcher", "shell/service/launcher/search", "desktop/service/clipboard", "desktop/icons"} {
		if slices.Contains(deps, "github.com/stubbedev/lys/"+pkg) {
			t.Errorf("lys-mcp links %s", pkg)
		}
	}
}
