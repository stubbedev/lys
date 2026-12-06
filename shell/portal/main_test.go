package portal

import (
	"os"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/testhome"
)

// TestMain serves an activated notification daemon when the bus starts
// the test binary as one. Otherwise it runs the tests where the host's
// Nix profiles are empty, for the xdg-desktop-portal they start lists
// the applications in them, and shortens the wait for an absent shell,
// which most tests that run without one only pass through.
func TestMain(m *testing.M) {
	if os.Getenv(activatedNotifydEnv) != "" {
		os.Exit(serveActivatedNotifyd())
	}
	runWithoutHostProfiles()
	shellAppearBound = 200 * time.Millisecond
	os.Exit(testhome.Main(m.Run))
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

// withShellAppearBound sets the wait for an absent shell for one test.
func withShellAppearBound(t *testing.T, bound time.Duration) {
	t.Helper()
	old := shellAppearBound
	shellAppearBound = bound
	t.Cleanup(func() { shellAppearBound = old })
}
