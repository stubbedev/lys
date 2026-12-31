package bar

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/pulse/native"
	"github.com/stubbedev/lys/lib/pulse/pulsetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

func TestAudioVolumeAndInputIcons(t *testing.T) {
	for _, tc := range []struct {
		pct   float64
		muted bool
		want  string
	}{
		{50, true, symbolic.VolumeX},
		{0, false, symbolic.VolumeX},
		{20, false, symbolic.Volume},
		{50, false, symbolic.Volume1},
		{80, false, symbolic.Volume2},
	} {
		if got := audioVolumeIcon(tc.pct, tc.muted); got != tc.want {
			t.Errorf("audioVolumeIcon(%v, %v) = %q, want %q", tc.pct, tc.muted, got, tc.want)
		}
	}
	if audioInputIcon(true) != symbolic.MicOff || audioInputIcon(false) != symbolic.Mic {
		t.Error("input icons")
	}
}

func TestAppDisplayName(t *testing.T) {
	for _, tc := range []struct{ app, stream, want string }{
		{"Firefox", "AudioStream", "Firefox"},
		{"", "AudioStream", "AudioStream"},
		{"spotify", "AudioStream", "Spotify"},
		{"", "", ""},
		{"élan", "", "Élan"},
	} {
		if got := appDisplayName(tc.app, tc.stream); got != tc.want {
			t.Errorf("appDisplayName(%q, %q) = %q, want %q", tc.app, tc.stream, got, tc.want)
		}
	}
}

func TestStreamIcon(t *testing.T) {
	mapped, native := config.AppIconSourceMapped, config.AppIconSourceNative
	for _, tc := range []struct {
		props  map[string]string
		source config.AppIconSource
		want   string
	}{
		{map[string]string{paAppIconName: "firefox"}, mapped, symbolic.LogoFirefox},
		{map[string]string{}, mapped, ""},
		{map[string]string{paAppName: "Microsoft Edge", paAppIconName: "microsoft-edge"}, mapped, symbolic.Globe},
		{map[string]string{paAppIconName: "xyzzy-unknown"}, mapped, "xyzzy-unknown-symbolic"},
		{map[string]string{paAppIconName: "my-app-symbolic"}, mapped, "my-app-symbolic"},
		{map[string]string{paAppIconName: "firefox"}, native, "firefox"},
		{map[string]string{paAppProcessBinary: "spotify"}, native, "spotify"},
		{map[string]string{paAppIconName: "custom-icon", paAppProcessBinary: "myapp"}, native, "custom-icon"},
		{map[string]string{}, native, ""},
	} {
		if got := streamIcon(tc.props, tc.source); got != tc.want {
			t.Errorf("streamIcon(%v, %s) = %q, want %q", tc.props, tc.source, got, tc.want)
		}
	}
	// A native icon the theme lacks falls back to the mapped one; one
	// it has is kept.
	props := map[string]string{paAppIconName: "firefox"}
	if got := resolveStreamIcon(props, native, func(string) bool { return false }); got != symbolic.LogoFirefox {
		t.Errorf("missing native icon = %q, want the mapped one", got)
	}
	if got := resolveStreamIcon(props, native, func(string) bool { return true }); got != "firefox" {
		t.Errorf("present native icon = %q", got)
	}
	if !isEventStream(map[string]string{paStreamRestoreID: paRoleEvent}) || isEventStream(map[string]string{}) {
		t.Error("isEventStream")
	}
}

func TestDeviceIcons(t *testing.T) {
	none := map[string]string{}
	for _, tc := range []struct {
		name, desc string
		props      map[string]string
		want       string
	}{
		{"alsa_output.pci", "Built-in Audio", map[string]string{paFormFactor: "speaker"}, symbolic.Speaker},
		{"alsa_output.pci", "Something", map[string]string{paFormFactor: "headphone"}, symbolic.Headphones},
		{"alsa_output.hdmi", "HDMI", none, symbolic.TV},
		{"bluez_output", "AirPods Pro", none, symbolic.Headset},
		{"alsa_output.pci", "Built-in Audio", none, symbolic.Speaker},
		// An unknown form factor falls through to the name.
		{"alsa_output.hdmi", "x", map[string]string{paFormFactor: "toaster"}, symbolic.TV},
	} {
		if got := outputDeviceIcon(tc.name, tc.desc, tc.props); got != tc.want {
			t.Errorf("outputDeviceIcon(%q, %q) = %q, want %q", tc.name, tc.desc, got, tc.want)
		}
	}
	for _, tc := range []struct {
		name, desc string
		props      map[string]string
		want       string
	}{
		{"bluez_input", "Headset", map[string]string{paFormFactor: "headset"}, symbolic.Headset},
		{"v4l2_input", "USB Webcam", none, symbolic.Webcam},
		{"alsa_input.pci", "Built-in Audio", none, symbolic.Mic},
	} {
		if got := inputDeviceIcon(tc.name, tc.desc, tc.props); got != tc.want {
			t.Errorf("inputDeviceIcon(%q, %q) = %q, want %q", tc.name, tc.desc, got, tc.want)
		}
	}
	ports := []pulse.DevicePort{{Name: "speaker", Description: "Speaker"}}
	if got := activePortDescription("speaker", ports); got != "Speaker" {
		t.Errorf("active port = %q", got)
	}
	if activePortDescription("", ports) != "" || activePortDescription("gone", ports) != "" {
		t.Error("no or unlisted active port: want none")
	}
}

func TestAppVolumeRowsFilterGroupAndSort(t *testing.T) {
	streams := []pulse.AudioStream{
		{Key: pulse.StreamKey{Index: 1}, ApplicationName: "zed", PID: 7, Muted: true},
		{Key: pulse.StreamKey{Index: 2}, ApplicationName: "zed", PID: 7},
		{Key: pulse.StreamKey{Index: 3}, ApplicationName: "bell", Properties: map[string]string{paStreamRestoreID: paRoleEvent}},
		{Key: pulse.StreamKey{Index: 4}, Name: "anon"},
		{Key: pulse.StreamKey{Index: 5}, Name: "anon2"},
		{Key: pulse.StreamKey{Index: 6}, ApplicationName: "zed", PID: 8, Muted: true},
	}
	rows := appVolumeRows(streams, config.AppIconSourceMapped, func(string) bool { return true })
	var got [][]uint32
	var muted []bool
	for _, r := range rows {
		var keys []uint32
		for _, s := range r.streams {
			keys = append(keys, s.key.Index)
		}
		got = append(got, keys)
		muted = append(muted, r.muted)
	}
	want := [][]uint32{{4}, {5}, {1, 2}, {6}}
	if !slices.EqualFunc(got, want, slices.Equal[[]uint32]) {
		t.Errorf("rows = %v, want no event stream, PID 7's two streams in one row, PID 8 its own row, the no-PID streams one row each", got)
	}
	if !slices.Equal(muted, []bool{false, false, false, true}) {
		t.Errorf("muted = %v, want PID 7's row unmuted while one of its streams plays", muted)
	}
}

func TestAnAppRowWritesEveryStreamOfItsProcess(t *testing.T) {
	srv, svc := audioFixture(t)
	second := playback(41, "firefox", 4242)
	second.Volume = native.CVolume{native.VolumeNorm / 2, native.VolumeNorm / 2}
	srv.PutSinkInput(second)
	srv.PutSinkInput(playback(50, "mpv", 5151))
	ctx := newTestContext(t, config.Defaults())
	ctx.Pulse = svc
	v := openView(t, ctx, audioDropdown).(*audioView)

	waitHeadless(t, v.ctx.loop, "a row per process", func() bool { return len(v.apps.items.held) == 2 })
	firefox := onHeadlessLoop(v.ctx.loop, func() *appVolumeItem { return v.apps.items.at(pulse.StreamKey{Index: 40, Type: pulse.StreamPlayback}) })
	if firefox == nil {
		t.Fatal("no row for firefox's first stream")
	}
	onHeadlessLoop(ctx.loop, func() bool { firefox.mute.ClickAt(widget.Point{}); return true })
	waitHeadless(t, ctx.loop, "both firefox streams muted", func() bool {
		a, _ := srv.SinkInput(40)
		b, _ := srv.SinkInput(41)
		return a.Mute && b.Mute
	})
	if st, _ := srv.SinkInput(50); st.Mute {
		t.Error("muting firefox muted mpv, another process")
	}

	onHeadlessLoop(ctx.loop, func() bool { firefox.slider.Knob.SetValue(20); return true })
	waitHeadless(t, ctx.loop, "both firefox streams at the new volume", func() bool {
		a, _ := srv.SinkInput(40)
		b, _ := srv.SinkInput(41)
		return a.Volume[0] == b.Volume[0] && a.Volume[0] < native.VolumeNorm/2
	})
	if st, _ := srv.SinkInput(50); st.Volume[0] != native.VolumeNorm {
		t.Errorf("mpv's volume %d, want it untouched by firefox's slider", st.Volume[0])
	}
}

func playback(index native.SinkInputIndex, app string, pid int) native.SinkInputInfo {
	return native.SinkInputInfo{
		Index: index, Name: "Playback", OwnerModule: native.InvalidIndex, Client: 12, Device: 1,
		SampleSpec: pulsetest.StereoSpec(), ChannelMap: pulsetest.StereoMap(),
		Volume:    native.CVolume{native.VolumeNorm, native.VolumeNorm},
		Props:     native.PropList{"application.name": app, "application.process.id": strconv.Itoa(pid)},
		HasVolume: true, VolumeWritable: true,
		Format: native.FormatInfo{Encoding: native.EncodingPCM, Props: native.PropList{}},
	}
}

// audioFixture is a pulsetest server with two sinks (one a headset by
// form factor), a monitor, a microphone, and a Firefox stream.
func audioFixture(t *testing.T) (*pulsetest.Server, *pulse.Service) {
	t.Helper()
	srv := pulsetest.New(t)
	srv.PutSink(pulsetest.Sink(1, "speakers", "Speakers", 2))
	headset := pulsetest.Sink(3, "bt", "Headset", 4)
	headset.Props[paFormFactor] = "headset"
	srv.PutSink(headset)
	srv.PutSource(pulsetest.Source(2, "speakers.monitor", "Monitor of Speakers", 1, "speakers"))
	srv.PutSource(pulsetest.Source(10, "mic", "Microphone", native.InvalidIndex, ""))
	srv.PutSinkInput(playback(40, "firefox", 4242))
	srv.SetDefaults("speakers", "mic")
	svc, err := pulse.Connect(context.Background(), srv.Addr())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	return srv, svc
}

func TestAudioDropdownEmptyWithoutDevices(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	v := openView(t, ctx, audioDropdown).(*audioView)
	if v.main.Visible() != "empty" || v.apps.Visible() != "empty" {
		t.Errorf("no service: main %q apps %q", v.main.Visible(), v.apps.Visible())
	}
	if v.output.item.Visible() || v.output.sliderRow.Visible() || !v.output.noDevice.Visible() {
		t.Error("no service: want the no-device row")
	}
}

func TestAudioDropdownSectionsAndApps(t *testing.T) {
	srv, svc := audioFixture(t)
	ctx := newTestContext(t, config.Defaults())
	ctx.Pulse = svc
	v := openView(t, ctx, audioDropdown).(*audioView)

	if v.main.Visible() != "devices" {
		t.Fatalf("main = %q", v.main.Visible())
	}
	if name := itemText(v.output.item, "title"); name != "Speakers" || v.output.icon.Name() != symbolic.Speaker {
		t.Errorf("output = %q %q", name, v.output.icon.Name())
	}
	if v.output.slider.Value() != 50 || v.output.muteIcon.Name() != symbolic.Volume1 {
		t.Errorf("output slider %v icon %q", v.output.slider.Value(), v.output.muteIcon.Name())
	}
	if name := itemText(v.input.item, "title"); name != "Microphone" || v.input.muteIcon.Name() != symbolic.Mic {
		t.Errorf("input = %q %q", name, v.input.muteIcon.Name())
	}
	if got := len(pickerRows(v.pickers[audioInput])); got != 1 {
		t.Errorf("input picker rows = %d, want the monitor dropped", got)
	}
	if got := len(pickerRows(v.pickers[audioOutput])); got != 2 {
		t.Errorf("output picker rows = %d", got)
	}
	selected := 0
	for _, c := range pickerRows(v.pickers[audioOutput]) {
		if widget.HasClass(c, "selected") {
			selected++
		}
	}
	if selected != 1 {
		t.Errorf("%d rows marked the default, want 1", selected)
	}
	if v.apps.Visible() != "apps" || len(v.apps.items.held) != 1 {
		t.Fatalf("apps page %q with %d rows", v.apps.Visible(), len(v.apps.items.held))
	}
	app := v.apps.items.at(pulse.StreamKey{Index: 40, Type: pulse.StreamPlayback})
	if app == nil || app.value.Text() != "100%" {
		t.Fatalf("firefox row = %+v", app)
	}

	// Mute writes to the server and the follow loop reflects it.
	doOnLoopOf(ctx, v.output.toggleMute)
	waitHeadless(t, v.ctx.loop, "the mute", func() bool { return v.output.mute.HasClass("muted") })
	if s, _ := srv.Sink(1); !s.Mute {
		t.Error("the server sink is not muted")
	}
	if name := onHeadlessLoop(v.ctx.loop, v.output.muteIcon.Name); name != symbolic.VolumeX {
		t.Errorf("muted icon = %q", name)
	}

	// A slider commit sets the device volume.
	onHeadlessLoop(v.ctx.loop, func() bool { v.output.slider.Knob.SetValue(30); return true })
	waitHeadless(t, ctx.loop, "the volume write", func() bool {
		s, _ := srv.Sink(1)
		return s.Volume[0] < 0x8000
	})

	// An app commit sets the stream volume; the row survives (no
	// rebuild on a property change).
	onHeadlessLoop(ctx.loop, func() bool { app.slider.Knob.SetValue(40); return true })
	waitHeadless(t, ctx.loop, "the app volume", func() bool {
		st, _ := srv.SinkInput(40)
		return st.Volume[0] < native.VolumeNorm
	})
	if v.apps.items.at(pulse.StreamKey{Index: 40, Type: pulse.StreamPlayback}) != app {
		t.Error("a volume change rebuilt the app row")
	}

	// Picking the headset returns to main and changes the default.
	page := onHeadlessLoop(v.ctx.loop, func() string {
		v.showPage("output")
		var headsetRow *widget.Item
		for _, c := range pickerRows(v.pickers[audioOutput]) {
			if it := c.(*widget.Item); !it.HasClass("selected") {
				headsetRow = it
			}
		}
		headsetRow.ClickAt(widget.Point{})
		return v.pages.Visible()
	})
	if page != "main" {
		t.Errorf("after pick page = %q", page)
	}
	waitHeadless(t, v.ctx.loop, "the new default", func() bool { return itemText(v.output.item, "title") == "Headset" })
	if sink, _ := srv.Defaults(); sink != "bt" {
		t.Errorf("default sink = %q", sink)
	}
	if name := onHeadlessLoop(v.ctx.loop, v.output.icon.Name); name != symbolic.Headset {
		t.Errorf("headset icon = %q", name)
	}

	// The stream going away shows the no-apps state.
	srv.RemoveSinkInput(40)
	waitHeadless(t, v.ctx.loop, "the no-apps state", func() bool { return v.apps.Visible() == "empty" })
	if shelllocale.T("dropdown-audio-no-apps") == "" {
		t.Error("no-apps string missing")
	}
}

// boundsOf reads a widget's arranged rect.
func boundsOf(w widget.Widget) render.Rect {
	return w.(interface{ Bounds() render.Rect }).Bounds()
}

func midX(r render.Rect) int { return r.X + r.W/2 }
func midY(r render.Rect) int { return r.Y + r.H/2 }

// sameWidgets reports the two children lists holding the same widget
// pointers in order.
func sameWidgets(a, b []widget.Widget) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Both empty states sit centered in their stack page, the app one's
// icon carries the sm size modifier and the main one does not.
func TestAudioEmptyStatesCenterVertically(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	v := openView(t, ctx, audioDropdown).(*audioView)
	doOnLoopOf(ctx, func() {
		sz := widget.SizeWithin(v, availSize(420, 700))
		v.Arrange(render.Rect{W: sz.W, H: 700})
	})

	for _, tc := range []struct {
		what string
		root widget.Widget
	}{
		{"main empty state", v.main},
		{"app empty state", v.apps},
	} {
		st := findByClass(tc.root, "empty-state")
		if st == nil {
			t.Fatalf("%s: no empty-state in the tree", tc.what)
		}
		labels := treetest.All[*widget.Label](st)
		top := boundsOf(treetest.First[*widget.Icon](t, st)).Y - boundsOf(st).Y
		last := boundsOf(labels[len(labels)-1])
		bottom := boundsOf(st).Y + boundsOf(st).H - (last.Y + last.H)
		if top <= 0 || bottom <= 0 || top-bottom > 25 || bottom-top > 25 {
			t.Errorf("%s content sits %dpx from the top and %dpx from the bottom, want it centered", tc.what, top, bottom)
		}
	}
}

// The picker's back button is the ghost icon button (icon-sized beside
// picker-back), and an option is lys-ui's Item with the device icon as
// its media: the check rides only the active one, and activating it
// goes back to the main page.
func TestAudioPickerBackAndOptionItems(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	v := openView(t, ctx, audioDropdown).(*audioView)
	found := findByClass(v.pickers[audioOutput], "picker-back")
	back, ok := found.(*widget.Button)
	if !ok {
		t.Fatalf("picker-back = %T, want a button", found)
	}
	if !back.HasClass(css.Icon) {
		t.Error("the back button is not icon-sized")
	}
	speakers := pickerOption{description: "Speakers", subtitle: "Built-in", icon: symbolic.Speaker}
	idle := v.pickers[audioOutput].row(speakers)
	if len(treetest.WithClass(idle, "media")) != 1 || len(treetest.WithClass(idle, "audio-device-option-check")) != 0 {
		t.Error("an idle option lacks its media tile or carries the check")
	}
	speakers.active = true
	active := v.pickers[audioOutput].row(speakers)
	if !active.HasClass("selected") || len(treetest.WithClass(active, "audio-device-option-check")) != 1 {
		t.Error("the active option lacks the selected class or the check")
	}
	page := onLoopOf(ctx, func() string {
		v.showPage("output")
		active.ClickAt(widget.Point{})
		return v.pages.Visible()
	})
	if page != "main" {
		t.Errorf("activating an option left page %q, want main", page)
	}
}

// The picker title keeps its natural width: the free width after it
// stays empty.
func TestAudioPickerTitleKeepsNaturalWidth(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	v := openView(t, ctx, audioDropdown).(*audioView)
	p := v.pickers[audioOutput]
	title := findByClass(p, "picker-title").(*widget.Label)
	header := findByClass(p, "picker-header").(*widget.Box)
	nat := onLoopOf(ctx, func() widget.Size {
		hh := widget.SizeWithin(header, availSize(420, 60))
		nat := widget.SizeWithin(title, availSize(hh.W+200, 60))
		header.Arrange(render.Rect{W: hh.W + 200, H: hh.H})
		return nat
	})
	if got := boundsOf(title).W; got != nat.W {
		t.Errorf("title width = %d, want its natural %d (it took the free width)", got, nat.W)
	}
}

// Picker rows rebuild only when the list or the default changed: a
// no-op tick — even one that only moved a device's volume — keeps the
// row widgets (their hover state with them), while a real change
// rebuilds the rows it is in.
func TestAudioPickerRowsRebuildOnlyOnChange(t *testing.T) {
	srv, svc := audioFixture(t)
	ctx := newTestContext(t, config.Defaults())
	ctx.Pulse = svc
	v := openView(t, ctx, audioDropdown).(*audioView)
	p := v.pickers[audioOutput]
	rows := pickerRows(p)

	// The service learns of server mutations through its event loop,
	// so each step waits until a read reflects it.
	await := func(what string, cond func(audioState) bool) audioState {
		t.Helper()
		var st audioState
		waittest.Until(t, func() bool {
			st = readAudioState(context.Background(), svc, config.AppIconSourceMapped)
			return cond(st)
		}, what)
		return st
	}

	// The same state again: nothing rebuilds.
	st := await("the settled state", func(st audioState) bool {
		return len(st.outputs) == 2 && st.defaultOut != nil && st.defaultOut.key.Index == 1
	})
	v.ctx.Invoke(func() { p.apply(st.outputs, st.defaultOut) })
	if !sameWidgets(rows, pickerRows(p)) {
		t.Error("a no-op tick rebuilt the picker rows")
	}

	// A volume change alone is still a no-op.
	quiet := pulsetest.Sink(1, "speakers", "Speakers", 2)
	quiet.Volume = native.CVolume{native.VolumeNorm / 4, native.VolumeNorm / 4}
	srv.PutSink(quiet)
	st = await("the quieter sink", func(st audioState) bool {
		return len(st.outputs) == 2 && st.outputs[0].volume.AveragePercentage() < 50
	})
	v.ctx.Invoke(func() { p.apply(st.outputs, st.defaultOut) })
	if !sameWidgets(rows, pickerRows(p)) {
		t.Error("a volume-only tick rebuilt the picker rows")
	}

	// A new default moves the selection: rebuild.
	srv.SetDefaults("bt", "mic")
	st = await("the new default", func(st audioState) bool {
		return st.defaultOut != nil && st.defaultOut.key.Index == 3
	})
	v.ctx.Invoke(func() { p.apply(st.outputs, st.defaultOut) })
	if sameWidgets(rows, pickerRows(p)) {
		t.Error("the new default did not rebuild the rows")
	}
	if row := pickerRow(p, "Headset"); row == nil || !row.HasClass("selected") {
		t.Error("the headset is not marked as the default")
	}
	rows = pickerRows(p)

	// A new device grows the list and leaves the rows it has.
	srv.PutSink(pulsetest.Sink(5, "usb", "USB DAC", 2))
	st = await("the third sink", func(st audioState) bool { return len(st.outputs) == 3 })
	v.ctx.Invoke(func() { p.apply(st.outputs, st.defaultOut) })
	if got := pickerRows(p); len(got) != 3 || !sameWidgets(rows, got[:2]) {
		t.Errorf("picker rows = %d, want the two there were and a third", len(got))
	}
}

// A device whose name is one long token still fits a narrow picker:
// the option's text ellipsizes, so the check stays inside the row.
func TestAudioOptionFitsANarrowPicker(t *testing.T) {
	ctx := styledContext(t, config.Defaults())
	v := openView(t, ctx, audioDropdown).(*audioView)
	const w = 240
	row := onLoopOf(ctx, func() *widget.Item {
		row := v.pickers[audioOutput].row(pickerOption{description: "alsa_output.pci-0000_00_1f.3.analog-stereo", icon: symbolic.Speaker, active: true})
		ctx.Theme.Attach(row)
		sz := widget.SizeWithin(row, widget.Size{W: w, H: 400})
		row.Arrange(render.Rect{W: w, H: sz.H})
		return row
	})
	check := treetest.WithClass(row, "audio-device-option-check")[0].(*widget.Icon)
	if end := check.Bounds().X + check.Bounds().W; end > w {
		t.Errorf("the check ends at %d, past the %d row", end, w)
	}
}

// pickerRows is a device picker's option rows in order.
func pickerRows(p *devicePicker) []widget.Widget {
	var out []widget.Widget
	for _, it := range treetest.All[*widget.Item](p.list) {
		out = append(out, it)
	}
	return out
}

// A volume section is lys-ui's Item: the device's name over its kind,
// the whole row opening the kind's picker, and the mute button keeping
// its own click, which mutes without leaving the main page.
func TestAudioSectionIsAnItem(t *testing.T) {
	srv, svc := audioFixture(t)
	ctx := newTestContext(t, config.Defaults())
	ctx.Pulse = svc
	v := openView(t, ctx, audioDropdown).(*audioView)
	if kind := itemText(v.input.item, "description"); kind != shelllocale.T("dropdown-audio-input") {
		t.Errorf("the input row's kind = %q", kind)
	}
	if page := onLoopOf(ctx, func() string { v.output.mute.OnClick(); return v.pages.Visible() }); page != "main" {
		t.Errorf("the mute button opened page %q, want main", page)
	}
	waitHeadless(t, ctx.loop, "the mute", func() bool { s, _ := srv.Sink(1); return s.Mute })
	if page := onLoopOf(ctx, func() string { v.input.item.ClickAt(widget.Point{}); return v.pages.Visible() }); page != "input" {
		t.Errorf("activating the input row opened page %q, want input", page)
	}
}

// A volume section's chevron is a button named for its kind's picker:
// a click on it lands on it, not on a glyph that takes no click, and
// opens that picker.
func TestAudioSectionChevronOpensItsPicker(t *testing.T) {
	_, svc := audioFixture(t)
	ctx := newTestContext(t, config.Defaults())
	ctx.Pulse = svc
	v := openView(t, ctx, audioDropdown).(*audioView)
	waitHeadless(t, v.ctx.loop, "both sections show their device", func() bool { return v.output.item.Visible() && v.input.item.Visible() })
	doOnLoopOf(ctx, func() {
		sz := widget.SizeWithin(v, availSize(420, 700))
		v.Arrange(render.Rect{W: sz.W, H: 700})
	})
	openers := map[audioKind]*widget.Button{}
	for _, s := range []*volumeSection{v.output, v.input} {
		opener, ok := onHeadlessLoop(ctx.loop, func() widget.Widget { return findByClass(s.item, "audio-picker-open") }).(*widget.Button)
		if !ok {
			t.Fatalf("the %s section has no chevron button", s.kind.page())
		}
		openers[s.kind] = opener
		if label := onHeadlessLoop(ctx.loop, opener.TooltipText); label != s.kind.pickerTitle() {
			t.Errorf("the %s chevron is named %q, want %q", s.kind.page(), label, s.kind.pickerTitle())
		}
		hit := onHeadlessLoop(v.ctx.loop, func() widget.Widget {
			at := boundsOf(opener)
			return v.HitTest(widget.Point{X: midX(at), Y: midY(at)})
		})
		if hit != widget.Widget(opener) {
			t.Errorf("a click on the %s chevron lands on %T, not on its button", s.kind.page(), hit)
		}
	}
	for _, kind := range []audioKind{audioOutput, audioInput} {
		click(ctx.loop, openers[kind])
		if page := onHeadlessLoop(v.ctx.loop, v.pages.Visible); page != kind.page() {
			t.Errorf("the %s chevron opened page %q", kind.page(), page)
		}
		doOnLoopOf(ctx, func() { v.showPage("main") })
	}
}

// A refused audio write says why over the pages, naming what was being
// done, and the next write that goes through hides it.
func TestAudioRefusedWriteShowsWhy(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	ctx.Pulse = &fakePulseSource{}
	v := &audioView{ctx: ctx, failed: writeAlert(ctx.Font, "audio-failed")}
	v.call("set volume", func(context.Context, pulse.Source) error { return errors.New("sink gone") })()
	if !onHeadlessLoop(v.ctx.loop, v.failed.Visible) {
		t.Fatal("a refused write shows nothing")
	}
	if title, desc := onHeadlessLoop(v.ctx.loop, v.failed.Title), onHeadlessLoop(v.ctx.loop, v.failed.Description); title != shelllocale.T("dropdown-audio-write-failed") || desc != "set volume: sink gone" {
		t.Errorf("the alert reads %q / %q", title, desc)
	}
	v.call("set volume", func(context.Context, pulse.Source) error { return nil })()
	if onHeadlessLoop(v.ctx.loop, v.failed.Visible) {
		t.Error("a write that went through left the alert")
	}
	v.ctx.Pulse = nil
	if v.call("set volume", func(context.Context, pulse.Source) error { return nil }) != nil {
		t.Error("a write without an audio source runs")
	}
}

// A write that lands after a later one was begun shows nothing: the
// latest write's outcome stands, so an earlier success cannot hide a
// later failure, nor an earlier failure outlive a later success.
func TestAudioOnlyTheLatestWritesOutcomeShows(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	ctx.Pulse = &fakePulseSource{}
	v := &audioView{ctx: ctx, failed: writeAlert(ctx.Font, "audio-failed")}
	earlier := v.call("set default device", func(context.Context, pulse.Source) error { return nil })
	v.call("set default device", func(context.Context, pulse.Source) error { return errors.New("device gone") })()
	earlier()
	if !onHeadlessLoop(v.ctx.loop, v.failed.Visible) {
		t.Fatal("an earlier write that went through hid the later one's failure")
	}
	earlierFailure := v.call("set volume", func(context.Context, pulse.Source) error { return errors.New("sink gone") })
	v.call("set volume", func(context.Context, pulse.Source) error { return nil })()
	earlierFailure()
	if onHeadlessLoop(v.ctx.loop, v.failed.Visible) {
		t.Error("an earlier write's failure outlived a later write that went through")
	}
}

func hdmiSink(available uint32) native.SinkInfo {
	d := pulsetest.Sink(5, "hdmi", "HDMI / DisplayPort 1 Output", 6)
	d.Ports = []native.Port{{Name: "hdmi-output-0", Description: "HDMI / DisplayPort", Priority: 500, Available: available}}
	d.ActivePort = "hdmi-output-0"
	return d
}

func pickerKeys(p *devicePicker) []uint32 {
	var out []uint32
	for _, d := range p.built {
		out = append(out, d.key.Index)
	}
	return out
}

// An HDMI sink with no display behind it is not offered until one is
// plugged, and leaves again when it is unplugged; the default stays
// listed even unplugged.
func TestAudioPickerOffersOnlyPluggedSinksAndTheDefault(t *testing.T) {
	srv, svc := audioFixture(t)
	srv.PutSink(hdmiSink(native.PortAvailableNo))
	ctx := newTestContext(t, config.Defaults())
	ctx.Pulse = svc
	v := openView(t, ctx, audioDropdown).(*audioView)
	p := v.pickers[audioOutput]
	listed := func(want ...uint32) func() bool {
		return func() bool { return slices.Equal(pickerKeys(p), want) }
	}

	waitHeadless(t, ctx.loop, "the speakers and headset, no unplugged HDMI", listed(1, 3))
	srv.PutSink(hdmiSink(native.PortAvailableYes))
	waitHeadless(t, ctx.loop, "the HDMI sink once its display is plugged", listed(1, 3, 5))
	srv.PutSink(hdmiSink(native.PortAvailableNo))
	waitHeadless(t, ctx.loop, "the HDMI sink gone once its display is unplugged", listed(1, 3))

	srv.SetDefaults("hdmi", "mic")
	waitHeadless(t, ctx.loop, "the unplugged default still listed", listed(1, 3, 5))
	if !onHeadlessLoop(ctx.loop, func() bool { return pickerRow(p, "HDMI / DisplayPort 1 Output").HasClass("selected") }) {
		t.Error("the unplugged default is not the checked row")
	}
}
