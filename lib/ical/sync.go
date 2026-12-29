package ical

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/mediatype"
)

// Rules are how the events and todos of a calendar that is synced are
// compared, merged and copied: property by property, a person, a category
// or an alarm at a time. It implements itemsync.Rules.
type Rules struct{}

type grammar struct{}

func (grammar) Line(l contentline.Line) (part string, sort contentline.Sort) {
	switch l.Name {
	case propStart, propEnd, propDue, propDuration, propRule:
		return propStart, contentline.Single
	case propStatus, propCompleted, propPercent:
		return propStatus, contentline.Single
	case propAttendee, propComment, "CONTACT", "RELATED-TO", "ATTACH", "CONFERENCE", "IMAGE", "":
		return l.Name, contentline.Several
	case propDates, propExcept, contentline.PropCategories, "RESOURCES":
		return l.Name, contentline.Listed
	case contentline.PropProduct, propMethod, propCreated, contentline.PropVersion, "CALSCALE":
		return l.Name, contentline.Noise
	case propSequence, propStamp, propModified, "ACKNOWLEDGED":
		return l.Name, contentline.Clock
	}
	return l.Name, contentline.Single
}

func (grammar) Component(c *contentline.Component) (key string, sort contentline.Sort) {
	switch c.Name {
	case compZone:
		return c.Text(propZoneID), contentline.Noise
	case compAlarm:
		if uid := c.Text(propUID); uid != "" {
			return uid, contentline.Single
		}
		return c.Text("X-WR-ALARMUID"), contentline.Single
	case compEvent, compTodo:
		return c.Text(propUID) + "\n" + recurrence(c), contentline.Single
	}
	return c.Name, contentline.Single
}

// recurrence names which time of its series c is, "" for the series.
func recurrence(c *contentline.Component) string {
	l, ok := c.Prop(propRecurrenceID)
	if !ok {
		return ""
	}
	return l.Param(paramZoneID) + ":" + l.Value
}

// Excludes has a series that is moved on one side exclude a change of
// single times of it on the other: they would be of a series that is no
// more.
func (grammar) Excludes(base, local, remote *contentline.Component) bool {
	return parted(base, local, remote) || parted(base, remote, local)
}

// Same implements itemsync.Rules.
func (Rules) Same(a, b itemsync.Content) bool { return contentline.SameFile(a.Data, b.Data, grammar{}) }

// Merge implements itemsync.Rules.
func (Rules) Merge(base, local, remote itemsync.Content) (itemsync.Content, bool) {
	merged, ok := contentline.MergeFile(base.Data, local.Data, remote.Data, grammar{})
	return itemsync.Content{Type: remote.Type, Data: merged}, ok
}

// parted reports that mover changed when a series is, and other which of
// its times are otherwise.
func parted(base, mover, other *contentline.Component) bool {
	series := func(root *contentline.Component, pick func(contentline.Line) bool) *contentline.Component {
		out := &contentline.Component{}
		for c := range entries(root) {
			if recurrence(c) == "" {
				lines := slices.DeleteFunc(slices.Clone(c.Lines), func(l contentline.Line) bool { return !pick(l) })
				out.Kids = append(out.Kids, &contentline.Component{Name: c.Name, Lines: append(lines, c.All(propUID)...)})
			}
		}
		return out
	}
	times := func(root *contentline.Component) *contentline.Component {
		return series(root, func(l contentline.Line) bool { return l.Name == propStart || l.Name == propRule })
	}
	if contentline.Same(times(base), times(mover), grammar{}) {
		return false
	}
	exceptions := func(root *contentline.Component) *contentline.Component {
		out := series(root, func(l contentline.Line) bool { return l.Name == propDates || l.Name == propExcept })
		for c := range entries(root) {
			if recurrence(c) != "" {
				out.Kids = append(out.Kids, c)
			}
		}
		return out
	}
	return !contentline.Same(exceptions(base), exceptions(other), grammar{})
}

// entries are the events and todos of a file, and what else has a UID
// beside them.
func entries(root *contentline.Component) func(yield func(*contentline.Component) bool) {
	return func(yield func(*contentline.Component) bool) {
		for _, calendar := range root.Kids {
			for _, c := range calendar.Kids {
				if _, ok := c.Prop(propUID); ok && !yield(c) {
					return
				}
			}
		}
	}
}

// paramAgent says who sends the messages about an entry (RFC 6638 section
// 7.1): the server, as where nothing is said, or agentClient, or nobody.
const (
	paramAgent  = "SCHEDULE-AGENT"
	agentServer = "SERVER"
	agentClient = "CLIENT"
)

// byAgent has the messages about an entry be sent by agent, the server for
// none.
func byAgent(entry *contentline.Component, agent ...string) {
	for i, l := range entry.Lines {
		if l.Name == propAttendee || l.Name == propOrganizer {
			entry.Lines[i] = l.WithParam(paramAgent, agent...)
		}
	}
}

// Copy implements itemsync.Rules. A server that writes to the people an
// entry has does not write to them about a copy.
func (Rules) Copy(c itemsync.Content, id itemsync.ID) itemsync.Content {
	root, _, err := contentline.ParseKept([]byte(c.Data))
	if err != nil {
		return c
	}
	for entry := range entries(root) {
		entry.SetText(propUID, string(id))
		byAgent(entry, agentClient)
	}
	return itemsync.Content{Type: c.Type, Data: string(root.Encode())}
}

// Silent reports an entry whose people the server is not to write to, as
// Copy and Hushed make one.
func (e Entry) Silent() bool {
	if e.from.comp == nil {
		return false
	}
	return slices.ContainsFunc(e.from.comp.Lines, func(l contentline.Line) bool {
		agent := l.Param(paramAgent)
		return (l.Name == propAttendee || l.Name == propOrganizer) && agent != "" && !strings.EqualFold(agent, agentServer)
	})
}

// Hushed is the calendar with entries of uid that the server is not to write
// to anybody about.
func (c *Calendar) Hushed(uid string) *Calendar { return c.sentBy(uid, agentClient) }

// Announced is the calendar with entries of uid that the server writes to
// their people about.
func (c *Calendar) Announced(uid string) *Calendar { return c.sentBy(uid) }

func (c *Calendar) sentBy(uid string, agent ...string) *Calendar {
	comps := make([]*contentline.Component, len(c.entries))
	for i, e := range c.entries {
		comps[i] = e.from.comp
		if e.UID == uid {
			comps[i] = comps[i].Clone()
			byAgent(comps[i], agent...)
		}
	}
	return c.withEntries(c.Method(), comps)
}

// Item is entries as an item to sync, which product wrote, as New has them.
func Item(product string, reader *time.Location, entries ...Entry) (itemsync.Content, error) {
	c, err := New(product, reader, entries...)
	if err != nil {
		return itemsync.Content{}, err
	}
	return c.item(), nil
}

func (c *Calendar) item() itemsync.Content {
	return itemsync.Content{Type: mediatype.Calendar, Data: string(c.Encode())}
}

var errOneTodo = errors.New("ical: an item that is not one todo")

// itemSeries is the todo that an item is, with its times, and the one that is
// next.
func itemSeries(c itemsync.Content, reader *time.Location) (*Calendar, *Series, Occurrence, error) {
	cal, err := Read([]byte(c.Data), reader)
	if err != nil {
		return nil, nil, Occurrence{}, err
	}
	all := cal.Series()
	if len(all) != 1 {
		return nil, nil, Occurrence{}, errOneTodo
	}
	for e := range all[0].Entries() {
		switch {
		case e.Type != Todo:
			return nil, nil, Occurrence{}, errOneTodo
		case e.Err != nil:
			return nil, nil, Occurrence{}, e.Err
		}
	}
	next, _ := all[0].Current()
	return cal, all[0], next, nil
}

// left is the rule of the series from o on, nil for none.
func (s *Series) left(o Occurrence) *Rule {
	if s.base == nil || s.base.Rule == nil {
		return nil
	}
	r := *s.base.Rule
	if r.Count > 0 && !s.base.anchor().IsZero() {
		r.Count = max(1, r.Count-s.toldBefore(s.wallOf(o.ID)))
	}
	return &r
}

// ItemTodo is the todo that an item is, for a server that does not know the
// times of one: of a todo that repeats, the first that is not done, or else the
// last, with the rule from there on. Reader is as for Read.
func ItemTodo(c itemsync.Content, reader *time.Location) (Entry, error) {
	_, s, next, err := itemSeries(c, reader)
	if err != nil {
		return Entry{}, err
	}
	e := next.Shown()
	e.Rule, e.RecurrenceID = s.left(next), Moment{}
	if s.base != nil {
		e.Dates = s.base.Dates
	}
	return e, nil
}

// WithTodo is the item c once its ItemTodo says to, since at. When that is,
// and whether it is done, is said of the one time alone of a todo that repeats,
// and all else of every time. One that repeats in another way does so from that
// time on, and the times before are gone.
func WithTodo(c itemsync.Content, reader *time.Location, to Entry, at time.Time) (itemsync.Content, error) {
	cal, s, next, err := itemSeries(c, reader)
	if err != nil {
		return itemsync.Content{}, err
	}
	is := next.Shown()
	edit := Edit{UID: s.UID, ID: next.ID, Scope: All, Now: at}
	if !sameRule(to.Rule, s.left(next)) {
		to.UID, to.RecurrenceID, to.Except = s.UID, Moment{}, nil
		if err := to.check(); err != nil {
			return itemsync.Content{}, err
		}
		cal = cal.defining(undefined(cal.zones.defined, []Entry{to}))
		return cal.replaced(s.UID, []*contentline.Component{revise(next.Entry.from.comp, to.written(), at)}).item(), nil
	}
	to.Rule, to.Dates = is.Rule, is.Dates
	if s.repeats() {
		every := to
		every.Start, every.End, every.Status, every.Percent, every.Completed = is.Start, is.End, is.Status, is.Percent, is.Completed
		edited, err := cal.Change(edit, every)
		if err != nil {
			return itemsync.Content{}, err
		}
		cal, edit.Scope = edited.Calendar, This
		if to.Start.Equal(is.Start) && to.End.Equal(is.End) && to.Status == is.Status && to.Percent == is.Percent && to.Completed.Equal(is.Completed) {
			return cal.item(), nil
		}
	}
	edited, err := cal.Change(edit, to)
	if err != nil {
		return itemsync.Content{}, err
	}
	return edited.Calendar.item(), nil
}
