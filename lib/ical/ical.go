// Package ical reads, writes, expands and edits calendars (RFC 5545), .ics
// files, and the invitations mail carries (RFC 5546). A Calendar keeps every
// property it was read with, known or not, and is never changed: an edit gives
// another.
package ical

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
)

// Is reports the head of an iCalendar file (RFC 5545), an .ics
// file: its first line begins its calendar.
func Is(b []byte) bool { return contentline.Begins(b, compCalendar) }

// Extension is what the names of iCalendar files end in.
const Extension = ".ics"

// Calendar is an iCalendar file: its events and todos, the zones it defines,
// and whatever else it holds.
type Calendar struct {
	tree    *contentline.Component
	faults  []contentline.Fault
	zones   *zones
	entries []Entry
}

// ErrNoCalendar is a file that holds none.
var ErrNoCalendar = errors.New("no calendar in an iCalendar file")

// Read reads an iCalendar file, one of several calendars as if they were one.
// Its floating times are in reader, which is also where a time of a zone
// neither it nor the tz database knows is taken to be.
func Read(b []byte, reader *time.Location) (*Calendar, error) {
	root, faults, err := contentline.Parse(b)
	if err != nil {
		return nil, fmt.Errorf("ical: %w", err)
	}
	calendars := root.Named(compCalendar)
	if len(calendars) == 0 {
		return nil, fmt.Errorf("ical: %w", ErrNoCalendar)
	}
	tree := calendars[0]
	for _, more := range calendars[1:] {
		tree.Kids = append(tree.Kids, more.Kids...)
	}
	c := calendarOf(tree, reader)
	c.faults = faults
	return c, nil
}

// calendarOf reads a VCALENDAR, which it keeps.
func calendarOf(tree *contentline.Component, reader *time.Location) *Calendar {
	c := &Calendar{tree: tree, zones: newZones(tree, reader)}
	cancels := c.Method() == Cancel
	for _, k := range tree.Kids {
		if k.Name != compEvent && k.Name != compTodo {
			continue
		}
		e := c.zones.entry(k)
		if cancels {
			e.Status = StatusCancelled
		}
		c.entries = append(c.entries, e)
	}
	return c
}

// blank is a calendar of nothing yet, made by product.
func blank(product string) *contentline.Component {
	return &contentline.Component{Name: compCalendar, Lines: []contentline.Line{
		{Name: contentline.PropVersion, Value: version2}, {Name: contentline.PropProduct, Value: contentline.Escape(product)},
	}}
}

// New is a calendar of entries, made by product (its PRODID), their floating
// times in reader. It defines the zones their times are in.
func New(product string, reader *time.Location, entries ...Entry) (*Calendar, error) {
	tree := blank(product)
	for _, e := range entries {
		if err := e.check(); err != nil {
			return nil, fmt.Errorf("ical: %w", err)
		}
	}
	tree.Kids = undefined(nil, entries)
	for _, e := range entries {
		tree.Kids = append(tree.Kids, e.written())
	}
	return calendarOf(tree, reader), nil
}

// undefined are definitions of the zones that entries are in and defined has
// none of, right from the first time in each.
func undefined(defined map[string]*contentline.Component, entries []Entry) []*contentline.Component {
	first := map[string]time.Time{}
	var names []string
	for _, e := range entries {
		for _, m := range e.moments() {
			zone := m.Time.Location()
			if m.Kind != Instant || zone == time.UTC || defined[zone.String()] != nil {
				continue
			}
			had, ok := first[zone.String()]
			if !ok {
				names = append(names, zone.String())
			}
			if !ok || m.Time.Before(had) {
				first[zone.String()] = m.Time
			}
		}
	}
	out := make([]*contentline.Component, len(names))
	for i, name := range names {
		out[i] = defineZone(first[name].Location(), first[name])
	}
	return out
}

// defining is the calendar with definitions, each in place of its own of the
// same zone.
func (c *Calendar) defining(definitions []*contentline.Component) *Calendar {
	if len(definitions) == 0 {
		return c
	}
	tree := &contentline.Component{Name: c.tree.Name, Lines: c.tree.Lines, Kids: slices.Clone(definitions)}
	for _, k := range c.tree.Kids {
		if k.Name != compZone || !slices.ContainsFunc(definitions, func(d *contentline.Component) bool { return d.Text(propZoneID) == k.Text(propZoneID) }) {
			tree.Kids = append(tree.Kids, k)
		}
	}
	return calendarOf(tree, c.zones.reader)
}

// withEntries is the calendar with entries in place of the events and todos it
// has, and method, which is of a message, in place of its own. It defines the
// zones they are in.
func (c *Calendar) withEntries(method Method, entries []*contentline.Component) *Calendar {
	tree := &contentline.Component{Name: c.tree.Name, Lines: slices.Clone(c.tree.Lines)}
	tree.Set(propMethod)
	if method != "" {
		tree.Set(propMethod, contentline.Line{Name: propMethod, Value: string(method)})
	}
	for _, k := range c.tree.Kids {
		if k.Name != compEvent && k.Name != compTodo {
			tree.Kids = append(tree.Kids, k)
		}
	}
	tree.Kids = append(tree.Kids, entries...)
	out := calendarOf(tree, c.zones.reader)
	return out.defining(undefined(out.zones.defined, out.entries))
}

// Encode is the calendar as a file has it.
func (c *Calendar) Encode() []byte { return c.tree.Encode() }

// Faults are what the file it was read from has wrong; none of them kept the
// rest from being read.
func (c *Calendar) Faults() []contentline.Fault { return c.faults }

// Name is the calendar's name, "" for none.
func (c *Calendar) Name() string { return c.tree.Text(propCalendarName) }

// Method is what a message of the calendar is for, "" for no message.
func (c *Calendar) Method() Method { return Method(strings.ToUpper(c.tree.Text(propMethod))) }

// Entries are its events and todos, in the order it has them.
func (c *Calendar) Entries() []Entry { return slices.Clone(c.entries) }

// Events are its events by when they start.
func (c *Calendar) Events() []Entry { return c.sorted(Event) }

// Todos are its todos by when they start, or else are due.
func (c *Calendar) Todos() []Entry { return c.sorted(Todo) }

func (c *Calendar) sorted(of Type) []Entry {
	var out []Entry
	for _, e := range c.entries {
		if e.Type == of {
			out = append(out, e)
		}
	}
	reader := c.zones.reader
	slices.SortStableFunc(out, func(a, b Entry) int { return a.anchor().In(reader).Compare(b.anchor().In(reader)) })
	return out
}

// Apart are the calendar's events and todos each in a calendar of its own, the
// entries of one UID together, with no more than the zones they are in. An
// entry that has no UID gets one, the same each time it is read.
func (c *Calendar) Apart() []*Calendar {
	var uids []string
	comps := map[string][]*contentline.Component{}
	for _, e := range c.entries {
		comp := e.from.comp
		if e.UID == "" {
			sum := sha256.Sum256(comp.Encode())
			e.UID = hex.EncodeToString(sum[:])
			comp = comp.Clone()
			comp.SetText(propUID, e.UID)
		}
		if _, ok := comps[e.UID]; !ok {
			uids = append(uids, e.UID)
		}
		comps[e.UID] = append(comps[e.UID], comp)
	}
	out := make([]*Calendar, len(uids))
	for i, uid := range uids {
		tree := &contentline.Component{Name: c.tree.Name, Lines: c.tree.Lines}
		for _, k := range c.tree.Kids {
			if k.Name == compZone && slices.ContainsFunc(comps[uid], func(e *contentline.Component) bool { return namesZone(e, k.Text(propZoneID)) }) {
				tree.Kids = append(tree.Kids, k)
			}
		}
		tree.Kids = append(tree.Kids, comps[uid]...)
		out[i] = calendarOf(tree, c.zones.reader)
	}
	return out
}

// namesZone reports a component with a time in a zone.
func namesZone(c *contentline.Component, id string) bool {
	return slices.ContainsFunc(c.Lines, func(l contentline.Line) bool { return l.Param(paramZoneID) == id }) ||
		slices.ContainsFunc(c.Kids, func(k *contentline.Component) bool { return namesZone(k, id) })
}

// Together is a calendar of all that calendars have, made by product and called
// name.
func Together(product, name string, reader *time.Location, calendars ...*Calendar) *Calendar {
	tree := blank(product)
	tree.SetText(propCalendarName, name)
	zones := map[string]bool{}
	var entries []*contentline.Component
	for _, c := range calendars {
		for _, k := range c.tree.Kids {
			if k.Name != compZone {
				entries = append(entries, k)
				continue
			}
			if id := k.Text(propZoneID); !zones[id] {
				zones[id] = true
				tree.Kids = append(tree.Kids, k)
			}
		}
	}
	tree.Kids = append(tree.Kids, entries...)
	return calendarOf(tree, reader)
}
