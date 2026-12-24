package bar

import (
	"slices"
	"syscall"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/ui/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

func TestACapturingAppsRowOpensAMenuOfItsButtons(t *testing.T) {
	v, _, signals := cameraDropdown(t, nil)
	size := widget.Size{W: 420, H: 900}
	menu := func() []widget.MenuItem {
		return onHeadlessLoop(v.ctx.loop, func() []widget.MenuItem {
			row := treetest.WithClass(v.capture, "audio-capture-row")[0].(widget.Boundser)
			return menutest.RightClick(t, v, row, size)
		})
	}
	end, cancel := shelllocale.T("dropdown-privacy-end"), shelllocale.T("dropdown-privacy-cancel")
	items := menu()
	if got := menutest.Labels(items); !slices.Equal(got, []string{end}) {
		t.Fatalf("the camera row's menu is %q, want End", got)
	}
	onHeadlessLoop(v.ctx.loop, func() bool { menutest.Choose(t, items, end); return true })
	if len(*signals) != 0 {
		t.Fatalf("End from the menu sent %v before the row confirmed", *signals)
	}
	items = menu()
	if got := menutest.Labels(items); !slices.Equal(got, []string{cancel, end}) {
		t.Fatalf("the confirming row's menu is %q, want Cancel and End", got)
	}
	onHeadlessLoop(v.ctx.loop, func() bool { menutest.Choose(t, items, end); return true })
	if !slices.Equal(*signals, []syscall.Signal{syscall.SIGTERM}) {
		t.Errorf("the confirmed End sent %v, want SIGTERM", *signals)
	}
	heading := onHeadlessLoop(v.ctx.loop, func() widget.Boundser { return treetest.WithClass(v, "dropdown-header")[0].(widget.Boundser) })
	if items := onHeadlessLoop(v.ctx.loop, func() []widget.MenuItem { return menutest.RightClick(t, v, heading, size) }); items != nil {
		t.Errorf("the header opened %q", menutest.Labels(items))
	}
}
