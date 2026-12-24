package search

import (
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// worldClockWord asks for the world clock.
const worldClockWord = "time"

var iconWorldClock launcher.Icon = launcher.IconName(symbolic.Globe)

// WorldClock answers `time` with the time now in each zone the world
// clock's format names, beside the calculator's `time in tokyo`. Any
// other query costs a comparison.
type WorldClock struct {
	zones []*time.Location
	now   func() time.Time
}

// NewWorldClock answers with zones, as of now.
func NewWorldClock(zones []*time.Location, now func() time.Time) *WorldClock {
	return &WorldClock{zones: zones, now: now}
}

// Spec implements Provider.
func (*WorldClock) Spec() Spec { return Spec{Section: SectionAnswer} }

// Answer implements Answerer.
func (w *WorldClock) Answer(query string) []Entry {
	if !strings.EqualFold(strings.TrimSpace(query), worldClockWord) || len(w.zones) == 0 {
		return nil
	}
	now := w.now()
	loader := shelllocale.Desktop()
	out := make([]Entry, len(w.zones))
	for i, zone := range w.zones {
		at := now.In(zone)
		place := zonePlace(zone)
		subtitle := place
		if civilDays(now, at) != 0 {
			subtitle = shelllocale.T("launcher-worldclock-on", i18n.Str("place", place), i18n.Str("day", loader.Weekday(at)))
		}
		clock := loader.Time(at)
		out[i] = Entry{
			ID: "worldclock:" + zone.String(), Title: clock, Subtitle: subtitle, Icon: iconWorldClock,
			LargeType: largeType(clock), Data: clock + " " + place,
		}
	}
	return out
}

// zonePlace is the place a zone is named for: Asia/Tokyo's Tokyo,
// America/New_York's New York.
func zonePlace(zone *time.Location) string {
	name := zone.String()
	return strings.ReplaceAll(name[strings.LastIndexByte(name, '/')+1:], "_", " ")
}

// Actions implements Provider: Copy the time and its place.
func (*WorldClock) Actions(e Entry) []Action {
	text, ok := e.Data.(string)
	if !ok {
		return nil
	}
	return []Action{copyAction(shelllocale.T("launcher-action-copy"), text)}
}
