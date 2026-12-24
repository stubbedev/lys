package bar

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/ui/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

func TestABackgroundAppStopsFromItsContextMenu(t *testing.T) {
	f, rec, ctx := followBackgroundApps(t, true)
	gate := newStopGate()
	ctx.BackgroundApps = gatedApps{stopRecorder: rec, gate: gate, stopped: func() error { return f.publish() }}
	f.set(t, backgroundApp("org.gnome.Fractal", "1234", "Syncing messages"))
	v := openView(t, ctx, backgroundAppsDropdown).(*backgroundAppsView)
	waitHeadless(t, v.ctx.loop, "the app listed", func() bool { return slices.Contains(treetest.Labels(v), "Fractal") })
	open := func() []widget.MenuItem {
		return onHeadlessLoop(v.ctx.loop, func() []widget.MenuItem {
			row := treetest.WithClass(v.list, "background-apps-dropdown-row")[0].(widget.Boundser)
			return menutest.RightClick(t, v.list, row, widget.Size{W: 380, H: 200})
		})
	}
	stop := shelllocale.T("dropdown-background-apps-stop")
	items := open()
	if got := menutest.Labels(items); !slices.Equal(got, []string{stop}) {
		t.Fatalf("the app's menu = %q, want %q", got, stop)
	}
	onHeadlessLoop(v.ctx.loop, func() bool { menutest.Choose(t, items, stop); return true })
	waitHeadless(t, v.ctx.loop, "the stop asked", func() bool { return gate.calls.Load() == 1 })
	if menutest.Entry(t, open(), stop).Enabled() {
		t.Error("Stop is enabled while the app is stopping")
	}
	gate.answers <- nil
	waitHeadless(t, v.ctx.loop, "the stop", func() bool { return slices.Equal(rec.recorded(), []string{"1234"}) })
}
