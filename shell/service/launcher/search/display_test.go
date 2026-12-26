package search

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/shell/service/brightnessipc"
	"github.com/stubbedev/lys/shell/service/kbdlight"
	"github.com/stubbedev/lys/shell/service/nightlightipc"
)

// fakeBrightness is one output's brightness, counting every read and set.
type fakeBrightness struct {
	mu            sync.Mutex
	output        string
	level         float64
	gone          error
	reads, writes int
	sets          []string
}

func (f *fakeBrightness) Level(_ context.Context, output string) (brightnessipc.Level, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	if output == "" {
		output = f.output
	}
	return brightnessipc.Level{Output: output, Percent: f.level}, nil
}

func (f *fakeBrightness) Set(_ context.Context, output string, c brightnessipc.Change) (float64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.writes++
	if f.gone != nil {
		return 0, f.gone
	}
	if output == "" {
		output = f.output
	}
	f.level = c.From(f.level)
	f.sets = append(f.sets, fmt.Sprintf("%s %v", output, f.level))
	return f.level, nil
}

func (f *fakeBrightness) asked() (int, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads + f.writes, slices.Clone(f.sets)
}

func brightnessAnswer(t *testing.T, f *fakeBrightness) *BrightnessAnswer {
	t.Helper()
	providers := NewBrightness(f, nil)
	if len(providers) != 1 {
		t.Fatalf("providers %v", providers)
	}
	return providers[0].(*BrightnessAnswer)
}

func queried(p Querier, query string) []Entry {
	var got []Entry
	p.Query(context.Background(), query, func(e []Entry) { got = e })
	return got
}

func TestBrightNSetsTheFocusedOutput(t *testing.T) {
	f := &fakeBrightness{output: "eDP-1", level: 30}
	b := brightnessAnswer(t, f)
	for _, q := range []string{"bright 60", "Brightness 60%", "bright  60 "} {
		rows := queried(b, q)
		if len(rows) != 1 || rows[0].Title != shelllocale.T("launcher-brightness-set", i18n.Int("percent", 60)) {
			t.Fatalf("%q: rows %+v", q, rows)
		}
		closes(t, b.Actions(rows[0])[0].Run(context.Background()))
	}
	if _, sets := f.asked(); !slices.Equal(sets, []string{"eDP-1 60", "eDP-1 60", "eDP-1 60"}) {
		t.Errorf("sets %q", sets)
	}
}

func TestBrightAloneShowsTheLevelWithASliderThatSetsIt(t *testing.T) {
	f := &fakeBrightness{output: "eDP-1", level: 42}
	b := brightnessAnswer(t, f)
	rows := queried(b, "bright")
	if len(rows) != 1 || rows[0].Title != shelllocale.T("launcher-brightness-level", i18n.Int("percent", 42)) || rows[0].Subtitle != "eDP-1" {
		t.Fatalf("rows %+v", rows)
	}
	level := rows[0].Preview.Level
	if level == nil || level.Percent != 42 {
		t.Fatalf("level %+v, want a slider at 42", level)
	}
	if err := level.Set(context.Background(), 75.4); err != nil {
		t.Fatal(err)
	}
	actions := b.Actions(rows[0])
	if len(actions) != 2 || actions[0].Title != shelllocale.T("launcher-action-brighter") || actions[1].Title != shelllocale.T("launcher-action-dimmer") {
		t.Fatalf("actions %+v", actions)
	}
	if _, ok := actions[0].Run(context.Background()).(Reload); !ok {
		t.Error("Brighter left the row as it was")
	}
	if _, sets := f.asked(); !slices.Equal(sets, []string{"eDP-1 75", "eDP-1 85"}) {
		t.Errorf("sets %q, want the slider's 75 then 10 brighter", sets)
	}
}

func TestABrightnessOutOfRangeSaysSoAndSetsNothing(t *testing.T) {
	f := &fakeBrightness{output: "eDP-1", level: 42}
	b := brightnessAnswer(t, f)
	rows := queried(b, "bright 140")
	if len(rows) != 1 || rows[0].Title != shelllocale.T("launcher-brightness-range") {
		t.Fatalf("rows %+v", rows)
	}
	if o, ok := b.Actions(rows[0])[0].Run(context.Background()).(Stay); !ok || o.Message != shelllocale.T("launcher-brightness-range") {
		t.Errorf("outcome %+v", o)
	}
	if n, _ := f.asked(); n != 0 {
		t.Errorf("asked the backlight %d times", n)
	}
}

func TestAnOutputGoneSinceItWasListedSaysSo(t *testing.T) {
	for _, why := range []error{dbusx.ErrNotFound, dbusx.ErrUnavailable} {
		f := &fakeBrightness{output: "DP-2", level: 42}
		b := brightnessAnswer(t, f)
		rows := queried(b, "bright")
		f.gone = why
		out, ok := b.Actions(rows[0])[1].Run(context.Background()).(Failed)
		if !ok || !errors.Is(out.Err, why) || out.Summary != shelllocale.T("launcher-brightness-gone", i18n.Str("output", "DP-2")) {
			t.Errorf("%v: outcome %+v", why, out)
		}
	}
}

func TestBrightnessAsksOnlyBrightnessQueries(t *testing.T) {
	b := brightnessAnswer(t, &fakeBrightness{output: "eDP-1"})
	for _, q := range []string{"bright", "bright ", "bright 60", "brightness", "Brightness 60%"} {
		if !b.Asks(q) {
			t.Errorf("%q: not asked", q)
		}
	}
	for _, q := range []string{"", "brig", "brightly", "brightnesss 60", "night 4000k", "firefox"} {
		if b.Asks(q) {
			t.Errorf("%q: asked", q)
		}
	}
}

func TestTypingAnythingButBrightAsksTheBacklightNothing(t *testing.T) {
	f := &fakeBrightness{output: "eDP-1", level: 42}
	b := brightnessAnswer(t, f)
	for _, q := range []string{"brig", "brightly", "bright x", "night 4000k", "firefox", "vol 40"} {
		if rows := queried(b, q); rows != nil {
			t.Errorf("%q: rows %+v", q, rows)
		}
	}
	if n, _ := f.asked(); n != 0 {
		t.Errorf("typing asked the backlight %d times", n)
	}
	s := &sink{}
	e := start(t, s, nil, NewBrightness(f, nil)...)
	for i, q := range []string{"b", "br", "bri", "brigh", "brighter", "nothing"} {
		e.SetQuery(q, uint64(i+1))
		untilQuery(t, s, q)
	}
	if n, _ := f.asked(); n != 0 {
		t.Errorf("typing in the panel asked the backlight %d times", n)
	}
}

type fakeKeyboard struct {
	mu     sync.Mutex
	levels []kbdlight.Level
	err    error
	sets   []kbdlight.Level
}

func (f *fakeKeyboard) Levels(context.Context) ([]kbdlight.Level, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.levels), f.err
}

func (f *fakeKeyboard) Set(_ context.Context, name string, raw uint32) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.ContainsFunc(f.levels, func(l kbdlight.Level) bool { return l.Name == name }) {
		return fmt.Errorf("%w: %s", kbdlight.ErrNoBacklight, name)
	}
	f.sets = append(f.sets, kbdlight.Level{Name: name, Raw: raw})
	return nil
}

func keyboardRows(t *testing.T, f *fakeKeyboard) (*KeyboardBacklightLevels, []Entry) {
	t.Helper()
	providers := NewBrightness(nil, f)
	if len(providers) != 1 {
		t.Fatalf("providers %v", providers)
	}
	k := providers[0].(*KeyboardBacklightLevels)
	return k, loaded(t, k)
}

func TestKeyboardBacklightLevelsAreRowsWithTheCurrentMarked(t *testing.T) {
	f := &fakeKeyboard{levels: []kbdlight.Level{{Name: "tpacpi::kbd_backlight", Raw: 1, Max: 2}}}
	k, rows := keyboardRows(t, f)
	var titles, hints []string
	for _, r := range rows {
		titles, hints = append(titles, r.Title), append(hints, r.Hint)
	}
	level := func(l string) string { return shelllocale.T("launcher-keyboard-backlight", i18n.Str("level", l)) }
	if want := []string{level(shelllocale.T("launcher-keyboard-backlight-off")), level("1"), level("2")}; !slices.Equal(titles, want) {
		t.Fatalf("titles %q, want %q", titles, want)
	}
	if want := []string{"", shelllocale.T("launcher-current"), ""}; !slices.Equal(hints, want) {
		t.Errorf("hints %q, want the 1 marked", hints)
	}
	closes(t, k.Actions(rows[2])[0].Run(context.Background()))
	if want := []kbdlight.Level{{Name: "tpacpi::kbd_backlight", Raw: 2}}; !slices.Equal(f.sets, want) {
		t.Errorf("sets %v, want %v", f.sets, want)
	}
}

func TestAKeyboardBacklightWithManyLevelsIsOfferedInQuarters(t *testing.T) {
	if got := keyboardSteps(100); !slices.Equal(got, []uint32{0, 25, 50, 75, 100}) {
		t.Errorf("steps %v", got)
	}
	if got := keyboardLevelName(50, 100); got != "50%" {
		t.Errorf("name %q", got)
	}
}

func TestNoKeyboardBacklightOffersNoRowsAndNoError(t *testing.T) {
	for _, f := range []*fakeKeyboard{{}, {err: errors.New("no LEDs")}, {levels: []kbdlight.Level{{Name: "x::kbd_backlight"}}}} {
		if _, rows := keyboardRows(t, f); rows != nil {
			t.Errorf("rows %+v", rows)
		}
	}
	if len(NewBrightness(nil, nil)) != 0 {
		t.Error("providers without a backlight or a keyboard")
	}
}

func TestAKeyboardBacklightGoneSinceItWasListedSaysSo(t *testing.T) {
	f := &fakeKeyboard{levels: []kbdlight.Level{{Name: "tpacpi::kbd_backlight", Raw: 1, Max: 2}}}
	k, rows := keyboardRows(t, f)
	f.levels = nil
	out, ok := k.Actions(rows[0])[0].Run(context.Background()).(Failed)
	if !ok || !errors.Is(out.Err, kbdlight.ErrNoBacklight) || out.Summary != shelllocale.T("launcher-keyboard-backlight-gone") {
		t.Errorf("outcome %+v", out)
	}
}

// fakeNightLight is the night light, counting every call.
type fakeNightLight struct {
	mu      sync.Mutex
	state   NightLightState
	running bool
	calls   int
	did     []string
}

func (f *fakeNightLight) State(context.Context) (NightLightState, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.state, f.running, nil
}

func (f *fakeNightLight) SetOn(_ context.Context, on bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.state.On = on
	f.did = append(f.did, fmt.Sprintf("on %v", on))
	return nil
}

func (f *fakeNightLight) SetTemperature(_ context.Context, kelvin uint32) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.state.Kelvin = kelvin
	f.did = append(f.did, fmt.Sprintf("temperature %d", kelvin))
	return nil
}

func (f *fakeNightLight) record() (int, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls, slices.Clone(f.did)
}

func TestTheNightLightRowTurnsItOnOrOff(t *testing.T) {
	f := &fakeNightLight{running: true, state: NightLightState{Kelvin: 4500}}
	n := NewNightLight(f)
	rows := loaded(t, n)
	if len(rows) != 1 || rows[0].Title != shelllocale.T("launcher-nightlight-on") || rows[0].Subtitle != shelllocale.T("launcher-nightlight-temperature", i18n.Int("kelvin", 4500)) {
		t.Fatalf("rows %+v", rows)
	}
	closes(t, n.Actions(rows[0])[0].Run(context.Background()))
	rows = loaded(t, n)
	if rows[0].Title != shelllocale.T("launcher-nightlight-off") {
		t.Fatalf("rows %+v", rows)
	}
	closes(t, n.Actions(rows[0])[0].Run(context.Background()))
	if _, did := f.record(); !slices.Equal(did, []string{"on true", "on false"}) {
		t.Errorf("did %q", did)
	}
}

func TestNightKSetsTheTemperatureAndTurnsItOn(t *testing.T) {
	f := &fakeNightLight{running: true, state: NightLightState{Kelvin: 4500}}
	n := NewNightLight(f)
	loaded(t, n)
	for _, q := range []string{"night 4000k", "Night 4000K", "night 4000"} {
		rows := n.Answer(q)
		if len(rows) != 1 || rows[0].Title != shelllocale.T("launcher-nightlight-set", i18n.Int("kelvin", 4000)) {
			t.Fatalf("%q: rows %+v", q, rows)
		}
	}
	closes(t, n.Actions(n.Answer("night 4000k")[0])[0].Run(context.Background()))
	closes(t, n.Actions(n.Answer("night 3000k")[0])[0].Run(context.Background()))
	if _, did := f.record(); !slices.Equal(did, []string{"temperature 4000", "on true", "temperature 3000"}) {
		t.Errorf("did %q, want it turned on once", did)
	}
}

func TestANightTemperatureOutOfRangeSaysSo(t *testing.T) {
	f := &fakeNightLight{running: true}
	n := NewNightLight(f)
	loaded(t, n)
	says := shelllocale.T("launcher-nightlight-range", i18n.Int("lowest", nightlightipc.MinTemp), i18n.Int("highest", nightlightipc.MaxTemp))
	rows := n.Answer("night 500k")
	if len(rows) != 1 || rows[0].Title != says {
		t.Fatalf("rows %+v", rows)
	}
	if o, ok := n.Actions(rows[0])[0].Run(context.Background()).(Stay); !ok || o.Message != says {
		t.Errorf("outcome %+v", o)
	}
	if _, did := f.record(); len(did) != 0 {
		t.Errorf("did %q", did)
	}
}

func TestANightLightThatDoesNotRunOffersNothing(t *testing.T) {
	f := &fakeNightLight{}
	n := NewNightLight(f)
	if rows := loaded(t, n); rows != nil || n.Answer("night 4000k") != nil {
		t.Errorf("rows %+v", rows)
	}
	if rows := loaded(t, NewNightLight(nil)); rows != nil || NewNightLight(nil).Answer("night 4000k") != nil {
		t.Errorf("rows without a night light %+v", rows)
	}
}

func TestANightLightStoppedSinceItWasListedSaysSo(t *testing.T) {
	f := &fakeNightLight{running: true}
	n := NewNightLight(f)
	rows := loaded(t, n)
	f.running = false
	out, ok := n.Actions(rows[0])[0].Run(context.Background()).(Failed)
	if !ok || !errors.Is(out.Err, errNightLightGone) || out.Summary != shelllocale.T("launcher-nightlight-gone") {
		t.Errorf("outcome %+v", out)
	}
	if _, did := f.record(); len(did) != 0 {
		t.Errorf("did %q", did)
	}
}

func TestTypingAsksTheNightLightNothingAndAllocatesNothing(t *testing.T) {
	f := &fakeNightLight{running: true}
	n := NewNightLight(f)
	loaded(t, n)
	before, _ := f.record()
	for _, q := range []string{"firefox", "night", "night x", "nightly 4000", "n", "night 4000k"} {
		if got := testbuild.AllocsPerRun(20, func() { n.Answer(q) }); got != 0 && q != "night 4000k" {
			t.Errorf("%q: %v allocations per keystroke", q, got)
		}
	}
	if after, _ := f.record(); after != before {
		t.Errorf("typing asked the night light %d times", after-before)
	}
}

func TestTheDisplaySourcesFollowTheConfig(t *testing.T) {
	d := Deps{Getenv: os.Getenv, Now: time.Now, Display: DisplayDeps{
		Brightness: &fakeBrightness{output: "eDP-1"}, KeyboardBacklight: &fakeKeyboard{},
		NightLight: &fakeNightLight{}, Appearance: newFakeAppearance(),
	}}
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchBrightness, config.SearchNightLight, config.SearchAppearance}
	if root := NewRoot(cfg, config.DefaultsPower(), d, t.TempDir()); len(root.Providers) != 4 {
		t.Errorf("providers %+v, want the brightness, keyboard, night light and appearance sources", root.Providers)
	}
	cfg.Providers = []config.LauncherSearchProvider{config.SearchNightLight}
	if root := NewRoot(cfg, config.DefaultsPower(), d, t.TempDir()); len(root.Providers) != 1 {
		t.Errorf("providers %+v, want the night light alone", root.Providers)
	}
	cfg.Providers = []config.LauncherSearchProvider{config.SearchBrightness, config.SearchNightLight, config.SearchAppearance}
	if root := NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: os.Getenv, Now: time.Now}, t.TempDir()); len(root.Providers) != 0 {
		t.Errorf("providers without the services %+v", root.Providers)
	}
}
