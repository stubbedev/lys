package shellipc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/procwait"
	"github.com/stubbedev/lys/lib/shellbus"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const activatedEnv = "LYS_SHELLIPC_ACTIVATED"

// linger is how long the activated shell still runs once it has left the
// bus, as a real one does while it cleans up.
const linger = 100 * time.Millisecond

// activated is this test binary as the shell the bus starts.
func activated(t *testing.T) dbustest.Service {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	return dbustest.Service{Name: Address.Name, Exec: []string{sh, "-c", activatedEnv + `=1 exec "$0"`, os.Args[0]}}
}

func serveActivated() int {
	conn, err := dbustest.StarterConn()
	if err == nil {
		err = serveShell(conn)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "shellipc: the activated shell:", err)
		return 1
	}
	<-conn.Context().Done()
	time.Sleep(linger)
	return 0
}

func serveShell(conn *dbus.Conn) error {
	if claimed, err := Claim(conn); err != nil || !claimed {
		return fmt.Errorf("claim the application id: %v, %w", claimed, err)
	}
	if _, err := NewDaemon(&fakeShell{conn: conn}).Export(conn); err != nil {
		return err
	}
	_, err := dbusx.Own(conn, Address.Name)
	return err
}

// shellProcess is the running shell's process.
func shellProcess(t *testing.T, conn *dbus.Conn) (int, *procwait.Process) {
	t.Helper()
	pid, err := dbusx.ProcessID(t.Context(), conn, shellbus.AppID)
	if err != nil {
		t.Fatal(err)
	}
	process, err := procwait.Open(pid)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = process.Close() })
	return pid, process
}

func requireEnded(t *testing.T, process *procwait.Process) {
	t.Helper()
	now, cancel := context.WithCancel(t.Context())
	cancel()
	if err := process.Wait(now); err != nil {
		t.Error(err)
	}
}

func TestStopReturnsOnceTheShellsProcessHasEnded(t *testing.T) {
	conn := dbustest.Start(t, activated(t)).Conn(t)
	client := NewClient(conn)
	if err := client.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	_, process := shellProcess(t, conn)
	if err := client.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	requireEnded(t, process)
}

func TestRestartGivesTheSessionANewShell(t *testing.T) {
	conn := dbustest.Start(t, activated(t)).Conn(t)
	client := NewClient(conn)
	if err := client.Restart(t.Context()); err != nil {
		t.Fatalf("without a shell: %v", err)
	}
	before, process := shellProcess(t, conn)
	if err := client.Restart(t.Context()); err != nil {
		t.Fatal(err)
	}
	requireEnded(t, process)
	if after, _ := shellProcess(t, conn); after == before {
		t.Errorf("process %d is still the shell", after)
	}
}

func TestARestartThatCannotStartAShellKeepsTheOneThereIs(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	shell := &fakeShell{conn: conn}
	claim(t, conn)
	shellbustest.Serve(t, conn, NewDaemon(shell).Export)
	client := NewClient(bus.Conn(t))
	if err := client.Restart(t.Context()); err == nil || errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("restart: %v, want why no shell can be started", err)
	}
	if asked := shell.asked.Load(); len(asked) != 0 {
		t.Errorf("the shell was asked to %q", asked)
	}
}
