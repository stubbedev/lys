package bar

import (
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/power/energy"
	"github.com/stubbedev/lys/shell/shell/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

func TestAnEnergyAppQuitsFromItsContextMenuWhenItCanBeQuit(t *testing.T) {
	src := &fakeEnergy{}
	src.set(busyReport(energy.SourceNone), true)
	v := openBatteryEnergy(t, src)
	menus := onHeadlessLoop(v.ctx.loop, func() [][]widget.MenuItem {
		var out [][]widget.MenuItem
		for _, row := range treetest.WithClass(v, "battery-energy-app") {
			out = append(out, menutest.RightClick(t, v.energy.list, row.(widget.Boundser), widget.Size{W: 380, H: 400}))
		}
		return out
	})
	quitLabel := i18n.T("dropdown-battery-energy-quit")
	var quittable [][]widget.MenuItem
	for _, items := range menus {
		if len(items) > 0 {
			quittable = append(quittable, items)
		}
	}
	if len(quittable) != 1 {
		t.Fatalf("%d apps offer a menu, want firefox's alone: docker's scope is the system's", len(quittable))
	}
	onHeadlessLoop(v.ctx.loop, func() bool { menutest.Choose(t, quittable[0], quitLabel); return true })
	waitHeadless(t, v.ctx.loop, "the quit", func() bool { return len(quit(src)) == 1 })
}
