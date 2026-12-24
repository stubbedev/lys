package main

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestTheServerLinksNothingTheShellServes(t *testing.T) {
	deps := testbuild.Dependencies(t, ".")
	for _, pkg := range []string{
		"shell/service/launcher", "shell/service/launcher/search", "desktop/service/clipboard",
		"desktop/i18n/greeterlocale", "desktop/i18n/settingslocale", "desktop/i18n/shelllocale",
	} {
		if slices.Contains(deps, "github.com/stubbedev/lys/"+pkg) {
			t.Errorf("lys-mcp links %s", pkg)
		}
	}
	for _, pkg := range []string{"ctl/locale", "desktop/i18n"} {
		if !slices.Contains(deps, "github.com/stubbedev/lys/"+pkg) {
			t.Errorf("lys-mcp links no %s, so the list is not that of lys-mcp", pkg)
		}
	}
}
