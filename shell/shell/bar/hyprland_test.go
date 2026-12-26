package bar

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/hyprland"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/compositor"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/sockdir"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/internal/appicons"
	"github.com/stubbedev/lys/ui/widget"
)

func occupiedHypr(id int, monitor string) hyprland.Workspace {
	return hyprland.Workspace{ID: id, Name: itoa(id), Windows: 1, Monitor: monitor}
}

func emptyHypr(id int, monitor string) hyprland.Workspace {
	return hyprland.Workspace{ID: id, Name: itoa(id), Monitor: monitor}
}

func itoa(i int) string { return strconv.Itoa(i) }

func filteredIDs(list []hyprFiltered) []int {
	out := make([]int, len(list))
	for i, ws := range list {
		out[i] = ws.id
	}
	return out
}

func TestHyprFilterWorkspaces(t *testing.T) {
	for _, tc := range []struct {
		name     string
		ws       []hyprland.Workspace
		f        hyprFilter
		want     []int
		has, not []int
	}{
		{
			name: "monitor specific", ws: []hyprland.Workspace{occupiedHypr(1, "DP-1"), occupiedHypr(2, "DP-2"), occupiedHypr(3, "DP-1")},
			f: hyprFilter{monitorSpecific: true, activeID: 1, barMonitor: "DP-1"}, want: []int{1, 3},
		},
		{
			name: "special excluded", ws: []hyprland.Workspace{occupiedHypr(1, "DP-1"), occupiedHypr(-99, "DP-1")},
			f: hyprFilter{activeID: 1}, want: []int{1},
		},
		{
			name: "special included", ws: []hyprland.Workspace{occupiedHypr(1, "DP-1"), occupiedHypr(-99, "DP-1")},
			f: hyprFilter{showSpecial: true, activeID: 1}, want: []int{-99, 1},
		},
		{
			name: "ignore", ws: []hyprland.Workspace{occupiedHypr(1, "DP-1"), occupiedHypr(2, "DP-1"), occupiedHypr(10, "DP-1")},
			f: hyprFilter{activeID: 1, ignore: []string{"10"}}, want: []int{1, 2},
		},
		{
			name: "placeholders", ws: []hyprland.Workspace{occupiedHypr(1, "DP-1")},
			f: hyprFilter{minCount: 3, activeID: 1}, want: []int{1, 2, 3},
		},
		{
			name: "active placeholder", ws: []hyprland.Workspace{occupiedHypr(1, "DP-1")},
			f: hyprFilter{minCount: 3, activeID: 5}, has: []int{5},
		},
		{
			name: "occupied beyond limit", ws: []hyprland.Workspace{occupiedHypr(1, "DP-1"), occupiedHypr(9, "DP-1")},
			f: hyprFilter{minCount: 8, activeID: 1}, has: []int{9},
		},
		{
			name: "empty beyond limit", ws: []hyprland.Workspace{occupiedHypr(1, "DP-1"), emptyHypr(9, "DP-1")},
			f: hyprFilter{minCount: 8, activeID: 1}, not: []int{9},
		},
		{
			name: "active on other monitor", ws: []hyprland.Workspace{occupiedHypr(1, "DP-1"), occupiedHypr(9, "DP-2")},
			f: hyprFilter{monitorSpecific: true, minCount: 8, activeID: 9, barMonitor: "DP-1"}, not: []int{9},
		},
		{
			name: "active on other monitor by rule", ws: []hyprland.Workspace{occupiedHypr(1, "DP-1")},
			f: hyprFilter{monitorSpecific: true, minCount: 8, activeID: 9, barMonitor: "DP-1", rules: map[int]string{9: "DP-2"}}, not: []int{9},
		},
		{
			name: "occupied beyond limit on bar monitor", ws: []hyprland.Workspace{occupiedHypr(1, "DP-1"), occupiedHypr(9, "DP-1")},
			f: hyprFilter{monitorSpecific: true, minCount: 8, activeID: 1, barMonitor: "DP-1"}, has: []int{9},
		},
		{
			name: "occupied beyond limit on other monitor", ws: []hyprland.Workspace{occupiedHypr(1, "DP-1"), occupiedHypr(9, "DP-2")},
			f: hyprFilter{monitorSpecific: true, minCount: 8, activeID: 1, barMonitor: "DP-1"}, not: []int{9},
		},
		{
			name: "active placeholder by bar rule", ws: []hyprland.Workspace{occupiedHypr(1, "DP-1")},
			f: hyprFilter{monitorSpecific: true, minCount: 8, activeID: 9, barMonitor: "DP-1", rules: map[int]string{9: "DP-1"}}, has: []int{9},
		},
		{
			name: "placeholders need rules", ws: []hyprland.Workspace{occupiedHypr(1, "DP-1")},
			f: hyprFilter{monitorSpecific: true, minCount: 5, activeID: 1, barMonitor: "DP-1", rules: map[int]string{1: "DP-1", 3: "DP-1"}}, has: []int{1, 3}, not: []int{2, 4, 5},
		},
		{
			name: "global placeholders", ws: []hyprland.Workspace{occupiedHypr(1, "DP-1")},
			f: hyprFilter{minCount: 5, activeID: 1}, want: []int{1, 2, 3, 4, 5},
		},
		{
			name: "placeholders ignore", ws: []hyprland.Workspace{occupiedHypr(1, "DP-1")},
			f: hyprFilter{minCount: 5, activeID: 1, ignore: []string{"3", "5"}}, want: []int{1, 2, 4},
		},
		{
			name: "active ignore", ws: []hyprland.Workspace{occupiedHypr(1, "DP-1")},
			f: hyprFilter{minCount: 5, activeID: 10, ignore: []string{"10"}}, not: []int{10},
		},
	} {
		got := filteredIDs(hyprFilterWorkspaces(tc.ws, tc.f))
		if tc.want != nil && !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: ids %v, want %v", tc.name, got, tc.want)
		}
		for _, id := range tc.has {
			if !containsInt(got, id) {
				t.Errorf("%s: ids %v miss %d", tc.name, got, id)
			}
		}
		for _, id := range tc.not {
			if containsInt(got, id) {
				t.Errorf("%s: ids %v carry %d", tc.name, got, id)
			}
		}
	}
}

func containsInt(list []int, v int) bool { return slices.Contains(list, v) }

func TestHyprNavigation(t *testing.T) {
	for _, tc := range [][4]int{{4, 1, 5, 0}, {0, -1, 5, 4}, {2, 1, 5, 3}, {2, -1, 5, 1}} {
		if got := hyprNavigate(tc[0], tc[1], tc[2]); got != tc[3] {
			t.Errorf("navigate(%d,%d,%d) = %d, want %d", tc[0], tc[1], tc[2], got, tc[3])
		}
	}
}

func TestHyprClassesAndStates(t *testing.T) {
	if barview.HyprIDClass(-98) != "workspace-id-neg98" || barview.HyprIDClass(3) != "workspace-id-3" {
		t.Error("id classes wrong")
	}
	if hyprState(true, true, 1) != "active" || hyprState(false, true, 1) != "active-other-monitor" ||
		hyprState(false, false, 1) != "occupied" || hyprState(false, false, 0) != "empty" {
		t.Error("state order wrong")
	}
}

func TestHyprIconsFollowTheSharedRule(t *testing.T) {
	user := map[string]string{"title:*YouTube*": "yt", "app:steam": "steam", "foot": "term"}
	icons := appicons.NewResolver(user, appicons.Default, "fb")
	for _, tc := range []struct {
		class, title, want string
	}{
		{"firefox", "Music - YouTube", "yt"},
		{"steam", "", "steam"},
		{"foot", "", "term"},
		{"firefox", "", symbolic.LogoFirefox},
		{"zz-none", "", "fb"},
		{"Foot", "", "fb"},
		{"Firefox", "", "fb"},
		{"", "", "fb"},
	} {
		c := hyprland.Client{Class: tc.class, Title: tc.title}
		if got := icons.Resolve(hyprAppWindow(c)); got != tc.want {
			t.Errorf("class %q title %q = %q, want %q", tc.class, tc.title, got, tc.want)
		}
	}
}

func TestHyprWorkspaceIconsDedupeByClass(t *testing.T) {
	clients := []hyprland.Client{
		{Address: "a", Class: "Kitty"},
		{Address: "b", Class: "kitty"},
		{Address: "c", Class: "firefox"},
		{Address: "d", Class: "kitty"},
	}
	for i := range clients {
		clients[i].Workspace.ID = 1
	}
	clients[3].Workspace.ID = 2
	cfg := config.DefaultsWorkspaces().View(compositor.Hyprland)
	icons := hyprWindows{clients: clients, urgent: map[string]bool{"b": true}}.workspaceIcons(1, cfg, appicons.NewResolver(nil, appicons.Default, "fb"))
	if len(icons) != 2 || len(icons[0].WindowIDs) != 2 || !icons[0].Urgent || icons[1].Urgent {
		t.Fatalf("deduped = %+v", icons)
	}
	cfg.AppIconsDedupe = false
	if icons := (hyprWindows{clients: clients}).workspaceIcons(1, cfg, appicons.NewResolver(nil, appicons.Default, "fb")); len(icons) != 3 {
		t.Fatalf("no dedupe = %+v", icons)
	}
}

// fakeHypr is a scriptable Hyprland: canned replies per request, the
// dispatches recorded, and event lines pushed to the subscriber.
type fakeHypr struct {
	mu       sync.Mutex
	replies  map[string]string
	dispatch []string
	events   chan net.Conn
	sub      net.Conn
	held     map[string]chan struct{}
	arrived  chan string
}

func startFakeHypr(t *testing.T, replies map[string]string) (*fakeHypr, *hyprland.Connection) {
	t.Helper()
	advertise(t, compositor.HyprlandSocketEnv)
	dir := sockdir.Dir(t)
	f := &fakeHypr{replies: replies, events: make(chan net.Conn, 1), held: map[string]chan struct{}{}, arrived: make(chan string, 16)}
	cmdPath, evPath := filepath.Join(dir, ".socket.sock"), filepath.Join(dir, ".socket2.sock")
	serveUnixAt(t, cmdPath, func(conn net.Conn, stop <-chan struct{}) {
		buf := make([]byte, 4096)
		n, _ := conn.Read(buf)
		req := string(buf[:n])
		f.mu.Lock()
		reply, ok := f.replies[req]
		if cmd, isDispatch := strings.CutPrefix(req, "dispatch "); isDispatch {
			f.dispatch = append(f.dispatch, cmd)
			if !ok {
				reply = "ok"
			}
		} else if !ok {
			reply = "[]"
		}
		held := f.held[req]
		f.mu.Unlock()
		if held != nil {
			select {
			case f.arrived <- req:
			case <-stop:
				return
			}
			select {
			case <-held:
			case <-stop:
				return
			}
		}
		_, _ = conn.Write(append([]byte(reply), '\x04'))
	})
	serveUnixAt(t, evPath, func(conn net.Conn, stop <-chan struct{}) {
		select {
		case f.events <- conn:
		case <-stop:
			return
		}
		<-stop
	})
	return f, hyprland.ConnectTo(cmdPath, evPath)
}

func (f *fakeHypr) hold(t *testing.T, req string) (free func()) {
	t.Helper()
	held := make(chan struct{})
	f.mu.Lock()
	defer f.mu.Unlock()
	f.held[req] = held
	free = sync.OnceFunc(func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		delete(f.held, req)
		close(held)
	})
	t.Cleanup(free)
	return free
}

func (f *fakeHypr) set(req, reply string) {
	f.mu.Lock()
	f.replies[req] = reply
	f.mu.Unlock()
}

// emit writes event lines to the subscriber, waiting for it to
// connect.
func (f *fakeHypr) emit(t *testing.T, lines ...string) {
	t.Helper()
	if f.sub == nil {
		f.sub = waittest.For(t, f.events, "the event subscriber to connect")
	}
	for _, line := range lines {
		if _, err := f.sub.Write([]byte(line + "\n")); err != nil {
			t.Fatal(err)
		}
	}
}

func (f *fakeHypr) dispatched() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.dispatch...)
}

const (
	hyprWorkspacesJSON = `[{"id":1,"name":"1","monitor":"DP-1","windows":2},{"id":2,"name":"2","monitor":"DP-1","windows":0},` +
		`{"id":3,"name":"3","monitor":"DP-2","windows":1},{"id":-98,"name":"special:magic","monitor":"DP-1","windows":1}]`
	hyprMonitorsJSON = `[{"id":0,"name":"DP-1","activeWorkspace":{"id":1,"name":"1"},"focused":true},` +
		`{"id":1,"name":"DP-2","activeWorkspace":{"id":3,"name":"3"},"focused":false}]`
	hyprClientsJSON = `[{"address":"0xaa","class":"kitty","title":"t","workspace":{"id":1,"name":"1"}},` +
		`{"address":"0xbb","class":"firefox","title":"f","workspace":{"id":1,"name":"1"}},` +
		`{"address":"0xcc","class":"foot","title":"x","workspace":{"id":3,"name":"3"}}]`
)

func hyprReplies() map[string]string {
	return map[string]string{
		"j/workspaces":      hyprWorkspacesJSON,
		"j/monitors":        hyprMonitorsJSON,
		"j/clients":         hyprClientsJSON,
		"j/workspacerules":  `[]`,
		"j/activeworkspace": `{"id":1,"name":"1","monitor":"DP-1","windows":2}`,
	}
}

func newTestHypr(t *testing.T, mutate func(*config.Config)) (*fakeHypr, *hyprlandWorkspaces) {
	t.Helper()
	f, conn := startFakeHypr(t, hyprReplies())
	cfg := config.Defaults()
	if mutate != nil {
		mutate(cfg)
	}
	ctx := newTestContext(t, cfg)
	ctx.Hyprland = conn
	ctx.Connector = "DP-1"
	module, err := createOnHeadlessLoop(config.ModuleWorkspaces, ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return f, module.(*hyprlandWorkspaces)
}

func modelIDs(models []barview.WorkspaceButton) []int {
	out := make([]int, len(models))
	for i, m := range models {
		out[i] = m.WS.Num
	}
	return out
}

func TestNewHyprlandWorkspacesRequiresHyprland(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	ctx.Hyprland = nil
	if _, err := createOnHeadlessLoop(config.ModuleWorkspaces, ctx); err == nil {
		t.Fatal("no Hyprland connection: want an error, got a module")
	}
}

func TestHyprlandModuleBuildsTheBarMonitorsRow(t *testing.T) {
	_, m := newTestHypr(t, nil)
	if got := modelIDs(m.models); !reflect.DeepEqual(got, []int{-98, 1, 2}) {
		t.Fatalf("ids = %v, want DP-1's workspaces with the special first", got)
	}
	special, one, two := m.models[0], m.models[1], m.models[2]
	if !slices.Contains(one.Classes, "active") || !slices.Contains(two.Classes, "empty") || !slices.Contains(special.Classes, "special") {
		t.Errorf("classes = %v / %v / %v", one.Classes, two.Classes, special.Classes)
	}
	want := []string{"workspace", "indicator-background", "workspace-id-1", "active"}
	if !reflect.DeepEqual(one.Classes, want) {
		t.Errorf("classes = %v, want %v", one.Classes, want)
	}
	if one.Label != "1" || special.Label != "magic" {
		t.Errorf("labels = %q %q", one.Label, special.Label)
	}
	if !widget.HasClass(m.strip.Segments(), "workspaces") || widget.HasClass(m.strip.Segments(), "hyprland") {
		t.Error("the hyprland container is plain .workspaces")
	}
}

func TestHyprlandActiveOnOtherMonitor(t *testing.T) {
	_, m := newTestHypr(t, func(c *config.Config) { c.Workspaces.MonitorSpecific = false })
	var three *barview.WorkspaceButton
	for i := range m.models {
		if m.models[i].WS.Num == 3 {
			three = &m.models[i]
		}
	}
	if three == nil || !slices.Contains(three.Classes, "active-other-monitor") {
		t.Fatalf("workspace 3 (DP-2's active) = %+v", three)
	}
	var seg *widget.Button
	for i, model := range m.strip.Shown() {
		if model.WS.Num == 3 {
			seg = m.strip.Segments().Segment(i)
		}
	}
	if seg == nil || !widget.HasClass(seg, "active-other-monitor") || widget.HasClass(seg, "active") {
		t.Fatal("workspace 3's segment is not marked active on another monitor alone")
	}
	want := "--ws-active-other-monitor-color: " + m.hcfg.ActiveOnOtherMonitorColor.ToCSS() + ";"
	if !strings.Contains(m.strip.Segments().InlineStyle(), want) {
		t.Errorf("row style %q misses %q", m.strip.Segments().InlineStyle(), want)
	}
	niri := newTestCws(t, config.DefaultsWorkspaces().View(compositor.Niri), newFakeCws(nil, nil))
	if strings.Contains(niri.strip.Segments().InlineStyle(), "--ws-active-other-monitor-color") {
		t.Error("a compositor without the state declares its color")
	}
}

func TestHyprlandUrgencyFromEvents(t *testing.T) {
	_, m := newTestHypr(t, nil)
	handleNow(t, m, hyprland.Event{Kind: hyprland.EventUrgent, Address: "bb"})
	if m.blink.stop == nil || !m.blink.on {
		t.Fatal("urgent window did not start the blink")
	}
	if !slices.Contains(m.models[1].Classes, "urgent") {
		t.Errorf("workspace 1 classes %v miss urgent", m.models[1].Classes)
	}
	// Focusing another window keeps it; focusing the urgent one clears.
	handleNow(t, m, hyprland.Event{Kind: hyprland.EventActiveWindowV2, Address: "aa"})
	if len(m.urgent) != 1 {
		t.Fatal("focusing an unrelated window cleared urgency")
	}
	handleNow(t, m, hyprland.Event{Kind: hyprland.EventActiveWindowV2, Address: "bb"})
	if len(m.urgent) != 0 || m.blink.stop != nil || slices.Contains(m.models[1].Classes, "urgent") {
		t.Error("focusing the urgent window left the pulse running")
	}
	// Switching to the urgent window's workspace clears it too.
	handleNow(t, m, hyprland.Event{Kind: hyprland.EventUrgent, Address: "aa"})
	handleNow(t, m, hyprland.Event{Kind: hyprland.EventWorkspaceV2, ID: 1, Name: "1"})
	if len(m.urgent) != 0 || m.blink.stop != nil {
		t.Error("activating the workspace kept its urgency")
	}
}

func TestHyprlandPerIconUrgency(t *testing.T) {
	_, m := newTestHypr(t, func(c *config.Config) {
		c.Workspaces.AppIconsShow = true
		c.Workspaces.UrgentMode = config.UrgentApplication
	})
	handleNow(t, m, hyprland.Event{Kind: hyprland.EventUrgent, Address: "bb"})
	one := m.models[1]
	if slices.Contains(one.Classes, "urgent") {
		t.Error("per-icon mode marked the whole button")
	}
	if len(one.AppIcons) != 2 || one.AppIcons[0].Urgent || !one.AppIcons[1].Urgent {
		t.Errorf("icons = %+v, want firefox's icon urgent", one.AppIcons)
	}
	// The pulse's off phase unmarks the icon and builds no button.
	icon := treetest.WithClass(m.strip.Segments().Segment(1), "workspace-icon")[1]
	if !widget.HasClass(icon, "urgent") {
		t.Fatal("the urgent window's icon starts unmarked with the pulse on")
	}
	m.blink.tick()
	if widget.HasClass(icon, "urgent") || !m.models[1].AppIcons[1].Urgent {
		t.Error("the off phase kept the icon marked, or dropped the model's urgency")
	}
}

func TestHyprlandStaleUrgencyPrunedOnClientChange(t *testing.T) {
	f, m := newTestHypr(t, nil)
	handleNow(t, m, hyprland.Event{Kind: hyprland.EventUrgent, Address: "bb"})
	f.set("j/clients", `[{"address":"0xaa","class":"kitty","title":"t","workspace":{"id":1,"name":"1"}}]`)
	handleNow(t, m, hyprland.Event{Kind: hyprland.EventCloseWindow, Address: "bb"})
	if len(m.urgent) != 0 || m.blink.stop != nil {
		t.Error("closed urgent window still tracked")
	}
}

func TestHyprlandMinCountPlaceholdersAndRelativeRules(t *testing.T) {
	f, m := newTestHypr(t, func(c *config.Config) {
		c.Workspaces.MinWorkspaceCount = 4
		c.Workspaces.Numbering = config.NumberingRelative
	})
	// No rules: monitor-specific placeholders need rules.
	if got := modelIDs(m.models); !reflect.DeepEqual(got, []int{-98, 1, 2}) {
		t.Errorf("without rules = %v", got)
	}
	f.set("j/workspacerules", `[{"workspaceString":"2","monitor":"DP-1"},{"workspaceString":"4","monitor":"DP-1"},{"workspaceString":"3","monitor":"DP-2"}]`)
	handleNow(t, m, hyprland.Event{Kind: hyprland.EventConfigReloaded})
	if got := modelIDs(m.models); !reflect.DeepEqual(got, []int{-98, 1, 2, 4}) {
		t.Errorf("with rules = %v, want placeholder 4", got)
	}
	// Relative numbering: 2 and 4 are DP-1's first and second.
	labels := []string{m.models[2].Label, m.models[3].Label}
	if !reflect.DeepEqual(labels, []string{"1", "2"}) {
		t.Errorf("relative labels = %v", labels)
	}
}

func TestHyprlandClicksDispatch(t *testing.T) {
	f, m := newTestHypr(t, nil)
	wait := func(n int) []string {
		t.Helper()
		waittest.Until(t, func() bool { return len(f.dispatched()) >= n }, fmt.Sprintf("%d dispatches", n))
		return f.dispatched()
	}
	buttons := []*widget.Button{m.strip.Segments().Segment(0), m.strip.Segments().Segment(1), m.strip.Segments().Segment(2)}
	buttons[2].ClickAt(widget.Point{})
	if got := wait(1); got[0] != "hl.dsp.focus({workspace = 2})" {
		t.Errorf("focus = %q", got[0])
	}
	// The special dispatches by quoted name; an instance without Lua falls back.
	f.set(`dispatch hl.dsp.focus({workspace = "name:special:magic"})`, "Invalid dispatcher")
	buttons[0].ClickAt(widget.Point{})
	got := wait(3)
	if got[1] != `hl.dsp.focus({workspace = "name:special:magic"})` || got[2] != "workspace name:special:magic" {
		t.Errorf("special dispatches = %q", got[1:])
	}
	// Scroll down from active 1 walks to 2 in the displayed order.
	router, p := treetest.Pointer(m.strip.Segments(), buttons[1], 500, 40)
	router.Axis(0, 1, 0)
	if got := wait(4); got[3] != "hl.dsp.focus({workspace = 2})" {
		t.Errorf("next = %q", got[3])
	}
	m.cfg.Click.MiddleClick = config.ParseWorkspaceClickAction("focus:last")
	router.Press(evdev.BTNMiddle, p, 0, widget.NoInputTime)
	if got := wait(5); got[4] != `hl.dsp.focus({workspace = "previous"})` {
		t.Errorf("last = %q", got[4])
	}
}

func TestHyprlandModuleIsUnwrapped(t *testing.T) {
	_, m := newTestHypr(t, nil)
	if _, ok := Module(m).(interface{ ownsChrome() }); !ok {
		t.Error("hyprland workspaces get the module-button wrapper")
	}
}

func TestLoadFileAppliesTheWorkspacesKeysHyprlandReads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := `
modules:
  workspaces:
    display-mode: icon
    active-color: "#89b4fa"
    numbering: relative
    min-workspace-count: 5
    label-use-name: true
    show-special: false
    highlight-active-on-other-monitor: false
    active-on-other-monitor-color: "#123456"
    urgent-mode: application
    app-icons-show: true
    workspace-ignore: ["1?"]
    left-click: "focus:last"
    workspace-map:
      "-98":
        color: "#f38ba8"
      "10":
        label: ten
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := config.LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	hw := c.Workspaces
	shared := hw.View(compositor.Hyprland)
	if shared.DisplayMode != config.DisplayModeIcon || shared.ActiveColor.Hex != "#89b4fa" ||
		hw.Numbering != config.NumberingRelative || hw.MinWorkspaceCount != 5 || !hw.LabelUseName || hw.ShowSpecial ||
		hw.HighlightActiveOnOtherMonitor || hw.ActiveOnOtherMonitorColor.Hex != "#123456" ||
		shared.UrgentMode != config.UrgentApplication || !shared.AppIconsShow ||
		shared.WorkspaceIgnore[0] != "1?" || shared.Click.LeftClick.Kind != config.WorkspaceClickFocusLast {
		t.Fatalf("config = %+v", hw)
	}
	if s := shared.WorkspaceMap["-98"]; s.Color == nil {
		t.Errorf("map[-98] = %+v", s)
	}
	if s := shared.WorkspaceMap["10"]; s.Label == nil || *s.Label != "ten" {
		t.Errorf("map[10] = %+v", s)
	}
}

func TestLoadFileRejectsBadWorkspacesKeys(t *testing.T) {
	for _, content := range []string{
		"display-mode: text",
		"active-indicator: glow",
		"numbering: roman",
		"min-workspace-count: 300",
		"active-color: not-a-token",
		"urgent-mode: loud",
		"workspace-map:\n  web:\n    color: 7",
	} {
		path := filepath.Join(t.TempDir(), "config.yaml")
		body := "modules:\n  workspaces:\n    " + strings.ReplaceAll(content, "\n", "\n    ") + "\n"
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := config.LoadFile(path); err == nil {
			t.Errorf("%q: want a load error, got nil", content)
		}
	}
}

func TestHyprlandIgnoredEventsCostNoQuery(t *testing.T) {
	f, m := newTestHypr(t, nil)
	// A broken command socket would fail any query; ignored events must
	// not reach it.
	f.set("j/workspaces", "not json")
	before := len(m.models)
	for _, ev := range []hyprland.Event{
		{Kind: hyprland.EventWindowTitleV2, Address: "aa", Title: "x"},
		{Kind: hyprland.EventActiveWindowV2, Address: "aa"},
		{Kind: hyprland.EventSubmap, Name: "resize"},
	} {
		if m.relevant(ev) {
			t.Errorf("%s is relevant without a reason", ev.Kind)
		}
		m.sync(m.handle(ev))
	}
	if len(m.models) != before {
		t.Error("an ignored event rebuilt the row")
	}
	// A title: pattern makes title events count.
	m.cfg.AppIconsShow = true
	m.cfg.AppIconMap = map[string]string{"title:*vim*": symbolic.Code}
	if !m.relevant(hyprland.Event{Kind: hyprland.EventWindowTitleV2}) {
		t.Error("title event ignored despite a title: pattern")
	}
}

func handleNow(t *testing.T, m *hyprlandWorkspaces, ev hyprland.Event) {
	t.Helper()
	if !m.relevant(ev) {
		return
	}
	if ev.Kind == hyprland.EventConfigReloaded {
		m.rulesDue.Store(true)
	}
	s, err := m.read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	m.take(s)
	m.sync(m.handle(ev))
}

// A click reads the module's state on the loop and dispatches off it: what
// the action does is settled when it is made, whatever the state does next.
func TestHyprlandActionsResolveWhenMade(t *testing.T) {
	m := &hyprlandWorkspaces{}
	m.workspaces = []hyprland.Workspace{{ID: -98, Name: "special:term"}}
	action, err := m.switchAction(-98)
	if err != nil {
		t.Fatal(err)
	}
	if want := hyprland.FocusNamedWorkspace("special:term"); !reflect.DeepEqual(action, want) {
		t.Errorf("action %+v, want %+v", action, want)
	}
	unresolved := m.switchTo(-7)
	m.workspaces = []hyprland.Workspace{{ID: -7, Name: "special:late"}}
	if err := unresolved(t.Context()); err == nil || !strings.Contains(err.Error(), "no resolvable selector") {
		t.Errorf("a workspace unknown at the click ran with %v, want the selector error", err)
	}
}

func hyprBusyClients(n, workspaces int) []hyprland.Client {
	classes := []string{"kitty", "firefox", "org.gnome.Nautilus", "code", "zz-unknown", "Slack"}
	out := make([]hyprland.Client, n)
	for i := range out {
		out[i] = hyprland.Client{Address: fmt.Sprintf("0x%x", i), Class: classes[i%len(classes)], Title: fmt.Sprintf("window %d", i)}
		out[i].Workspace.ID = 1 + i%workspaces
	}
	return out
}

func hyprBusyModule(t *testing.T) *hyprlandWorkspaces {
	t.Helper()
	_, m := newTestHypr(t, func(c *config.Config) {
		c.Workspaces.AppIconsShow = true
		c.Workspaces.AppIconsDedupe = false
		c.Workspaces.MonitorSpecific = false
		c.Workspaces.AppIconMap = map[string]string{"title:*vim*": "vim", "app:*kitty*": "cat"}
	})
	const workspaces = 10
	m.workspaces = make([]hyprland.Workspace, workspaces)
	for i := range m.workspaces {
		m.workspaces[i] = occupiedHypr(i+1, "DP-1")
	}
	m.clients = hyprBusyClients(30, workspaces)
	return m
}

func TestHyprlandRenderAllocationsStayFlat(t *testing.T) {
	m := hyprBusyModule(t)
	m.rebuild()
	if got := len(m.models); got != 10 {
		t.Fatalf("rendered %d workspaces, want 10", got)
	}
	if icons := m.models[0].AppIcons; len(icons) != 3 || icons[0].Name != "cat" {
		t.Fatalf("workspace 1 icons = %+v", icons)
	}
	const limit = 400
	if allocs := testbuild.AllocsPerRun(20, m.render); allocs > limit {
		t.Errorf("a render of 30 clients on 10 workspaces allocates %v times, want at most %d", allocs, limit)
	}
}

func TestHyprlandApplyRendersOncePerBatch(t *testing.T) {
	m := hyprBusyModule(t)
	s := hyprSnapshot{workspaces: m.workspaces, monitors: m.monitors, clients: m.clients}
	single := testbuild.AllocsPerRun(20, func() {
		m.pending = []hyprland.Event{{Kind: hyprland.EventOpenWindow}}
		m.apply(s)
	})
	batch := testbuild.AllocsPerRun(20, func() {
		m.pending = []hyprland.Event{
			{Kind: hyprland.EventOpenWindow},
			{Kind: hyprland.EventMoveWindowV2},
			{Kind: hyprland.EventCreateWspcV2},
			{Kind: hyprland.EventWindowTitleV2},
			{Kind: hyprland.EventCloseWindow},
		}
		m.apply(s)
	})
	if batch > single*1.5 {
		t.Errorf("five events in one batch allocate %v times, one event %v: the batch rendered more than once", batch, single)
	}
	none := testbuild.AllocsPerRun(20, func() {
		m.pending = []hyprland.Event{{Kind: hyprland.EventFocusedMonV2, Name: "DP-2", ID: 3}}
		m.cfg.MonitorSpecific = true
		m.apply(s)
		m.cfg.MonitorSpecific = false
	})
	if none*4 > single {
		t.Errorf("an event for another monitor allocates %v times against a render's %v: it rendered", none, single)
	}
}

func TestHyprlandUrgentThenActiveInOneBatchEndsUnblinked(t *testing.T) {
	_, m := newTestHypr(t, nil)
	s, err := m.read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	m.pending = []hyprland.Event{{Kind: hyprland.EventUrgent, Address: "bb"}, {Kind: hyprland.EventActiveWindowV2, Address: "bb"}}
	m.apply(s)
	if len(m.urgent) != 0 || m.blink.stop != nil || slices.Contains(m.models[1].Classes, "urgent") {
		t.Errorf("urgent then focused in one batch left urgency %v, pulse running %v, classes %v", m.urgent, m.blink.stop != nil, m.models[1].Classes)
	}
	m.pending = []hyprland.Event{{Kind: hyprland.EventUrgent, Address: "bb"}}
	m.apply(s)
	if m.blink.stop == nil || !m.blink.on || !slices.Contains(m.models[1].Classes, "urgent") {
		t.Errorf("an urgent window alone did not pulse: classes %v", m.models[1].Classes)
	}
}
