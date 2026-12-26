package calendar

import (
	"slices"
	"testing"
	"time"
)

func TestAnOverrideTakesItsDayFromEverySeriesOfItsUID(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, time.March, d, 9, 0, 0, 0, time.UTC) }
	got := applyOverrides([]Event{
		{UID: "a", recurrenceID: day(3), rule: &rule{}},
		{UID: "a", rule: &rule{}},
		{UID: "b", rule: &rule{}},
		{UID: "a", rule: &rule{}},
		{UID: "a", recurrenceID: day(1)},
		{UID: "lone", recurrenceID: day(2), rule: &rule{}},
	})
	for i, want := range [][]time.Time{nil, {day(3), day(1)}, nil, {day(3), day(1)}, nil, nil} {
		if !slices.Equal(got[i].except, want) {
			t.Errorf("event %d leaves out %v, want %v", i, got[i].except, want)
		}
		if series := got[i].recurrenceID.IsZero(); (got[i].rule != nil) != series {
			t.Errorf("event %d repeats: %v, want %v", i, got[i].rule != nil, series)
		}
	}
}
