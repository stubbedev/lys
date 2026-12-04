package sleep_test

import (
	"context"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"

	"github.com/stubbedev/lys/power/sleep"
)

var slept = time.Date(2026, 11, 20, 23, 0, 0, 0, time.UTC)

func shallow() sleep.Report {
	return sleep.Report{
		Slept: slept, Woke: slept.Add(6 * time.Hour), Depth: sleep.Measured(0.3),
		Drain: sleep.Drew(1400), Blockers: []string{"USB2PLL_OFF_STS"}, Wake: sleep.Woken("PNP0C0D:00"), Hibernated: 150 * time.Minute,
	}
}

func TestTheSleepsAreReadAndEveryNewListAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	first := sleep.Report{Slept: slept.Add(-24 * time.Hour), Woke: slept.Add(-20 * time.Hour), Depth: sleep.Unmeasured()}
	s, release, err := sleep.Serve(bus.Conn(t), []sleep.Report{first})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	conn := bus.Conn(t)
	client := sleep.NewClient(conn)
	if err := conn.AddMatchSignal(dbus.WithMatchObjectPath(sleep.ServicePath), dbus.WithMatchInterface(dbusx.PropertiesInterface)); err != nil {
		t.Fatal(err)
	}
	ch := make(chan *dbus.Signal, 8)
	conn.Signal(ch)

	got, err := client.Sleeps(context.Background())
	if err != nil || !reflect.DeepEqual(got, []sleep.Report{first}) {
		t.Fatalf("Sleeps = %+v, %v; want %+v", got, err, first)
	}
	want := []sleep.Report{first, shallow()}
	if err := s.Publish(want); err != nil {
		t.Fatal(err)
	}
	for {
		rs, ok, err := sleep.Changed(waittest.For(t, ch, "a Sleeps change"))
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			continue
		}
		if !reflect.DeepEqual(rs, want) {
			t.Errorf("announced %+v, want %+v", rs, want)
		}
		break
	}
	if mw, ok := want[1].Drained(); !ok || mw != 1400 {
		t.Errorf("a shallow sleep on battery is not worth a report: %d, %v", mw, ok)
	}
}

func TestAReportThatContradictsItselfIsRefused(t *testing.T) {
	for name, w := range map[string]sleep.Wire{
		"woke before it slept":                 {Slept: 10, Woke: 5, Depth: "deep"},
		"unknown depth":                        {Depth: "sound"},
		"share above one":                      {Depth: "deep", DeepShare: 1.5},
		"an unknown drain":                     {Depth: "deep", DrainMilliwatts: 300},
		"hibernated backwards":                 {Depth: "deep", Hibernated: -1},
		"hibernated for ages":                  {Depth: "deep", Hibernated: math.MaxInt64},
		"a named wake of no source":            {Depth: "deep", Wake: "named"},
		"an unaccounted wake by a source":      {Depth: "deep", Wake: "unaccounted", WokenBy: []string{"rtc0"}},
		"an unknown wake":                      {Depth: "deep", Wake: "sound"},
		"substates of a deep sleep":            {Depth: "deep", DeepShare: 1, Substates: []string{"S0i2.0"}},
		"substates of an unmeasured sleep":     {Depth: "unmeasured", Substates: []string{"S0i2.0"}},
		"a never-deep sleep whose share moved": {Depth: "never deep", DeepShare: 0.4, Substates: []string{"S0i2.0"}},
	} {
		if r, err := sleep.FromWire(w); err == nil {
			t.Errorf("%s: FromWire = %+v, want an error", name, r)
		}
	}
	for _, r := range []sleep.Report{shallow(), {
		Slept: slept, Woke: slept.Add(30 * time.Minute), Depth: sleep.NeverDeep("S0i2.0", "S0i2.1", "S0i2.2"), Drain: sleep.Drew(2400), Wake: sleep.Unaccounted(),
	}, {
		Slept: slept, Woke: slept.Add(30 * time.Minute), Depth: sleep.Measured(0), Drain: sleep.Drew(2400), Wake: sleep.Unaccounted(),
	}, {Slept: slept, Woke: slept.Add(30 * time.Minute), Depth: sleep.Unmeasured(), Wake: sleep.Unnamed()}} {
		got, err := sleep.FromWire(sleep.ToWire(r))
		if err != nil || !reflect.DeepEqual(got, r) {
			t.Errorf("a report of %s %s round trips as %+v, %v; want %+v", r.Depth, r.Wake, got, err, r)
		}
	}
	if _, err := sleep.ParseDepth("DepthKind(9)", 0, nil); err == nil || !strings.Contains(err.Error(), "unmeasured, never deep, shallow or deep") {
		t.Errorf("ParseDepth of no depth = %v", err)
	}
}

func TestADepthIsMeasuredFromTheShareTheCounterMoved(t *testing.T) {
	for _, tc := range []struct {
		share   float64
		kind    sleep.DepthKind
		printed string
	}{
		{0, sleep.DepthNeverDeep, "never deep"},
		{0.5, sleep.DepthShallow, "shallow"},
		{sleep.DeepShare, sleep.DepthDeep, "deep"},
		{1, sleep.DepthDeep, "deep"},
	} {
		d := sleep.Measured(tc.share)
		if d.Kind() != tc.kind || d.String() != tc.printed {
			t.Errorf("a share of %v reads %s (%s), want %s", tc.share, d, d.Kind(), tc.printed)
		}
		if share, measured := d.Share(); !measured || share != tc.share {
			t.Errorf("a share of %v reads back as %v (%v)", tc.share, share, measured)
		}
	}
	if d := sleep.Unmeasured(); d.Kind() != sleep.DepthUnmeasured || d.String() != "unmeasured" {
		t.Errorf("an unmeasured depth reads %s", d)
	} else if share, measured := d.Share(); measured || share != 0 {
		t.Errorf("an unmeasured depth reads a share of %v (%v), want none", share, measured)
	}
	if d := sleep.NeverDeep("S0i2.2", "S0i2.0", "S0i2.1"); d.Kind() != sleep.DepthNeverDeep || !slices.Equal(d.Substates(), []string{"S0i2.0", "S0i2.1", "S0i2.2"}) {
		t.Errorf("a never-deep sleep of substates reads %s as %v, want them in order", d, d.Substates())
	} else if share, measured := d.Share(); !measured || share != 0 {
		t.Errorf("a never-deep sleep reads a share of %v (%v), want the measured zero", share, measured)
	}
	if d := sleep.Measured(0.5); len(d.Substates()) != 0 {
		t.Errorf("a shallow sleep names the substates %v, want none", d.Substates())
	}
}

func TestASleepWorthTellingOfDrewWithoutGoingDeep(t *testing.T) {
	base := sleep.Report{Slept: slept, Woke: slept.Add(3 * time.Hour), Drain: sleep.Drew(1400)}
	for _, tc := range []struct {
		name  string
		depth sleep.Depth
		known bool
		told  bool
	}{
		{"shallow on battery", sleep.Measured(0.4), true, true},
		{"never deep on battery", sleep.NeverDeep("S0i2.0"), true, true},
		{"no idle driver on battery", sleep.NoIdleDriver(), true, true},
		{"deep on battery", sleep.Measured(1), true, false},
		{"unmeasured on battery", sleep.Unmeasured(), true, false},
		{"no idle driver off battery", sleep.NoIdleDriver(), false, false},
	} {
		r := base
		r.Depth = tc.depth
		if !tc.known {
			r.Drain = sleep.Drain{}
		}
		if _, told := r.Drained(); told != tc.told {
			t.Errorf("%s reads told %v, want %v", tc.name, told, tc.told)
		}
	}
}

func TestAWakeNamesItsSourcesOrThatNoneAreAccountedFor(t *testing.T) {
	if w := sleep.Woken("rtc0", "PNP0C0D:00"); w.Kind() != sleep.WakeNamed || !slices.Equal(w.Sources(), []string{"rtc0", "PNP0C0D:00"}) {
		t.Errorf("a wake of two sources reads %s as %v", w, w.Sources())
	}
	if w := sleep.Woken(); w.Kind() != sleep.WakeUnnamed || len(w.Sources()) != 0 {
		t.Errorf("a wake of no source reads %s as %v, want unnamed", w, w.Sources())
	}
	if w := sleep.Unaccounted(); w.Kind() != sleep.WakeUnaccounted || len(w.Sources()) != 0 {
		t.Errorf("an unaccounted wake reads %s as %v", w, w.Sources())
	}
	if w := sleep.Unnamed(); w.Kind() != sleep.WakeUnnamed {
		t.Errorf("an unnamed wake reads %s", w)
	}
	var w sleep.Wake
	if w.Kind() != sleep.WakeUnread {
		t.Errorf("a sleep whose wakeup counts were not read reads a wake of %s, want unread", w)
	}
}
