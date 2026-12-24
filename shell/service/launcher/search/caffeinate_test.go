package search

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/idleinhibit/inhibitduration"
	"github.com/stubbedev/lys/shell/service/idleinhibit"
	"github.com/stubbedev/lys/shell/service/idleinhibitipc"
)

// fixedNow is the tests' clock: 16:00 on a Monday, two hours east of UTC.
func fixedNow() time.Time {
	return time.Date(2026, 12, 14, 16, 0, 0, 0, time.FixedZone("here", 2*3600))
}

// fakeInhibitor is an inhibitor whose state stands still, recording
// the runs it was asked for.
type fakeInhibitor struct {
	status idleinhibitipc.Status
	runs   []time.Duration
}

func (f *fakeInhibitor) Status() idleinhibitipc.Status { return f.status }
func (f *fakeInhibitor) Disable()                      { f.status = idleinhibitipc.Status{} }

func (f *fakeInhibitor) Enable(length inhibitduration.Duration) {
	f.runs = append(f.runs, length.Length())
	f.status.Active = true
}

// fakeDND records the ends do-not-disturb was turned on until.
type fakeDND struct {
	until []time.Time
	err   error
}

func (f *fakeDND) SetDNDUntil(until time.Time) error {
	if f.err != nil {
		return f.err
	}
	f.until = append(f.until, until)
	return nil
}

func TestCaffeinateOffersKeepingAwakeThenStopping(t *testing.T) {
	state := idleinhibit.NewState(fakeclock.New(), inhibitduration.Duration{})
	c := NewCaffeinate(state, fixedNow)
	on := entryTitled(t, loaded(t, c), shelllocale.T("launcher-caffeinate-on"))
	if o := c.Actions(on)[0].Run(context.Background()); o != (Close{}) || !state.Status().Indefinite() {
		t.Fatalf("outcome %#v, indefinite %v", o, state.Status().Indefinite())
	}
	off := entryTitled(t, loaded(t, c), shelllocale.T("launcher-caffeinate-off"))
	if off.Subtitle != shelllocale.T("launcher-caffeinate-indefinite") {
		t.Errorf("subtitle %q", off.Subtitle)
	}
	if o := c.Actions(off)[0].Run(context.Background()); o != (Close{}) || state.Active() {
		t.Errorf("outcome %#v, active %v", o, state.Active())
	}
}

func TestATimedRunSaysWhatIsLeft(t *testing.T) {
	f := &fakeInhibitor{status: idleinhibitipc.Status{Active: true, Ends: fixedNow().Add(5400 * time.Second)}}
	off := entryTitled(t, loaded(t, NewCaffeinate(f, fixedNow)), shelllocale.T("launcher-caffeinate-off"))
	if want := shelllocale.T("launcher-caffeinate-remaining", i18n.Str("time", "1:30:00")); off.Subtitle != want {
		t.Errorf("subtitle %q, want %q", off.Subtitle, want)
	}
}

func TestCaffeinateAnswersASpanAndKeepsAwakeThatLongFromWhenChosen(t *testing.T) {
	f := &fakeInhibitor{}
	now := fixedNow()
	a := NewCaffeinateAnswer(f, func() time.Time { return now })
	for _, tc := range []struct {
		query, title string
		run          time.Duration
	}{
		{"for 30m", shelllocale.T("launcher-caffeinate-for", i18n.Str("span", "30m")), 30 * time.Minute},
		{"caffeinate 1h", shelllocale.T("launcher-caffeinate-for", i18n.Str("span", "1h")), time.Hour},
		{"awake until 17:30", shelllocale.T("launcher-caffeinate-until", i18n.Str("time", "17:30")), 89 * time.Minute},
		{"until 17:00", shelllocale.T("launcher-caffeinate-until", i18n.Str("time", "17:00")), 59 * time.Minute},
	} {
		now = fixedNow()
		got := a.Answer(tc.query)
		if len(got) != 1 || got[0].Title != tc.title {
			t.Errorf("%q answered %q, want %q", tc.query, entryTitles(got), tc.title)
			continue
		}
		now = now.Add(time.Minute)
		if o := a.Actions(got[0])[0].Run(context.Background()); o != (Close{}) {
			t.Errorf("%q: outcome %#v", tc.query, o)
		}
		if run := f.runs[len(f.runs)-1]; run != tc.run {
			t.Errorf("%q kept awake %v, want %v from when it was chosen", tc.query, run, tc.run)
		}
	}
}

func TestCaffeinateAnswersNoOtherQuery(t *testing.T) {
	a := NewCaffeinateAnswer(&fakeInhibitor{}, fixedNow)
	for _, q := range []string{"30m", "caffeinate", "for", "for ever", "until noon", "fortune", "awake", "caffeinate later"} {
		if got := a.Answer(q); len(got) != 0 {
			t.Errorf("%q answered %q", q, entryTitles(got))
		}
	}
}

func TestDNDAnswersASpanAndIsQuietUntilItEnds(t *testing.T) {
	dnd := &fakeDND{}
	a := NewDNDAnswer(dnd, fixedNow)
	got := a.Answer("dnd 1h")
	if len(got) != 1 || got[0].Title != shelllocale.T("launcher-dnd-for", i18n.Str("span", "1h")) {
		t.Fatalf("dnd 1h answered %q", entryTitles(got))
	}
	if o := a.Actions(got[0])[0].Run(context.Background()); o != (Close{}) || len(dnd.until) != 1 || !dnd.until[0].Equal(fixedNow().Add(time.Hour)) {
		t.Errorf("outcome %#v, until %v", o, dnd.until)
	}
	until := a.Answer("dnd until 17:00")
	if len(until) != 1 || until[0].Title != shelllocale.T("launcher-dnd-until", i18n.Str("time", "17:00")) {
		t.Fatalf("dnd until 17:00 answered %q", entryTitles(until))
	}
	dnd.err = errors.New("do-not-disturb until a time that has passed")
	if o, ok := a.Actions(until[0])[0].Run(context.Background()).(Failed); !ok || !errors.Is(o.Err, dnd.err) {
		t.Errorf("a refusal: %#v", o)
	}
	for _, q := range []string{"dnd", "dnd soon", "dndx 1h", "1h"} {
		if got := a.Answer(q); len(got) != 0 {
			t.Errorf("%q answered %q", q, entryTitles(got))
		}
	}
}

func TestTheSessionSourcesNeedTheirServiceAndTheirProvider(t *testing.T) {
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchAudio, config.SearchKeyboardLayouts, config.SearchCaffeinate, config.SearchToggles}
	bare := Deps{Getenv: func(string) string { return "" }, Now: fixedNow}
	if root := NewRoot(cfg, config.DefaultsPower(), bare, t.TempDir()); len(root.Providers) != 0 {
		t.Errorf("without their services: %T", root.Providers)
	}
	full := bare
	full.Audio, full.Inhibitor, full.DND = &fakeMixer{}, &fakeInhibitor{}, &fakeDND{}
	full.Compositor.Layouts = &fakeLayouts{}
	var kinds []string
	for _, p := range NewRoot(cfg, config.DefaultsPower(), full, t.TempDir()).Providers {
		kinds = append(kinds, fmt.Sprintf("%T", p))
	}
	want := []string{"*search.Audio", "*search.VolumeAnswer", "*search.KeyboardLayouts", "*search.Caffeinate", "*search.CaffeinateAnswer", "*search.DNDAnswer"}
	if !slices.Equal(kinds, want) {
		t.Errorf("providers %q, want %q", kinds, want)
	}
	cfg.Providers = nil
	if root := NewRoot(cfg, config.DefaultsPower(), full, t.TempDir()); len(root.Providers) != 0 {
		t.Errorf("none configured: %T", root.Providers)
	}
}
