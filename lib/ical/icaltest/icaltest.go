// Package icaltest writes iCalendar files (.ics) for tests.
package icaltest

import "strings"

// Sample is a calendar named Work of four events. "Team meeting", in a
// zone the calendar defines as Windows names it (UTC+1, UTC+2 from the
// last Sunday of March to the last of October), on 2 March 2026 from
// 09:30 to 10:30, every two weeks on Monday and Wednesday until 30 June
// 2026, in Room 4, organised by Ann <ann@example.com> and attended by
// Bea <bea@example.com> and carl@example.com, its description two lines,
// the second linking to https://example.com/agenda. "Holiday", all day
// from 5 to 7 March 2026. "Call", at 09:00 in New York on 10 March 2026,
// for 30 minutes. "Summer", at 09:30 in the defined zone on 1 July 2026.
func Sample() []byte {
	lines := []string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//lys//icaltest//EN",
		"X-WR-CALNAME:Work",
		"BEGIN:VTIMEZONE",
		"TZID:W. Europe Standard Time",
		"BEGIN:STANDARD",
		"DTSTART:16010101T030000",
		"TZOFFSETFROM:+0200",
		"TZOFFSETTO:+0100",
		"RRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=10",
		"END:STANDARD",
		"BEGIN:DAYLIGHT",
		"DTSTART:16010101T020000",
		"TZOFFSETFROM:+0100",
		"TZOFFSETTO:+0200",
		"RRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=3",
		"END:DAYLIGHT",
		"END:VTIMEZONE",
		"BEGIN:VEVENT",
		"UID:2@example.com",
		"SUMMARY:Call",
		"DTSTART;TZID=America/New_York:20260310T090000",
		"DURATION:PT30M",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:1@example.com",
		"SUMMARY:Team meeting",
		`DTSTART;TZID="W. Europe Standard Time":20260302T093000`,
		"DTEND;TZID=W. Europe Standard Time:20260302T103000",
		"RRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=WE,MO;UNTIL=20260630T000000Z",
		"LOCATION:Room 4",
		"ORGANIZER;CN=Ann:mailto:ann@example.com",
		`ATTENDEE;CN="Bea";PARTSTAT=ACCEPTED:mailto:bea@example.com`,
		"ATTENDEE:mailto:carl@example.com",
		"DESCRIPTION:The plan\\, briefly.\\nSee https://example.com/agen",
		" da.",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:3@example.com",
		"SUMMARY:Holiday",
		"DTSTART;VALUE=DATE:20260305",
		"DTEND;VALUE=DATE:20260308",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:4@example.com",
		"SUMMARY:Summer",
		"DTSTART;TZID=W. Europe Standard Time:20260701T093000",
		"END:VEVENT",
		"END:VCALENDAR",
		"",
	}
	return []byte(strings.Join(lines, "\r\n"))
}
