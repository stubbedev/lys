package bar

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/ui/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

var audioDropdownSize = widget.Size{W: 420, H: 700}

func TestAudioRowsContextMenus(t *testing.T) {
	srv, svc := audioFixture(t)
	ctx := newTestContext(t, config.Defaults())
	ctx.Pulse = svc
	v := openView(t, ctx, audioDropdown).(*audioView)
	waitHeadless(t, v.ctx.loop, "the output and its app", func() bool { return v.output.item.Visible() && len(v.apps.items.held) == 1 })
	firefox := onHeadlessLoop(v.ctx.loop, func() *appVolumeItem { return v.apps.items.at(pulse.StreamKey{Index: 40, Type: pulse.StreamPlayback}) })

	var output, app, title []widget.MenuItem
	doOnLoopOf(ctx, func() {
		output = menutest.RightClick(t, v, v.output.item, audioDropdownSize)
		app = menutest.RightClick(t, v, firefox.item, audioDropdownSize)
		title = menutest.RightClick(t, v, findByClass(v, "dropdown-header").(widget.Boundser), audioDropdownSize)
	})
	mute := shelllocale.T("dropdown-audio-mute")
	if got, want := menutest.Labels(output), []string{mute, audioOutput.pickerTitle()}; !slices.Equal(got, want) {
		t.Fatalf("the output menu = %q, want %q", got, want)
	}
	if got := menutest.Labels(app); !slices.Equal(got, []string{mute}) {
		t.Fatalf("the app menu = %q", got)
	}
	if title != nil {
		t.Errorf("a right click on the title opened %q", menutest.Labels(title))
	}

	doOnLoopOf(ctx, func() { menutest.Choose(t, output, mute) })
	waitHeadless(t, ctx.loop, "the output muted", func() bool { s, _ := srv.Sink(1); return s.Mute })
	doOnLoopOf(ctx, func() { menutest.Choose(t, app, mute) })
	waitHeadless(t, ctx.loop, "the app muted", func() bool { s, _ := srv.SinkInput(40); return s.Mute })
	waitHeadless(t, ctx.loop, "the output shown muted", func() bool { return v.output.device.muted })
	var muted []widget.MenuItem
	doOnLoopOf(ctx, func() { muted = menutest.RightClick(t, v, v.output.item, audioDropdownSize) })
	menutest.Entry(t, muted, shelllocale.T("dropdown-audio-unmute"))

	doOnLoopOf(ctx, func() { menutest.Choose(t, output, audioOutput.pickerTitle()) })
	if page := onHeadlessLoop(v.ctx.loop, v.pages.Visible); page != audioOutput.page() {
		t.Errorf("the picker entry opened page %q", page)
	}
}

func TestAudioDeviceOptionContextMenu(t *testing.T) {
	srv, svc := audioFixture(t)
	ctx := newTestContext(t, config.Defaults())
	ctx.Pulse = svc
	v := openView(t, ctx, audioDropdown).(*audioView)
	p := v.pickers[audioOutput]
	waitHeadless(t, v.ctx.loop, "both outputs listed", func() bool { return len(pickerRows(p)) == 2 })
	doOnLoopOf(ctx, func() { v.showPage(audioOutput.page()) })
	setDefault := shelllocale.T("dropdown-audio-set-default")
	menus := map[string][]widget.MenuItem{}
	doOnLoopOf(ctx, func() {
		for _, row := range pickerRows(p) {
			menus[itemText(row, "title")] = menutest.RightClick(t, v, row.(widget.Boundser), audioDropdownSize)
		}
	})
	if menutest.Entry(t, menus["Speakers"], setDefault).Enabled() {
		t.Error("the default device offers to become the default")
	}
	doOnLoopOf(ctx, func() { menutest.Choose(t, menus["Headset"], setDefault) })
	waitHeadless(t, ctx.loop, "the headset the default", func() bool { sink, _ := srv.Defaults(); return sink == "bt" })
	if page := onHeadlessLoop(v.ctx.loop, v.pages.Visible); page != "main" {
		t.Errorf("setting the default left page %q, want main", page)
	}
}
