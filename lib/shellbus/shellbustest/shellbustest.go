// Package shellbustest puts a stand-in for the shell on a test's bus.
package shellbustest

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Export puts one of the shell's interfaces on a connection until the
// returned func runs, as a contract package's daemon does.
type Export func(*dbus.Conn) (unexport func(), err error)

// Serve has conn be the running shell until the test ends: it exports what
// exports do, then takes the shell's name. A test adds an interface to the
// shell it already serves by calling it again on the same connection.
func Serve(t testing.TB, conn *dbus.Conn, exports ...Export) {
	t.Helper()
	for _, export := range exports {
		unexport, err := export(conn)
		if err != nil {
			t.Fatalf("export to the stand-in shell: %v", err)
		}
		t.Cleanup(unexport)
	}
	Own(t, conn)
}

// Own takes the shell's name on conn until the test ends, serving nothing
// under it; a conn that has the name keeps it.
func Own(t testing.TB, conn *dbus.Conn) {
	t.Helper()
	if slices.Contains(conn.Names(), shellbus.Name) {
		return
	}
	release, err := dbusx.Own(conn, shellbus.Name)
	if err != nil {
		t.Fatalf("stand in for the shell: %v", err)
	}
	t.Cleanup(release)
}
