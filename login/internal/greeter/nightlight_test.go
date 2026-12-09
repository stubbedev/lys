package greeter

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/geo"

	"github.com/stubbedev/lys/shell/service/nightlight"
)

// fakeTint records what the tint asked of the filter.
type fakeTint struct {
	applied []nightlight.Setting
	clears  int
	closed  bool
	refuse  error
}

func (f *fakeTint) Apply(s nightlight.Setting) error {
	f.applied = append(f.applied, s)
	return f.refuse
}

func (f *fakeTint) Clear() error { f.clears++; return nil }
func (f *fakeTint) Close()       { f.closed = true }

// tintRig runs a night tint on a clock the test moves: every wait
// advances it by what was waited, until steps run out.
type tintRig struct {
	tint   nightTint
	filter *fakeTint
	opens  int
	clock  time.Time
	waits  []time.Duration
	jump   func(i int) time.Duration
}

func newTintRig(t *testing.T, cfg config.NightlightConfig, easeIn time.Duration, at time.Time, steps int) *tintRig {
	t.Helper()
	r := &tintRig{filter: &fakeTint{}, clock: at}
	r.tint = nightTint{
		cfg: cfg, easeIn: easeIn,
		open:   func() (tintFilter, error) { r.opens++; return r.filter, nil },
		locate: func() (geo.Coordinates, error) { return geo.Coordinates{}, errors.New("the zone is nowhere") },
		now:    func() time.Time { return r.clock },
		wait: func(_ context.Context, d time.Duration) bool {
			r.waits = append(r.waits, d)
			if len(r.waits) > steps {
				return false
			}
			if r.jump != nil {
				d = r.jump(len(r.waits))
			}
			r.clock = r.clock.Add(d)
			return true
		},
	}
	return r
}

// atTheEquator is a night light that follows the sun where noon UTC is
// day and midnight UTC is night the year round.
func atTheEquator(t *testing.T) config.NightlightConfig {
	t.Helper()
	at, err := geo.NewCoordinates(0.5, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Defaults().Nightlight
	cfg.AutoSchedule, cfg.Schedule, cfg.Temperature = true, config.NightlightScheduleSun, 4500
	cfg.Location = config.PinPlace(geo.NewPlace("the equator", at))
	return cfg
}

var (
	equatorMidnight = time.Date(2026, 3, 20, 0, 0, 0, 0, time.UTC)
	equatorNoon     = time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)
)

func nightOf(t *testing.T, cfg config.NightlightConfig) nightlight.Setting {
	t.Helper()
	s, err := nightlight.NewSetting(int(cfg.Temperature), int(cfg.Gamma))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestTheGreeterIsTintedAtNightAsTheScheduleAsks(t *testing.T) {
	cfg := atTheEquator(t)
	r := newTintRig(t, cfg, 0, equatorMidnight, 3)
	r.tint.run(context.Background())
	if len(r.filter.applied) != 1 || r.filter.applied[0] != nightOf(t, cfg) {
		t.Fatalf("at midnight the greeter applied %v, want the night's %v once", r.filter.applied, nightOf(t, cfg))
	}
	if r.filter.clears != 0 || r.filter.closed {
		t.Errorf("the tint was cleared %d times and closed (%v) when the greeter left: the session takes it over as it is", r.filter.clears, r.filter.closed)
	}
	for _, d := range r.waits {
		if d != nightTintTick {
			t.Fatalf("outside an ease the schedule is read every %v, want every %v", d, nightTintTick)
		}
	}
}

func TestTheGreeterIsNotTintedByDayAndTheTintGoesWhenDayComes(t *testing.T) {
	cfg := atTheEquator(t)
	r := newTintRig(t, cfg, 0, equatorNoon, 3)
	r.tint.run(context.Background())
	if len(r.filter.applied) != 0 || r.filter.clears != 0 {
		t.Fatalf("at noon the greeter applied %v and cleared %d times, want nothing", r.filter.applied, r.filter.clears)
	}
	r = newTintRig(t, cfg, 0, equatorMidnight, 1)
	r.jump = func(int) time.Duration { return 12 * time.Hour }
	r.tint.run(context.Background())
	if len(r.filter.applied) != 1 || r.filter.clears != 1 {
		t.Fatalf("from midnight to noon the greeter applied %v and cleared %d times, want the night then one clear", r.filter.applied, r.filter.clears)
	}
}

func TestTheTintComesInOverTheGreetersOwnFade(t *testing.T) {
	cfg := atTheEquator(t)
	easeIn := 10 * nightTintStep
	r := newTintRig(t, cfg, easeIn, equatorMidnight, 12)
	r.tint.run(context.Background())
	night := nightOf(t, cfg)
	if len(r.filter.applied) != 10 {
		t.Fatalf("a tint coming in over %v was applied %d times, want a step a frame for 10 frames: %v", easeIn, len(r.filter.applied), r.filter.applied)
	}
	if first := r.filter.applied[0]; first == night {
		t.Fatalf("the first frame is already the whole night's %v over the splash's untinted frame", night)
	}
	if last := r.filter.applied[len(r.filter.applied)-1]; last != night {
		t.Fatalf("the tint settled on %v, not the night's %v", last, night)
	}
	for i := 1; i < len(r.filter.applied); i++ {
		if r.filter.applied[i].Temp() > r.filter.applied[i-1].Temp() {
			t.Fatalf("step %d cools to %dK from %dK on the way to the night", i, r.filter.applied[i].Temp(), r.filter.applied[i-1].Temp())
		}
	}
}

func TestAGreeterWithoutAScheduleOpensNoFilter(t *testing.T) {
	cfg := atTheEquator(t)
	cfg.AutoSchedule = false
	r := newTintRig(t, cfg, 0, equatorMidnight, 3)
	r.tint.run(context.Background())
	if r.opens != 0 {
		t.Errorf("a night light with no schedule opened %d filters in the greeter, which has no toggle to turn one on", r.opens)
	}
}

func TestAGreeterThatCannotPlaceTheSunOpensNoFilter(t *testing.T) {
	cfg := atTheEquator(t)
	cfg.Location = config.Defaults().Nightlight.Location
	r := newTintRig(t, cfg, 0, equatorMidnight, 3)
	r.tint.run(context.Background())
	if r.opens != 0 {
		t.Errorf("a schedule with no place to follow the sun at opened %d filters", r.opens)
	}
}

func TestATintTheDisplayRefusesIsGivenUp(t *testing.T) {
	cfg := atTheEquator(t)
	r := newTintRig(t, cfg, 0, equatorMidnight, 3)
	r.filter.refuse = errors.New("the output takes no matrix")
	r.tint.run(context.Background())
	if len(r.filter.applied) != 1 || !r.filter.closed || len(r.waits) != 0 {
		t.Errorf("a refused tint was applied %d times, closed %v, and waited %d times; want one try, then the filter closed", len(r.filter.applied), r.filter.closed, len(r.waits))
	}
}
