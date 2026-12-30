package dbusxtest

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/waittest"
)

const endGuard = 20 * time.Second

// EndsWithTheBus runs a service, which serves name on the session bus until it
// ends, and fails unless it ends once that bus did.
func EndsWithTheBus(t testing.TB, name string, run func() error) {
	t.Helper()
	bus := dbustest.Session(t)
	ended := make(chan error, 1)
	go func() { ended <- run() }()
	conn := bus.Conn(t)
	waittest.UntilSlow(t, func() bool {
		select {
		case err := <-ended:
			t.Fatalf("the service of %s ended before it served: %v", name, err)
		default:
		}
		served, err := dbusx.HasOwner(t.Context(), conn, name)
		if err != nil {
			t.Fatal(err)
		}
		return served
	}, name+" to be served")
	bus.Stop(t)
	select {
	case err := <-ended:
		t.Logf("the service of %s ended with %v", name, err)
	case <-time.After(endGuard):
		t.Fatalf("the service of %s still runs without its bus", name)
	}
}
