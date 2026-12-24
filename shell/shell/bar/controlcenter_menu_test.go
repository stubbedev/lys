package bar

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/ui/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

var controlCenterSize = widget.Size{W: 420, H: 900}

// controlCenterMenu right-clicks target in the open control center:
// the entries of the menu that opened, nil when none did.
func controlCenterMenu(t *testing.T, v *controlCenterView, target widget.Boundser) []widget.MenuItem {
	t.Helper()
	return onHeadlessLoop(v.ctx.loop, func() []widget.MenuItem { return menutest.RightClick(t, v, target, controlCenterSize) })
}

func TestControlCenterTilesOpenMenusOfTheirSwitchAndPage(t *testing.T) {
	ctx := controlCenterContext(t, config.Defaults())
	bt := ctx.Bluetooth.(*fakeBluetooth)
	radios := laptopRadios()
	v := openControlCenter(t, ctx, radios)
	btName := shelllocale.T("dropdown-dashboard-bluetooth")
	details := shelllocale.T("dropdown-control-center-details", i18n.Str("section", btName))
	btTile := controlTileTitled(v, btName)

	items := controlCenterMenu(t, v, btTile)
	if got := menutest.Labels(items); !slices.Equal(got, []string{btName, details}) {
		t.Fatalf("the Bluetooth tile's menu is %q, want its switch and its page", got)
	}
	if sw := menutest.Entry(t, items, btName); sw.Kind != widget.ItemCheck || sw.IsChecked() {
		t.Errorf("the Bluetooth entry is kind %v checked %v, want an unchecked check entry while it is off", sw.Kind, sw.IsChecked())
	}
	onHeadlessLoop(ctx.loop, func() bool { menutest.Choose(t, items, btName); return true })
	waitHeadless(t, ctx.loop, "Bluetooth switched on", func() bool { return slices.Equal(bt.Calls(), []string{"enable"}) })

	items = controlCenterMenu(t, v, btTile)
	onHeadlessLoop(ctx.loop, func() bool { menutest.Choose(t, items, details); return true })
	if onHeadlessLoop(ctx.loop, func() bool { return v.shown == nil || v.shown.name != "bluetooth" }) {
		t.Error("the tile's page entry did not open the Bluetooth page")
	}
	onHeadlessLoop(ctx.loop, func() bool { v.back(); return true })

	airplaneName := shelllocale.T("dropdown-dashboard-airplane")
	airplane := controlTileTitled(v, airplaneName)
	if got := menutest.Labels(controlCenterMenu(t, v, airplane)); !slices.Equal(got, []string{airplaneName}) {
		t.Errorf("the airplane tile's menu is %q, want its switch alone: it has no page", got)
	}
	items = controlCenterMenu(t, v, airplane)
	onHeadlessLoop(ctx.loop, func() bool { menutest.Choose(t, items, airplaneName); return true })
	waitHeadless(t, ctx.loop, "airplane mode on", func() bool { return airplane.HasClass("active") })
	if sw := menutest.Entry(t, controlCenterMenu(t, v, btTile), btName); sw.Enabled() {
		t.Error("the Bluetooth entry takes a press while airplane mode holds it")
	}
}

func TestControlCenterSliderCardsOfferTheirButtonsAndOpenNothingElsewhere(t *testing.T) {
	ctx := controlCenterContext(t, config.Defaults())
	v := openControlCenter(t, ctx, laptopRadios())
	titled := func(section string) widget.Boundser {
		return onHeadlessLoop(ctx.loop, func() widget.Boundser {
			return findByClass(findByClass(v.main, section), "control-section-title").(widget.Boundser)
		})
	}
	if got, want := menutest.Labels(controlCenterMenu(t, v, titled("control-center-sound"))), []string{audioMuteLabel(false), audioOutput.pickerTitle()}; !slices.Equal(got, want) {
		t.Errorf("the sound card's menu is %q, want %q", got, want)
	}
	if got, want := menutest.Labels(controlCenterMenu(t, v, titled("control-center-brightness"))), []string{shelllocale.T("dropdown-brightness-title")}; !slices.Equal(got, want) {
		t.Errorf("the display card's menu is %q, want %q", got, want)
	}
	header := onHeadlessLoop(ctx.loop, func() widget.Boundser { return findByClass(v.main, "dropdown-header").(widget.Boundser) })
	if items := controlCenterMenu(t, v, header); items != nil {
		t.Errorf("the header opened %q", menutest.Labels(items))
	}
}
