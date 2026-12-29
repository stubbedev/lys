package ical

import (
	"github.com/stubbedev/lys/lib/contentline"
)

// Origin is what a todo was assigned to the user from.
type Origin string

// The origins.
const (
	OriginDocument Origin = "document"
	OriginChat     Origin = "chat"
	OriginOther    Origin = "elsewhere"
)

// Assignment is a todo that someone gave the user elsewhere: the todo there is
// the original, and goes with the one here. It is zero for a todo of the
// user's own.
type Assignment struct {
	From Origin
	// URL is the original, "" for one that has no address.
	URL string
}

func assignmentOf(c *contentline.Component) Assignment {
	l, ok := c.Prop(propOrigin)
	if !ok {
		return Assignment{}
	}
	from := Origin(l.Param(paramOrigin))
	if from != OriginDocument && from != OriginChat {
		from = OriginOther
	}
	return Assignment{From: from, URL: l.Value}
}

func (a Assignment) lines() []contentline.Line {
	if a.From == "" {
		return nil
	}
	return []contentline.Line{contentline.Line{Name: propOrigin, Value: a.URL}.WithParam(paramOrigin, string(a.From))}
}

// Unassigned is c as a calendar of the user's own todos: a copy of one that was
// assigned is not the one that was.
func (c *Calendar) Unassigned() *Calendar {
	comps, assigned := make([]*contentline.Component, len(c.entries)), false
	for i, e := range c.entries {
		comps[i] = e.from.comp
		if e.Assigned != (Assignment{}) {
			assigned, comps[i] = true, comps[i].Clone()
			comps[i].Set(propOrigin)
		}
	}
	if !assigned {
		return c
	}
	return c.withEntries(c.Method(), comps)
}
