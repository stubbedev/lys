package ical

import (
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/contentline"
	"github.com/stubbedev/lys/lib/itemsync"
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

// paramAgent says who sends the messages about an entry (RFC 6638), and
// agentClient that the server does not.
const (
	paramAgent  = "SCHEDULE-AGENT"
	agentClient = "CLIENT"
)

// Copy implements itemsync.Rules. A server that writes to the people an
// entry has does not write to them about a copy.
func (Rules) Copy(c itemsync.Content, id itemsync.ID) itemsync.Content {
	root, _, err := contentline.ParseKept([]byte(c.Data))
	if err != nil {
		return c
	}
	for entry := range entries(root) {
		entry.SetText(propUID, string(id))
		for i, l := range entry.Lines {
			if l.Name == propAttendee || l.Name == propOrganizer {
				entry.Lines[i] = l.WithParam(paramAgent, agentClient)
			}
		}
	}
	return itemsync.Content{Type: c.Type, Data: string(root.Encode())}
}

// Silent reports an entry whose people the server is not to write to, as
// Copy makes one.
func (e Entry) Silent() bool {
	if e.from.comp == nil {
		return false
	}
	return slices.ContainsFunc(e.from.comp.Lines, func(l contentline.Line) bool {
		return (l.Name == propAttendee || l.Name == propOrganizer) && strings.EqualFold(l.Param(paramAgent), agentClient)
	})
}
