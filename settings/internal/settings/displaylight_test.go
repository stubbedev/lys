package settings

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/service/backlight"
	"github.com/stubbedev/lys/desktop/service/backlight/backlighttest"
	"github.com/stubbedev/lys/desktop/service/outputs"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/shellbus"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/shell/service/brightness"
	"github.com/stubbedev/lys/shell/service/brightnessipc"
	"github.com/stubbedev/lys/shell/service/nightlightipc"
)

type fakeBrightness struct {
	tell   func([]brightnessipc.Level)
	fail   func(error)
	at     brightnessipc.Level
	setErr error
	sets   []string
	closed bool
}

func (f *fakeBrightness) follow(handle func([]brightnessipc.Level), failed func(error)) error {
	f.tell, f.fail = handle, failed
	handle([]brightnessipc.Level{f.at})
	return nil
}

func (f *fakeBrightness) set(_ context.Context, output string, change brightnessipc.Change) (float64, error) {
	if f.setErr != nil {
		return 0, f.setErr
	}
	f.sets = append(f.sets, output)
	f.at.Percent = change.From(f.at.Percent)
	return f.at.Percent, nil
}

func (f *fakeBrightness) close() error {
	f.closed = true
	return nil
}

func lightPanel(t *testing.T, f brightnessControl, err error) *displaysPanel {
	t.Helper()
	k := testKit(t, "")
	fakeHeads(k, []outputs.Head{head("eDP-1", 0), head("HDMI-A-1", 1920)}, nil)
	k.brightness = func() (brightnessControl, error) { return f, err }
	p := mustPartAt[*displaysPanel](displaysLead(k))
	t.Cleanup(p.close)
	return p
}

func TestEachDisplayShowsAndSetsItsOwnBrightness(t *testing.T) {
	f := &fakeBrightness{at: brightnessipc.Level{Output: "eDP-1", Percent: 60}}
	p := lightPanel(t, f, nil)
	if !p.lightRow.Visible() || !p.lightSlider.Visible() || p.lightSlider.Value() != 60 || p.lightState.root.Visible() {
		t.Fatalf("the built-in display shows row %v slider %v at %v, note %q", p.lightRow.Visible(), p.lightSlider.Visible(), p.lightSlider.Value(), p.lightState.Text())
	}
	p.lightSlider.OnCommit(30)
	if !slices.Equal(f.sets, []string{"eDP-1"}) || f.at.Percent != 30 || p.lightSlider.Value() != 30 {
		t.Errorf("sliding to 30 set %v to %+v, the slider shows %v", f.sets, f.at, p.lightSlider.Value())
	}
	p.selectOutput(1)
	if p.lightSlider.Visible() || !p.lightState.root.Visible() || p.lightState.Text() != locale.T().Get("settings-displays-brightness-none") {
		t.Errorf("a display nothing drives shows slider %v, note %q", p.lightSlider.Visible(), p.lightState.Text())
	}
	p.close()
	if !f.closed {
		t.Error("closing the page left lys-shell's brightness open")
	}
}

func TestABrightnessLysShellRefusesIsSaid(t *testing.T) {
	f := &fakeBrightness{at: brightnessipc.Level{Output: "eDP-1", Percent: 60}, setErr: errors.New("logind: access denied")}
	p := lightPanel(t, f, nil)
	p.lightSlider.OnCommit(30)
	if !p.status.root.Visible() || p.status.Text() != locale.T().Get("settings-displays-brightness-failed") || p.status.detail.Text() != "logind: access denied" || f.at.Percent != 60 {
		t.Errorf("a refused level shows status %v %q over %q, level %v", p.status.root.Visible(), p.status.Text(), p.status.detail.Text(), f.at.Percent)
	}
}

func TestWithoutLysShellTheDisplaysSayTheirBrightnessCannotBeRead(t *testing.T) {
	p := lightPanel(t, nil, errors.New("no lys-shell"))
	st := p.lightState
	if !p.lightRow.Visible() || p.lightSlider.Visible() || !st.root.Visible() || st.kind != stateUnavailable || st.Text() != locale.T().Get("settings-displays-brightness-unavailable") || st.detail.Text() != "no lys-shell" || st.detail.Visible() {
		t.Errorf("without lys-shell: row %v, slider %v, note %q over %q", p.lightRow.Visible(), p.lightSlider.Visible(), st.Text(), st.detail.Text())
	}
}

type fakeNightlight struct {
	on         bool
	setErr     error
	previewErr error
	previews   []uint32
}

func (f *fakeNightlight) preview(_ context.Context, kelvin uint32) error {
	if f.previewErr != nil {
		return f.previewErr
	}
	f.previews = append(f.previews, kelvin)
	return nil
}

func (f *fakeNightlight) read(context.Context) (bool, error) { return f.on, nil }

func (f *fakeNightlight) changes(context.Context) (<-chan struct{}, error) {
	return make(chan struct{}), nil
}

func (f *fakeNightlight) set(_ context.Context, on bool) error {
	if f.setErr != nil {
		return f.setErr
	}
	f.on = on
	return nil
}

func (f *fakeNightlight) close() error { return nil }

func nightSwitch(t *testing.T, f *fakeNightlight) *shellSwitch[bool] {
	t.Helper()
	k := testKit(t, "")
	k.nightlight = func() (nightlightControl, error) { return f, nil }
	s := mustPartAt[*shellSwitch[bool]](nightlightNow(k).widget())
	t.Cleanup(s.close)
	return s
}

func TestTheDisplaysPageSwitchesTheNightLight(t *testing.T) {
	f := &fakeNightlight{}
	s := nightSwitch(t, f)
	if s.toggle.On() || s.root.Description() != locale.T().Get("settings-nightlight-is-off") {
		t.Fatalf("off reads on %v, %q", s.toggle.On(), s.root.Description())
	}
	s.toggle.SetOn(true)
	if !f.on || s.root.Description() != locale.T().Get("settings-nightlight-is-on") || s.status.root.Visible() {
		t.Errorf("switching on left the shell's night light on %v, status %q, problem %q", f.on, s.root.Description(), s.status.Text())
	}
}

func TestARefusedNightLightSwitchIsSaid(t *testing.T) {
	f := &fakeNightlight{setErr: errors.New("access denied")}
	s := nightSwitch(t, f)
	s.toggle.SetOn(true)
	if s.status.kind != stateError || s.status.Text() != locale.T().Get("settings-nightlight-refused") || s.toggle.On() {
		t.Errorf("a refusal shows %q (%v), switch on %v", s.status.Text(), s.status.root.Visible(), s.toggle.On())
	}
}

func TestTheNightLightAndBrightnessLiveOnDisplays(t *testing.T) {
	for _, path := range []string{"modules.nightlight.temperature", "modules.nightlight.schedule", "modules.brightness.min-brightness", "modules.brightness.enable-external"} {
		if got := sectionOf(t, displaysID, path); got == "" {
			t.Errorf("%s has no section on Displays", path)
		}
	}
	for page, paths := range map[string][]string{
		"nightlight": {"modules.nightlight.temperature", "modules.nightlight.schedule", "modules.nightlight.gamma"},
		"brightness": {"modules.brightness.min-brightness", "modules.brightness.enable-external"},
	} {
		for _, path := range paths {
			if slices.Contains(rowPaths(bothParts, page), path) {
				t.Errorf("%s is still on the %s page", path, page)
			}
		}
	}
	if got := sectionOf(t, displaysID, "modules.nightlight.temperature"); got != "settings-section-nightlight-filter" {
		t.Errorf("the temperature sits in %s, want the night light section with its switch", got)
	}
}

func TestTheBrightnessClientFollowsAndSetsLysShellsLevels(t *testing.T) {
	bus := dbustest.Start(t)
	src := backlighttest.NewSource(backlight.Device{Name: "intel_backlight", Type: backlight.TypeRaw, Brightness: 50, Max: 100, Connector: "eDP-1"})
	outputs := brightness.NewOutputs(src, func() (string, bool) { return "", false }, func() float64 { return 5 })
	outputs.SetConnected([]string{"eDP-1", "HDMI-A-1"})
	shellbustest.Serve(t, bus.Conn(t), brightnessipc.NewDaemon(outputs).Export)
	ctl, err := openBrightness(func() (*dbus.Conn, error) { return bus.Conn(t), nil })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ctl.close() })
	told := make(chan []brightnessipc.Level, 4)
	if err := ctl.follow(func(levels []brightnessipc.Level) { told <- levels }, func(err error) { t.Error(err) }); err != nil {
		t.Fatal(err)
	}
	requireTold := func(percent float64) {
		t.Helper()
		if got := waittest.For(t, told, "the levels"); !slices.Equal(got, []brightnessipc.Level{{Output: "eDP-1", Percent: percent}}) {
			t.Errorf("told %v, want eDP-1 at %v alone", got, percent)
		}
	}
	requireTold(50)
	low, err := brightnessipc.Absolute(2)
	if err != nil {
		t.Fatal(err)
	}
	if level, err := ctl.set(t.Context(), "eDP-1", low); err != nil || level != 5 {
		t.Errorf("setting 2%% gave %v (%v), want the 5%% floor", level, err)
	}
	requireTold(5)
	if _, err := ctl.set(t.Context(), "HDMI-A-1", low); !errors.Is(err, dbusx.ErrUnavailable) {
		t.Errorf("setting a display nothing drives: %v, want ErrUnavailable", err)
	}
}

func TestTheDisplaysSliderFollowsLysShell(t *testing.T) {
	f := &fakeBrightness{at: brightnessipc.Level{Output: "eDP-1", Percent: 60}}
	p := lightPanel(t, f, nil)
	f.tell([]brightnessipc.Level{{Output: "eDP-1", Percent: 45}})
	if p.lightSlider.Value() != 45 {
		t.Errorf("after a brightness key the slider shows %v, want 45", p.lightSlider.Value())
	}
	f.fail(errors.New("lys-shell left"))
	if p.lightSlider.Visible() || p.lightState.kind != stateUnavailable || p.lightState.detail.Text() != "lys-shell left" {
		t.Errorf("without lys-shell the slider shows %v, note %q", p.lightSlider.Visible(), p.lightState.detail.Text())
	}
	f.tell([]brightnessipc.Level{{Output: "eDP-1", Percent: 70}})
	if !p.lightSlider.Visible() || p.lightState.root.Visible() || p.lightSlider.Value() != 70 {
		t.Errorf("once lys-shell is back the slider shows %v at %v", p.lightSlider.Visible(), p.lightSlider.Value())
	}
	p.close()
	f.tell(nil)
	if !f.closed || len(p.light.levels) != 1 {
		t.Errorf("a closed page took the levels %v, brightness closed %v", p.light.levels, f.closed)
	}
}

// shownNightlight is a night light that is on or off as it is told.
type shownNightlight struct{ daemon *nightlightipc.Daemon }

func (n *shownNightlight) SetEnabled(on bool) error {
	n.daemon.Show(nightlightipc.Status{Enabled: on})
	return nil
}

func (*shownNightlight) Preview(uint32) error { return nil }

func TestTheNightLightClientFollowsLysShell(t *testing.T) {
	bus := dbustest.Start(t)
	light := &shownNightlight{}
	light.daemon = nightlightipc.NewDaemon(light)
	shellbustest.Serve(t, bus.Conn(t), light.daemon.Export)
	ctl, err := openNightlight(func() (*dbus.Conn, error) { return bus.Conn(t), nil })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ctl.close() })
	if on, err := ctl.read(t.Context()); err != nil || on {
		t.Fatalf("at the start the night light reads %v (%v)", on, err)
	}
	ticks, err := ctl.changes(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := ctl.set(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, ticks, "the switch settings made")
	if on, err := ctl.read(t.Context()); err != nil || !on {
		t.Errorf("after switching on the night light reads %v (%v)", on, err)
	}
}

func TestTheShellsClientsNeverStartIt(t *testing.T) {
	service, started := dbustest.Unstartable(t, shellbus.Name)
	bus := dbustest.Start(t, service)
	dial := func() (*dbus.Conn, error) { return bus.Conn(t), nil }
	light, lightErr := openNightlight(dial)
	levels, levelsErr := openBrightness(dial)
	dnd, dndErr := openDND(dial)
	if err := errors.Join(lightErr, levelsErr, dndErr); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = errors.Join(light.close(), levels.close(), dnd.close()) })
	ctx := t.Context()
	for name, ask := range map[string]func() error{
		"read the night light": func() error { _, err := light.read(ctx); return err },
		"set the night light":  func() error { return light.set(ctx, true) },
		"follow the brightness": func() error {
			left := make(chan error, 1)
			if err := levels.follow(func([]brightnessipc.Level) {}, func(err error) { left <- err }); err != nil {
				return err
			}
			return waittest.For(t, left, "word that lys-shell does not run")
		},
		"set the brightness":          func() error { _, err := levels.set(ctx, "eDP-1", brightnessipc.Relative(5)); return err },
		"read whether not to disturb": func() error { _, err := dnd.read(ctx); return err },
		"set whether not to disturb":  func() error { return dnd.set(ctx, true) },
	} {
		if err := ask(); !errors.Is(err, dbusx.ErrNotRunning) {
			t.Errorf("%s with no shell = %v, want ErrNotRunning", name, err)
		}
	}
	if started() {
		t.Error("settings started the shell")
	}
}

func TestTheNightLightClientSaysWhenLysShellIsNotThere(t *testing.T) {
	bus := dbustest.Start(t)
	ctl, err := openNightlight(func() (*dbus.Conn, error) { return bus.Conn(t), nil })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ctl.close() })
	if _, err := ctl.read(t.Context()); err == nil {
		t.Error("the night light read without lys-shell on the bus")
	}
}

// The temperature slider's track is white as the filter tints it: red
// with no blue at the warmest end, white at the neutral end, and bluer
// at every step towards it.
func TestTheTemperatureTrackRunsFromWarmToNeutral(t *testing.T) {
	track := kelvinTrack()
	if len(track) != kelvinStops {
		t.Fatalf("%d stops, want %d", len(track), kelvinStops)
	}
	if warm := track[0]; warm.R() != 255 || warm.B() != 0 {
		t.Errorf("warmest stop %#x, want full red and no blue", uint32(warm))
	}
	if cool := track[len(track)-1]; cool != render.RGB(255, 255, 255) {
		t.Errorf("coolest stop %#x, want white", uint32(cool))
	}
	for i := 2; i < len(track); i++ {
		if track[i].B() <= track[i-1].B() {
			t.Errorf("stop %d (%#x) is no bluer than stop %d (%#x)", i, uint32(track[i]), i-1, uint32(track[i-1]))
		}
	}
}

func kelvinRow(t *testing.T, f *fakeNightlight) (*kelvinEditor, *fakeclock.Clock) {
	t.Helper()
	k := testKit(t, "modules:\n  nightlight:\n    temperature: 3200\n")
	clock := fakeclock.New()
	k.clock = clock
	k.nightlight = func() (nightlightControl, error) { return f, nil }
	c, ok := partAt[*kelvinEditor](fieldControl(k, k.store, pageRow(t, displaysID, "modules.nightlight.temperature")).widget())
	if !ok {
		t.Fatal("the temperature is not a kelvin slider")
	}
	return c, clock
}

// Preview shows the slider's temperature through lys-shell and says so
// until lys-shell puts the screen back.
func TestTheTemperaturePreviewShowsTheSlidersValueForAWhile(t *testing.T) {
	f := &fakeNightlight{}
	c, clock := kelvinRow(t, f)
	c.button.OnClick()
	if !slices.Equal(f.previews, []uint32{3200}) {
		t.Fatalf("previewed %v, want 3200", f.previews)
	}
	if c.button.Enabled() || c.label.Text() != locale.T().Get("settings-nightlight-previewing") {
		t.Errorf("while previewing the button is enabled %v and reads %q", c.button.Enabled(), c.label.Text())
	}
	clock.Advance(nightlightipc.PreviewLength - time.Millisecond)
	if c.button.Enabled() {
		t.Error("the button came back before the preview ended")
	}
	clock.Advance(time.Millisecond)
	if !c.button.Enabled() || c.label.Text() != locale.T().Get("settings-nightlight-preview") || c.problem.root.Visible() {
		t.Errorf("after the preview the button is enabled %v, reads %q, problem %q", c.button.Enabled(), c.label.Text(), c.problem.Text())
	}
}

func TestARefusedTemperaturePreviewIsSaid(t *testing.T) {
	f := &fakeNightlight{previewErr: errors.New("temperature refused")}
	c, _ := kelvinRow(t, f)
	c.button.OnClick()
	if !c.problem.root.Visible() || c.problem.kind != stateError || c.problem.Text() != locale.T().Get("settings-nightlight-preview-failed") || !strings.Contains(c.problem.detail.Text(), "temperature refused") || c.problem.detail.Visible() {
		t.Errorf("a refused preview shows %q over %q (%v)", c.problem.Text(), c.problem.detail.Text(), c.problem.root.Visible())
	}
	if !c.button.Enabled() {
		t.Error("a refused preview left the button disabled")
	}
}
