package ical

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
)

// Method is what a message of a calendar is for (RFC 5546), "" for a calendar
// that is none.
type Method string

// The methods: an organizer tells of, invites to and calls off; an attendee
// answers and proposes another time.
const (
	Publish Method = "PUBLISH"
	Request Method = "REQUEST"
	Cancel  Method = "CANCEL"
	Reply   Method = "REPLY"
	Counter Method = "COUNTER"
)

var (
	// ErrNotInvited is an answer of, or for, somebody who does not attend.
	ErrNotInvited = errors.New("not among the attendees")
	// ErrNoOrganizer is a message about an entry that nobody organizes.
	ErrNoOrganizer = errors.New("no organizer")
	// ErrOtherOrganizer is a message about an entry that another organizes.
	ErrOtherOrganizer = errors.New("another organizer")
	// ErrOutdated is a message older than what the calendar has.
	ErrOutdated = errors.New("older than what is known")
	// ErrMethod is a message of a method Apply does not know.
	ErrMethod = errors.New("a message of no known method")
)

// Matter is what a message is about: an entry, or, of an ID, one time of its
// series; and when it is sent.
type Matter struct {
	UID string
	ID  Moment
	Now time.Time
}

// matter is what m is about as one entry: the first of its UID, or the one
// time.
func (c *Calendar) matter(m Matter) (Entry, error) {
	if !m.ID.IsZero() {
		t, err := c.target(Edit{UID: m.UID, ID: m.ID, Now: m.Now})
		if err != nil {
			return Entry{}, err
		}
		return t.alone(), nil
	}
	for _, e := range c.entries {
		if e.UID == m.UID {
			return e, nil
		}
	}
	return Entry{}, fmt.Errorf("%w: %q", ErrNoOccurrence, m.UID)
}

// message is entries as a message of the calendar, without its alarms, which
// are each reader's own.
func (c *Calendar) message(method Method, entries ...Entry) (*Calendar, error) {
	comps := make([]*contentline.Component, len(entries))
	for i, e := range entries {
		if e.Organizer == nil {
			return nil, fmt.Errorf("ical: %s of %q: %w", method, e.UID, ErrNoOrganizer)
		}
		comps[i] = e.written().Clone()
		byAgent(comps[i])
		comps[i].Kids = slices.DeleteFunc(slices.Clone(comps[i].Kids), func(k *contentline.Component) bool { return k.Name == compAlarm })
	}
	return c.withEntries(method, comps), nil
}

// Invitation is the message that invites the attendees of m, or tells them it
// changed.
func (c *Calendar) Invitation(m Matter) (*Calendar, error) {
	first, err := c.matter(m)
	if err != nil {
		return nil, fmt.Errorf("ical: invitation: %w", err)
	}
	entries := []Entry{first}
	if m.ID.IsZero() {
		entries = slices.DeleteFunc(c.Entries(), func(e Entry) bool { return e.UID != m.UID })
	}
	for i := range entries {
		entries[i].Stamp = m.Now
	}
	return c.message(Request, entries...)
}

// Newer is the calendar as it is, the entries of m newer than what known has of
// them: it is what brings back what others were told is otherwise.
func (c *Calendar) Newer(m Matter, known *Calendar) *Calendar {
	last := 0
	for _, e := range slices.Concat(known.entries, c.entries) {
		if e.UID == m.UID {
			last = max(last, e.Sequence)
		}
	}
	return c.taking(Matter{UID: m.UID, Now: m.Now}, func(e Entry) Entry {
		e.Sequence, e.Stamp, e.Modified = last+1, m.Now, m.Now
		return e
	})
}

// Cancellation is the message that calls m off for people, everybody who
// attends where there are none.
func (c *Calendar) Cancellation(m Matter, people ...Person) (*Calendar, error) {
	e, err := c.matter(m)
	if err != nil {
		return nil, fmt.Errorf("ical: cancellation: %w", err)
	}
	if len(people) > 0 {
		e.Attendees = slices.DeleteFunc(slices.Clone(e.Attendees), func(a Attendee) bool { return !slices.ContainsFunc(people, a.Is) })
	}
	if len(e.Attendees) == 0 {
		return nil, fmt.Errorf("ical: cancellation of %q: %w", e.UID, ErrNotInvited)
	}
	e.Status, e.Stamp = StatusCancelled, m.Now
	e.Sequence++
	return c.message(Cancel, e)
}

// Answered is an answer to an invitation: the message that gives it, and the
// calendar as it is with it.
type Answered struct{ Message, Calendar *Calendar }

// Answer answers m as me, saying comment.
func (c *Calendar) Answer(m Matter, me Person, answer Answer, comment string) (Answered, error) {
	e, err := c.matter(m)
	if err != nil {
		return Answered{}, fmt.Errorf("ical: answer: %w", err)
	}
	mine := func(a Attendee) bool { return a.Is(me) }
	at := slices.IndexFunc(e.Attendees, mine)
	if at < 0 {
		return Answered{}, fmt.Errorf("ical: answer to %q: %w: %s", m.UID, ErrNotInvited, me.uri())
	}
	answered := func(e Entry) Entry {
		e.Attendees = slices.Clone(e.Attendees)
		for i := range e.Attendees {
			if mine(e.Attendees[i]) {
				e.Attendees[i].Answer, e.Attendees[i].Asked = answer, false
			}
		}
		return e
	}
	reply := answered(e)
	reply.Attendees = reply.Attendees[at : at+1]
	reply.Comment, reply.Stamp = comment, m.Now
	message, err := c.message(Reply, reply)
	if err != nil {
		return Answered{}, err
	}
	return Answered{message, c.taking(m, answered)}, nil
}

// taking is the calendar, no message any more, with what change makes of m:
// of one time an entry of its own, or of every entry of its UID.
func (c *Calendar) taking(m Matter, change func(Entry) Entry) *Calendar {
	var comps []*contentline.Component
	whole := m.ID.IsZero()
	taken := whole
	for _, e := range c.entries {
		switch {
		case e.UID != m.UID:
		case whole, e.RecurrenceID.Equal(m.ID) && !e.ThisAndFuture:
			e = change(e)
			comps, taken = append(comps, e.written()), true
		default:
			comps = append(comps, e.from.comp)
		}
	}
	if !taken {
		if e, err := c.matter(m); err == nil {
			e = change(e)
			comps = append(comps, e.written())
		}
	}
	return c.withoutMethod().replaced(m.UID, comps)
}

func (c *Calendar) withoutMethod() *Calendar {
	if c.Method() == "" {
		return c
	}
	comps := make([]*contentline.Component, len(c.entries))
	for i, e := range c.entries {
		comps[i] = e.from.comp
	}
	return c.withEntries("", comps)
}

// Counter is the message in which me proposes that m be as proposal has it,
// saying comment. The organizer who applies it takes the proposal.
func (c *Calendar) Counter(m Matter, me Person, proposal Entry, comment string) (*Calendar, error) {
	e, err := c.matter(m)
	if err != nil {
		return nil, fmt.Errorf("ical: counter: %w", err)
	}
	if !slices.ContainsFunc(e.Attendees, func(a Attendee) bool { return a.Is(me) }) {
		return nil, fmt.Errorf("ical: counter to %q: %w: %s", m.UID, ErrNotInvited, me.uri())
	}
	proposal.UID, proposal.RecurrenceID, proposal.ThisAndFuture = e.UID, e.RecurrenceID, e.ThisAndFuture
	proposal.Organizer, proposal.Attendees, proposal.Sequence = e.Organizer, e.Attendees, e.Sequence
	proposal.Comment, proposal.Stamp = comment, m.Now
	if !m.ID.IsZero() {
		proposal.Rule, proposal.Dates, proposal.Except = nil, nil, nil
	}
	if proposal.from.comp == nil {
		proposal.from = e.from
	}
	if err := proposal.check(); err != nil {
		return nil, fmt.Errorf("ical: counter: %w", err)
	}
	return c.defining(undefined(c.zones.defined, []Entry{proposal})).message(Counter, proposal)
}

// Apply is kept, the calendar of what a message is about, nil for none, with
// what the message says: an invitation's entries in place of older ones, each
// reader's alarms kept; what is called off, called off; an attendee's answer
// with the attendee; and a proposal taken, at now, for the organizer to invite
// to. A message older than what is kept is ErrOutdated.
func Apply(kept, message *Calendar, now time.Time) (*Calendar, error) {
	method := message.Method()
	failed := func(uid string, err error) (*Calendar, error) {
		return nil, fmt.Errorf("ical: %s of %q: %w", method, uid, err)
	}
	if kept == nil {
		if method != Request && method != Publish {
			return failed("", ErrNoOccurrence)
		}
		return message.withoutMethod(), nil
	}
	var apply func(*Calendar, Entry) (*Calendar, error)
	switch method {
	case Request, Publish:
		return invited(kept, message)
	case Cancel:
		apply = cancelled
	case Reply:
		apply = replied
	case Counter:
		apply = func(c *Calendar, e Entry) (*Calendar, error) { return proposed(c, e, now) }
	default:
		return failed("", ErrMethod)
	}
	kept = kept.defining(message.tree.Named(compZone))
	for _, e := range message.entries {
		known, err := kept.matter(Matter{UID: e.UID, ID: e.RecurrenceID})
		if err == nil {
			err = sameOrganizer(known, e)
		}
		if err == nil {
			kept, err = apply(kept, e)
		}
		if err != nil {
			return failed(e.UID, err)
		}
	}
	return kept, nil
}

func sameOrganizer(known, e Entry) error {
	if known.Organizer != nil && (e.Organizer == nil || !known.Organizer.Is(*e.Organizer)) {
		return ErrOtherOrganizer
	}
	return nil
}

// older reports e older than known, as their organizer sent them.
func (e *Entry) older(known Entry) bool {
	if e.Sequence != known.Sequence {
		return e.Sequence < known.Sequence
	}
	return e.Stamp.Before(known.Stamp)
}

// invited is kept with the entries of an invitation.
func invited(kept, message *Calendar) (*Calendar, error) {
	kept = kept.withoutMethod().defining(message.tree.Named(compZone))
	var uids []string
	for _, e := range message.entries {
		if !slices.Contains(uids, e.UID) {
			uids = append(uids, e.UID)
		}
	}
	for _, uid := range uids {
		of := func(c *Calendar) []Entry {
			return slices.DeleteFunc(c.Entries(), func(e Entry) bool { return e.UID != uid })
		}
		known, news := of(kept), of(message)
		// A series sent whole takes the place of all that is known of it, but
		// for the times that were as they are when it last changed.
		whole := slices.IndexFunc(news, func(e Entry) bool { return e.RecurrenceID.IsZero() })
		var comps []*contentline.Component
		for _, k := range known {
			if err := sameOrganizer(k, news[0]); err != nil {
				return nil, fmt.Errorf("ical: invitation to %q: %w", uid, err)
			}
			at := slices.IndexFunc(news, func(e Entry) bool { return e.RecurrenceID.Equal(k.RecurrenceID) })
			switch {
			case at >= 0 && news[at].older(k):
				return nil, fmt.Errorf("ical: invitation to %q: %w", uid, ErrOutdated)
			case at >= 0:
				news[at] = news[at].keeping(k)
			case whole < 0 || k.Sequence >= news[whole].Sequence:
				comps = append(comps, k.from.comp)
			}
		}
		for _, e := range news {
			comps = append(comps, e.written())
		}
		kept = kept.replaced(uid, comps)
	}
	return kept, nil
}

// keeping is the entry with what its reader had of known: the alarms, and
// answers the organizer did not have yet.
func (e Entry) keeping(known Entry) Entry {
	if len(e.Alarms) == 0 {
		e.Alarms = known.Alarms
	}
	if e.Sequence != known.Sequence {
		return e
	}
	e.Attendees = slices.Clone(e.Attendees)
	for i, a := range e.Attendees {
		if a.Answer != AnswerNeeded {
			continue
		}
		if at := slices.IndexFunc(known.Attendees, func(k Attendee) bool { return k.Is(a.Person) }); at >= 0 {
			e.Attendees[i].Answer, e.Attendees[i].Asked = known.Attendees[at].Answer, known.Attendees[at].Asked
		}
	}
	return e
}

// cancelled is kept with what e calls off called off.
func cancelled(kept *Calendar, e Entry) (*Calendar, error) {
	m := Matter{UID: e.UID, ID: e.RecurrenceID}
	known, err := kept.matter(m)
	if err != nil {
		return nil, err
	}
	if e.Sequence < known.Sequence {
		return nil, ErrOutdated
	}
	return kept.taking(m, func(k Entry) Entry {
		k.Status, k.Sequence, k.Stamp = StatusCancelled, e.Sequence, e.Stamp
		k.ThisAndFuture = k.ThisAndFuture || e.ThisAndFuture
		return k
	}), nil
}

// replied is kept with the answers of e.
func replied(kept *Calendar, e Entry) (*Calendar, error) {
	m := Matter{UID: e.UID, ID: e.RecurrenceID}
	known, err := kept.matter(m)
	if err != nil {
		return nil, err
	}
	if _, says := e.from.comp.Prop(propSequence); says && e.Sequence < known.Sequence {
		return nil, ErrOutdated
	}
	if len(e.Attendees) == 0 {
		return nil, ErrNotInvited
	}
	for _, a := range e.Attendees {
		at := slices.IndexFunc(known.Attendees, func(k Attendee) bool { return k.Is(a.Person) })
		if at < 0 {
			return nil, fmt.Errorf("%w: %s", ErrNotInvited, a.uri())
		}
		if e.Stamp.Before(known.Attendees[at].Answered) {
			return nil, ErrOutdated
		}
	}
	return kept.taking(m, func(k Entry) Entry {
		k.Attendees = slices.Clone(k.Attendees)
		for i, was := range k.Attendees {
			if at := slices.IndexFunc(e.Attendees, func(a Attendee) bool { return a.Is(was.Person) }); at >= 0 {
				k.Attendees[i].Answer, k.Attendees[i].Asked, k.Attendees[i].Answered = e.Attendees[at].Answer, false, e.Stamp
			}
		}
		return k
	}), nil
}

// proposed is kept with e, a proposal, taken at now.
func proposed(kept *Calendar, e Entry, now time.Time) (*Calendar, error) {
	m := Matter{UID: e.UID, ID: e.RecurrenceID}
	known, err := kept.matter(m)
	if err != nil {
		return nil, err
	}
	if e.Sequence < known.Sequence {
		return nil, ErrOutdated
	}
	id, scope := e.RecurrenceID, This
	if id.IsZero() {
		id, scope = known.anchor(), All
	}
	t, err := kept.target(Edit{UID: e.UID, ID: id})
	if err != nil {
		return nil, err
	}
	to := t.occurrence.Shown()
	to.Start, to.End = e.Start, e.End
	to.Summary, to.Location, to.Description = e.Summary, e.Location, e.Description
	if scope == All {
		to.Rule = e.Rule
	}
	edited, err := kept.Change(Edit{UID: e.UID, ID: id, Scope: scope, Now: now}, to)
	return edited.Calendar, err
}
