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
// the applications in them.
func TestMain(m *testing.M) {
	if os.Getenv(activatedNotifydEnv) != "" {
		os.Exit(serveActivatedNotifyd())
	}
	runWithoutHostProfiles()
	os.Exit(testhome.Main(m.Run))
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

// testShellBound is the wait for an absent shell in the tests' backends,
// which most tests that run without one only pass through.
const testShellBound = 200 * time.Millisecond
