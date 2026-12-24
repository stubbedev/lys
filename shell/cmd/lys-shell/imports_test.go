package main

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/xdg"
)

// lys-shell links no login screen: locking runs in `lys-login lock`, and
// the shell holds only the client that starts it. lys-login must never
// come into its import graph (lys-login imports lys-shell, so that would
// be a cycle) beyond the names of its programs, nor lys-secrets' keys (its
// internals, or the test server that serves them).
var realHome, realCacheHome = os.Getenv("HOME"), os.Getenv(xdg.CacheHomeEnv)

func TestShellLinksNoLoginScreen(t *testing.T) {
	deps := testbuild.Dependencies(t, ".", "HOME="+realHome, xdg.CacheHomeEnv+"="+realCacheHome)
	forbidden := []string{"github.com/stubbedev/lys/login/", "github.com/stubbedev/lys/secrets/internal/", "github.com/stubbedev/lys/secrets/secretstest"}
	for _, dep := range deps {
		if dep == "github.com/stubbedev/lys/login/program" {
			continue
		}
		if slices.ContainsFunc(forbidden, func(prefix string) bool { return strings.HasPrefix(dep, prefix) }) {
			t.Errorf("lys-shell imports %s", dep)
		}
	}
	found := slices.Contains(deps, "github.com/stubbedev/lys/desktop/shell/lockclient")
	if !found {
		t.Error("lys-shell does not import shell/lockclient: the check above lists nothing")
	}
}
