// Package dbustest runs private dbus-daemons for tests, so services that
// export or call D-Bus objects are exercised over a real bus without
// touching the user's session or system bus. Each bus is configured from
// a file the helper writes itself, so a test needs dbus-daemon on PATH
// and nothing in /etc, where a distro's session.conf may be absent
// (NixOS, minimal containers).
package dbustest

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/sockdir"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// config is a session-bus policy that lets every connection own any
// name and talk to anyone, like the stock session.conf.
const config = `<!DOCTYPE busconfig PUBLIC "-//freedesktop//DTD D-BUS Bus Configuration 1.0//EN"
 "http://www.freedesktop.org/standards/dbus/1.0/busconfig.dtd">
<busconfig>
  <type>session</type>
  <listen>unix:path=%SOCKET%</listen>
  <auth>EXTERNAL</auth>
  <policy context="default">
    <allow send_destination="*" eavesdrop="true"/>
    <allow eavesdrop="true"/>
    <allow own="*"/>
  </policy>
  <servicedir>%SERVICES%</servicedir>
</busconfig>
`

const hangGuard = 2 * time.Minute

// Bus is one private bus.
type Bus struct {
	// Address is the bus address, for dbus.Connect or
	// DBUS_SESSION_BUS_ADDRESS.
	Address string
	daemon  *exec.Cmd
	stop    sync.Once
}

// Service is a name the bus activates on demand: the first message to
// Name that does not forbid auto-start makes the bus run Exec, which
// connects back to the address in StarterEnv (StarterConn) and owns
// Name. The process inherits the environment the bus was started in.
type Service struct {
	Name string
	Exec []string
}

// Unstartable is an activatable service that is not running and fails to
// start: a call that may start it fails, and started reports whether the
// bus has tried.
func Unstartable(t testing.TB, name string) (service Service, started func() bool) {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatalf("dbustest: %v", err)
	}
	marker := filepath.Join(t.TempDir(), "started")
	return Service{Name: name, Exec: []string{sh, "-c", `: > "$0"; exit 1`, marker}}, func() bool {
		_, err := os.Stat(marker)
		return err == nil
	}
}

// StarterEnv is the variable the bus hands an activated Service its
// address in.
const StarterEnv = "DBUS_STARTER_ADDRESS"

// Start launches a dbus-daemon on a fresh socket (SocketPath) for the
// test, able to activate services, and stops it at cleanup. A missing
// dbus-daemon fails the test: the dev shell provides one.
func Start(t testing.TB, services ...Service) *Bus {
	t.Helper()
	return StartAt(t, SocketPath(t), services...)
}

// SocketPath is a fresh bus socket path, removed with the test, in a
// directory short enough for AF_UNIX's 108-byte sun_path (sockdir). A
// bus stopped there can be followed by another at the same path, which
// a client dialing that fixed address sees as the bus restarting.
func SocketPath(t testing.TB) string {
	t.Helper()
	return filepath.Join(sockdir.Dir(t), "bus")
}

// StartAt launches a dbus-daemon bound to sock for the test, able to
// activate services, and stops it at cleanup. The bus accepts
// connections once StartAt returns.
func StartAt(t testing.TB, sock string, services ...Service) *Bus {
	t.Helper()
	b, err := launch(t.TempDir(), sock, services, time.After)
	if err != nil {
		t.Fatalf("dbustest: %v", err)
	}
	t.Cleanup(func() { b.Stop(t) })
	return b
}

func writeServices(dir string, services []Service) error {
	if err := os.Mkdir(dir, 0o700); err != nil {
		return fmt.Errorf("create the service directory %s: %w", dir, err)
	}
	for _, s := range services {
		line, err := execLine(s.Exec)
		if err != nil {
			return fmt.Errorf("the service %s: %w", s.Name, err)
		}
		path := filepath.Join(dir, s.Name+".service")
		file := "[D-BUS Service]\nName=" + s.Name + "\nExec=" + line + "\n"
		if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
			return fmt.Errorf("write the service file %s: %w", path, err)
		}
	}
	return nil
}

func execLine(argv []string) (string, error) {
	if len(argv) == 0 {
		return "", errors.New("no command to run")
	}
	quoted := make([]string, len(argv))
	for i, arg := range argv {
		if strings.ContainsAny(arg, "\n\x00") {
			return "", fmt.Errorf("argument %q holds a line break or NUL, which a service file cannot carry", arg)
		}
		quoted[i] = "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
	}
	return strings.ReplaceAll(strings.Join(quoted, " "), `\`, `\\`), nil
}

// StarterConn connects an activated Service to the bus that started it.
func StarterConn() (*dbus.Conn, error) {
	addr := os.Getenv(StarterEnv)
	if addr == "" {
		return nil, fmt.Errorf("dbustest: %s is unset: the process was not activated by a bus", StarterEnv)
	}
	conn, err := dbus.Connect(addr)
	if err != nil {
		return nil, fmt.Errorf("dbustest: connect the starter bus %s: %w", addr, err)
	}
	return conn, nil
}

// launch runs a dbus-daemon bound to sock that activates services, its
// config and service files written to dir,
// and returns once the daemon prints its address: it does so only
// after binding the socket. A daemon that exits first fails at once;
// the hang guard armed with after only stops one that does neither.
func launch(dir, sock string, services []Service, after func(time.Duration) <-chan time.Time) (*Bus, error) {
	daemon, err := exec.LookPath("dbus-daemon")
	if err != nil {
		return nil, fmt.Errorf("dbus-daemon not on PATH: %w", err)
	}
	serviceDir := filepath.Join(dir, "services")
	if err := writeServices(serviceDir, services); err != nil {
		return nil, err
	}
	var escapedDir strings.Builder
	if err := xml.EscapeText(&escapedDir, []byte(serviceDir)); err != nil {
		return nil, fmt.Errorf("escape the service directory %s: %w", serviceDir, err)
	}
	confPath := filepath.Join(dir, "bus.conf")
	conf := strings.NewReplacer("%SOCKET%", dbus.EscapeBusAddressValue(sock), "%SERVICES%", escapedDir.String()).Replace(config)
	if err := os.WriteFile(confPath, []byte(conf), 0o600); err != nil {
		return nil, fmt.Errorf("write bus config %s: %w", confPath, err)
	}
	cmd := exec.Command(daemon, "--config-file="+confPath, "--nofork", "--print-address=1") //nolint:gosec // the test daemon from PATH, a config this helper wrote
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("dbus-daemon stdout: %w", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", daemon, err)
	}
	addresses := make(chan string, 1)
	go func() {
		defer close(addresses)
		if line, err := bufio.NewReader(stdout).ReadString('\n'); err == nil {
			addresses <- strings.TrimSpace(line)
		}
	}()
	var failure string
	select {
	case addr, ok := <-addresses:
		if ok && addr != "" {
			return &Bus{Address: addr, daemon: cmd}, nil
		}
		failure = "printed no address"
	case <-after(hangGuard):
		failure = "hung without printing its address for " + hangGuard.String()
	}
	_ = cmd.Process.Kill()
	waitErr := cmd.Wait()
	return nil, fmt.Errorf("dbus-daemon on %s %s (%w): %s", sock, failure, waitErr, strings.TrimSpace(stderr.String()))
}

// Stop terminates the daemon and waits for it to exit, so a bus started
// next at the same socket does not race a dying one; connections to it
// see the bus go away. Stopping again does nothing.
func (b *Bus) Stop(t testing.TB) {
	t.Helper()
	b.stop.Do(func() {
		if err := b.daemon.Process.Signal(syscall.SIGTERM); err != nil {
			t.Errorf("dbustest: stop dbus-daemon at %s: %v", b.Address, err)
		}
		var exit *exec.ExitError
		if err := b.daemon.Wait(); err != nil && !errors.As(err, &exit) {
			t.Errorf("dbustest: wait for dbus-daemon at %s: %v", b.Address, err)
		}
	})
}

// Conn opens a new authenticated connection to the bus, closed at
// cleanup. Each call is a distinct peer with its own unique name.
func (b *Bus) Conn(t testing.TB, opts ...dbus.ConnOption) *dbus.Conn {
	t.Helper()
	conn, err := dbus.Connect(b.Address, opts...)
	if err != nil {
		t.Fatalf("dbustest: connect %s: %v", b.Address, err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// UseAsSessionBus points DBUS_SESSION_BUS_ADDRESS at the bus for the
// test, for code that dials the session bus itself.
func (b *Bus) UseAsSessionBus(t testing.TB) {
	t.Helper()
	t.Setenv(dbusx.SessionBusEnv, b.Address)
}

// UseAsSystemBus points DBUS_SYSTEM_BUS_ADDRESS at the bus for the
// test, for code that dials the system bus itself.
func (b *Bus) UseAsSystemBus(t testing.TB) {
	t.Helper()
	t.Setenv(dbusx.SystemBusEnv, b.Address)
}

// Session starts a private bus and makes it the test's session bus,
// for daemon and CLI halves that both dial the session bus.
func Session(t testing.TB) *Bus {
	t.Helper()
	b := Start(t)
	b.UseAsSessionBus(t)
	return b
}

// SessionConn opens a connection to the session bus the test pointed
// at a private bus (Session or UseAsSessionBus), closed at cleanup.
func SessionConn(t testing.TB) *dbus.Conn {
	t.Helper()
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatalf("dbustest: connect session bus: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// RoundTrip returns once the bus has answered conn, and so has routed
// everything conn sent before; an error says that conn cannot reach the
// bus any more.
func RoundTrip(conn *dbus.Conn) error {
	if err := conn.BusObject().Call("org.freedesktop.DBus.GetId", 0).Err; err != nil {
		return fmt.Errorf("dbustest: a round trip of %v: %w", conn.Names(), err)
	}
	return nil
}

// MatchRules are the match rules the bus holds for conn, as the bus
// prints them (org.freedesktop.DBus.Debug.Stats): what a test reads to
// see that a watch left a shared connection as it found it.
func MatchRules(t testing.TB, conn *dbus.Conn) []string {
	t.Helper()
	var all map[string][]string
	if err := conn.BusObject().Call("org.freedesktop.DBus.Debug.Stats.GetAllMatchRules", 0).Store(&all); err != nil {
		t.Fatalf("dbustest: match rules of %v: %v", conn.Names(), err)
	}
	return all[conn.Names()[0]]
}
