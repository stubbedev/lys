package settings

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/linetest"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/shell/service/widgetipc"
)

func pageLead(t *testing.T, k *kit, id string) *tryButton {
	t.Helper()
	spec, ok := pageByID(layout(k.store.svc.Config(), bothParts), id)
	if !ok || spec.lead == nil {
		t.Fatalf("page %s has no lead", id)
	}
	tries := treetest.All[*tryButton](spec.lead(k))
	if len(tries) != 1 {
		t.Fatalf("page %s leads with %d try buttons", id, len(tries))
	}
	return tries[0]
}

func TestTheNotificationsPageSendsATestNotification(t *testing.T) {
	k := testKit(t, "")
	var sent []string
	k.notify = func(summary, body string) error {
		sent = append(sent, summary, body)
		return nil
	}
	b := pageLead(t, k, "notifications")
	b.button.OnClick()
	tr := locale.T()
	if want := []string{tr.Get("settings-test-notification-summary"), tr.Get("settings-test-notification-body")}; !slices.Equal(sent, want) {
		t.Fatalf("the button sent %q, want %q", sent, want)
	}
	if b.outcome.Visible() {
		t.Errorf("a sent notification shows %q", b.outcome.Text())
	}
}

func TestATestNotificationNoDaemonTakesSaysWhy(t *testing.T) {
	k := testKit(t, "")
	b := pageLead(t, k, "notifications")
	b.button.OnClick()
	if !failedWith(b.outcome, locale.T().Get("settings-try-failed"), "no notification daemon in the tests") {
		t.Errorf("a refused notification shows %q over %q (visible %v)", b.outcome.Text(), b.outcome.detail.Text(), b.outcome.Visible())
	}
}

func TestTheOSDPageShowsAVolumeToast(t *testing.T) {
	k := testKit(t, "")
	var shown []widgetipc.Toast
	k.showToast = func(toast widgetipc.Toast) error {
		shown = append(shown, toast)
		return nil
	}
	pageLead(t, k, "osd").button.OnClick()
	want := []widgetipc.Toast{{Label: locale.T().Get("settings-osd-preview-label"), Icon: symbolic.Volume2, Percentage: new(70.0)}}
	if !reflect.DeepEqual(shown, want) {
		t.Errorf("Show OSD showed %+v, want %+v", shown, want)
	}
}

func TestAToastPresetCardShowsItsPresetAndItsCommand(t *testing.T) {
	k := testKit(t, "osd:\n  presets:\n    - id: brb\n      label: Back soon\n")
	var shown []widgetipc.Toast
	k.showToast = func(toast widgetipc.Toast) error {
		shown = append(shown, toast)
		return errors.New("lys-shell is not running")
	}
	c := fieldControl(k, k.store, field("osd.presets", toastPresetList))
	layOutCards(c.(*cardList))
	tries := treetest.All[*presetTry](c)
	if len(tries) != 1 {
		t.Fatalf("one preset has %d try controls", len(tries))
	}
	p := tries[0]
	if got := p.command.Text(); got != "lysctl widget toast --preset brb" {
		t.Errorf("the preset's command reads %q", got)
	}
	linetest.Require(t, []string{p.command.Text()})
	b := treetest.All[*tryButton](p)[0]
	b.button.OnClick()
	if !slices.Equal(shown, []widgetipc.Toast{{Preset: "brb"}}) {
		t.Errorf("trying the preset showed %+v", shown)
	}
	if !failedWith(b.outcome, locale.T().Get("settings-try-failed"), "lys-shell is not running") {
		t.Errorf("a failed try shows %q over %q (visible %v)", b.outcome.Text(), b.outcome.detail.Text(), b.outcome.Visible())
	}
}

func TestTheTryLeadsLeaveWithLysShell(t *testing.T) {
	for _, id := range []string{"notifications", "osd"} {
		spec, _ := pageByID(layout(nil, bothParts), id)
		if _, shown := spec.on(parts{wm: true}); shown {
			t.Errorf("%s shows without lys-shell", id)
		}
		if got, shown := spec.on(parts{shell: true}); !shown || got.lead == nil {
			t.Errorf("%s lost its try button with lys-shell", id)
		}
	}
}

type fakeDesktop struct {
	widgetipc.Desktop
	shown chan widgetipc.Toast
}

func (d fakeDesktop) ShowToast(toast widgetipc.Toast) error {
	d.shown <- toast
	return nil
}

func TestTheShellShowsAToastOverTheBus(t *testing.T) {
	bus := dbustest.Start(t)
	dial := func() (*dbus.Conn, error) { return bus.Conn(t), nil }
	if err := showToastOver(dial, osdSampleToast()); !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("without lys-shell showing a toast says %v", err)
	}
	desktop := fakeDesktop{shown: make(chan widgetipc.Toast, 1)}
	shellbustest.Serve(t, bus.Conn(t), widgetipc.NewDaemon(desktop, widgetipc.Configured{}).Export)
	if err := showToastOver(dial, osdSampleToast()); err != nil {
		t.Fatal(err)
	}
	if got := waittest.For(t, desktop.shown, "the toast"); !reflect.DeepEqual(got, osdSampleToast()) {
		t.Errorf("the shell shows %+v, want %+v", got, osdSampleToast())
	}
}
