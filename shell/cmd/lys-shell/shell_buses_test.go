package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/shellbus"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/baripc"
	"github.com/stubbedev/lys/shell/service/brightnessipc"
	"github.com/stubbedev/lys/shell/service/calendaripc"
	"github.com/stubbedev/lys/shell/service/clipboardipc"
	"github.com/stubbedev/lys/shell/service/focusipc"
	"github.com/stubbedev/lys/shell/service/idleinhibit"
	"github.com/stubbedev/lys/shell/service/idleinhibitipc"
	"github.com/stubbedev/lys/shell/service/launcherbus"
	"github.com/stubbedev/lys/shell/service/mtp"
	"github.com/stubbedev/lys/shell/service/nightlightipc"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
	"github.com/stubbedev/lys/shell/service/recorderipc"
	"github.com/stubbedev/lys/shell/service/shellipc"
	"github.com/stubbedev/lys/shell/service/sni"
	"github.com/stubbedev/lys/shell/service/trayipc"
	"github.com/stubbedev/lys/shell/service/vpnipc"
	"github.com/stubbedev/lys/shell/service/wallpaperipc"
	"github.com/stubbedev/lys/shell/service/widgetipc"
	"github.com/stubbedev/lys/shell/shell/dialogqueue"
	"github.com/stubbedev/lys/shell/shell/filechooser"
	"github.com/stubbedev/lys/shell/shell/printdialog"
	"github.com/stubbedev/lys/shell/shell/screenshot"
	"github.com/stubbedev/lys/shell/shell/sharepicker"
)

var shellSessionNames = []string{
	shellipc.AppID, shellbus.Name, fdnotify.Interface, idleinhibit.ScreenSaverName, sni.WatcherName,
}

var shellInterfaces = []dbusx.Address{
	pulse.Address, baripc.Address, brightnessipc.Address, calendaripc.Address, clipboardipc.Address, dialogqueue.ConfirmAddress, filechooser.Address, focusipc.Address,
	idleinhibitipc.Address, launcherbus.Address, mpris.Address, mtp.Address, nightlightipc.Address, notificationsipc.Address,
	portaldialogs.Address, printdialog.Address, recorderipc.Address, screenshot.Address,
	sharepicker.Address, shellipc.Address, trayipc.Address, vpnipc.Address, wallpaperipc.Address, widgetipc.Address,
}

func reach(t *testing.T, conn *dbus.Conn, at dbusx.Address) error {
	t.Helper()
	return dbusx.ReadAll(t.Context(), dbusx.NewRemote(conn, at))
}

func requireInterfaces(t *testing.T, conn *dbus.Conn, off ...dbusx.Address) {
	t.Helper()
	for _, at := range shellInterfaces {
		err := reach(t, conn, at)
		if slices.Contains(off, at) {
			if dbusxtest.ErrorName(err) != dbusx.NameUnknownObject || !errors.Is(err, dbusx.ErrUnavailable) {
				t.Errorf("%s, which this shell has off, answered %v; want %s", at.Interface, err, dbusx.NameUnknownObject)
			}
		} else if err != nil {
			t.Errorf("%s of the running shell: %v", at.Interface, err)
		}
	}
}

func redImage(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "red.jpg")
	if err := os.WriteFile(path, redJPEG(t), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func ownerOf(t *testing.T, conn *dbus.Conn, name string) (owner string) {
	t.Helper()
	err := conn.BusObject().CallWithContext(t.Context(), "org.freedesktop.DBus.GetNameOwner", 0, name).Store(&owner)
	if err != nil && dbusxtest.ErrorName(err) != dbusx.NameHasNoOwner {
		t.Fatal(err)
	}
	return owner
}

func awaitShellOnTheBus(t *testing.T, conn *dbus.Conn) (owner string) {
	t.Helper()
	waittest.UntilSlow(t, func() bool { owner = ownerOf(t, conn, shellbus.Name); return owner != "" }, "the shell to take its name")
	return owner
}

func TestTheShellServesEveryInterfaceOnceItHasItsName(t *testing.T) {
	startBareSession(t)
	requests := monitorNameRequests(t)
	conn := dbustest.SessionConn(t)
	s := startShellProcess(t, redImage(t))
	shared := awaitShellOnTheBus(t, conn)
	requireInterfaces(t, conn)
	waittest.UntilSlow(t, func() bool {
		return !slices.ContainsFunc(shellSessionNames, func(name string) bool { return ownerOf(t, conn, name) == "" })
	}, "every session name")
	for _, name := range shellSessionNames {
		if owner := ownerOf(t, conn, name); owner != shared {
			t.Errorf("%s is owned by %s, the shell's name by %s", name, owner, shared)
		}
	}
	var pid uint32
	if err := conn.BusObject().Call("org.freedesktop.DBus.GetConnectionUnixProcessID", 0, shared).Store(&pid); err != nil || int(pid) != s.cmd.Process.Pid {
		t.Errorf("the shared connection belongs to pid %d (%v), want the shell's %d", pid, err, s.cmd.Process.Pid)
	}
	awaitBar(t)
	asked := requests()
	if asked[shellbus.Name] != 1 {
		t.Errorf("the shell asked for %s %d times, want once", shellbus.Name, asked[shellbus.Name])
	}
	for name := range asked {
		if strings.HasPrefix(name, "dev.stubbe.lys.") && name != shellbus.Name && name != shellipc.AppID {
			t.Errorf("the shell asked for %s, want one name for all its interfaces", name)
		}
	}
}

func TestAFeatureThatIsOffIsAnUnknownObjectAndTheOthersAreServed(t *testing.T) {
	startBareSession(t)
	other := dbustest.SessionConn(t)
	if _, err := dbusx.Own(other, fdnotify.Interface); err != nil {
		t.Fatal(err)
	}
	s := startShellProcess(t, redImage(t))
	conn := dbustest.SessionConn(t)
	awaitShellOnTheBus(t, conn)
	requireInterfaces(t, conn, notificationsipc.Address)
	if logs := s.logs(t); !strings.Contains(logs, "notifications: daemon: ") {
		t.Errorf("the notification service that did not start logged nothing:\n%s", logs)
	}
	if _, stderr, code := runCaptured(t, false, "notify", "status"); code != 1 || stderr != "Error: Notification service not available: the running lys-shell does not serve it.\n" {
		t.Errorf("notify status = %d %q, want it told apart from a stopped shell", code, stderr)
	}
}

func TestATakenShellNameIsReported(t *testing.T) {
	startBareSession(t)
	other := dbustest.SessionConn(t)
	shellbustest.Own(t, other)
	s := startShellProcess(t, redImage(t))
	waittest.UntilSlow(t, func() bool {
		return strings.Contains(s.logs(t), "request "+shellbus.Name+": "+dbusx.ErrNameTaken.Error())
	}, "the shell to report its taken name")
	awaitBar(t)
}

func activatedShell(t *testing.T) dbustest.Service {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	const start = "DBUS_SESSION_BUS_ADDRESS=$" + dbustest.StarterEnv + ` LYS_SHELL_TEST_CLI=1 LYS_UI_RENDERER=cpu exec "$0" shell`
	return dbustest.Service{Name: shellbus.Name, Exec: []string{sh, "-c", start, os.Args[0]}}
}

func killWithTheTest(t *testing.T, conn *dbus.Conn, owner string) {
	t.Helper()
	var pid uint32
	if err := conn.BusObject().Call("org.freedesktop.DBus.GetConnectionUnixProcessID", 0, owner).Store(&pid); err != nil {
		t.Fatal(err)
	}
	shell, err := os.FindProcess(int(pid))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = shell.Kill() })
}

func requireDialogCallAnswered(t *testing.T, conn *dbus.Conn) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	if found, err := portaldialogs.NewClient(conn).UpdateChoices(ctx, "/no/such/request", []string{"org.app"}); err != nil || found {
		t.Fatalf("UpdateChoices = %v, %v; want the shell's answer that no chooser is open", found, err)
	}
}

func TestADialogCallStartsAStoppedShellAndIsAnswered(t *testing.T) {
	startBareSession(t, activatedShell(t))
	writeShellConfig(t, shellConfig(redImage(t), nil, false))
	conn := dbustest.SessionConn(t)
	requireDialogCallAnswered(t, conn)
	killWithTheTest(t, conn, ownerOf(t, conn, shellbus.Name))
}

func TestAWallpaperCallThatStartsTheShellFindsItsOutputs(t *testing.T) {
	startBareSession(t, activatedShell(t))
	writeShellConfig(t, shellConfig(redImage(t), nil, false))
	conn := dbustest.SessionConn(t)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	wallpapers, image := wallpaperipc.NewClient(conn), redImage(t)
	if err := wallpapers.Set(ctx, "HEADLESS-1", image); err != nil {
		t.Fatalf("the call that started the shell = %v, want the wallpaper on an output it knows", err)
	}
	killWithTheTest(t, conn, ownerOf(t, conn, shellbus.Name))
	if state, err := wallpapers.State(ctx); err != nil || len(state.Outputs) != 1 || state.Outputs[0].Path != image {
		t.Errorf("the state after it = %+v, %v; want %s on the one output", state, err, image)
	}
}

func TestADialogCallWhileTheShellStartsIsAnswered(t *testing.T) {
	startBareSession(t, activatedShell(t))
	conn := dbustest.SessionConn(t)
	s := startShellProcess(t, redImage(t), "DBUS_SYSTEM_BUS_ADDRESS="+silentBus(t))
	waittest.UntilSlow(t, func() bool { return ownerOf(t, conn, shellipc.AppID) != "" }, "the shell to claim its application id")
	if owner := ownerOf(t, conn, shellbus.Name); owner != "" {
		t.Fatalf("%s has the owner %s before the shell's services are up", shellbus.Name, owner)
	}
	requireDialogCallAnswered(t, conn)
	var pid uint32
	if err := conn.BusObject().Call("org.freedesktop.DBus.GetConnectionUnixProcessID", 0, ownerOf(t, conn, shellbus.Name)).Store(&pid); err != nil || int(pid) != s.cmd.Process.Pid {
		t.Errorf("pid %d (%v) answered, want the shell that was starting, %d", pid, err, s.cmd.Process.Pid)
	}
}

func TestOnlyDialogsStartAStoppedShell(t *testing.T) {
	for _, args := range [][]string{
		{"audio", "status"},
		{"audio", "output-volume"},
		{"audio", "sinks"},
		{"audio", "output-mute"},
		{"brightness", "+5"},
		{"focus", "status"},
		{"idle", "status"},
		{"idle", "on"},
		{"media", "list"},
		{"media", "active"},
		{"notify", "status"},
		{"notify", "list"},
		{"notify", "dnd"},
		{"panel", "reveal"},
		{"recorder", "status"},
		{"recorder", "start"},
		{"systray", "list"},
		{"systray", "status"},
		{"toast", "x"},
		{"wallpaper", "info"},
		{"widget", "update", "gpu", "42"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			service, started := dbustest.Unstartable(t, shellbus.Name)
			dbustest.Start(t, service).UseAsSessionBus(t)
			_, stderr, code := runCaptured(t, false, args...)
			if code != 1 || !strings.Contains(stderr, "not running") {
				t.Errorf("exit %d, stderr %q; want it to say that the shell is not running", code, stderr)
			}
			if started() {
				t.Error("it started the shell")
			}
		})
	}
	for _, args := range [][]string{
		{"portal", "show", "access"},
		{"portal", "show", "file-chooser"},
		{"portal", "show", "print"},
		{"portal", "show", "screen-cast"},
		{"screenshot", "region"},
		{"wallpaper", "next"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			service, started := dbustest.Unstartable(t, shellbus.Name)
			dbustest.Start(t, service).UseAsSessionBus(t)
			if _, _, code := runCaptured(t, false, args...); code != 1 {
				t.Errorf("exit %d with a shell that fails to start, want 1", code)
			}
			if !started() {
				t.Error("it did not start the shell")
			}
		})
	}
}

func TestTheInterfacesADialogIsAskedThroughAreTheActivatableOnes(t *testing.T) {
	want := []dbusx.Address{
		dialogqueue.ConfirmAddress, filechooser.Address, portaldialogs.Address, printdialog.Address,
		screenshot.Address, sharepicker.Address, wallpaperipc.Address,
	}
	paths := map[dbus.ObjectPath]string{}
	for _, at := range shellInterfaces {
		if at.Name != shellbus.Name {
			t.Errorf("%s is served as %s, want %s", at.Interface, at.Name, shellbus.Name)
		}
		if taken, ok := paths[at.Path]; ok {
			t.Errorf("%s and %s share the object %s", at.Interface, taken, at.Path)
		}
		paths[at.Path] = at.Interface
		if at.Activatable != slices.Contains(want, at) {
			t.Errorf("a call to %s may start the shell: %v", at.Interface, at.Activatable)
		}
	}
}

func monitorNameRequests(t *testing.T) (asked func() map[string]int) {
	t.Helper()
	monitor := dbustest.SessionConn(t)
	marker := dbustest.SessionConn(t)
	rules := []string{"type='method_call',interface='org.freedesktop.DBus',member='RequestName'"}
	if err := monitor.BusObject().Call("org.freedesktop.DBus.Monitoring.BecomeMonitor", 0, rules, uint32(0)).Err; err != nil {
		t.Fatal(err)
	}
	messages := make(chan *dbus.Message, 64)
	monitor.Eavesdrop(messages)
	const last = "test.monitor.Marker"
	return func() map[string]int {
		t.Helper()
		if _, err := marker.RequestName(last, dbus.NameFlagDoNotQueue); err != nil {
			t.Fatal(err)
		}
		names := map[string]int{}
		for {
			msg := waittest.For(t, messages, "the monitor to see the marker's name request")
			if msg.Type != dbus.TypeMethodCall || len(msg.Body) == 0 {
				continue
			}
			name, _ := msg.Body[0].(string)
			if name == last {
				return names
			}
			names[name]++
		}
	}
}

func connectionSerial(t *testing.T, connect func(...dbus.ConnOption) (*dbus.Conn, error)) int {
	t.Helper()
	conn, err := connect()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	name := conn.Names()[0]
	_, serial, ok := strings.Cut(name, ".")
	if !ok {
		t.Fatalf("unique name %q has no serial", name)
	}
	n, err := strconv.Atoi(serial)
	if err != nil {
		t.Fatalf("unique name %q: %v", name, err)
	}
	return n
}

func TestTheShellOpensOneConnectionPerBusBeforeItsBarMaps(t *testing.T) {
	startBareSession(t)
	image := filepath.Join(t.TempDir(), "red.jpg")
	if err := os.WriteFile(image, redJPEG(t), 0o600); err != nil {
		t.Fatal(err)
	}
	session, system := connectionSerial(t, dbus.ConnectSessionBus), connectionSerial(t, dbus.ConnectSystemBus)
	s := startShellProcess(t, image)
	awaitBar(t)
	sessionOpened := connectionSerial(t, dbus.ConnectSessionBus) - session - 1
	systemOpened := connectionSerial(t, dbus.ConnectSystemBus) - system - 1
	if sessionOpened != 1 || systemOpened != 1 {
		t.Errorf("by the time the bar mapped the shell had opened %d session and %d system bus connections, want 1 and 1\nshell log:\n%s", sessionOpened, systemOpened, s.logs(t))
	}
}
