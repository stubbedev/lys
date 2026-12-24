package search

import (
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/daytime"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/wallclock"
)

// span is how long a timed setting lasts, as typed: for a length from
// when it is chosen (`for 30m`, `1h30m`), or until a time of day
// (`until 17:00`). text is the length or the time of day as typed,
// which its row repeats.
type span struct {
	length time.Duration
	clock  daytime.Time
	until  bool
	text   string
}

// The words a span starts with.
const (
	spanFor   = "for "
	spanUntil = "until "
)

// parseSpan reads text as a span: `for` and a length, a bare length, or
// `until` and a time of day. A length is whole hours and minutes, each
// a number and its unit (`1h30m`); a time of day is 24-hour `H:MM`. Any
// other text is false. It allocates nothing.
func parseSpan(text string) (span, bool) {
	text = strings.TrimSpace(text)
	if at, ok := typedArg(text, spanUntil); ok {
		clock, ok := parseTimeOfDay(at)
		return span{clock: clock, until: true, text: at}, ok
	}
	length := text
	if rest, ok := typedArg(text, spanFor); ok {
		length = rest
	}
	d, ok := parseLength(length, spanUnits)
	return span{length: d, text: length}, ok
}

// lasting is the span of length, as a person would type it.
func lasting(length time.Duration) span {
	return span{length: length, text: wallclock.FormatDuration(length)}
}

// title is the span's row title: forKey's message with the length, or
// untilKey's with the time of day, each with args besides.
func (s span) title(forKey, untilKey string, args ...i18n.Arg) string {
	if s.until {
		return shelllocale.T(untilKey, append(args, i18n.Str("time", s.text))...)
	}
	return shelllocale.T(forKey, append(args, i18n.Str("span", s.text))...)
}

// lengthUnit is a unit a typed length counts in: its letter and size.
type lengthUnit struct {
	unit byte
	each time.Duration
}

// The units of a span's length, and of a timer's, which counts seconds
// too.
var (
	spanUnits  = []lengthUnit{{'h', time.Hour}, {'m', time.Minute}}
	timerUnits = []lengthUnit{{'h', time.Hour}, {'m', time.Minute}, {'s', time.Second}}
)

// parseLength reads a length in units, largest first, each at most once
// as a number and its letter (`1h30m`, `45m`, `2h`), adding up to more
// than nothing.
func parseLength(text string, units []lengthUnit) (time.Duration, bool) {
	var total time.Duration
	for _, u := range units {
		at := strings.IndexByte(text, u.unit)
		if at < 0 {
			continue
		}
		n, ok := typedUint(text[:at])
		if !ok {
			return 0, false
		}
		total += time.Duration(n) * u.each
		text = text[at+1:]
	}
	return total, text == "" && total > 0
}

// parseTimeOfDay reads 24-hour `H:MM`.
func parseTimeOfDay(text string) (daytime.Time, bool) {
	hours, minutes, ok := strings.Cut(text, ":")
	if !ok || len(minutes) != 2 {
		return daytime.Time{}, false
	}
	h, okH := typedUint(hours)
	m, okM := typedUint(minutes)
	if !okH || !okM {
		return daytime.Time{}, false
	}
	at, err := daytime.At(int(h), int(m))
	return at, err == nil
}

// End is when the span ends if it starts at now: now plus its length, or
// the next time the clock of now's location shows its time of day.
func (s span) End(now time.Time) time.Time {
	if !s.until {
		return now.Add(s.length)
	}
	return s.clock.Next(now)
}
