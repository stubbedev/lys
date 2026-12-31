package bar

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/backlight/backlighttest"
	"github.com/stubbedev/lys/desktop/service/bluetooth"
	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/internal/notifytest"
	"github.com/stubbedev/lys/shell/service/brightness"
	"github.com/stubbedev/lys/ui/widget"
)

// listedPulse is a fakePulseSource that also lists its devices and
// streams, as the audio page reads them: dev the one output and input
// unless reading the defaults fails, then none, and no streams.
type listedPulse struct{ *fakePulseSource }

func (f listedPulse) OutputDevices() []pulse.OutputDevice {
	if f.err != nil {
		return nil
	}
	return []pulse.OutputDevice{{Device: f.dev}}
}

func (f listedPulse) InputDevices() []pulse.InputDevice {
	if f.err != nil {
		return nil
	}
	return []pulse.InputDevice{{Device: f.dev}}
}

func (listedPulse) PlaybackStreams() []pulse.AudioStream { return nil }

func (listedPulse) RecordingStreams() []pulse.AudioStream { return nil }

// openControlCenter builds and opens the control center on radios, as
// its popover's opening would, and reads its services once.
func openControlCenter(t *testing.T, ctx ModuleContext, radios radioSource) *controlCenterView {
	t.Helper()
	v := openView(t, ctx, func(ctx ModuleContext) *controlCenterView { return newControlCenterDropdown(ctx, radios) })
	doOnLoopOf(ctx, v.refreshAll)
	return v
}

// controlCenterContext is a context with every service the control
// center shows there: a powered-off Bluetooth adapter, do not disturb
// off, a speaker that is also the microphone, one backlight, and a
// playing player.
func controlCenterContext(t *testing.T, cfg *config.Config) ModuleContext {
	t.Helper()
	ctx := newTestContext(t, cfg)
	ctx.Bluetooth = newFakeBluetooth(bluetooth.State{Available: true})
	ctx.Notifications = notifytest.NewService(t)
	ctx.Notifications.SetDND(false)
	ctx.Pulse = listedPulse{&fakePulseSource{dev: pulse.Device{Description: "Speakers", Volume: pct(40)}, ticks: make(chan struct{}, 2)}}
	ctx.Brightness = backlighttest.NewSource(brightness.Device{Name: "intel_backlight", Type: brightness.TypeRaw, Brightness: 50, Max: 100})
	ctx.Media = newFakeMedia(mpris.Player{BusName: "org.mpris.MediaPlayer2.x", Title: "Song", Artist: "Band", State: mpris.StatePlaying})
	return ctx
}

// controlCenterSections are the classes of the sections the main page
// shows, top to bottom.
func controlCenterSections(v *controlCenterView) []string {
	return onHeadlessLoop(v.ctx.loop, func() []string {
		var shown []string
		box := findByClass(v.main, "control-center-content-box").(*widget.Box)
		for _, w := range box.Children() {
			for _, s := range []config.ControlCenterSection{config.ControlCenterTiles, config.ControlCenterSound, config.ControlCenterMicrophone, config.ControlCenterBrightness, config.ControlCenterMedia} {
				if w.(*widget.Box).HasClass("control-center-"+string(s)) && w.(*widget.Box).Visible() {
					shown = append(shown, string(s))
				}
			}
		}
		return shown
	})
}

// controlTileTitled is the tile on screen titled title, nil for none.
func controlTileTitled(v *controlCenterView, title string) *widget.Box {
	return onHeadlessLoop(v.ctx.loop, func() *widget.Box {
		var tile *widget.Box
		walkTree(v.main, func(w widget.Widget) bool {
			box, ok := w.(*widget.Box)
			if !ok || !box.HasClass("control-tile") {
				return tile == nil
			}
			if l, ok := findByClass(box, "control-tile-title").(*widget.Label); ok && l.Text() == title {
				tile = box
			}
			return false
		})
		return tile
	})
}

// tileButton is the tile's button carrying class.
func tileButton(t *testing.T, tile *widget.Box, class string) *widget.Button {
	t.Helper()
	b, ok := findByClass(tile, class).(*widget.Button)
	if !ok {
		t.Fatalf("the tile has no %s button", class)
	}
	return b
}

func click(loop eventLoop, b *widget.Button) {
	onHeadlessLoop(loop, func() bool { b.OnClick(); return true })
}

func TestControlCenterShowsEverySectionWhileItsDeviceIsThere(t *testing.T) {
	v := openControlCenter(t, controlCenterContext(t, config.Defaults()), laptopRadios())
	want := []string{"tiles", "brightness", "sound", "microphone", "media"}
	if got := controlCenterSections(v); !slices.Equal(got, want) {
		t.Fatalf("sections = %v, want %v", got, want)
	}
	for _, title := range []string{shelllocale.T("dropdown-dashboard-bluetooth"), shelllocale.T("dropdown-dashboard-airplane"), shelllocale.T("dropdown-dashboard-dnd")} {
		if controlTileTitled(v, title) == nil {
			t.Errorf("no %s tile", title)
		}
	}
}

func TestControlCenterSectionsFollowTheConfiguredOrder(t *testing.T) {
	cfg := config.Defaults()
	cfg.ControlCenter.Sections = []config.ControlCenterSection{config.ControlCenterMedia, config.ControlCenterSound, config.ControlCenterTiles, config.ControlCenterMedia}
	v := openControlCenter(t, controlCenterContext(t, cfg), laptopRadios())
	if got, want := controlCenterSections(v), []string{"media", "sound", "tiles"}; !slices.Equal(got, want) {
		t.Errorf("sections = %v, want %v: the listed order, the repeat once, the rest left out", got, want)
	}
	if v.reads&(readSource|readBrightness) != 0 {
		t.Errorf("reads %b: the left-out microphone and brightness are read", v.reads)
	}
	cfg = config.Defaults()
	cfg.ControlCenter.Sections = nil
	empty := openControlCenter(t, controlCenterContext(t, cfg), laptopRadios())
	if got := controlCenterSections(empty); len(got) != 0 || len(empty.details) != 0 || empty.reads != 0 {
		t.Errorf("no sections: shown %v, %d pages, reads %b, want none", got, len(empty.details), empty.reads)
	}
}

// A section or tile whose device is absent is not there: no Bluetooth
// adapter, an adapter BlueZ reports unavailable, no backlight, no
// microphone, no player, no kill switch, no notifications.
func TestControlCenterHidesWhatHasNoDevice(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	ctx.Pulse = listedPulse{&fakePulseSource{err: pulse.ErrNoDefaultDevice, ticks: make(chan struct{}, 2)}}
	v := openControlCenter(t, ctx, &fakeRadios{})
	if got, want := controlCenterSections(v), []string{"sound"}; !slices.Equal(got, want) {
		t.Errorf("sections without devices = %v, want only %v", got, want)
	}
	for _, title := range []string{shelllocale.T("dropdown-dashboard-bluetooth"), shelllocale.T("dropdown-dashboard-airplane"), shelllocale.T("dropdown-dashboard-dnd")} {
		if controlTileTitled(v, title) != nil {
			t.Errorf("the %s tile shows without its device", title)
		}
	}
	for _, d := range v.details {
		if d.name == "bluetooth" {
			t.Error("the Bluetooth page is built without an adapter")
		}
	}
	if desc := onHeadlessLoop(v.ctx.loop, func() string {
		return findByClass(findByClass(v.main, "control-center-sound"), "control-section-title").(*widget.Item).Description()
	}); desc != shelllocale.T("dropdown-dashboard-no-device") {
		t.Errorf("sound without an output says %q, want the no-device text", desc)
	}

	ctx = controlCenterContext(t, cfg)
	ctx.Bluetooth = newFakeBluetooth(bluetooth.State{Available: false})
	ctx.Brightness = backlighttest.NewSource()
	v = openControlCenter(t, ctx, laptopRadios())
	if controlTileTitled(v, shelllocale.T("dropdown-dashboard-bluetooth")) != nil {
		t.Error("the Bluetooth tile shows while BlueZ has no adapter")
	}
	if slices.Contains(controlCenterSections(v), "brightness") {
		t.Error("the display section shows without a backlight")
	}
}

func TestControlCenterTilesDriveTheirServices(t *testing.T) {
	ctx := controlCenterContext(t, config.Defaults())
	bt := ctx.Bluetooth.(*fakeBluetooth)
	radios := laptopRadios()
	v := openControlCenter(t, ctx, radios)

	btTile := controlTileTitled(v, shelllocale.T("dropdown-dashboard-bluetooth"))
	click(ctx.loop, tileButton(t, btTile, "control-tile-toggle"))
	waitHeadless(t, ctx.loop, "Bluetooth switched on", func() bool { return slices.Equal(bt.Calls(), []string{"enable"}) })
	waitHeadless(t, ctx.loop, "the Bluetooth toggle free after its write", tileButton(t, btTile, "control-tile-toggle").Enabled)
	bt.setState(bluetooth.State{Available: true, Enabled: true, Connected: []string{"AA"}, Devices: []bluetooth.Device{{Address: "AA", Alias: "Headphones", Connected: true}}})
	doOnLoopOf(ctx, v.refreshAll)
	if !onHeadlessLoop(ctx.loop, func() bool { return btTile.HasClass("active") }) {
		t.Error("the Bluetooth tile is not active with the adapter on")
	}
	if state := onHeadlessLoop(ctx.loop, func() string { return findByClass(btTile, "control-tile-state").(*widget.Label).Text() }); state != "Headphones" {
		t.Errorf("the Bluetooth tile says %q, want the connected device", state)
	}
	click(ctx.loop, tileButton(t, btTile, "control-tile-toggle"))
	waitHeadless(t, ctx.loop, "Bluetooth switched off", func() bool { return slices.Equal(bt.Calls(), []string{"enable", "disable"}) })

	dnd := controlTileTitled(v, shelllocale.T("dropdown-dashboard-dnd"))
	click(ctx.loop, tileButton(t, dnd, "control-tile-body"))
	if !ctx.Notifications.DND() {
		t.Error("the Do Not Disturb tile did not turn it on")
	}

	airplane := controlTileTitled(v, shelllocale.T("dropdown-dashboard-airplane"))
	click(ctx.loop, tileButton(t, airplane, "control-tile-body"))
	waitHeadless(t, ctx.loop, "airplane mode on", func() bool { return airplane.HasClass("active") })
	if got := radios.writes(); !slices.Equal(got, []bool{true}) {
		t.Errorf("airplane writes = %v, want [true]", got)
	}
	if onHeadlessLoop(ctx.loop, tileButton(t, btTile, "control-tile-toggle").Enabled) {
		t.Error("the Bluetooth toggle takes a press in airplane mode")
	}
	if !onHeadlessLoop(ctx.loop, tileButton(t, btTile, "control-tile-body").Enabled) {
		t.Error("airplane mode closed the way to the Bluetooth page")
	}
	click(ctx.loop, tileButton(t, btTile, "control-tile-toggle"))
	click(ctx.loop, tileButton(t, airplane, "control-tile-body"))
	waitHeadless(t, ctx.loop, "airplane mode off", func() bool { return !airplane.HasClass("active") })
	waitHeadless(t, ctx.loop, "the Bluetooth toggle free out of airplane mode", tileButton(t, btTile, "control-tile-toggle").Enabled)
	click(ctx.loop, tileButton(t, btTile, "control-tile-toggle"))
	waitHeadless(t, ctx.loop, "the Bluetooth toggle free after its write", tileButton(t, btTile, "control-tile-toggle").Enabled)
	if got, want := bt.Calls(), []string{"enable", "disable", "disable"}; !slices.Equal(got, want) {
		t.Errorf("BlueZ calls = %v, want %v: a press of the held toggle reached BlueZ, or the freed one did not", got, want)
	}
}

func TestTheNetworkTileShowsTheLinkInUse(t *testing.T) {
	cfg := plainIcons().Network
	wifi := &panelSwitch{labelID: "dropdown-dashboard-wifi", offIcon: "off", onIcon: "on", has: true, on: true}
	wifiUp := network.Snapshot{HasWifi: true, WifiEnabled: true, Wifi: network.StatusConnected, WifiSSID: "home", WifiStrength: 90, Primary: network.ConnectionWifi}
	face := networkTileFace(cfg, panelReadings{network: wifiUp, networkOK: true}, wifi)
	if !face.shown || !face.active || face.title != shelllocale.T("dropdown-dashboard-wifi") || face.state != "home" {
		t.Errorf("wifi in use: %+v, want the active Wi-Fi tile naming home", face)
	}
	wired := wifiUp
	wired.HasWired, wired.Wired, wired.Primary = true, network.StatusConnected, network.ConnectionWired
	face = networkTileFace(cfg, panelReadings{network: wired, networkOK: true}, wifi)
	if !face.shown || !face.active || face.title != shelllocale.T("dropdown-dashboard-network-ethernet") || face.state != shelllocale.T("bar-network-wired") {
		t.Errorf("wired in use: %+v, want the Ethernet tile", face)
	}
	wifi.on = false
	face = networkTileFace(cfg, panelReadings{network: network.Snapshot{HasWifi: true, HasWired: true, Primary: network.ConnectionWifi}, networkOK: true}, wifi)
	if !face.shown || face.active || face.title != shelllocale.T("dropdown-dashboard-wifi") || face.state != shelllocale.T("dropdown-control-center-off") {
		t.Errorf("wifi off beside idle wired: %+v, want the inactive Wi-Fi tile saying off", face)
	}
	wifi.has = false
	face = networkTileFace(cfg, panelReadings{network: network.Snapshot{HasWired: true, Wired: network.StatusDisconnected}, networkOK: true}, wifi)
	if !face.shown || face.active || face.title != shelllocale.T("dropdown-dashboard-network-ethernet") {
		t.Errorf("wired alone: %+v, want the inactive Ethernet tile", face)
	}
	face = networkTileFace(cfg, panelReadings{}, wifi)
	if face.shown {
		t.Errorf("no wifi device and no read: %+v, want no tile", face)
	}
}

func TestTheNetworkTileWearsTheAnimatedIconInTheLinksState(t *testing.T) {
	cfg := config.Defaults().Network
	wifi := &panelSwitch{labelID: "dropdown-dashboard-wifi", offIcon: "off", onIcon: "on", has: true, on: true}
	wifiUp := network.Snapshot{HasWifi: true, WifiEnabled: true, Wifi: network.StatusConnected, WifiSSID: "home", WifiStrength: 90, Primary: network.ConnectionWifi}
	want := config.IconChoice{Name: config.WifiAnimatedIcon, State: config.WifiFull}
	if got := networkTileFace(cfg, panelReadings{network: wifiUp, networkOK: true}, wifi).icon; got != want {
		t.Errorf("full-strength wifi tile icon = %+v, want %+v", got, want)
	}
	wired := wifiUp
	wired.HasWired, wired.Wired, wired.Primary = true, network.StatusConnected, network.ConnectionWired
	want = config.IconChoice{Name: config.WiredAnimatedIcon, State: config.WiredConnected}
	if got := networkTileFace(cfg, panelReadings{network: wired, networkOK: true}, wifi).icon; got != want {
		t.Errorf("wired tile icon = %+v, want %+v", got, want)
	}
	wifi.on = false
	want = config.IconChoice{Name: "off"}
	if got := networkTileFace(cfg, panelReadings{network: wifiUp, networkOK: true}, wifi).icon; got != want {
		t.Errorf("switched-off wifi tile icon = %+v, want the switch's off glyph with no state, %+v", got, want)
	}
}

func TestControlCenterOpensASectionInItsPlaceAndGoesBack(t *testing.T) {
	ctx := controlCenterContext(t, config.Defaults())
	v := openControlCenter(t, ctx, laptopRadios())
	page := func() string { return onHeadlessLoop(v.ctx.loop, v.pages.Visible) }

	btTile := controlTileTitled(v, shelllocale.T("dropdown-dashboard-bluetooth"))
	click(ctx.loop, tileButton(t, btTile, "control-tile-body"))
	if page() != "bluetooth" || v.shown == nil {
		t.Fatalf("the Bluetooth tile opened page %q, want bluetooth", page())
	}
	btPage := v.shown.content.(*btDropdownRoot).d
	if btPage.hide == nil {
		t.Error("the Bluetooth page does not follow its service while shown")
	}
	click(v.ctx.loop, v.shown.back)
	if page() != controlCenterMain || v.shown != nil {
		t.Fatalf("back left page %q, want the main page", page())
	}
	if btPage.hide != nil {
		t.Error("the Bluetooth page still follows its service after back")
	}

	for _, tc := range []struct {
		section, picker string
	}{{"control-center-sound", audioOutput.page()}, {"control-center-microphone", audioInput.page()}} {
		item := onHeadlessLoop(v.ctx.loop, func() *widget.Item {
			return findByClass(findByClass(v.main, tc.section), "control-section-title").(*widget.Item)
		})
		onHeadlessLoop(btPage.ctx.loop, func() bool { item.ClickAt(widget.Point{}); return true })
		if page() != "audio" || onHeadlessLoop(v.ctx.loop, v.audio.pages.Visible) != tc.picker {
			t.Errorf("%s opened page %q at %q, want the audio page at %q", tc.section, page(), onHeadlessLoop(v.ctx.loop, v.audio.pages.Visible), tc.picker)
		}
		hideView(ctx, v)
		if page() != controlCenterMain || v.audio.hide != nil {
			t.Errorf("a closing popover left page %q, the audio page following %v, want the main page", page(), v.audio.hide != nil)
		}
		reopenView(ctx, v)
	}

	display := onHeadlessLoop(v.ctx.loop, func() *widget.Item {
		return findByClass(findByClass(v.main, "control-center-brightness"), "control-section-title").(*widget.Item)
	})
	onHeadlessLoop(btPage.ctx.loop, func() bool { display.ClickAt(widget.Point{}); return true })
	if page() != "brightness" {
		t.Errorf("the display section opened page %q, want brightness", page())
	}
	if v.NavigateFocus(v.shown.back, widget.KeyDown) != nil {
		t.Error("the arrows of a section's page move through the main page")
	}
	closeView(ctx, v)
	if page() != controlCenterMain {
		t.Errorf("a released control center shows page %q", page())
	}
	if v.audio.life.Err() == nil || btPage.life.Err() == nil {
		t.Error("a page outlives the released control center")
	}
}

// The control-center module is the icon-only button whose left click
// opens its dropdown.
func TestTheControlCenterModuleOpensItsDropdown(t *testing.T) {
	rig := newDashboardRig(t)
	rig.reg.builders[config.DropdownControlCenter] = func(ctx ModuleContext) widget.Widget { return newControlCenterDropdown(ctx, &fakeRadios{}) }
	ctx := rig.reg.ctx
	ctx.Dropdowns, ctx.Connector = rig.reg, dashboardRigOutput
	btn := apptest.On(rig.a, func() *barButton {
		if err := appendModule(rig.anchor, config.BarItem{Module: config.ModuleControlCenter}, ctx); err != nil {
			t.Fatalf("mount the control center: %v", err)
		}
		b, _ := findByClass(rig.anchor, "control-center").(*widget.Box).Children()[0].(*barButton)
		return b
	})
	if btn == nil {
		t.Fatal("the module is no bar button")
	}
	if icon := apptest.On(rig.a, func() string { return shownIcon(btn).Name() }); icon != rig.reg.cfg.ControlCenter.IconName {
		t.Fatalf("the module shows %q, want its icon %q", icon, rig.reg.cfg.ControlCenter.IconName)
	}
	apptest.Until(t, rig.a, "the button is laid out", func() bool { return btn.Bounds().W > 0 })
	apptest.On(rig.a, func() bool { btn.KeyAction(widget.KeyEnter, 0); return true })
	apptest.Until(t, rig.a, "the control center opened", func() bool {
		rig.reg.mu.Lock()
		defer rig.reg.mu.Unlock()
		_, built := rig.reg.instances[config.DropdownControlCenter]
		return rig.reg.opened[dashboardRigOutput].name == config.DropdownControlCenter && built
	})
}

// laidOutControlCenter is the control center styled by the bar's
// stylesheet, still, and laid out w pixels wide.
func laidOutControlCenter(t *testing.T, w int) *controlCenterView {
	t.Helper()
	cfg := config.Defaults()
	cfg.Animations.Enabled = false
	isolateConfigDir(t)
	ctx := controlCenterContext(t, cfg)
	ctx.Theme = newAppTheme(t, cfg)
	v := openControlCenter(t, ctx, laptopRadios())
	doOnLoopOf(ctx, func() {
		root := widget.NewBox(widget.Column, 0, 0)
		root.Append(v, false)
		ctx.Theme.Attach(root)
		for range 2 {
			widget.SizeWithin(root, widget.Size{W: w, H: 1 << 12})
			root.Arrange(render.Rect{W: w, H: 1 << 12})
			widget.CollectDamage(root)
		}
	})
	return v
}

// The control center's sections share one inset: a slider section's
// title starts in the column its row's glyph is drawn in, every
// slider's track starts at the same x, a section's chevron takes the
// clicks on it, a tile's glyph sits in the middle of its circle, and a
// tile's body reaches the tile's edges, so its hover and its clicks do.
func TestTheControlCenterLinesItsSectionsUp(t *testing.T) {
	v := laidOutControlCenter(t, 360)
	onHeadlessLoop(v.ctx.loop, func() bool {
		var tracks []int
		for _, section := range []string{"control-center-brightness", "control-center-sound", "control-center-microphone"} {
			card := findByClass(v.main, section)
			title := boundsOf(findByClass(findByClass(card, "control-section-title"), "title"))
			row := findByClass(card, "dashboard-slider-row").(*widget.Box)
			icons := treetest.All[*widget.Icon](row)
			if len(icons) == 0 {
				t.Errorf("%s: the slider row has no glyph", section)
				continue
			}
			glyph := boundsOf(icons[0])
			if drawn := midX(glyph) - itemIconPx/2; abs(title.X-drawn) > 1 {
				t.Errorf("%s: the title starts at x %d, its row's glyph is drawn from x %d", section, title.X, drawn)
			}
			if n := len(treetest.All[*widget.Icon](findByClass(card, "control-section-title"))); n != 1 {
				t.Errorf("%s: the title row holds %d icons, want only its chevron", section, n)
			}
			opener := findByClass(findByClass(card, "control-section-title"), "control-section-open")
			if at := boundsOf(opener); v.HitTest(widget.Point{X: midX(at), Y: midY(at)}) != opener {
				t.Errorf("%s: a click on the chevron lands on %T, not on the chevron's button", section, v.HitTest(widget.Point{X: midX(at), Y: midY(at)}))
			}
			tracks = append(tracks, boundsOf(findByClass(row, "dashboard-slider")).X)
		}
		if len(tracks) != 3 || tracks[0] != tracks[1] || tracks[1] != tracks[2] {
			t.Errorf("the sliders' tracks start at x %v, want one x", tracks)
		}
		for _, tile := range treetest.WithClass(v.main, "control-tile") {
			box := boundsOf(tile)
			for _, body := range treetest.WithClass(tile, "control-tile-body") {
				b := boundsOf(body)
				if b.Y-box.Y > 1 || box.Y+box.H-(b.Y+b.H) > 1 || box.X+box.W-(b.X+b.W) > 1 {
					t.Errorf("a tile %+v holds its body at %+v, short of its edges", box, b)
				}
			}
			for _, circle := range treetest.WithClass(tile, "control-tile-icon") {
				c, icon := boundsOf(circle), boundsOf(treetest.All[*widget.Icon](circle)[0])
				if abs(midX(c)-midX(icon)) > 1 || abs(midY(c)-midY(icon)) > 1 {
					t.Errorf("a tile's glyph %+v sits off the middle of its circle %+v", icon, c)
				}
			}
		}
		return true
	})
}
