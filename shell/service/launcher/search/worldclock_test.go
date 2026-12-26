package search

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/testbuild"
)

func loadZones(t *testing.T, names ...string) []*time.Location {
	t.Helper()
	out := make([]*time.Location, len(names))
	for i, n := range names {
		loc, err := time.LoadLocation(n)
		if err != nil {
			t.Fatal(err)
		}
		out[i] = loc
	}
	return out
}

func TestTimeShowsTheWorldClocksZones(t *testing.T) {
	now := time.Date(2026, 12, 14, 20, 30, 0, 0, time.UTC)
	w := NewWorldClock(loadZones(t, "Asia/Tokyo", "America/New_York"), func() time.Time { return now })
	rows := w.Answer(" Time ")
	loader := shelllocale.Desktop()
	tokyo := now.In(loadZones(t, "Asia/Tokyo")[0])
	if len(rows) != 2 || rows[0].Title != loader.Time(tokyo) || rows[0].Subtitle != shelllocale.T("launcher-worldclock-on", i18n.Str("place", "Tokyo"), i18n.Str("day", loader.Weekday(tokyo))) {
		t.Fatalf("rows %+v", rows)
	}
	if rows[1].Subtitle != "New York" {
		t.Errorf("a zone on the same day: %q", rows[1].Subtitle)
	}
	if o, ok := w.Actions(rows[1])[0].Run(context.Background()).(Copy); !ok || o.Text != rows[1].Title+" New York" {
		t.Errorf("copy %#v", o)
	}
}

func TestOnlyTimeAsksTheWorldClock(t *testing.T) {
	w := NewWorldClock(loadZones(t, "UTC"), time.Now)
	for _, q := range []string{"tim", "times", "time in tokyo", ""} {
		if rows := w.Answer(q); len(rows) != 0 {
			t.Errorf("%q: %+v", q, rows)
		}
	}
	if allocs := testbuild.AllocsPerRun(100, func() { w.Answer("timestamp 1700000000") }); allocs != 0 {
		t.Errorf("a query it does not answer allocates %.0f", allocs)
	}
}

func TestTheWorldClockFollowsTheConfigAndItsZones(t *testing.T) {
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchWorldClock}
	zones := func() []*time.Location { return loadZones(t, "UTC") }
	if got := len(NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: os.Getenv, Now: time.Now, WorldZones: zones}, t.TempDir()).Providers); got != 1 {
		t.Errorf("providers %d with zones", got)
	}
	none := func() []*time.Location { return nil }
	if got := len(NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: os.Getenv, Now: time.Now, WorldZones: none}, t.TempDir()).Providers); got != 0 {
		t.Errorf("providers %d without zones", got)
	}
}
