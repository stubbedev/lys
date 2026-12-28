package ical

import (
	"cmp"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
	"github.com/stubbedev/lys/lib/urischeme"
)

// Person is who organises an entry or attends it: their name, or their address
// where a calendar gives none, the address mail reaches them at, "" for none,
// and, for one of no such address, the URI that names them.
type Person struct{ Name, Address, URI string }

func personOf(l contentline.Line) Person {
	const scheme = urischeme.Mailto
	uri := strings.TrimSpace(l.Value)
	if len(uri) >= len(scheme) && strings.EqualFold(uri[:len(scheme)], scheme) {
		address := uri[len(scheme):]
		return Person{Name: cmp.Or(strings.TrimSpace(l.Param(paramName)), address), Address: address}
	}
	return Person{Name: cmp.Or(strings.TrimSpace(l.Param(paramName)), uri), URI: uri}
}

// Is reports the same person as q, by their address, in any case.
func (p Person) Is(q Person) bool { return strings.EqualFold(p.uri(), q.uri()) }

func (p Person) uri() string {
	if p.Address != "" {
		return urischeme.Mailto + p.Address
	}
	return p.URI
}

// line is the person as a line named name, made from l, one that tells of them
// or the zero Line.
func (p Person) line(name string, l contentline.Line) contentline.Line {
	l.Name = name
	if was := personOf(l); was == p {
		return l
	}
	l.Value = p.uri()
	if p.Name == "" || p.Name == p.Address || p.Name == p.URI {
		return l.WithParam(paramName)
	}
	return l.WithParam(paramName, p.Name)
}

// Answer is what an attendee says to an invitation.
type Answer string

// The answers.
const (
	AnswerNeeded Answer = "NEEDS-ACTION"
	Accepted     Answer = "ACCEPTED"
	Declined     Answer = "DECLINED"
	Tentative    Answer = "TENTATIVE"
	Delegated    Answer = "DELEGATED"
)

// Role is what an attendee is there for.
type Role string

// The roles.
const (
	RoleRequired Role = "REQ-PARTICIPANT"
	RoleOptional Role = "OPT-PARTICIPANT"
	RoleChair    Role = "CHAIR"
	RoleInformed Role = "NON-PARTICIPANT"
)

// UserType is what an attendee is.
type UserType string

// The types of attendee.
const (
	Individual UserType = "INDIVIDUAL"
	Group      UserType = "GROUP"
	Resource   UserType = "RESOURCE"
	Room       UserType = "ROOM"
)

// Attendee is a person who attends, what they answer, what for, what they are,
// and whether they are asked to answer; Answered is when the answer that is
// known was sent, zero for not known.
type Attendee struct {
	Person
	Answer   Answer
	Role     Role
	Type     UserType
	Asked    bool
	Answered time.Time
}

func (a Attendee) equal(b Attendee) bool {
	same := a.Answered.Equal(b.Answered)
	a.Answered, b.Answered = time.Time{}, time.Time{}
	return same && a == b
}

func attendeeOf(l contentline.Line) Attendee {
	answered, _ := time.Parse(timeLayout+utcSuffix, l.Param(paramAnswered))
	param := func(name, otherwise string) string { return cmp.Or(strings.ToUpper(l.Param(name)), otherwise) }
	return Attendee{
		Person: personOf(l),
		Answer: Answer(param(paramAnswer, string(AnswerNeeded))),
		Role:   Role(param(paramRole, string(RoleRequired))),
		Type:   UserType(param(paramUserType, string(Individual))),
		Asked:  param(paramReply, valueFalse) == valueTrue,

		Answered: answered,
	}
}

// line is the attendee as a line, made from l as Person.line has it.
func (a Attendee) line(l contentline.Line) contentline.Line {
	was := attendeeOf(l)
	l = a.Person.line(propAttendee, l)
	for _, p := range [...]struct{ name, was, now string }{
		{paramAnswer, string(was.Answer), string(cmp.Or(a.Answer, AnswerNeeded))},
		{paramRole, string(was.Role), string(cmp.Or(a.Role, RoleRequired))},
		{paramUserType, string(was.Type), string(cmp.Or(a.Type, Individual))},
	} {
		if p.now != p.was {
			l = l.WithParam(p.name, p.now)
		}
	}
	switch {
	case a.Asked && !was.Asked:
		l = l.WithParam(paramReply, valueTrue)
	case !a.Asked && was.Asked:
		l = l.WithParam(paramReply)
	}
	if !a.Answered.Equal(was.Answered) {
		l = l.WithParam(paramAnswered, stamp(a.Answered))
	}
	return l
}

// writeAttendees makes c's attendees people, each by the line that c had of
// them, if any.
func writeAttendees(c *contentline.Component, people []Attendee) {
	had := c.All(propAttendee)
	lines := make([]contentline.Line, len(people))
	for i, a := range people {
		var from contentline.Line
		for _, l := range had {
			if personOf(l).Is(a.Person) {
				from = l
				break
			}
		}
		lines[i] = a.line(from)
	}
	c.Set(propAttendee, lines...)
}
