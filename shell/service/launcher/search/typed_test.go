package search

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestTypedArgIsWhatFollowsTheWord(t *testing.T) {
	for _, tc := range []struct {
		query, arg string
		ok         bool
	}{
		{"vol 40", "40", true},
		{"VOL  40 ", "40", true},
		{"vol", "", true},
		{" vol ", "", true},
		{"volume", "", false},
		{"vo", "", false},
		{"bright 60", "", false},
	} {
		arg, ok := typedArg(tc.query, volumePrefix)
		if arg != tc.arg || ok != tc.ok {
			t.Errorf("typedArg(%q) = %q, %v; want %q, %v", tc.query, arg, ok, tc.arg, tc.ok)
		}
	}
}

func TestTypedPercentIsAWholeNumberUpToAHundred(t *testing.T) {
	for _, tc := range []struct {
		text string
		n    uint8
		ok   bool
	}{{"0", 0, true}, {"40", 40, true}, {"100%", 100, true}, {"101", 0, false}, {"-5", 0, false}, {"4.5", 0, false}, {"", 0, false}, {"9999999999", 0, false}} {
		n, ok := typedPercent(tc.text)
		if ok != tc.ok || ok && n != tc.n {
			t.Errorf("typedPercent(%q) = %d, %v; want %d, %v", tc.text, n, ok, tc.n, tc.ok)
		}
	}
}

func TestTypingAQueryThatNamesNoWordAllocatesNothing(t *testing.T) {
	matched := 0
	if n := testbuild.AllocsPerRun(100, func() {
		for _, ok := range []bool{
			func() bool { _, ok := typedArg("firefox", volumePrefix); return ok }(),
			func() bool { _, ok := caffeinateSpan("firefox"); return ok }(),
			func() bool { _, ok := parseSpan("1h30m"); return ok }(),
			func() bool { _, ok := parseSpan("until 17:00"); return ok }(),
			func() bool { _, ok := typedPercent("40"); return ok }(),
		} {
			if ok {
				matched++
			}
		}
	}); n != 0 {
		t.Errorf("%v allocations a keystroke", n)
	}
}

func TestASpanIsALengthOrATimeOfDay(t *testing.T) {
	zone := time.FixedZone("here", 2*3600)
	now := time.Date(2026, 12, 14, 16, 0, 0, 0, zone)
	for _, tc := range []struct {
		text string
		end  time.Time
	}{
		{"30m", now.Add(30 * time.Minute)},
		{"for 1h30m", now.Add(90 * time.Minute)},
		{"2h", now.Add(2 * time.Hour)},
		{"until 17:00", time.Date(2026, 12, 14, 17, 0, 0, 0, zone)},
		{"until 9:05", time.Date(2026, 12, 15, 9, 5, 0, 0, zone)},
		{"until 16:00", time.Date(2026, 12, 15, 16, 0, 0, 0, zone)},
	} {
		s, ok := parseSpan(tc.text)
		if !ok {
			t.Errorf("%q is no span", tc.text)
			continue
		}
		if got := s.End(now); !got.Equal(tc.end) {
			t.Errorf("%q ends %v, want %v", tc.text, got, tc.end)
		}
	}
}

func TestTextThatIsNoSpanIsRefused(t *testing.T) {
	for _, text := range []string{"", "for", "0m", "30", "30s", "1m1h", "1h1h", "h", "until", "until 24:00", "until 7:5", "until 17", "until noon", "for ever"} {
		if s, ok := parseSpan(text); ok {
			t.Errorf("%q read as %+v", text, s)
		}
	}
}
