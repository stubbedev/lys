package dbusxtest

import (
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/sockdir"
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

// SilentBus has the environment variable env name a bus that takes connections
// and answers none.
func SilentBus(t testing.TB, env string) net.Listener {
	t.Helper()
	sock := filepath.Join(sockdir.Dir(t), "silent")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	t.Setenv(env, "unix:path="+sock)
	return ln
}

// EndsWhileItConnects runs a service that ends at SIGTERM, and fails unless it
// ends without an error when it is told to before the session bus answered it,
// and with one when there is no such bus.
func EndsWhileItConnects(t testing.TB, run func() error) {
	t.Helper()
	ended := make(chan error, 1)
	bus := SilentBus(t, dbusx.SessionBusEnv)
	go func() { ended <- run() }()
	conn, err := bus.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := waittest.For(t, ended, "the service to end"); err != nil {
		t.Errorf("told to end while it connects, the service fails: %v", err)
	}
	t.Setenv(dbusx.SessionBusEnv, "unix:path="+filepath.Join(sockdir.Dir(t), "absent"))
	if err := run(); err == nil {
		t.Error("without a session bus the service ends as if it was told to")
	}
}
