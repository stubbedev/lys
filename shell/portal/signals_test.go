package portal

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/logtest"
)

func TestASignalTheBusDoesNotTakeIsLogged(t *testing.T) {
	conn := dbustest.Start(t).Conn(t)
	logged := logtest.Capture(t)
	state := inhibitState{Session: sessA, State: Vardict{}}
	announce(conn, ObjectPath, inhibitStateChanged, state)
	if got := logged.String(); got != "" {
		t.Errorf("a signal that went out logged %q", got)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	announce(conn, ObjectPath, inhibitStateChanged, state)
	if got := logged.String(); !strings.Contains(got, inhibitStateChanged.Name()) {
		t.Errorf("a signal on a closed connection logged %q, want it named", got)
	}
}
