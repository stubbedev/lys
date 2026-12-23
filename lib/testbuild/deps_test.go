package testbuild

import (
	"slices"
	"testing"
)

func TestDependenciesListThePackageAndWhatItLinks(t *testing.T) {
	deps := Dependencies(t, "github.com/stubbedev/lys/lib/testbuild")
	for _, linked := range []string{"github.com/stubbedev/lys/lib/testbuild", "github.com/stubbedev/lys/lib/debug", "os/exec"} {
		if !slices.Contains(deps, linked) {
			t.Errorf("the dependencies of testbuild leave out %s", linked)
		}
	}
	if slices.Contains(deps, "github.com/stubbedev/lys/lib/render") {
		t.Error("the dependencies of testbuild name lib/render, which it does not import")
	}
}
