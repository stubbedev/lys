package search

import (
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// unixWord asks for a Unix time: the one typed after it, or now.
const unixWord = "unix "

// The digits a bare Unix time has: seconds from 2001-09-09 to 5138,
// milliseconds from 2001-09-09 on.
const (
	unixSecondsDigits      = 10
	unixMillisecondsDigits = 13
)

// isoLayouts are the dates with a time a query may be, the zone-less
// ones read in the local zone.
var isoLayouts = []string{time.RFC3339Nano, "2006-01-02T15:04:05", isoMinute, time.DateTime, "2006-01-02 15:04"}

// isoMinute is the shortest of them.
const isoMinute = "2006-01-02T15:04"

// iconTimestamp leads every timestamp row.
var iconTimestamp launcher.Icon = launcher.IconName(symbolic.Clock)

// Timestamps answers a Unix time, of ten digits in seconds or thirteen
// in milliseconds, or `unix` with one or alone for now, with its ISO
// date in UTC and in the local zone; and an ISO date with a time with
// its Unix time and both zones' dates. The local zone is now's. Any
// other query costs a few comparisons.
type Timestamps struct{ now func() time.Time }

// NewTimestamps reads the time and the local zone from now.
func NewTimestamps(now func() time.Time) *Timestamps { return &Timestamps{now: now} }

// Spec implements Provider.
func (*Timestamps) Spec() Spec { return Spec{Section: SectionAnswer} }

func (*Timestamps) prefixes() []string { return []string{"unix"} }

// Answer implements Answerer.
func (t *Timestamps) Answer(query string) []Entry {
	q := strings.TrimSpace(query)
	if rest, ok := typedArg(q, unixWord); ok {
		if rest == "" {
			return t.rows(t.now(), true)
		}
		q = rest
	}
	if at, ok := unixTime(q); ok {
		return t.rows(at, false)
	}
	if at, ok := t.isoTime(q); ok {
		return t.rows(at, true)
	}
	return nil
}

// unixTime reads ten digits as seconds and thirteen as milliseconds
// since the epoch.
func unixTime(q string) (time.Time, bool) {
	if len(q) != unixSecondsDigits && len(q) != unixMillisecondsDigits {
		return time.Time{}, false
	}
	if strings.ContainsFunc(q, func(r rune) bool { return r < '0' || r > '9' }) {
		return time.Time{}, false
	}
	n, err := strconv.ParseInt(q, 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	if len(q) == unixMillisecondsDigits {
		return time.UnixMilli(n), true
	}
	return time.Unix(n, 0), true
}

// looksISO is a query shaped as a date and a time: isoMinute or that
// with a space, at least.
func looksISO(q string) bool {
	return len(q) >= len(isoMinute) && q[4] == '-' && q[7] == '-' && (q[10] == 'T' || q[10] == ' ')
}

func (t *Timestamps) isoTime(q string) (time.Time, bool) {
	if !looksISO(q) {
		return time.Time{}, false
	}
	local := t.now().Location()
	for _, layout := range isoLayouts {
		if at, err := time.ParseInLocation(layout, q, local); err == nil {
			return at, true
		}
	}
	return time.Time{}, false
}

// rows are at in UTC and in the local zone, with its Unix time first
// when withUnix.
func (t *Timestamps) rows(at time.Time, withUnix bool) []Entry {
	local := at.In(t.now().Location())
	out := make([]Entry, 0, 3)
	if withUnix {
		out = append(out, textAnswer("timestamp:unix", shelllocale.T("launcher-timestamp-unix"), iconTimestamp, strconv.FormatInt(at.Unix(), 10)))
	}
	out = append(out, textAnswer("timestamp:utc", "UTC", iconTimestamp, at.UTC().Format(time.RFC3339)))
	if local.Location() != time.UTC {
		out = append(out, textAnswer("timestamp:local", shelllocale.T("launcher-timestamp-local", i18n.Str("zone", local.Format("MST"))), iconTimestamp, local.Format(time.RFC3339)))
	}
	return out
}

// Actions implements Provider.
func (*Timestamps) Actions(e Entry) []Action { return textActions(e) }
