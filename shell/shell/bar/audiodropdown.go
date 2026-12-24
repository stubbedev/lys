package bar

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/icons/iconname"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/internal/appicons"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// PulseAudio property keys the dropdown reads.
const (
	paStreamRestoreID  = "module-stream-restore.id"
	paRoleEvent        = "sink-input-by-media-role:event"
	paAppIconName      = "application.icon_name"
	paAppName          = "application.name"
	paAppProcessBinary = "application.process.binary"
	paFormFactor       = "device.form_factor"
)

// isEventStream: event sounds have no app row.
func isEventStream(props map[string]string) bool {
	return props[paStreamRestoreID] == paRoleEvent
}

// streamIcon: Mapped tries the curated map on the app
// name, binary, then icon name, falling back to the icon name made
// symbolic; Native is the icon name, else the binary. "" is none.
func streamIcon(props map[string]string, source config.AppIconSource) string {
	if source == config.AppIconSourceNative {
		if name := props[paAppIconName]; name != "" {
			return name
		}
		return props[paAppProcessBinary]
	}
	for _, key := range []string{paAppName, paAppProcessBinary, paAppIconName} {
		if value, ok := props[key]; ok {
			if icon, ok := appicons.Lookup(value); ok {
				return icon
			}
		}
	}
	name, ok := props[paAppIconName]
	if !ok {
		return ""
	}
	return iconname.Symbolic(name)
}

// resolveStreamIcon is the stream's icon; a Native icon the theme
// lacks falls back to the Mapped one.
func resolveStreamIcon(props map[string]string, source config.AppIconSource, exists func(string) bool) string {
	icon := streamIcon(props, source)
	if source == config.AppIconSourceNative && (icon == "" || !exists(icon)) {
		return streamIcon(props, config.AppIconSourceMapped)
	}
	return icon
}

func audioVolumeIcon(percentage float64, muted bool) string {
	switch {
	case muted || percentage <= 0:
		return symbolic.VolumeX
	case percentage < 34:
		return symbolic.Volume
	case percentage < 67:
		return symbolic.Volume1
	}
	return symbolic.Volume2
}

func audioInputIcon(muted bool) string {
	if muted {
		return symbolic.MicOff
	}
	return symbolic.Mic
}

// appDisplayName is the application name, else the
// stream name, first rune uppercased.
func appDisplayName(applicationName, streamName string) string {
	name := applicationName
	if name == "" {
		name = streamName
	}
	if name == "" {
		return ""
	}
	r, size := utf8.DecodeRuneInString(name)
	return string(unicode.ToUpper(r)) + name[size:]
}

// outputDeviceIcon is the form factor, else a guess
// from the name and description.
func outputDeviceIcon(name, description string, props map[string]string) string {
	switch props[paFormFactor] {
	case "internal", "speaker", "hifi":
		return symbolic.Speaker
	case "headphone":
		return symbolic.Headphones
	case "headset":
		return symbolic.Headset
	case "phone":
		return symbolic.Smartphone
	case "portable":
		return symbolic.Radio
	case "car":
		return symbolic.Car
	case "computer":
		return symbolic.Monitor
	}
	haystack := strings.ToLower(name + " " + description)
	switch {
	case strings.Contains(haystack, "hdmi"), strings.Contains(haystack, "displayport"), strings.Contains(haystack, "monitor"):
		return symbolic.TV
	case strings.Contains(haystack, "headset"), strings.Contains(haystack, "airpods"):
		return symbolic.Headset
	case strings.Contains(haystack, "headphone"), strings.Contains(haystack, "bluetooth"):
		return symbolic.Headphones
	}
	return symbolic.Speaker
}

func inputDeviceIcon(name, description string, props map[string]string) string {
	switch props[paFormFactor] {
	case "internal", "microphone":
		return symbolic.Mic
	case "headset":
		return symbolic.Headset
	case "webcam":
		return symbolic.Webcam
	case "phone":
		return symbolic.Smartphone
	}
	haystack := strings.ToLower(name + " " + description)
	switch {
	case strings.Contains(haystack, "headset"), strings.Contains(haystack, "airpods"):
		return symbolic.Headset
	case strings.Contains(haystack, "bluetooth"):
		return symbolic.Headphones
	case strings.Contains(haystack, "webcam"), strings.Contains(haystack, "camera"):
		return symbolic.Webcam
	}
	return symbolic.Mic
}

// activePortDescription is the active port's description, "" when
// the device has no active port or it is not listed.
func activePortDescription(active string, ports []pulse.DevicePort) string {
	if active == "" {
		return ""
	}
	for _, p := range ports {
		if p.Name == active {
			return p.Description
		}
	}
	return ""
}

type audioKind int

const (
	audioOutput audioKind = iota
	audioInput
)

// page is the audio dropdown's page picking kind's default device.
func (k audioKind) page() string {
	if k == audioInput {
		return "input"
	}
	return "output"
}

// pickerTitle names the audio dropdown's page picking kind's default
// device, and every button opening it.
func (k audioKind) pickerTitle() string {
	if k == audioInput {
		return shelllocale.T("dropdown-audio-input-devices")
	}
	return shelllocale.T("dropdown-audio-output-devices")
}

// glyph is kind's mute button icon at level.
func (k audioKind) glyph(level float64, muted bool) string {
	if k == audioInput {
		return audioInputIcon(muted)
	}
	return audioVolumeIcon(level, muted)
}

// setMuted mutes or unmutes kind's default device.
func (k audioKind) setMuted(ctx context.Context, src pulse.Source, muted bool) error {
	if k == audioInput {
		return src.SetSourceMuted(ctx, muted)
	}
	return src.SetMuted(ctx, muted)
}

// setVolume sets kind's default device, dev, to percent.
func (k audioKind) setVolume(ctx context.Context, src pulse.Source, dev pulse.Device, percent float64) error {
	if k == audioInput {
		return src.SetDeviceVolume(ctx, dev.Key, pulse.VolumeFromPercentage(percent, dev.Volume.Channels()))
	}
	return src.SetVolume(ctx, percent)
}

// audioDevice is one device as a section or picker row shows it.
type audioDevice struct {
	key         pulse.DeviceKey
	description string
	subtitle    string
	icon        string
	volume      pulse.Volume
	muted       bool
}

// audioState is one read of the service: the physical devices of each
// kind a user can pick (monitors dropped from the inputs, unplugged
// devices from both unless one is the default), the defaults, and the
// playback streams.
type audioState struct {
	outputs, inputs       []audioDevice
	defaultOut, defaultIn *audioDevice
	streams               []pulse.AudioStream
	capture               captureState
}

func outputEntry(d pulse.Device) audioDevice {
	return audioDevice{
		d.Key, d.Description, activePortDescription(d.ActivePort, d.Ports),
		outputDeviceIcon(d.Name, d.Description, d.Properties), d.Volume, d.Muted,
	}
}

func inputEntry(d pulse.Device) audioDevice {
	return audioDevice{
		d.Key, d.Description, activePortDescription(d.ActivePort, d.Ports),
		inputDeviceIcon(d.Name, d.Description, d.Properties), d.Volume, d.Muted,
	}
}

// readAudioState snapshots src.
func readAudioState(ctx context.Context, src pulse.Source) audioState {
	var s audioState
	out, err := src.DefaultSink(ctx)
	hasOut := err == nil
	if hasOut {
		e := outputEntry(out.Device)
		s.defaultOut = &e
	}
	in, err := src.DefaultSource(ctx)
	hasIn := err == nil && !in.IsMonitor()
	if hasIn {
		e := inputEntry(in.Device)
		s.defaultIn = &e
	}
	for _, d := range pickableOutputs(src.OutputDevices(), out.Key, hasOut) {
		s.outputs = append(s.outputs, outputEntry(d.Device))
	}
	for _, d := range pickableInputs(src.InputDevices(), in.Key, hasIn) {
		s.inputs = append(s.inputs, inputEntry(d.Device))
	}
	s.streams = src.PlaybackStreams()
	return s
}

// pickableOutputs are the outputs of all the output picker offers, the
// default sink def among them while hasDefault.
func pickableOutputs(all []pulse.OutputDevice, def pulse.DeviceKey, hasDefault bool) []pulse.OutputDevice {
	return slices.DeleteFunc(all, func(d pulse.OutputDevice) bool {
		return !d.Pickable(hasDefault && d.Key == def)
	})
}

// pickableInputs are the inputs of all the input picker offers, no
// monitor among them, the default source def while hasDefault.
func pickableInputs(all []pulse.InputDevice, def pulse.DeviceKey, hasDefault bool) []pulse.InputDevice {
	return slices.DeleteFunc(all, func(d pulse.InputDevice) bool {
		return d.IsMonitor() || !d.Pickable(hasDefault && d.Key == def)
	})
}

// audioView is the audio dropdown: the main page (what captures the
// user, over the default output and input sections and the application
// volumes, or the empty state) and a device picker page per kind.
type audioView struct {
	ctx  ModuleContext
	font render.Font
	px   float64

	*widget.Box
	pages *widget.Stack
	main  *widget.Stack

	capture       *captureSection
	output, input *volumeSection
	apps          *appVolumes
	pickers       [2]*devicePicker
	failed        *widget.Alert
	// writes counts the writes begun, so only the latest one's
	// outcome shows: a slower earlier write landing after a later
	// one neither hides its failure nor shows a stale one.
	writes uint64

	*openFollow
	reads *refresher[audioState]
}

func audioDropdown(ctx ModuleContext) widget.Widget { return newAudioView(ctx) }

func newAudioView(ctx ModuleContext) *audioView {
	font, px := dropdownFont(ctx)
	v := &audioView{ctx: ctx, font: font, px: px}
	v.openFollow = newOpenFollow(ctx, v.follow)
	v.Box = widget.NewBox(widget.Column, 0, 0)
	v.AddClass("dropdown", "audio-dropdown")
	v.Append(dropdownHeader(font, symbolic.Volume2, shelllocale.T("dropdown-audio-title")), false)

	v.output = newVolumeSection(v, audioOutput)
	v.input = newVolumeSection(v, audioInput)
	v.apps = newAppVolumes(v)
	content := widget.NewBox(widget.Column, 2*widget.Current().Spacing, 0)
	devices, group := itemCard()
	devices.AddClass("audio-devices")
	group.Append(v.output)
	group.Append(v.input)
	content.Append(devices, false)
	apps := dropdownSection(sectionLabel(font, shelllocale.T("dropdown-audio-app-volume")))
	apps.Append(v.apps, true)
	content.Append(apps, true)
	v.main = pageStack()
	v.main.Add("devices", content)
	v.main.Add("empty", widgets.EmptyState(widget.TextFace{Font: font, Px: px}, symbolic.VolumeX, shelllocale.T("dropdown-audio-no-devices-title"), shelllocale.T("dropdown-audio-no-devices-description")))

	v.pickers[audioOutput] = newDevicePicker(v, audioOutput)
	v.pickers[audioInput] = newDevicePicker(v, audioInput)
	v.pages = pageStack()
	pageSlide(v.pages, ctx.Config)
	v.capture = newCaptureSection(ctx, font, px, func() { v.reads.request() })
	mainPage := widget.NewBox(widget.Column, 2*widget.Current().Spacing, 0)
	mainPage.Append(v.capture, false)
	mainPage.Append(v.main, true)
	v.pages.Add("main", mainPage)
	v.pages.Add(audioOutput.page(), v.pickers[audioOutput])
	v.pages.Add(audioInput.page(), v.pickers[audioInput])
	v.pages.Show("main")
	page := dropdownContent()
	v.failed = writeAlert(font, "audio-failed")
	page.Append(v.failed, false)
	page.Append(v.pages, true)
	v.Append(page, true)

	v.apply(audioState{})
	v.reads = newRefresher(ctx, v.life, v.read, v.apply)
	return v
}

// read is the devices and streams there are, and what captures.
func (v *audioView) read(ctx context.Context) audioState {
	var s audioState
	if src := v.ctx.Pulse; src != nil {
		s = readAudioState(ctx, src)
	}
	s.capture = readCapture(v.ctx)
	return s
}

// apply pushes one state into every part.
func (v *audioView) apply(s audioState) {
	v.capture.apply(s.capture)
	v.output.apply(s.defaultOut, len(s.outputs) > 0)
	v.input.apply(s.defaultIn, len(s.inputs) > 0)
	if len(s.outputs) > 0 || len(s.inputs) > 0 {
		v.main.Show("devices")
	} else {
		v.main.Show("empty")
	}
	v.apps.apply(s.streams)
	v.pickers[audioOutput].apply(s.outputs, s.defaultOut)
	v.pickers[audioInput].apply(s.inputs, s.defaultIn)
}

// showPage switches the page stack ("main", "output", "input").
func (v *audioView) showPage(name string) { v.pages.Show(name) }

// write runs a service control off the loop; the follow loop picks up
// the result.
func (v *audioView) write(what string, fn func(context.Context, pulse.Source) error) {
	if call := v.call(what, fn); call != nil {
		v.ctx.Go(call)
	}
}

// call is fn against the audio source as one blocking write under the
// module's write bound, its failure shown over the pages until a later
// write goes through; nil without a source. Made on the loop, so the
// writes count in the order they were begun.
func (v *audioView) call(what string, fn func(context.Context, pulse.Source) error) func() {
	src := v.ctx.Pulse
	if src == nil {
		return nil
	}
	v.writes++
	seq := v.writes
	return func() {
		err := boundedWrite(v.ctx, func(ctx context.Context) error { return fn(ctx, src) })
		if err != nil {
			err = fmt.Errorf("%s: %w", what, err)
		}
		v.ctx.Invoke(func() {
			if seq != v.writes {
				return
			}
			reportWrite(v.failed, "audio", shelllocale.T("dropdown-audio-write-failed"), err)
		})
	}
}

func (v *audioView) follow(life context.Context) {
	for _, feed := range captureFeeds(v.ctx) {
		followTicks(life, feed, v.reads.request)
	}
	src := v.ctx.Pulse
	if src == nil {
		v.reads.first()
		return
	}
	followInto(life, "audio", infallibleStop(src.Subscribe), v.reads)
}

// volumeSection is the default device as an Item (its
// icon, its name over the kind, the row and its chevron button opening
// the picker, the mute button) over its labeled slider, or the
// no-device row.
type volumeSection struct {
	*widget.Box
	view *audioView
	kind audioKind

	item           *widget.Item
	sliderRow      *widget.Box
	noDevice       *widget.Item
	icon, muteIcon *widget.Icon
	mute           *widget.Button
	slider         *widgets.DebouncedSlider

	device *audioDevice
}

func newVolumeSection(v *audioView, kind audioKind) *volumeSection {
	s := &volumeSection{view: v, kind: kind, Box: widget.NewBox(widget.Column, 0, 0)}
	s.AddClass("audio-device")
	title := shelllocale.T("dropdown-audio-output")
	if kind == audioInput {
		title = shelllocale.T("dropdown-audio-input")
	}
	s.item = widget.NewItem(v.font, "", title)
	s.item.SetSmall(true)
	s.item.SetEllipsize(true)
	s.icon = widget.NewThemeIcon("", itemIconPx)
	s.item.SetMedia(s.icon, widget.MediaTile)
	openPicker := func() { v.showPage(kind.page()) }
	s.item.SetOnActivate(openPicker)
	s.muteIcon = widget.NewThemeIcon("", itemIconPx)
	s.mute = iconButton(s.muteIcon, audioMuteLabel(false), s.toggleMute, "audio-mute-btn", css.Ghost, css.Icon, css.Small)
	s.item.AddAction(s.mute)
	s.item.AddAction(ghostIconButton(widget.NewThemeIcon(symbolic.ChevronRight, itemIconPx), kind.pickerTitle(), openPicker, "audio-picker-open"))
	s.Append(widget.NewContextMenuFunc(v.font, s.item, func() []widget.MenuItem {
		return []widget.MenuItem{
			{Label: audioMuteLabel(s.device != nil && s.device.muted), OnClick: s.toggleMute},
			{Label: kind.pickerTitle(), OnClick: openPicker},
		}
	}), false)

	s.slider = widgets.NewDebouncedSlider(0, widget.TextFace{Font: v.font, Px: v.px}, v.ctx.sliderLoop())
	s.slider.ValueLabel().AddClass("audio-slider-value", css.Numeric)
	s.slider.Write = s.volumeWrite
	s.slider.OnValue = func(float64) { s.syncMuteIcon() }
	s.sliderRow = itemBody()
	s.sliderRow.Append(s.slider, false)
	s.Append(s.sliderRow, false)

	s.noDevice = widget.NewItem(v.font, shelllocale.T("dropdown-audio-no-device"), title)
	s.noDevice.SetSmall(true)
	s.noDevice.AddClass("audio-no-device")
	s.noDevice.SetMedia(widget.NewThemeIcon(symbolic.Failed, itemIconPx), widget.MediaTile)
	s.Append(s.noDevice, false)
	return s
}

// apply is DeviceChanged plus VolumeOrMuteChanged: has decides the
// trigger or the no-device row; the default, when there is one, syncs
// the name, icon, slider, and mute state.
func (s *volumeSection) apply(dev *audioDevice, has bool) {
	s.item.SetVisible(has)
	s.sliderRow.SetVisible(has)
	s.noDevice.SetVisible(!has)
	if dev == nil {
		return
	}
	s.device = dev
	s.item.SetTitle(dev.description)
	s.icon.SetThemeName(dev.icon)
	s.slider.Set(dev.volume.AveragePercentage())
	s.setMuted(dev.muted)
}

func (s *volumeSection) setMuted(muted bool) {
	if muted {
		s.AddClass("muted")
		s.mute.AddClass("muted")
	} else {
		s.RemoveClass("muted")
		s.mute.RemoveClass("muted")
	}
	s.syncMuteIcon()
}

// audioMuteLabel names a mute button by what a click does.
func audioMuteLabel(muted bool) string {
	if muted {
		return shelllocale.T("dropdown-audio-unmute")
	}
	return shelllocale.T("dropdown-audio-mute")
}

func (s *volumeSection) syncMuteIcon() {
	muted := s.device != nil && s.device.muted
	s.mute.SetTooltip(audioMuteLabel(muted))
	s.muteIcon.SetThemeName(s.kind.glyph(s.slider.Value(), muted))
}

// volumeWrite is the device write the slider runs off
// the loop, nil without a device.
func (s *volumeSection) volumeWrite(pct float64) func() {
	if s.device == nil {
		return nil
	}
	key, volume := s.device.key, pulse.VolumeFromPercentage(pct, s.device.volume.Channels())
	return s.view.call("set volume", func(ctx context.Context, src pulse.Source) error {
		return src.SetDeviceVolume(ctx, key, volume)
	})
}

func (s *volumeSection) toggleMute() {
	if s.device == nil {
		return
	}
	key, muted := s.device.key, !s.device.muted
	s.view.write("toggle mute", func(ctx context.Context, src pulse.Source) error {
		return src.SetDeviceMute(ctx, key, muted)
	})
}

type appStream struct {
	key      pulse.StreamKey
	channels int
}

// appVolume is one AppVolumeItem row: every playback stream of one
// process, shown at the first stream's volume and muted only when every
// stream is.
type appVolume struct {
	streams []appStream
	name    string
	icon    string
	vol     pulse.Volume
	muted   bool
}

func (r appVolume) id() pulse.StreamKey { return r.streams[0].key }

// appVolumeRows filters the streams: no event streams, one row per
// process holding all of its streams, a row per stream without a
// process, sorted by name.
func appVolumeRows(streams []pulse.AudioStream, source config.AppIconSource, exists func(string) bool) []appVolume {
	byPID := map[uint32]int{}
	var rows []appVolume
	for _, st := range streams {
		if isEventStream(st.Properties) {
			continue
		}
		member := appStream{key: st.Key, channels: st.Volume.Channels()}
		if i, ok := byPID[st.PID]; ok {
			rows[i].streams = append(rows[i].streams, member)
			rows[i].muted = rows[i].muted && st.Muted
			continue
		}
		if st.PID != 0 {
			byPID[st.PID] = len(rows)
		}
		rows = append(rows, appVolume{
			streams: []appStream{member},
			name:    appDisplayName(st.ApplicationName, st.Name),
			icon:    resolveStreamIcon(st.Properties, source, exists),
			vol:     st.Volume,
			muted:   st.Muted,
		})
	}
	slices.SortStableFunc(rows, func(a, b appVolume) int { return strings.Compare(a.name, b.name) })
	return rows
}

// appVolumes is the scrolled rows or the no-apps state.
type appVolumes struct {
	*widget.Stack
	view  *audioView
	list  *widget.ItemGroup
	rows  []appVolume
	items map[pulse.StreamKey]*appVolumeItem
}

func newAppVolumes(v *audioView) *appVolumes {
	a := &appVolumes{view: v, Stack: pageStack()}
	card, list := itemCard()
	card.AddClass("audio-app-list")
	a.list = list
	a.Add("apps", scrolledCard(card, "app-volumes-scroll"))
	a.Add("empty", widgets.EmptyState(widget.TextFace{Font: v.font, Px: v.px}, symbolic.VolumeX, shelllocale.T("dropdown-audio-no-apps"), ""))
	return a
}

// apply rebuilds when the rows' identity changed (the stream list),
// otherwise pushes each stream's volume and mute into its row.
func (a *appVolumes) apply(streams []pulse.AudioStream) {
	rows := appVolumeRows(streams, a.view.ctx.Config.Audio.DropdownAppIcons, widget.ThemeIconExists)
	same := a.items != nil && slices.EqualFunc(rows, a.rows, func(x, y appVolume) bool {
		return slices.Equal(x.streams, y.streams) && x.name == y.name && x.icon == y.icon
	})
	a.rows = rows
	if same {
		for _, r := range rows {
			a.items[r.id()].apply(r)
		}
		return
	}
	a.list.Clear()
	a.items = make(map[pulse.StreamKey]*appVolumeItem, len(rows))
	for _, r := range rows {
		item := newAppVolumeItem(a.view, r)
		a.items[r.id()] = item
		a.list.Append(item)
	}
	if len(rows) == 0 {
		a.Show("empty")
	} else {
		a.Show("apps")
	}
}

// appVolumeItem is the app as an Item (its icon, its
// name, the value and the mute button) over its slider.
type appVolumeItem struct {
	*widget.Box
	view     *audioView
	row      appVolume
	item     *widget.Item
	value    *widget.Label
	mute     *widget.Button
	muteIcon *widget.Icon
	slider   *widgets.DebouncedSlider
}

func newAppVolumeItem(v *audioView, r appVolume) *appVolumeItem {
	it := &appVolumeItem{view: v, row: r, Box: widget.NewBox(widget.Column, 0, 0)}
	it.AddClass("audio-app-item")
	iconName := r.icon
	if iconName == "" {
		iconName = symbolic.AppWindow
	}
	it.item = widget.NewItem(v.font, r.name, "")
	it.item.SetSmall(true)
	it.item.SetEllipsize(true)
	it.item.SetMedia(widget.NewThemeIcon(iconName, itemIconPx), widget.MediaTile)
	it.value = widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px}, "", 0)
	it.value.AddClass("audio-app-value", css.DimLabel, css.Numeric)
	it.item.AddAction(it.value)
	it.muteIcon = widget.NewThemeIcon("", itemIconPx)
	it.mute = iconButton(it.muteIcon, audioMuteLabel(false), it.toggleMute, "audio-mute-btn", css.Ghost, css.Icon, css.Small)
	it.item.AddAction(it.mute)
	it.Append(widget.NewContextMenuFunc(v.font, it.item, func() []widget.MenuItem {
		return []widget.MenuItem{{Label: audioMuteLabel(it.row.muted), OnClick: it.toggleMute}}
	}), false)

	it.slider = widgets.NewUnlabeledSlider(r.vol.AveragePercentage(), v.ctx.sliderLoop())
	it.slider.AddClass("audio-app-slider")
	it.slider.Write = it.volumeWrite
	it.slider.OnValue = func(float64) { it.sync() }
	body := itemBody()
	body.Append(it.slider, false)
	it.Append(body, false)
	it.sync()
	return it
}

func (it *appVolumeItem) apply(r appVolume) {
	it.row = r
	it.slider.Set(r.vol.AveragePercentage())
	it.sync()
}

// sync refreshes the value label, mute icon, and classes.
func (it *appVolumeItem) sync() {
	pct := it.slider.Value()
	it.value.SetText(strconv.FormatFloat(pct, 'f', 0, 64) + "%")
	it.muteIcon.SetThemeName(audioVolumeIcon(pct, it.row.muted))
	it.mute.SetTooltip(audioMuteLabel(it.row.muted))
	if it.row.muted {
		it.AddClass("audio-muted")
		it.mute.AddClass("muted")
	} else {
		it.RemoveClass("audio-muted")
		it.mute.RemoveClass("muted")
	}
}

// volumeWrite is the write of every stream of the row the slider runs
// off the loop.
func (it *appVolumeItem) volumeWrite(pct float64) func() {
	streams := it.row.streams
	return it.view.call("set app volume", func(ctx context.Context, src pulse.Source) error {
		return eachStream(streams, func(s appStream) error {
			return src.SetStreamVolume(ctx, s.key, pulse.VolumeFromPercentage(pct, s.channels))
		})
	})
}

func (it *appVolumeItem) toggleMute() {
	streams, muted := it.row.streams, !it.row.muted
	it.view.write("toggle app mute", func(ctx context.Context, src pulse.Source) error {
		return eachStream(streams, func(s appStream) error {
			return src.SetStreamMute(ctx, s.key, muted)
		})
	})
}

func eachStream(streams []appStream, write func(appStream) error) error {
	var errs []error
	for _, s := range streams {
		if err := write(s); err != nil {
			errs = append(errs, fmt.Errorf("stream %d: %w", s.key.Index, err))
		}
	}
	return errors.Join(errs...)
}

// devicePicker is the back button and title over one row
// per physical device of the kind, the default checked.
type devicePicker struct {
	*widget.Box
	view *audioView
	kind audioKind
	list *widget.ItemGroup
	// built snapshots the rows the list shows and which is the
	// default, so a tick that changed nothing skips the clear+rebuild
	// and the row widgets (their hover state with them) survive.
	built     []audioDevice
	active    pulse.DeviceKey
	hasActive bool
}

func newDevicePicker(v *audioView, kind audioKind) *devicePicker {
	th := widget.Current()
	p := &devicePicker{view: v, kind: kind, Box: widget.NewBox(widget.Column, 2*th.Spacing, 0)}
	header := widget.NewBox(widget.Row, th.Spacing, 0)
	header.AddClass("picker-header")
	back := widget.NewThemeIcon(symbolic.ArrowLeft, int(v.px))
	backBtn := iconButton(back, shelllocale.T("dropdown-audio-back"), func() { v.showPage("main") }, "picker-back", css.Ghost, css.Icon, css.Small)
	header.AppendAligned(backBtn, false, widget.AlignCenter)
	titleLabel := widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px}, kind.pickerTitle(), 0)
	titleLabel.AddClass("picker-title", css.Heading)
	header.AppendAligned(titleLabel, false, widget.AlignCenter)
	p.Append(header, false)
	card, list := itemCard()
	card.AddClass("audio-device-list")
	p.list = list
	p.Append(scrolledCard(card, "picker-body"), true)
	return p
}

// apply rebuilds the rows only when the list or the default changed, so no-op ticks keep the row widgets alive.
func (p *devicePicker) apply(devices []audioDevice, def *audioDevice) {
	active, hasActive := pulse.DeviceKey{}, false
	if def != nil {
		active, hasActive = def.key, true
	}
	same := p.built != nil && hasActive == p.hasActive && active == p.active &&
		len(devices) == len(p.built) &&
		slices.EqualFunc(devices, p.built, func(a, b audioDevice) bool {
			return a.key == b.key && a.description == b.description &&
				a.subtitle == b.subtitle && a.icon == b.icon
		})
	if same {
		return
	}
	p.built, p.hasActive, p.active = devices, hasActive, active
	p.list.Clear()
	for _, d := range devices {
		p.list.Append(p.option(d, def != nil && def.key == d.key))
	}
}

// row is DeviceOptionItem on lys-ui's Item: the device icon as the
// media, the description over the subtitle, the check on the active
// one. Activating it returns to the main page and makes the device the
// default.
func (p *devicePicker) row(d audioDevice, active bool) *widget.Item {
	v := p.view
	key := d.key
	it := widget.NewItem(v.font, d.description, d.subtitle)
	it.SetSmall(true)
	it.SetEllipsize(true)
	it.AddClass("audio-device-option")
	it.SetMedia(widget.NewThemeIcon(d.icon, itemIconPx), widget.MediaTile)
	if active {
		it.AddClass("selected")
		check := widget.NewThemeIcon(symbolic.Check, itemIconPx)
		check.AddClass("audio-device-option-check")
		it.AddAction(check)
	}
	it.SetOnActivate(func() { p.choose(key) })
	return it
}

// option is the row for d with its context menu, which makes d the
// default unless it already is.
func (p *devicePicker) option(d audioDevice, active bool) widget.Widget {
	key := d.key
	return widget.NewContextMenuFunc(p.view.font, p.row(d, active), func() []widget.MenuItem {
		return []widget.MenuItem{{Label: shelllocale.T("dropdown-audio-set-default"), Disabled: active, OnClick: func() { p.choose(key) }}}
	})
}

// choose returns to the main page and makes the device key the default.
func (p *devicePicker) choose(key pulse.DeviceKey) {
	p.view.showPage("main")
	p.view.write("set default device", func(ctx context.Context, src pulse.Source) error {
		return src.SetDefault(ctx, key)
	})
}
