package search

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/outputs"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
)

// fakeDisplays is a compositor's outputs: the view it reports, the
// layouts applied to it and the roles asked of it, each counted.
type fakeDisplays struct {
	mu      sync.Mutex
	view    outputs.View
	err     error
	views   int
	applied [][]outputs.Setting
	roles   []string
	refuse  error
}

func (f *fakeDisplays) View(context.Context) (outputs.View, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.views++
	return f.view, f.err
}

func (f *fakeDisplays) Control() outputs.Control {
	return outputs.NewControl(fakeDisplayLayout{f}, fakeDisplayRoles{f})
}

func (f *fakeDisplays) appliedLayouts() [][]outputs.Setting {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.applied)
}

type fakeDisplayLayout struct{ f *fakeDisplays }

func (l fakeDisplayLayout) Test([]outputs.Setting) error { return nil }

func (l fakeDisplayLayout) Apply(s []outputs.Setting) error {
	l.f.mu.Lock()
	defer l.f.mu.Unlock()
	l.f.applied = append(l.f.applied, s)
	return nil
}

type fakeDisplayRoles struct{ f *fakeDisplays }

func (r fakeDisplayRoles) call(text string) error {
	r.f.mu.Lock()
	defer r.f.mu.Unlock()
	r.f.roles = append(r.f.roles, text)
	return r.f.refuse
}

func (r fakeDisplayRoles) Mirror(output, source string) error {
	return r.call("mirror " + output + " " + source)
}

func (r fakeDisplayRoles) Unmirror(output string) error { return r.call("unmirror " + output) }

func (r fakeDisplayRoles) SetPrimaryOutput(output string) error { return r.call("primary " + output) }
func (r fakeDisplayRoles) ClearPrimaryOutput() error            { return r.call("clearprimary") }

var displayModes = []outputs.Mode{{Width: 1920, Height: 1080, RefreshMHz: 60000}, {Width: 2560, Height: 1440, RefreshMHz: 59951, Preferred: true}}

func twoDisplays() outputs.View {
	return outputs.View{Heads: []outputs.Head{
		{Name: "DP-1", Make: "Dell", Model: "U2720Q", Enabled: true, Modes: displayModes, Current: 1, Scale: 1.5},
		{Name: "HDMI-A-1", Description: "Projector", Modes: displayModes, Current: -1},
	}}
}

// onLysWM is v as lys-wm reports it besides: DP-1 primary, and eDP-1
// mirroring it, which output management leaves out.
func onLysWM(v outputs.View) outputs.View {
	for _, h := range v.Heads {
		if h.Enabled {
			v.Outputs = append(v.Outputs, wmipc.Output{Name: h.Name, Primary: h.Name == "DP-1"})
		}
	}
	v.Outputs = append(v.Outputs, wmipc.Output{Name: "eDP-1", Description: "Laptop", MirrorOf: "DP-1", Scale: 2, Mode: wmipc.Mode{Width: 2560, Height: 1440, RefreshMHz: 60000}})
	return v
}

func newTestDisplays(f *fakeDisplays) (*Displays, *fakeclock.Clock) {
	clock := fakeclock.New()
	return NewDisplays(f, NewDisplayChanges(clock)), clock
}

func TestEachDisplayIsARowWithItsModeAndScale(t *testing.T) {
	d, _ := newTestDisplays(&fakeDisplays{view: onLysWM(twoDisplays())})
	rows := loaded(t, d)
	if got, want := entryTitles(rows), []string{"Dell U2720Q", "Projector", "Laptop"}; !slices.Equal(got, want) {
		t.Fatalf("rows %q, want %q", got, want)
	}
	mode := shelllocale.T("launcher-display-mode", i18n.Int("width", 2560), i18n.Int("height", 1440), i18n.Int("hz", 60))
	if want := "DP-1 · " + mode + " · " + shelllocale.T("launcher-display-scale", i18n.Int("percent", 150)) + " · " + shelllocale.T("launcher-display-primary"); rows[0].Subtitle != want {
		t.Errorf("the lit display says %q, want %q", rows[0].Subtitle, want)
	}
	if want := "HDMI-A-1 · " + shelllocale.T("launcher-display-off"); rows[1].Subtitle != want {
		t.Errorf("the display off says %q, want %q", rows[1].Subtitle, want)
	}
	if want := "eDP-1 · " + shelllocale.T("launcher-display-mirrors", i18n.Str("output", "DP-1")); rows[2].Subtitle != want {
		t.Errorf("the mirror says %q, want %q", rows[2].Subtitle, want)
	}
}

func TestADisplaysActionsFollowWhatItIsAndWhatTheCompositorHas(t *testing.T) {
	scale, rotate, off := shelllocale.T("launcher-action-display-scale"), shelllocale.T("launcher-action-display-rotate"), shelllocale.T("launcher-action-turn-off-display")
	mirror, primary := shelllocale.T("launcher-action-display-mirror"), shelllocale.T("launcher-action-make-primary")
	lit := twoDisplays()
	lit.Heads[1].Enabled, lit.Heads[1].Current = true, 0
	for _, tc := range []struct {
		what string
		view outputs.View
		row  string
		want []string
	}{
		{"lit, on lys-wm, primary", onLysWM(lit), "Dell U2720Q", []string{scale, rotate, mirror, off}},
		{"lit, on lys-wm, not primary", onLysWM(lit), "Projector", []string{scale, rotate, mirror, primary, off}},
		{"lit, elsewhere", lit, "Projector", []string{scale, rotate, off}},
		{"the only one lit, on lys-wm", onLysWM(twoDisplays()), "Dell U2720Q", []string{scale, rotate, off}},
		{"off", twoDisplays(), "Projector", []string{shelllocale.T("launcher-action-turn-on-display")}},
		{"a mirror", onLysWM(twoDisplays()), "Laptop", []string{shelllocale.T("launcher-action-stop-mirroring")}},
	} {
		d, _ := newTestDisplays(&fakeDisplays{view: tc.view})
		if got := actionTitles(d.Actions(entryTitled(t, loaded(t, d), tc.row))); !slices.Equal(got, tc.want) {
			t.Errorf("%s: actions %q, want %q", tc.what, got, tc.want)
		}
	}
}

func TestAHeadLysWMSaysMirrorsIsThatMirror(t *testing.T) {
	v := twoDisplays()
	v.Heads[1].Enabled, v.Heads[1].Current = true, 0
	v.Outputs = []wmipc.Output{{Name: "DP-1", Primary: true}, {Name: "HDMI-A-1", MirrorOf: "DP-1"}}
	d, _ := newTestDisplays(&fakeDisplays{view: v})
	rows := loaded(t, d)
	if got := actionTitles(d.Actions(entryTitled(t, rows, "Projector"))); !slices.Equal(got, []string{shelllocale.T("launcher-action-stop-mirroring")}) {
		t.Errorf("the mirroring head offers %q", got)
	}
	if got := actionTitles(d.Actions(entryTitled(t, rows, "Dell U2720Q"))); slices.Contains(got, shelllocale.T("launcher-action-display-mirror")) {
		t.Errorf("the source offers to mirror its own mirror: %q", got)
	}
}

func TestDisplaysThatCannotBeReadOfferNothing(t *testing.T) {
	d, _ := newTestDisplays(&fakeDisplays{err: outputs.ErrNoOutputManagement})
	if got := loaded(t, d); len(got) != 0 {
		t.Errorf("rows %q", entryTitles(got))
	}
}

func TestAChangeLeavingNoDisplayLitIsRefusedWithASummary(t *testing.T) {
	f := &fakeDisplays{view: twoDisplays()}
	d, clock := newTestDisplays(f)
	o, ok := runAction(t, d.Actions(entryTitled(t, loaded(t, d), "Dell U2720Q")), shelllocale.T("launcher-action-turn-off-display")).(Failed)
	if !ok || !errors.Is(o.Err, wmipc.ErrNoOutputLit) || o.Summary != shelllocale.T("launcher-display-none-lit") {
		t.Fatalf("outcome %#v, want the refusal said in the launcher's words", o)
	}
	if len(f.appliedLayouts()) != 0 || clock.Armed() != 0 {
		t.Errorf("applied %v and armed %d timers, want nothing changed and nothing counting down", f.appliedLayouts(), clock.Armed())
	}

	f = &fakeDisplays{view: onLysWM(twoDisplays()), refuse: wmipc.ErrNoOutputLit}
	d, _ = newTestDisplays(f)
	lit := twoDisplays()
	lit.Heads[1].Enabled, lit.Heads[1].Current = true, 0
	f.view = onLysWM(lit)
	level := runAction(t, d.Actions(entryTitled(t, loaded(t, d), "Projector")), shelllocale.T("launcher-action-display-mirror")).(Push).Level
	o, ok = runAction(t, level.Providers[0].Actions(level.Providers[0].(*fixedProvider).entries[0]), shelllocale.T("launcher-display-mirror-of", i18n.Str("output", "DP-1"))).(Failed)
	if !ok || o.Summary != shelllocale.T("launcher-display-none-lit") {
		t.Errorf("lys-wm refusing a mirror: %#v", o)
	}
}

// countdownOf is the countdown level an outcome shows, failing the test
// for any other outcome.
func countdownOf(t *testing.T, o Outcome) *displayCountdown {
	t.Helper()
	var level *Level
	switch o := o.(type) {
	case Push:
		level = o.Level
	case Replace:
		level = o.Level
	default:
		t.Fatalf("outcome %#v, want the change's countdown", o)
	}
	p, ok := level.Providers[0].(*displayCountdown)
	if !ok {
		t.Fatalf("the level shows %T, want the countdown", level.Providers[0])
	}
	return p
}

// scaledTo runs Scale… on DP-1 and picks percent's row.
func scaledTo(t *testing.T, d *Displays, percent int64) Outcome {
	t.Helper()
	level := runAction(t, d.Actions(entryTitled(t, loaded(t, d), "Dell U2720Q")), shelllocale.T("launcher-action-display-scale")).(Push).Level
	picker := level.Providers[0].(*fixedProvider)
	row := entryTitled(t, picker.entries, shelllocale.T("launcher-display-scale", i18n.Int("percent", percent)))
	return picker.Actions(row)[0].Run(context.Background())
}

func TestAChangeNotKeptRevertsOnItsOwn(t *testing.T) {
	f := &fakeDisplays{view: twoDisplays()}
	d, clock := newTestDisplays(f)
	p := countdownOf(t, scaledTo(t, d, 200))
	if got := f.appliedLayouts(); len(got) != 1 || got[0][0].Scale != 2 {
		t.Fatalf("applied %+v, want DP-1 at 2", got)
	}
	if s := p.change.state(); s.left != int64(outputs.RevertAfter/time.Second) || s.end != changeWaiting {
		t.Fatalf("the countdown stands at %+v", s)
	}
	clock.Advance(outputs.RevertAfter - time.Second)
	if len(f.appliedLayouts()) != 1 {
		t.Fatal("reverted before the deadline")
	}
	clock.Advance(time.Second)
	got := f.appliedLayouts()
	if len(got) != 2 || !slices.Equal(got[1], outputs.Settings(twoDisplays().Heads)) || p.change.state().end != changeReverted {
		t.Fatalf("at the deadline applied %+v, ended %v; want the layout before put back", got, p.change.state().end)
	}
	if d.changes.waiting() != nil {
		t.Error("a reverted change still waits")
	}
}

func TestAKeptChangeNeverReverts(t *testing.T) {
	f := &fakeDisplays{view: twoDisplays()}
	d, clock := newTestDisplays(f)
	p := countdownOf(t, scaledTo(t, d, 200))
	clock.Advance(3 * time.Second)
	keep := p.Actions(entryTitled(t, p.rows(p.change.state()), shelllocale.T("launcher-action-keep-display")))
	if o := keep[0].Run(context.Background()); o != (Return{}) {
		t.Fatalf("Keep: %#v", o)
	}
	clock.Advance(2 * outputs.RevertAfter)
	if got := f.appliedLayouts(); len(got) != 1 || clock.Armed() != 0 {
		t.Fatalf("after keeping applied %+v with %d timers armed, want the change alone", got, clock.Armed())
	}
	o, ok := keep[0].Run(context.Background()).(Failed)
	if !ok || !errors.Is(o.Err, errDisplayChangeEnded) || o.Summary != shelllocale.T("launcher-display-kept") {
		t.Errorf("Keep again: %#v", o)
	}
}

func TestRevertPutsTheChangeBackAtOnce(t *testing.T) {
	lit := twoDisplays()
	lit.Heads[1].Enabled, lit.Heads[1].Current = true, 0
	f := &fakeDisplays{view: onLysWM(lit)}
	d, clock := newTestDisplays(f)
	p := countdownOf(t, runAction(t, d.Actions(entryTitled(t, loaded(t, d), "Projector")), shelllocale.T("launcher-action-make-primary")))
	revert := p.Actions(entryTitled(t, p.rows(p.change.state()), shelllocale.T("launcher-action-revert-display")))
	if o := revert[0].Run(context.Background()); o != (Return{}) {
		t.Fatalf("Revert: %#v", o)
	}
	if want := []string{"primary HDMI-A-1", "primary DP-1"}; !slices.Equal(f.roles, want) || clock.Armed() != 0 {
		t.Errorf("asked %q with %d timers armed, want %q and nothing counting", f.roles, clock.Armed(), want)
	}
}

func TestOneChangeWaitsAtATime(t *testing.T) {
	f := &fakeDisplays{view: twoDisplays()}
	d, _ := newTestDisplays(f)
	first := countdownOf(t, scaledTo(t, d, 200))
	level := runAction(t, d.Actions(entryTitled(t, loaded(t, d), "Dell U2720Q")), shelllocale.T("launcher-action-display-rotate")).(Push).Level
	picker := level.Providers[0].(*fixedProvider)
	second := countdownOf(t, picker.Actions(entryTitled(t, picker.entries, shelllocale.T("launcher-display-rotation-90")))[0].Run(context.Background()))
	if got := f.appliedLayouts(); len(got) != 1 {
		t.Fatalf("applied %d layouts while one change waited, want only the first", len(got))
	}
	if second.change != first.change {
		t.Error("a second change showed a countdown of its own instead of the waiting one")
	}
}

func TestADisplayGoneSaysSo(t *testing.T) {
	f := &fakeDisplays{view: twoDisplays()}
	d, _ := newTestDisplays(f)
	row := entryTitled(t, loaded(t, d), "Projector")
	f.view.Heads = f.view.Heads[:1]
	o, ok := runAction(t, d.Actions(row), shelllocale.T("launcher-action-turn-on-display")).(Failed)
	if !ok || !errors.Is(o.Err, errDisplayGone) || o.Summary != shelllocale.T("launcher-display-gone", i18n.Str("display", "Projector")) || len(f.appliedLayouts()) != 0 {
		t.Errorf("outcome %#v, applied %v", o, f.appliedLayouts())
	}
}

func TestAMirrorAskedOfADisplayTurnedOffSinceSaysSo(t *testing.T) {
	lit := twoDisplays()
	lit.Heads[1].Enabled, lit.Heads[1].Current = true, 0
	f := &fakeDisplays{view: onLysWM(lit)}
	d, _ := newTestDisplays(f)
	level := runAction(t, d.Actions(entryTitled(t, loaded(t, d), "Projector")), shelllocale.T("launcher-action-display-mirror")).(Push).Level
	f.view = onLysWM(twoDisplays())
	picker := level.Providers[0].(*fixedProvider)
	o, ok := picker.Actions(picker.entries[0])[0].Run(context.Background()).(Failed)
	if !ok || !errors.Is(o.Err, outputs.ErrOff) || o.Summary != shelllocale.T("launcher-display-now-off", i18n.Str("display", "Projector")) || len(f.roles) != 0 {
		t.Errorf("outcome %#v, asked %q", o, f.roles)
	}
}

func TestTheCountdownShowsEachSecondAndWhatItEndedAs(t *testing.T) {
	f := &fakeDisplays{view: twoDisplays()}
	d, clock := newTestDisplays(f)
	p := countdownOf(t, scaledTo(t, d, 200))
	rows := make(chan []Entry, 64)
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.Load(context.Background(), func(e []Entry) { rows <- e })
	}()
	reverts := func(seconds int64) string {
		return shelllocale.T("launcher-display-reverts-in", i18n.Int("seconds", seconds))
	}
	next := func(what string, holds func([]Entry) bool) {
		t.Helper()
		for !holds(waittest.For(t, rows, "the rows "+what)) {
		}
	}
	next("counting from fifteen", func(e []Entry) bool { return len(e) == 2 && e[0].Subtitle == reverts(15) })
	clock.Advance(time.Second)
	next("at fourteen", func(e []Entry) bool { return len(e) == 2 && e[0].Subtitle == reverts(14) })
	clock.Advance(outputs.RevertAfter)
	next("saying it reverted", func(e []Entry) bool { return len(e) == 1 && e[0].Title == shelllocale.T("launcher-display-reverted") })
	waittest.For(t, done, "the countdown's load to end with the change")
}

func TestDisplaysAreReadOncePerPanel(t *testing.T) {
	f := &fakeDisplays{view: twoDisplays()}
	d := Deps{Getenv: func(string) string { return "" }, Now: fixedNow, Display: DisplayDeps{Outputs: f, Changes: NewDisplayChanges(fakeclock.New())}}
	e, s := controlRoot(t, d, config.SearchDisplays)
	for i, q := range []string{"pr", "pro", "proj", "xyz"} {
		e.SetQuery(q, uint64(i+1))
	}
	until(t, s)
	e.SetQuery("projector", 9)
	until(t, s, "#"+SectionDisplays.Title(), "Projector")
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.views != 1 {
		t.Errorf("read the outputs %d times, want once for the panel", f.views)
	}
}

func TestDisplaysNeedTheOutputsAndTheirChanges(t *testing.T) {
	for _, dd := range []DisplayDeps{{Outputs: &fakeDisplays{}}, {Changes: NewDisplayChanges(fakeclock.New())}} {
		level := NewRoot(config.LauncherSearchConfig{Providers: []config.LauncherSearchProvider{config.SearchDisplays}}, config.DefaultsPower(), Deps{Getenv: func(string) string { return "" }, Now: fixedNow, Display: dd}, t.TempDir())
		if slices.ContainsFunc(level.Providers, func(p Provider) bool { _, ok := p.(*Displays); return ok }) {
			t.Errorf("%+v offered displays", dd)
		}
	}
}
