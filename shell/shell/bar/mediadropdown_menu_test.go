package bar

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/ui/menutest"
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
	if !menutest.Entry(t, refused, shelllocale.T("dropdown-media-sources")).Enabled() {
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
	next := shelllocale.T("dropdown-media-next")
	doOnLoopOf(ctx, func() { menutest.Choose(t, items, next) })
	assertCallsOnlyTo(t, source, []string{"next " + controllable.BusName})
}

func TestAMediaSourceRowOpensAMenuThatControlsIt(t *testing.T) {
	source := newFakeMedia(
		mpris.Player{BusName: "org.mpris.MediaPlayer2.vlc", Identity: "VLC"},
		mpris.Player{BusName: "org.mpris.MediaPlayer2.mpv", Identity: "mpv"},
	)
	ctx := newTestContext(t, config.Defaults())
	ctx.Media = source
	v := openView(t, ctx, mediaDropdown).(*mediaView)
	doOnLoopOf(ctx, v.showPicker)
	size := widget.Size{W: 380, H: 500}
	menu := func(target widget.Boundser) []widget.MenuItem {
		return onHeadlessLoop(ctx.loop, func() []widget.MenuItem { return menutest.RightClick(t, v, target, size) })
	}
	label := shelllocale.T("dropdown-media-control-source")
	rows := treetest.WithClass(v.sources, "media-source-option")
	for i, want := range []bool{true, false} {
		items := menu(rows[i].(widget.Boundser))
		if got := menutest.Labels(items); !slices.Equal(got, []string{label}) {
			t.Fatalf("row %d's menu is %q, want %q", i, got, label)
		}
		if e := menutest.Entry(t, items, label); e.Kind != widget.ItemRadio || e.IsChecked() != want {
			t.Errorf("row %d's entry is kind %v checked %v, want a radio entry checked %v", i, e.Kind, e.IsChecked(), want)
		}
	}
	items := menu(rows[1].(widget.Boundser))
	onHeadlessLoop(ctx.loop, func() bool { menutest.Choose(t, items, label); return true })
	if source.active != 1 {
		t.Errorf("the active player is %d, want mpv chosen from its menu", source.active)
	}
	doOnLoopOf(ctx, v.showPicker)
	header := treetest.WithClass(v.sources, "picker-header")[0].(widget.Boundser)
	if items := menu(header); items != nil {
		t.Errorf("the picker's header opened %q", menutest.Labels(items))
	}
}
