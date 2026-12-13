package bar

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/ui/widget"
)

// pickPulse is an audio server listing its outputs and inputs apart,
// each default the listed device keyed so, none without one. SetDefault
// makes a listed device the default and fails for one that is gone, as
// the service does.
type pickPulse struct {
	pulse.Source
	ticks chan struct{}

	mu           sync.Mutex
	outputs      []pulse.OutputDevice
	inputs       []pulse.InputDevice
	sink, source *pulse.DeviceKey
}

func outputKey(d pulse.OutputDevice) pulse.DeviceKey { return d.Key }

func inputKey(d pulse.InputDevice) pulse.DeviceKey { return d.Key }

// listedDefault is the device of devices keyed def, the no-default
// failure when def is nil or names none of them.
func listedDefault[D any](devices []D, key func(D) pulse.DeviceKey, def *pulse.DeviceKey) (D, error) {
	i := slices.IndexFunc(devices, func(d D) bool { return def != nil && key(d) == *def })
	if i < 0 {
		var none D
		return none, pulse.ErrNoDefaultDevice
	}
	return devices[i], nil
}

func (f *pickPulse) DefaultSink(context.Context) (pulse.OutputDevice, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return listedDefault(f.outputs, outputKey, f.sink)
}

func (f *pickPulse) DefaultSource(context.Context) (pulse.InputDevice, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return listedDefault(f.inputs, inputKey, f.source)
}

func (f *pickPulse) OutputDevices() []pulse.OutputDevice {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.outputs)
}

func (f *pickPulse) InputDevices() []pulse.InputDevice {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.inputs)
}

func (*pickPulse) PlaybackStreams() []pulse.AudioStream { return nil }

func (*pickPulse) RecordingStreams() []pulse.AudioStream { return nil }

func (f *pickPulse) Subscribe(context.Context) (<-chan struct{}, func(), error) {
	return f.ticks, func() {}, nil
}

func (f *pickPulse) SetDefault(_ context.Context, key pulse.DeviceKey) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case key.Type == pulse.DeviceOutput && slices.ContainsFunc(f.outputs, func(d pulse.OutputDevice) bool { return d.Key == key }):
		f.sink = &key
	case key.Type == pulse.DeviceInput && slices.ContainsFunc(f.inputs, func(d pulse.InputDevice) bool { return d.Key == key }):
		f.source = &key
	default:
		return &pulse.DeviceNotFoundError{Key: key}
	}
	return nil
}

// defaultOf is the key of kind's default device, false for none.
func (f *pickPulse) defaultOf(kind audioKind) (pulse.DeviceKey, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	def := f.sink
	if kind == audioInput {
		def = f.source
	}
	if def == nil {
		return pulse.DeviceKey{}, false
	}
	return *def, true
}

// vanish drops the device keyed key, telling no one, as one unplugged
// between a read and a pick is gone.
func (f *pickPulse) vanish(key pulse.DeviceKey) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.outputs = slices.DeleteFunc(f.outputs, func(d pulse.OutputDevice) bool { return d.Key == key })
	f.inputs = slices.DeleteFunc(f.inputs, func(d pulse.InputDevice) bool { return d.Key == key })
}

func pickDevice(index uint32, kind pulse.DeviceType, description string) pulse.Device {
	return pulse.Device{Key: pulse.DeviceKey{Index: index, Type: kind}, Name: strings.ToLower(strings.ReplaceAll(description, " ", "-")), Description: description, Volume: pct(50)}
}

func testOutput(index uint32, description string) pulse.OutputDevice {
	return pulse.OutputDevice{Device: pickDevice(index, pulse.DeviceOutput, description)}
}

func testInput(index uint32, description string) pulse.InputDevice {
	return pulse.InputDevice{Device: pickDevice(index, pulse.DeviceInput, description)}
}

// monitorOf is the monitor source of the sink out, an input no one
// picks.
func monitorOf(index uint32, out pulse.OutputDevice) pulse.InputDevice {
	in := testInput(index, "Monitor of "+out.Description)
	in.MonitorOfSink, in.MonitorOfSinkName = pulse.IndexOf(out.Key.Index), out.Name
	return in
}

// twoOfEach is a server with speakers and headphones, the speakers'
// monitor, and two microphones; the speakers and the built-in
// microphone are the defaults.
func twoOfEach() *pickPulse {
	speakers := testOutput(1, "Speakers")
	f := &pickPulse{
		ticks:   make(chan struct{}, 2),
		outputs: []pulse.OutputDevice{speakers, testOutput(2, "Headphones")},
		inputs:  []pulse.InputDevice{monitorOf(3, speakers), testInput(4, "Built-in Microphone"), testInput(5, "Headset Microphone")},
	}
	sink, source := f.outputs[0].Key, f.inputs[1].Key
	f.sink, f.source = &sink, &source
	return f
}

// sectionOpener is the chevron button of the control center's section
// carrying class.
func sectionOpener(t *testing.T, v *controlCenterView, section string) *widget.Button {
	t.Helper()
	b, ok := onHeadlessLoop(v.ctx.loop, func() widget.Widget { return findByClass(findByClass(v.main, section), "control-section-open") }).(*widget.Button)
	if !ok {
		t.Fatalf("the %s section has no chevron button", section)
	}
	return b
}

// pickerRow is the picker's row titled title, nil for none; on the
// loop.
func pickerRow(p *devicePicker, title string) *widget.Item {
	for _, it := range treetest.All[*widget.Item](p.list) {
		if it.Title() == title {
			return it
		}
	}
	return nil
}

// pick activates the picker's row titled title, as a click on it
// would, and is the key of its device.
func pickRow(t *testing.T, p *devicePicker, title string) pulse.DeviceKey {
	t.Helper()
	var key pulse.DeviceKey
	found := onHeadlessLoop(p.view.ctx.loop, func() bool {
		row := pickerRow(p, title)
		i := slices.IndexFunc(p.built, func(d audioDevice) bool { return d.description == title })
		if row == nil || i < 0 {
			return false
		}
		key = p.built[i].key
		row.ClickAt(widget.Point{})
		return true
	})
	if !found {
		t.Fatalf("the picker lists no %s", title)
	}
	return key
}

// pickerTitles are the titles of the picker's rows in order; on the
// loop.
func pickerTitles(p *devicePicker) []string {
	var titles []string
	for _, it := range treetest.All[*widget.Item](p.list) {
		titles = append(titles, it.Title())
	}
	return titles
}

// The sound and microphone sections' chevrons open the audio
// dropdown's picker of their kind in the control center's place,
// listing what it lists; a pick there makes the device the default,
// and a pick of a device gone since the list was read shows the audio
// page's write failure, the default left as it was.
func TestTheControlCenterPicksTheDefaultDevices(t *testing.T) {
	for _, tc := range []struct {
		section        string
		kind           audioKind
		current, other string
	}{
		{"control-center-sound", audioOutput, "Speakers", "Headphones"},
		{"control-center-microphone", audioInput, "Built-in Microphone", "Headset Microphone"},
	} {
		t.Run(tc.kind.page(), func(t *testing.T) {
			src := twoOfEach()
			ctx := newTestContext(t, config.Defaults())
			ctx.Pulse = src
			v := openControlCenter(t, ctx, &fakeRadios{})
			opener := sectionOpener(t, v, tc.section)
			if label := onHeadlessLoop(ctx.loop, opener.TooltipText); label != tc.kind.pickerTitle() {
				t.Errorf("the chevron is named %q, want %q", label, tc.kind.pickerTitle())
			}
			click(ctx.loop, opener)
			if page, at := onHeadlessLoop(v.ctx.loop, v.pages.Visible), onHeadlessLoop(v.ctx.loop, v.audio.pages.Visible); page != "audio" || at != tc.kind.page() {
				t.Fatalf("the chevron opened page %q at %q, want the audio page at %q", page, at, tc.kind.page())
			}
			picker := v.audio.pickers[tc.kind]
			want := []string{tc.current, tc.other}
			waitHeadless(t, ctx.loop, "the picker lists the devices", func() bool { return slices.Equal(pickerTitles(picker), want) })
			if !onHeadlessLoop(ctx.loop, func() bool { return pickerRow(picker, tc.current).HasClass("selected") }) {
				t.Errorf("%s, the default, is not the selected row", tc.current)
			}

			picked := pickRow(t, picker, tc.other)
			waitHeadless(t, ctx.loop, tc.other+" made the default", func() bool { key, ok := src.defaultOf(tc.kind); return ok && key == picked })
			if onHeadlessLoop(v.ctx.loop, v.audio.failed.Visible) {
				t.Error("a pick that went through shows a failure")
			}

			click(v.livePanel.ctx.loop, v.shown.back)
			click(ctx.loop, opener)
			waitHeadless(t, ctx.loop, "the reopened picker selects "+tc.other, func() bool {
				row := pickerRow(picker, tc.other)
				return row != nil && row.HasClass("selected")
			})
			src.vanish(onHeadlessLoop(ctx.loop, func() pulse.DeviceKey {
				return picker.built[slices.IndexFunc(picker.built, func(d audioDevice) bool { return d.description == tc.current })].key
			}))
			pickRow(t, picker, tc.current)
			waitHeadless(t, v.ctx.loop, "the failed pick shown", v.audio.failed.Visible)
			if title, desc := onHeadlessLoop(v.ctx.loop, v.audio.failed.Title), onHeadlessLoop(v.ctx.loop, v.audio.failed.Description); title != i18n.T("dropdown-audio-write-failed") || !strings.HasPrefix(desc, "set default device: ") {
				t.Errorf("the failed pick reads %q / %q, want the audio write failure naming the pick", title, desc)
			}
			if key, ok := src.defaultOf(tc.kind); !ok || key != picked {
				t.Errorf("the failed pick moved the default to %+v (%v), want %+v", key, ok, picked)
			}
		})
	}
}

// With inputs there and none the default, the microphone section still
// shows, its chevron opening the input picker, where a pick makes one
// the default. With no input but a monitor, the default or not, it
// stays hidden.
func TestTheMicrophoneSectionShowsWhileAnInputIsThereToPick(t *testing.T) {
	src := twoOfEach()
	src.source = nil
	ctx := newTestContext(t, config.Defaults())
	ctx.Pulse = src
	v := openControlCenter(t, ctx, &fakeRadios{})
	if !slices.Contains(controlCenterSections(v), "microphone") {
		t.Fatal("the microphone section is hidden while two inputs are there and none is the default")
	}
	click(v.livePanel.ctx.loop, sectionOpener(t, v, "control-center-microphone"))
	if at := onHeadlessLoop(v.ctx.loop, v.audio.pages.Visible); at != audioInput.page() {
		t.Fatalf("the microphone chevron opened the audio page at %q, want %q", at, audioInput.page())
	}
	picker := v.audio.pickers[audioInput]
	want := []string{"Built-in Microphone", "Headset Microphone"}
	waitHeadless(t, ctx.loop, "the input picker lists the microphones", func() bool { return slices.Equal(pickerTitles(picker), want) })
	picked := pickRow(t, picker, "Headset Microphone")
	waitHeadless(t, ctx.loop, "the headset microphone made the default", func() bool {
		key, ok := src.defaultOf(audioInput)
		return ok && key == picked
	})

	for _, tc := range []struct {
		name           string
		monitorDefault bool
	}{{"no default", false}, {"the monitor the default", true}} {
		t.Run(tc.name, func(t *testing.T) {
			src := twoOfEach()
			src.inputs = src.inputs[:1]
			src.source = nil
			if tc.monitorDefault {
				monitor := src.inputs[0].Key
				src.source = &monitor
			}
			ctx := newTestContext(t, config.Defaults())
			ctx.Pulse = src
			v := openControlCenter(t, ctx, &fakeRadios{})
			if got := controlCenterSections(v); slices.Contains(got, "microphone") || !slices.Contains(got, "sound") {
				t.Errorf("sections with only a monitor for input = %v, want sound and no microphone", got)
			}
		})
	}
}
