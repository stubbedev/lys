package spawn

import (
	"context"
	"errors"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/systemd1"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/login/program"
)

type unitProp struct {
	Name  string
	Value dbus.Variant
}

type auxUnit struct {
	Name  string
	Props []unitProp
}

type fakeManager struct {
	mu      sync.Mutex
	scopes  map[string]map[string]dbus.Variant
	senders map[dbus.Sender]bool
	fail    bool
	hold    chan struct{}
	entered chan struct{}
}

func (m *fakeManager) StartTransientUnit(sender dbus.Sender, name, mode string, props []unitProp, _ []auxUnit) (dbus.ObjectPath, *dbus.Error) {
	if m.hold != nil {
		m.entered <- struct{}{}
		<-m.hold
	}
	if m.fail {
		return "", dbus.NewError("org.freedesktop.systemd1.UnitExists", []any{"exists"})
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.senders == nil {
		m.senders = map[dbus.Sender]bool{}
	}
	m.senders[sender] = true
	got := map[string]dbus.Variant{"mode": dbus.MakeVariant(mode)}
	for _, p := range props {
		got[p.Name] = p.Value
	}
	m.scopes[name] = got
	return "/org/freedesktop/systemd1/job/1", nil
}

func (m *fakeManager) scope(name string) (map[string]dbus.Variant, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.scopes[name]
	return s, ok
}

func onBus(t *testing.T, manager *fakeManager) *Spawner {
	t.Helper()
	bus := dbustest.Start(t)
	s := New()
	t.Cleanup(s.Settle)
	if manager != nil {
		conn := bus.Conn(t)
		if err := conn.Export(manager, systemd1.Path, systemd1.ManagerInterface); err != nil {
			t.Fatal(err)
		}
		if reply, err := conn.RequestName(systemd1.BusName, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
			t.Fatalf("own %s: %v %v", systemd1.BusName, reply, err)
		}
	}
	bus.UseAsSessionBus(t)
	return s
}

func running(t *testing.T, s *Spawner, name string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("sleep", "30")
	if err := s.Detached(cmd, name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	s.Settle()
	return cmd
}

func TestDetachedRunsInItsOwnScope(t *testing.T) {
	m := &fakeManager{scopes: map[string]map[string]dbus.Variant{}}
	s := onBus(t, m)
	cmd := running(t, s, "/usr/bin/my-app")
	name := Scope{Launcher: identity.Name, Name: "my-app", PID: cmd.Process.Pid, Slice: AppSlice}.unit()
	scope, ok := m.scope(name)
	if !ok {
		t.Fatalf("no scope %s; asked for %v", name, m.scopes)
	}
	if pids, _ := scope["PIDs"].Value().([]uint32); !slices.Equal(pids, []uint32{uint32(cmd.Process.Pid)}) {
		t.Errorf("scope PIDs %v, want the app's %d", scope["PIDs"], cmd.Process.Pid)
	}
	if slice, _ := scope["Slice"].Value().(string); slice != "app.slice" {
		t.Errorf("scope slice %q, want app.slice", slice)
	}
}

func TestScopedRunsUnderTheSliceItIsGiven(t *testing.T) {
	m := &fakeManager{scopes: map[string]map[string]dbus.Variant{}}
	s := onBus(t, m)
	for _, slice := range []Slice{SessionSlice, AppSlice} {
		cmd := exec.Command("sleep", "30")
		if err := s.Scoped(cmd, program.Login, slice); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
		s.Settle()
		want := map[Slice]string{AppSlice: "app-", SessionSlice: "session-"}[slice] + `lys\x2dshell-lys\x2dlogin-` + strconv.Itoa(cmd.Process.Pid) + ".scope"
		scope, ok := m.scope(want)
		if !ok {
			t.Fatalf("no scope %s for %s; asked for %v", want, slice, m.scopes)
		}
		if got, _ := scope["Slice"].Value().(string); got != slice.String() {
			t.Errorf("a scope asked under %s runs under %q", slice, got)
		}
	}
}

func TestSliceNames(t *testing.T) {
	for slice, want := range map[Slice]string{AppSlice: "app.slice", SessionSlice: "session.slice", 0: "Slice(0)", 3: "Slice(3)"} {
		if got := slice.String(); got != want {
			t.Errorf("Slice %d is %q, want %q", uint8(slice), got, want)
		}
	}
}

func TestDetachedWithoutSystemdJustStarts(t *testing.T) {
	s := onBus(t, nil)
	logs := logtest.Capture(t)
	cmd := running(t, s, "my-app")
	if cmd.Process == nil {
		t.Fatal("the app did not start")
	}
	if logs.String() != "" {
		t.Errorf("starting without systemd logged %q", logs.String())
	}
}

func TestDetachedLogsARefusedScope(t *testing.T) {
	s := onBus(t, &fakeManager{fail: true})
	logs := logtest.Capture(t)
	cmd := running(t, s, "my-app")
	if cmd.Process == nil {
		t.Fatal("the app did not start")
	}
	if !strings.Contains(logs.String(), "my-app runs in the shell's cgroup") {
		t.Errorf("a refused scope logged %q", logs.String())
	}
}

func TestQuietReturnsWhileTheBusHolds(t *testing.T) {
	m := &fakeManager{scopes: map[string]map[string]dbus.Variant{}, hold: make(chan struct{}), entered: make(chan struct{}, 8)}
	s := onBus(t, m)
	release := sync.OnceFunc(func() { close(m.hold) })
	t.Cleanup(release)
	const commands = 3
	for range commands {
		s.Quiet("true")
	}
	for range commands {
		waittest.For(t, m.entered, "the commands' scopes to reach the manager")
	}
	release()
	s.Settle()
	m.mu.Lock()
	defer m.mu.Unlock()
	if got := len(m.senders); got != 1 {
		t.Errorf("%d session bus connections for %d commands, want 1", got, commands)
	}
	if got := len(m.scopes); got != commands {
		t.Errorf("%d scopes, want %d", got, commands)
	}
}

func TestScopeMoveEndsAtItsDeadline(t *testing.T) {
	m := &fakeManager{scopes: map[string]map[string]dbus.Variant{}, hold: make(chan struct{}), entered: make(chan struct{}, 2)}
	onBus(t, m)
	t.Cleanup(sync.OnceFunc(func() { close(m.hold) }))
	mover := &scopeMover{timeout: 50 * time.Millisecond}
	t.Cleanup(func() { _ = mover.conn.Close() })
	if err := mover.move(Scope{Launcher: identity.Name, Name: "held", PID: os.Getpid(), Slice: AppSlice}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("move against a silent manager: %v, want its deadline", err)
	}
	if !mover.conn.Connected() {
		t.Error("the deadline closed the shared connection")
	}
}

func TestScopeMoverReconnectsAfterTheBusCloses(t *testing.T) {
	m := &fakeManager{scopes: map[string]map[string]dbus.Variant{}}
	onBus(t, m)
	mover := &scopeMover{timeout: 5 * time.Second}
	if err := mover.move(Scope{Launcher: identity.Name, Name: "first", PID: os.Getpid(), Slice: AppSlice}); err != nil {
		t.Fatal(err)
	}
	first := mover.conn
	_ = first.Close()
	t.Cleanup(func() { _ = mover.conn.Close() })
	if err := mover.move(Scope{Launcher: identity.Name, Name: "second", PID: os.Getpid(), Slice: AppSlice}); err != nil {
		t.Fatalf("move after the connection closed: %v", err)
	}
	if mover.conn == first {
		t.Error("the closed connection was kept")
	}
}

func TestScopeMoverAsksOnTheConnectionItIsGiven(t *testing.T) {
	m := &fakeManager{scopes: map[string]map[string]dbus.Variant{}}
	onBus(t, m)
	given := dbustest.SessionConn(t)
	mover := &scopeMover{timeout: 5 * time.Second}
	mover.use(given)
	for _, name := range []string{"first", "second"} {
		if err := mover.move(Scope{Launcher: identity.Name, Name: name, PID: os.Getpid(), Slice: AppSlice}); err != nil {
			t.Fatalf("move %s: %v", name, err)
		}
	}
	m.mu.Lock()
	senders := slices.Collect(maps.Keys(m.senders))
	m.mu.Unlock()
	if want := []dbus.Sender{dbus.Sender(given.Names()[0])}; !slices.Equal(senders, want) {
		t.Errorf("the scopes were asked for by %v, want only the given connection %v", senders, want)
	}
	if mover.conn != given || mover.ownConn {
		t.Error("the mover opened a connection of its own beside the given one")
	}
}

func TestScopeMoverOpensItsOwnConnectionOnceTheGivenOneCloses(t *testing.T) {
	m := &fakeManager{scopes: map[string]map[string]dbus.Variant{}}
	onBus(t, m)
	given := dbustest.SessionConn(t)
	mover := &scopeMover{timeout: 5 * time.Second}
	mover.use(given)
	_ = given.Close()
	if err := mover.move(Scope{Launcher: identity.Name, Name: "after", PID: os.Getpid(), Slice: AppSlice}); err != nil {
		t.Fatalf("move after the given connection closed: %v", err)
	}
	own := mover.conn
	if own == given || !mover.ownConn || !own.Connected() {
		t.Fatal("the mover kept the closed connection instead of opening its own")
	}
	next := dbustest.SessionConn(t)
	mover.use(next)
	if own.Connected() {
		t.Error("the mover's own connection stayed open once another was given")
	}
	if !next.Connected() || mover.conn != next {
		t.Error("the mover does not ask on the connection given last")
	}
}

func TestASpawnerAsksOnTheConnectionThatItsProcessGives(t *testing.T) {
	m := &fakeManager{scopes: map[string]map[string]dbus.Variant{}}
	onBus(t, m)
	given := dbustest.SessionConn(t)
	s := On(func(context.Context) (*dbus.Conn, error) { return given, nil })
	running(t, s, "first")
	running(t, s, "second")
	m.mu.Lock()
	senders := slices.Collect(maps.Keys(m.senders))
	m.mu.Unlock()
	if want := []dbus.Sender{dbus.Sender(given.Names()[0])}; !slices.Equal(senders, want) {
		t.Errorf("the scopes were asked for by %v, want only the given connection %v", senders, want)
	}
	if !given.Connected() {
		t.Error("the spawner closed a connection that is not its own")
	}
}

func TestASpawnerWhoseProcessHasNoConnectionJustStarts(t *testing.T) {
	m := &fakeManager{scopes: map[string]map[string]dbus.Variant{}}
	onBus(t, m)
	none := errors.New("no bus")
	s := On(func(context.Context) (*dbus.Conn, error) { return nil, none })
	if cmd := running(t, s, "app"); !alive(cmd.Process.Pid) {
		t.Error("the app does not run")
	}
	if _, err := s.SessionBus(t.Context()); !errors.Is(err, none) {
		t.Errorf("the connection fails with %v, want %v", err, none)
	}
	if len(m.senders) != 0 {
		t.Errorf("the scope was asked for by %v", m.senders)
	}
}

func TestScopeName(t *testing.T) {
	for _, c := range []struct {
		launcher, name string
		slice          Slice
		want           string
	}{
		{identity.Name, "org.mozilla.firefox", AppSlice, `app-lys\x2dshell-org.mozilla.firefox-7.scope`},
		{identity.Name, "/usr/bin/my-app", AppSlice, `app-lys\x2dshell-my\x2dapp-7.scope`},
		{identity.Name, ".hidden", AppSlice, `app-lys\x2dshell-\x2ehidden-7.scope`},
		{identity.Name, "a b", AppSlice, `app-lys\x2dshell-a\x20b-7.scope`},
		{wmipc.Program, "ghostty", AppSlice, `app-lys\x2dwm-ghostty-7.scope`},
		{identity.Name, program.Login, SessionSlice, `session-lys\x2dshell-lys\x2dlogin-7.scope`},
	} {
		if got := (Scope{Launcher: c.launcher, Name: c.name, PID: 7, Slice: c.slice}).unit(); got != c.want {
			t.Errorf("unit of %q, %q, %s = %s, want %s", c.launcher, c.name, c.slice, got, c.want)
		}
	}
}

func TestStartScopeRefusesAnUnknownSliceBeforeAskingTheBus(t *testing.T) {
	for _, slice := range []Slice{0, SessionSlice + 1} {
		if err := StartScope(t.Context(), nil, Scope{Launcher: identity.Name, Name: "x", PID: 7, Slice: slice}); err == nil || !strings.Contains(err.Error(), "is not a slice") {
			t.Errorf("a scope under %s: %v, want refused as no slice", slice, err)
		}
	}
}

func TestProgramIsTheFirstWordOfTheCommand(t *testing.T) {
	for command, want := range map[string]string{
		"ghostty --class=mail -e nvim": "ghostty",
		"\t/usr/bin/foot  -e top":      "/usr/bin/foot",
		"notify-send":                  "notify-send",
		"":                             "",
		" \t ":                         "",
	} {
		if got := Program(command); got != want {
			t.Errorf("Program(%q) = %q, want %q", command, got, want)
		}
	}
}

func TestSettleReturnsOnceEveryStartedCommandIsInItsScope(t *testing.T) {
	m := &fakeManager{scopes: map[string]map[string]dbus.Variant{}, hold: make(chan struct{}), entered: make(chan struct{}, 1)}
	s := onBus(t, m)
	release := sync.OnceFunc(func() { close(m.hold) })
	t.Cleanup(release)
	cmd := exec.Command("sleep", "30")
	if err := s.Detached(cmd, "held"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	go func() {
		<-m.entered
		release()
	}()
	s.Settle()
	if _, ok := m.scope(Scope{Launcher: identity.Name, Name: "held", PID: cmd.Process.Pid, Slice: AppSlice}.unit()); !ok {
		t.Error("Settle returned before the scope of the started command was made")
	}
}

func TestAppOfNamesTheAppOfAUnit(t *testing.T) {
	const manager = "0::/user.slice/user-1000.slice/user@1000.service/"
	own := Scope{Name: "org.example.Text-Editor", Launcher: identity.Name, Slice: AppSlice, PID: 42}
	for cgroup, want := range map[string]string{
		manager + "app.slice/" + own.unit() + "\n":                              "org.example.Text-Editor",
		manager + "app.slice/app-gnome-org.gnome.Ptyxis-4711.scope\n":           "org.gnome.Ptyxis",
		manager + "app.slice/app-org.example.Mail@a1b2.service\n":               "org.example.Mail",
		manager + `app.slice/app-gnome\x2dsession-one\x2dtwo.service` + "\n":    "one-two",
		manager + "session.slice/session-lys\\x2dshell-lys\\x2dlogin-7.scope\n": "",
		manager + "app.slice/lys-agentd.service\n":                              "",
		manager + `app.slice/app-lys-a\xzz\x2-7.scope`:                          `a\xzz\x2`,
		manager + "app.slice/app-.scope\n":                                      "",
		"0::/system.slice/udisks2.service\n":                                    "",
		"0::/\n":                                                                "",
		"":                                                                      "",
	} {
		if got := AppOf(cgroup); got != want {
			t.Errorf("AppOf(%q) = %q, want %q", cgroup, got, want)
		}
	}
}
