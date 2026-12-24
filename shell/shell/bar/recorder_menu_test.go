package bar

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/recorder/devicechoice"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/ui/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

func TestRecorderSwitchRowsAndControlsOpenMenus(t *testing.T) {
	ctx, log, _ := recorderTestCtx(t, []devicechoice.DeviceChoice{{ID: "", Label: "Automatic"}})
	v := openView(t, ctx, recorderDropdown).(*recorderView)
	size := widget.Size{W: 420, H: 1000}
	menu := func(target widget.Boundser) []widget.MenuItem {
		return onHeadlessLoop(ctx.loop, func() []widget.MenuItem { return menutest.RightClick(t, v, target, size) })
	}
	micRow := treetest.WithClass(v, "recorder-row")[0].(widget.Boundser)
	micSwitch := treetest.First[*widget.Switch](t, micRow.(widget.Widget))
	name := shelllocale.T("dropdown-recorder-microphone")
	items := menu(micRow)
	if got := menutest.Labels(items); !slices.Equal(got, []string{name}) {
		t.Fatalf("the microphone row's menu is %q, want its switch", got)
	}
	was := micSwitch.On()
	if e := menutest.Entry(t, items, name); e.Kind != widget.ItemCheck || e.IsChecked() != was {
		t.Errorf("the switch entry is kind %v checked %v, want a check entry showing %v", e.Kind, e.IsChecked(), was)
	}
	onHeadlessLoop(ctx.loop, func() bool { menutest.Choose(t, items, name); return true })
	if micSwitch.On() == was || log.get(recorderPathMic) != !was {
		t.Errorf("choosing the entry left the switch %v and wrote %v, want it flipped and written", micSwitch.On(), log.get(recorderPathMic))
	}

	controls := treetest.WithClass(v, "recorder-controls")[0].(widget.Boundser)
	want := []string{shelllocale.T("dropdown-recorder-record"), shelllocale.T("dropdown-recorder-pause"), shelllocale.T("dropdown-recorder-replay-save")}
	items = menu(controls)
	if got := menutest.Labels(items); !slices.Equal(got, want) {
		t.Fatalf("the controls' menu is %q, want %q", got, want)
	}
	if menutest.Entry(t, items, want[1]).Enabled() {
		t.Error("Pause is offered while nothing records")
	}
	onHeadlessLoop(ctx.loop, func() bool { menutest.Choose(t, items, want[0]); return true })
	waitHeadless(t, ctx.loop, "recording", func() bool { return v.status.Visible() })
	doOnLoopOf(ctx, v.record.OnClick)
	waitHeadless(t, ctx.loop, "stopped", func() bool { return !v.status.Visible() })

	position := treetest.WithClass(v, "recorder-position")[0].(widget.Boundser)
	if items := menu(position); items != nil {
		t.Errorf("the position row opened %q", menutest.Labels(items))
	}
}
