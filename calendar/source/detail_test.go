package source_test

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/source"
	"github.com/stubbedev/lys/lib/ical"
)

func TestADetailIsSaidByTheTodosThatHaveIt(t *testing.T) {
	all := []source.Detail{
		source.TimeOfDay, source.Reminders, source.Priority, source.Repeating, source.Planned,
		source.Categories, source.Location, source.Link, source.Parts,
	}
	for lines, want := range map[string][]source.Detail{
		"DUE;VALUE=DATE:20260605\r\nDESCRIPTION:x": nil,
		"DUE:20260605T180000Z":                     {source.TimeOfDay},
		"BEGIN:VALARM\r\nACTION:DISPLAY\r\nDESCRIPTION:x\r\nTRIGGER:-PT5M\r\nEND:VALARM": {source.Reminders},
		"PRIORITY:1": {source.Priority},
		"DUE;VALUE=DATE:20260605\r\nRRULE:FREQ=DAILY": {source.Repeating},
		"DTSTART;VALUE=DATE:20260605":                 {source.Planned},
		"CATEGORIES:home":                             {source.Categories},
		"LOCATION:here":                               {source.Location},
		"URL:https://example.org/":                    {source.Link},
		"RELATED-TO:other":                            {source.Parts},
	} {
		c, err := ical.Read([]byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\nBEGIN:VTODO\r\nUID:x\r\nDTSTAMP:20260101T000000Z\r\n"+lines+"\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"), time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		var got []source.Detail
		for _, d := range all {
			if source.Says(c.Todos()[0], []source.Detail{d}) {
				got = append(got, d)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q says %v, want %v", lines, got, want)
		}
	}
}
