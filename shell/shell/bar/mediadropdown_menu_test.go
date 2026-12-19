package bar

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/shell/shell/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

func TestMediaPlayerContextMenu(t *testing.T) {
	refusing, controllable := refusingAndControllablePlayers()
	source := newFakeMedia(refusing, controllable)
	ctx := newTestContext(t, config.Defaults())
	ctx.Media = source
	v := openView(t, ctx, mediaDropdown).(*mediaView)
	size := widget.Size{W: 400, H: 640}
	transport := func() []widget.Widget { return []widget.Widget{v.playPause, v.previous, v.next, v.shuffle, v.loop} }
	labelOf := func(w widget.Widget) string { return w.(*widget.Button).TooltipText() }

	var refused []widget.MenuItem
	doOnLoopOf(ctx, func() { refused = menutest.RightClick(t, v, v.title, size) })
	for _, w := range transport() {
		if menutest.Entry(t, refused, labelOf(w)).Enabled() {
			t.Errorf("a player refusing control offers %q", labelOf(w))
		}
	}
	if !menutest.Entry(t, refused, i18n.T("dropdown-media-sources")).Enabled() {
		t.Error("the sources entry is disabled")
	}

	if err := source.SetActive(controllable.BusName); err != nil {
		t.Fatal(err)
	}
	var items []widget.MenuItem
	doOnLoopOf(ctx, func() {
		v.refresh()
		items = menutest.RightClick(t, v, v.title, size)
	})
	next := i18n.T("dropdown-media-next")
	doOnLoopOf(ctx, func() { menutest.Choose(t, items, next) })
	assertCallsOnlyTo(t, source, []string{"next " + controllable.BusName})
}
