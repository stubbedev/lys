package main

import (
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/power/sleep"
)

func TestStatusListsTheLastSleepsNewestFirst(t *testing.T) {
	slept := time.Date(2026, 11, 20, 23, 0, 0, 0, time.UTC)
	reports := []sleep.Report{
		{Slept: slept.Add(-72 * time.Hour), Woke: slept.Add(-71 * time.Hour), Depth: sleep.Measured(0), Drain: sleep.Drew(2400), Wake: sleep.Unaccounted(), Hibernated: 2*time.Hour + 40*time.Minute + 10*time.Second},
		{Slept: slept.Add(-48 * time.Hour), Woke: slept.Add(-47 * time.Hour), Depth: sleep.Measured(0)}, // never deep
		{Slept: slept.Add(-24 * time.Hour), Woke: slept.Add(-23 * time.Hour), Depth: sleep.Unmeasured()},
		{
			Slept: slept, Woke: slept.Add(6*time.Hour + 20*time.Second), Depth: sleep.Measured(0.257), Drain: sleep.Drew(1400),
			Blockers: []string{"USB2PLL_OFF_STS", "ISH_VNNAON_REQ"}, Wake: sleep.Woken("PNP0C0D:00"),
		},
		{Slept: slept.Add(24 * time.Hour), Woke: slept.Add(25 * time.Hour), Depth: sleep.NeverDeep("S0i2.0", "S0i2.1", "S0i2.2"), Drain: sleep.Drew(600), Wake: sleep.Unnamed()},
	}
	want := "sleeps:      the last 5, newest first\n" +
		"  2026-11-21 23:00 for 1h0m0s: never deep, it tried S0i2.0, S0i2.1, S0i2.2 and reached none, drew 600 mW\n" +
		"  2026-11-20 23:00 for 6h0m0s: shallow, 25% in the deepest state, drew 1400 mW\n" +
		"    kept shallow by USB2PLL_OFF_STS, ISH_VNNAON_REQ\n" +
		"    woken by PNP0C0D:00\n" +
		"  2026-11-19 23:00 for 1h0m0s: unmeasured\n" +
		"  2026-11-18 23:00 for 1h0m0s: never deep, the platform never entered the deepest state\n" +
		"  2026-11-17 23:00 for 1h0m0s: never deep, the platform never entered the deepest state, drew 2400 mW, then hibernated for 2h40m0s\n" +
		"    woke with no accounted source\n"
	if got := string(appendSleeps(nil, reports, nil, time.UTC)); got != want {
		t.Errorf("status prints\n%s\nwant\n%s", got, want)
	}
	if got := string(appendSleeps(nil, nil, nil, time.UTC)); got != "sleeps:      none measured yet\n" {
		t.Errorf("no sleeps print %q", got)
	}
	if got := string(appendSleeps(nil, nil, errors.New("parsing the sleep reports: bad"), time.UTC)); got != "sleeps:      parsing the sleep reports: bad\n" {
		t.Errorf("unreadable sleeps print %q", got)
	}
}
