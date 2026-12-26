package bar

import (
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/shellbus"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/shell/service/baripc"
	"github.com/stubbedev/lys/shell/shell/launcher"
	"github.com/stubbedev/lys/ui/app"
)

type fakeShortcuts struct {
	registered []string
	presses    map[string]func(pressed bool, unixSec uint64)
	refuse     string
}

func (f *fakeShortcuts) register(id, appID, _, trigger string, on func(bool, uint64), done func(*app.GlobalShortcut, error)) {
	f.registered = append(f.registered, appID+":"+id+"@"+trigger)
	if id == f.refuse {
		done(nil, errors.New("refused"))
		return
	}
	f.presses[id] = on
	done(&app.GlobalShortcut{}, nil)
}

func TestAPressedShortcutOpensItsPanelInProcess(t *testing.T) {
	f := &fakeShortcuts{presses: map[string]func(bool, uint64){}}
	opened, toggled := 0, 0
	stop := registerShellShortcuts(f.register, shellShortcuts(func() { opened++ }, func() { toggled++ }, &surfaceSet[config.BarLayout]{}))
	defer stop()
	want := []string{
		shellbus.AppID + ":launcher@SUPER+Space", shellbus.AppID + ":dashboard@SUPER+A",
		shellbus.AppID + ":bar-hide@", shellbus.AppID + ":bar-show@", shellbus.AppID + ":bar-toggle@",
	}
	if !slices.Equal(f.registered, want) {
		t.Fatalf("registered %v, want %v", f.registered, want)
	}
	f.presses["launcher"](true, 1)
	if opened != 1 || toggled != 0 {
		t.Errorf("a launcher press opened %d launchers and %d dashboards, want 1 and 0", opened, toggled)
	}
	f.presses["launcher"](false, 1)
	if opened != 1 {
		t.Errorf("a release opened the launcher again (%d)", opened)
	}
	f.presses["dashboard"](true, 2)
	if toggled != 1 {
		t.Errorf("a dashboard press toggled %d times, want 1", toggled)
	}
}

func TestARefusedShortcutLeavesTheOthersBound(t *testing.T) {
	f := &fakeShortcuts{presses: map[string]func(bool, uint64){}, refuse: "launcher"}
	toggled := 0
	stop := registerShellShortcuts(f.register, shellShortcuts(func() { t.Error("a refused shortcut fired") }, func() { toggled++ }, &surfaceSet[config.BarLayout]{}))
	defer stop()
	if _, ok := f.presses["launcher"]; ok {
		t.Error("the refused shortcut is live")
	}
	f.presses["dashboard"](true, 1)
	if toggled != 1 {
		t.Errorf("the dashboard toggled %d times, want 1", toggled)
	}
}

func TestTheShortcutSessionIsTheSearchPanelApartFromCLISessions(t *testing.T) {
	var sessions inProcessSessions
	a, b := sessions.open(launcher.SearchMode), sessions.open(launcher.SearchMode)
	if a.Options.Mode == nil || *a.Options.Mode != launcher.SearchMode || a.Options.Dmenu || a.Replace {
		t.Errorf("session options = %+v, want the search panel as lysctl launcher -show search asks", a.Options)
	}
	if a.ID>>63 != 1 || b.ID == a.ID {
		t.Errorf("session ids %d %d, want distinct ids outside the socket's counter", a.ID, b.ID)
	}
}

func TestTheBarShortcutsHideAndShowEveryBar(t *testing.T) {
	f := &fakeShortcuts{presses: map[string]func(bool, uint64){}}
	set := newSurfaceSet((&fakeOpener{}).open, noWallpaper)
	set.plug(&app.Output{Name: "DP-1"}, clockLayout, true)
	set.plug(&app.Output{Name: "HDMI-A-1"}, clockLayout, true)
	published := 0
	set.publishTo(func([]baripc.Output) { published++ })
	published = 0
	both := []string{"DP-1", "HDMI-A-1"}
	stop := registerShellShortcuts(f.register, shellShortcuts(func() {}, func() {}, set))
	defer stop()
	f.presses["bar-hide"](true, 1)
	if !slices.Equal(hiddenBars(set), both) {
		t.Fatal("bar-hide left a bar shown")
	}
	f.presses["bar-hide"](false, 1)
	f.presses["bar-toggle"](true, 2)
	if len(hiddenBars(set)) != 0 {
		t.Fatal("bar-toggle with every bar hidden left one hidden")
	}
	f.presses["bar-toggle"](true, 3)
	if !slices.Equal(hiddenBars(set), both) {
		t.Fatal("bar-toggle with every bar shown left one shown")
	}
	f.presses["bar-show"](true, 4)
	if len(hiddenBars(set)) != 0 {
		t.Fatal("bar-show left a bar hidden")
	}
	if published != 4 {
		t.Errorf("the bars changed %d times, want once per press and none per release", published)
	}
}

func TestAShortcutPressReachesItsPanelWithoutAllocating(t *testing.T) {
	f := &fakeShortcuts{presses: map[string]func(bool, uint64){}}
	opened := 0
	stop := registerShellShortcuts(f.register, shellShortcuts(func() { opened++ }, func() {}, &surfaceSet[config.BarLayout]{}))
	defer stop()
	press := f.presses["launcher"]
	if allocs := testbuild.AllocsPerRun(100, func() { press(true, 1) }); allocs != 0 {
		t.Errorf("a launcher press allocates %v on its way to the launcher", allocs)
	}
	if opened != 101 {
		t.Errorf("the launcher opened %d times for 101 presses", opened)
	}
}
