package client

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
)

func TestTheFirstTimesThatSuitAll(t *testing.T) {
	on := func(day, hour, minute int) time.Time {
		return time.Date(2026, time.October, day, hour, minute, 0, 0, zone)
	}
	until := on(30, 0, 0)
	for _, tc := range []struct {
		name   string
		taken  []span
		from   time.Time
		until  time.Time
		length time.Duration
		want   []time.Time
	}{
		{"nobody is busy", nil, on(21, 10, 20), until, time.Hour, []time.Time{on(21, 10, 30), on(21, 11, 30), on(21, 12, 30)}},
		{
			"around what is taken",
			[]span{{on(21, 12, 0), on(21, 13, 15)}, {on(21, 10, 0), on(21, 11, 0)}},
			on(21, 10, 20), until, time.Hour,
			[]time.Time{on(21, 11, 0), on(21, 13, 30), on(21, 14, 30)},
		},
		{"before a day of work", nil, on(21, 6, 0), until, 8 * time.Hour, []time.Time{on(21, 9, 0), on(22, 9, 0), on(23, 9, 0)}},
		{"over the weekend", nil, on(23, 16, 30), until, time.Hour, []time.Time{on(26, 9, 0), on(26, 10, 0), on(26, 11, 0)}},
		{"with none left", []span{{on(20, 0, 0), on(30, 0, 0)}}, on(21, 10, 0), until, time.Hour, nil},
		{"fewer than asked for", nil, on(21, 15, 0), on(21, 17, 0), time.Hour, []time.Time{on(21, 15, 0), on(21, 16, 0)}},
		{"longer than a day of work", nil, on(21, 9, 0), until, 9 * time.Hour, nil},
		{"of no length", nil, on(21, 9, 0), until, 0, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []time.Time
			for _, s := range suiting(tc.taken, config.DefaultsCalendar().WorkHours, tc.from, tc.until, tc.length, 3) {
				got = append(got, s.from)
				if s.to.Sub(s.from) != tc.length {
					t.Errorf("%v lasts %v", s.from, s.to.Sub(s.from))
				}
			}
			if !slices.EqualFunc(got, tc.want, time.Time.Equal) {
				t.Errorf("found %v, want %v", got, tc.want)
			}
		})
	}
}
