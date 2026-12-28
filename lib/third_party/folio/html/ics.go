package html

import (
	"errors"
	"fmt"
	"io"
	"strings"

	xhtml "golang.org/x/net/html"

	"github.com/stubbedev/lys/lib/contentline"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/urischeme"
)

// openCalendar reads an iCalendar file: one page of its events, by
// when they start, each its summary, when it is in the reader's zone (a
// day, or a moment taken from the zone its time names, of the tz
// database or as the calendar defines it), where, how it repeats in
// words, its organizer and attendees as mailto: links, its description
// with the links it writes out made links, and its address. Its labels,
// times and repeats are o's.
func openCalendar(r io.ReaderAt, size int64, o Options) (*Document, error) {
	b, err := readAll(r, size)
	if err != nil {
		return nil, err
	}
	cal, err := ical.Read(b, o.Zone)
	switch {
	case errors.Is(err, contentline.ErrTooLarge):
		return nil, fmt.Errorf("%w: %w", ErrUnsupported, err)
	case err != nil:
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	title, events := cal.Name(), cal.Events()
	if title == "" && len(events) > 0 {
		title = events[0].Summary
	}
	page := calendarPage(title, events, o)
	item := Item{Path: htmlPath, Type: "text/html", Linear: true}
	d := &Document{kind: KindCalendar, spine: []Item{item}, manifest: []Item{item}}
	d.meta.Title = title
	d.read = func(p string) ([]byte, error) {
		if p == htmlPath {
			return page, nil
		}
		return nil, fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	return d, nil
}

// calendarPage is the markup of a calendar's events.
func calendarPage(title string, events []ical.Entry, o Options) []byte {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html><head><meta charset="utf-8"><title>` + xhtml.EscapeString(title) + `</title></head><body>`)
	for i, ev := range events {
		style := composedBox
		if i > 0 {
			style += ";border-top:1px solid #c8c8c8;padding-top:12px;margin-top:12px"
		}
		b.WriteString(`<div style="` + style + `"><div style="font-size:17px;font-weight:bold;margin-bottom:6px">` + xhtml.EscapeString(ev.Summary) + "</div>")
		row := func(l Label, markup string) {
			if markup != "" {
				b.WriteString(`<div><b>` + xhtml.EscapeString(o.Words.Label(l)) + `</b> ` + markup + "</div>")
			}
		}
		if ev.Cancelled() {
			b.WriteString(`<div><b>` + xhtml.EscapeString(o.Words.Label(LabelCancelled)) + "</b></div>")
		}
		row(LabelWhen, xhtml.EscapeString(ev.When(o.Words, o.Zone)))
		row(LabelLocation, linkedText(ev.Location))
		if ev.Rule != nil {
			row(LabelRepeats, xhtml.EscapeString(o.Words.Repeats(*ev.Rule, o.Zone)))
		}
		if ev.Organizer != nil {
			row(LabelOrganizer, personMarkup(*ev.Organizer))
		}
		people := make([]string, len(ev.Attendees))
		for i, a := range ev.Attendees {
			people[i] = personMarkup(a.Person)
		}
		row(LabelAttendees, strings.Join(people, ", "))
		if ev.Description != "" {
			b.WriteString(`<pre style="white-space:pre-wrap;font-family:sans-serif;font-size:13px;margin:8px 0 0">` + linkedText(ev.Description) + "</pre>")
		}
		if ev.URL != "" {
			b.WriteString(`<div style="margin-top:6px"><a href="` + xhtml.EscapeString(ev.URL) + `">` + xhtml.EscapeString(ev.URL) + "</a></div>")
		}
		b.WriteString("</div>")
	}
	b.WriteString("</body></html>")
	return []byte(b.String())
}

// personMarkup is an organizer or attendee: their name, a link to the address
// mail reaches them at.
func personMarkup(p ical.Person) string {
	name := xhtml.EscapeString(p.Name)
	if p.Address == "" {
		return name
	}
	return `<a href="` + xhtml.EscapeString(urischeme.Mailto+p.Address) + `">` + name + "</a>"
}
