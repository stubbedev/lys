package ical

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
)

// Type is what an Entry is.
type Type int

// The types of entry.
const (
	Event Type = iota
	Todo
)

// Component is what a calendar calls an entry of the type, and says it takes.
func (t Type) Component() string {
	if t == Todo {
		return compTodo
	}
	return compEvent
}

// Status is how an entry stands, "" where it does not say.
type Status string

// The statuses: an event's, a todo's, and the last both's.
const (
	StatusTentative   Status = "TENTATIVE"
	StatusConfirmed   Status = "CONFIRMED"
	StatusNeedsAction Status = "NEEDS-ACTION"
	StatusInProcess   Status = "IN-PROCESS"
	StatusCompleted   Status = "COMPLETED"
	StatusCancelled   Status = "CANCELLED"
)

// Privacy is who may see an entry, "" for everybody the calendar is shared
// with.
type Privacy string

// The privacies.
const (
	Public       Privacy = "PUBLIC"
	Private      Privacy = "PRIVATE"
	Confidential Privacy = "CONFIDENTIAL"
)

// Entry is an event or a todo: a single one, a series, or, of a RecurrenceID,
// what one time of its series is instead, and those after it where
// ThisAndFuture. What it does not tell is zero. An entry read from a calendar
// keeps what else it has through an edit.
type Entry struct {
	Type Type
	UID  string

	Summary, Description, Location string
	URL, Color                     string
	// Comment is what a message about it says beside it.
	Comment    string
	Categories []string

	// Start is when it starts, and End when it is over, or a todo is due.
	Start, End Moment
	// Rule is how it repeats, nil for not by a rule; Dates are when it is
	// besides, each its own length where it has an End, and Except when it is
	// not.
	Rule          *Rule
	Dates         []Period
	Except        []Moment
	RecurrenceID  Moment
	ThisAndFuture bool

	Organizer *Person
	Attendees []Attendee
	Alarms    []Alarm

	Status  Status
	Privacy Privacy
	// Priority is 1 for the most urgent to 9, 0 for none.
	Priority int
	// Free is an event that leaves its time free.
	Free bool
	// Completed is when a todo was done, and Percent how much of it is.
	Completed time.Time
	Percent   int
	// Parent is the UID of the entry it is a part of, "" for none, and Order
	// where it is among the others of that, or of its calendar, 0 for where it
	// does not tell.
	Parent string
	Order  int
	// Assigned is where a todo was assigned to the user, zero for one of
	// their own.
	Assigned Assignment
	// Travel is how long it takes to get there.
	Travel time.Duration

	// Sequence counts the times its organizer changed when it is, and Stamp is
	// when what it says was sent, or last changed.
	Sequence int
	Stamp    time.Time
	Created  time.Time
	Modified time.Time

	// Err is what does not read of when it is, how it repeats or its alarms;
	// a rule that does not is Unread.
	Err error

	from source
}

// source is the component an entry was read from, nil for none, and the zones
// its times were read in.
type source struct {
	comp  *contentline.Component
	zones *zones
}

// read reads the entry again.
func (s source) read() Entry {
	z := &zones{defined: s.zones.defined, loaded: map[string]*time.Location{}, reader: s.zones.reader}
	return z.entry(s.comp)
}

// Cancelled reports an entry called off.
func (e Entry) Cancelled() bool { return e.Status == StatusCancelled }

// Untimed reports a todo that is neither planned nor due.
func (e *Entry) Untimed() bool { return e.Start.IsZero() && e.End.IsZero() }

// DoneAt is when a todo was done, or called off, zero for neither. One that
// does not say when was done as long ago as can be.
func (e *Entry) DoneAt() time.Time {
	switch {
	case !e.Completed.IsZero():
		return e.Completed
	case e.Status == StatusCompleted || e.Cancelled():
		if e.Modified.IsZero() {
			return time.Unix(1, 0).UTC()
		}
		return e.Modified
	}
	return time.Time{}
}

// Finish has a todo be done, at a time that is zero for not known.
func (e *Entry) Finish(at time.Time) {
	e.Status, e.Percent, e.Completed = StatusCompleted, 100, at.UTC()
}

// Repeats reports an entry of more than one time.
func (e Entry) Repeats() bool { return e.Rule != nil || len(e.Dates) > 0 }

// anchor is when the entry is counted from: its start, or when a todo that has
// none is due.
func (e *Entry) anchor() Moment {
	if e.Start.IsZero() {
		return e.End
	}
	return e.Start
}

func (e *Entry) endName() string {
	if e.Type == Todo {
		return propDue
	}
	return propEnd
}

// moments are the entry's times that name a zone.
func (e *Entry) moments() []Moment {
	out := []Moment{e.Start, e.End, e.RecurrenceID}
	out = append(out, e.Except...)
	for _, p := range e.Dates {
		out = append(out, p.Start, p.End)
	}
	return slices.DeleteFunc(out, Moment.IsZero)
}

// entry reads a VEVENT or a VTODO, which it keeps.
func (z *zones) entry(c *contentline.Component) Entry {
	number := func(name string) int {
		n, err := strconv.Atoi(c.Text(name))
		if err != nil {
			return 0
		}
		return n
	}
	at := func(name string) time.Time {
		l, _ := c.Prop(name)
		m, _ := z.moment(l)
		return m.Time
	}
	e := Entry{
		UID: c.Text(propUID), Summary: c.Text(propSummary), Description: c.Text(propDescription), Location: c.Text(propLocation),
		Color: c.Text(propColor), Comment: c.Text(propComment), Status: Status(strings.ToUpper(c.Text(propStatus))), Privacy: Privacy(strings.ToUpper(c.Text(propClass))),
		Priority: number(propPriority), Percent: number(propPercent), Sequence: number(propSequence), Order: number(propOrder),
		Free:  strings.EqualFold(c.Text(propTransparent), valueTransparent),
		Stamp: at(propStamp), Created: at(propCreated), Modified: at(propModified), Completed: at(propCompleted),
		from: source{c, z},
	}
	if c.Name == compTodo {
		e.Type = Todo
	}
	url, _ := c.Prop(propURL)
	e.URL = url.Value
	for _, l := range c.All(contentline.PropCategories) {
		e.Categories = append(e.Categories, contentline.Split(l.Value, ',')...)
	}
	if at := slices.IndexFunc(c.All(propRelated), ofParent); at >= 0 {
		e.Parent = contentline.Text(c.All(propRelated)[at].Value)
	}
	e.Assigned = assignmentOf(c)
	if l, ok := c.Prop(propOrganizer); ok {
		p := personOf(l)
		e.Organizer = &p
	}
	for _, l := range c.All(propAttendee) {
		e.Attendees = append(e.Attendees, attendeeOf(l))
	}
	e.Err = errors.Join(z.times(c, &e), z.repeats(c, &e))
	if l, ok := c.Prop(propTravel); ok {
		s, err := parseSpan(l.Value)
		e.Travel, e.Err = s.length(), errors.Join(e.Err, err)
	}
	for _, k := range c.Named(compAlarm) {
		a, err := readAlarm(k)
		if err != nil {
			e.Err = errors.Join(e.Err, err)
			continue
		}
		e.Alarms = append(e.Alarms, a)
	}
	return e
}

// ofParent reports a RELATED-TO that names what an entry is a part of, which
// one of no RELTYPE does.
func ofParent(l contentline.Line) bool {
	relation := l.Param(paramRelation)
	return relation == "" || strings.EqualFold(relation, valueParent)
}

var errNoStart = errors.New("no " + propStart)

// times reads when an entry is.
func (z *zones) times(c *contentline.Component, e *Entry) error {
	var errs []error
	read := func(name string) Moment {
		l, ok := c.Prop(name)
		if !ok {
			return Moment{}
		}
		m, err := z.moment(l)
		errs = append(errs, err)
		return m
	}
	e.Start, e.End, e.RecurrenceID = read(propStart), read(e.endName()), read(propRecurrenceID)
	if id, _ := c.Prop(propRecurrenceID); strings.EqualFold(id.Param(paramRange), valueThisAndFuture) {
		e.ThisAndFuture = true
	}
	if l, ok := c.Prop(propDuration); ok && e.End.IsZero() && !e.Start.IsZero() {
		s, err := parseSpan(l.Value)
		errs = append(errs, err)
		if e.Start.Kind == Day {
			s = Span{Days: s.Days + int(s.Clock/(24*time.Hour))}
		}
		if err == nil {
			e.End = Moment{Time: s.After(e.Start.Time), Kind: e.Start.Kind}
		}
	}
	switch _, starts := c.Prop(propStart); {
	case !starts && e.Type == Event:
		errs = append(errs, errNoStart)
	case !e.Start.IsZero() && !e.End.IsZero():
		errs = append(errs, inOrder(e.Start, e.End))
	}
	return errors.Join(errs...)
}

var errOrder = errors.New("it ends before it starts")

func inOrder(start, end Moment) error {
	if (start.Kind == Day) != (end.Kind == Day) {
		return errors.New("it is of days and of times")
	}
	if end.Time.Before(start.Time) {
		return errOrder
	}
	return nil
}

// repeats reads how an entry repeats.
func (z *zones) repeats(c *contentline.Component, e *Entry) error {
	var errs []error
	if l, ok := c.Prop(propRule); ok {
		r, err := ParseRule(l.Value, z.reader)
		errs = append(errs, err)
		e.Rule = &r
	}
	each := func(name string, take func(contentline.Line) error) {
		for _, l := range c.All(name) {
			for value := range strings.SplitSeq(l.Value, ",") {
				l.Value = strings.TrimSpace(value)
				if l.Value != "" {
					errs = append(errs, take(l))
				}
			}
		}
	}
	each(propDates, func(l contentline.Line) error {
		p, err := z.period(l)
		if err == nil {
			e.Dates = append(e.Dates, p)
		}
		return err
	})
	each(propExcept, func(l contentline.Line) error {
		m, err := z.moment(l)
		if err == nil {
			e.Except = append(e.Except, m)
		}
		return err
	})
	return errors.Join(errs...)
}

// ErrEntry is an entry that cannot be written: one that does not read, or that
// says what none may.
var ErrEntry = errors.New("no entry of a calendar")

// check refuses an entry that would not be read as it is.
func (e *Entry) check() error {
	refused := func(err error) error { return fmt.Errorf("%w: %q: %w", ErrEntry, e.UID, err) }
	switch {
	case e.Err != nil:
		return refused(e.Err)
	case e.UID == "":
		return refused(errors.New("no " + propUID))
	case e.Start.IsZero() && (e.Type == Event || e.Repeats() && e.End.IsZero()):
		return refused(errNoStart)
	}
	if !e.Start.IsZero() && !e.End.IsZero() {
		if err := inOrder(e.Start, e.End); err != nil {
			return refused(err)
		}
	}
	for _, m := range e.moments() {
		if name := m.Time.Location().String(); m.Kind == Instant && (name == "" || name == localZone) {
			return refused(fmt.Errorf("%w: %q", ErrUnknownZone, name))
		}
	}
	if e.Rule != nil {
		if err := e.Rule.check(); err != nil {
			return refused(err)
		}
	}
	for _, a := range e.Alarms {
		if err := a.check(); err != nil {
			return refused(err)
		}
	}
	return nil
}

func writeNumber(c *contentline.Component, name string, n int) {
	value := ""
	if n != 0 {
		value = strconv.Itoa(n)
	}
	c.SetValue(name, value)
}

func writeStamp(c *contentline.Component, name string, t time.Time) {
	value := ""
	if !t.IsZero() {
		value = stamp(t)
	}
	c.SetValue(name, value)
}

func writeMoment(c *contentline.Component, name string, m Moment) {
	if m.IsZero() {
		c.Set(name)
		return
	}
	c.Set(name, m.line(name))
}

// written is the entry as a component of its own: the one it was read from,
// changed only where the entry differs from it.
func (e *Entry) written() *contentline.Component {
	was := Entry{Type: e.Type}
	c := &contentline.Component{Name: e.Type.Component()}
	if e.from.comp != nil {
		was, c = e.from.read(), e.from.comp.Clone()
	}
	c.SetText(propUID, e.UID)
	if !e.Start.same(was.Start) || !e.End.same(was.End) {
		writeMoment(c, propStart, e.Start)
		c.Set(propDuration)
		writeMoment(c, e.endName(), e.End)
	}
	if !e.RecurrenceID.same(was.RecurrenceID) || e.ThisAndFuture != was.ThisAndFuture {
		writeMoment(c, propRecurrenceID, e.RecurrenceID)
		if l, ok := c.Prop(propRecurrenceID); ok && e.ThisAndFuture {
			c.Set(propRecurrenceID, l.WithParam(paramRange, valueThisAndFuture))
		}
	}
	e.writeRepeats(c, was)
	for _, p := range [...]struct{ name, text string }{
		{propSummary, e.Summary}, {propDescription, e.Description}, {propLocation, e.Location}, {propColor, e.Color}, {propComment, e.Comment},
	} {
		c.SetText(p.name, p.text)
	}
	c.SetValue(propURL, e.URL)
	if !slices.Equal(e.Categories, was.Categories) {
		c.Set(contentline.PropCategories)
		c.SetValue(contentline.PropCategories, contentline.Join(e.Categories, ','))
	}
	switch {
	case e.Organizer == nil:
		c.Set(propOrganizer)
	case was.Organizer == nil || *e.Organizer != *was.Organizer:
		l, _ := c.Prop(propOrganizer)
		c.Set(propOrganizer, e.Organizer.line(propOrganizer, l))
	}
	if !slices.EqualFunc(e.Attendees, was.Attendees, Attendee.equal) {
		writeAttendees(c, e.Attendees)
	}
	if e.Status != was.Status {
		c.SetValue(propStatus, string(e.Status))
	}
	if e.Privacy != was.Privacy {
		c.SetValue(propClass, string(e.Privacy))
	}
	if e.Free != was.Free {
		transparent := valueOpaque
		if e.Free {
			transparent = valueTransparent
		}
		c.SetValue(propTransparent, transparent)
	}
	writeNumbers(c, e, was)
	if e.Parent != was.Parent {
		related := slices.DeleteFunc(c.All(propRelated), ofParent)
		if e.Parent != "" {
			related = append(related, contentline.Line{Name: propRelated, Value: contentline.Escape(e.Parent)}.WithParam(paramRelation, valueParent))
		}
		c.Set(propRelated, related...)
	}
	if e.Assigned != was.Assigned {
		c.Set(propOrigin, e.Assigned.lines()...)
	}
	switch e.Travel {
	case was.Travel:
	case 0:
		c.Set(propTravel)
	default:
		c.Set(propTravel, contentline.Line{Name: propTravel, Value: Span{Clock: e.Travel}.text()}.WithParam(contentline.ParamValue, valueSpan))
	}
	if !slices.EqualFunc(e.Alarms, was.Alarms, Alarm.equal) {
		writeAlarms(c, e.Alarms, e.Summary)
	}
	return c
}

func writeNumbers(c *contentline.Component, e *Entry, was Entry) {
	for _, n := range [...]struct {
		name     string
		was, now int
	}{{propPriority, was.Priority, e.Priority}, {propPercent, was.Percent, e.Percent}, {propSequence, was.Sequence, e.Sequence}, {propOrder, was.Order, e.Order}} {
		if n.now != n.was {
			writeNumber(c, n.name, n.now)
		}
	}
	for _, s := range [...]struct {
		name     string
		was, now time.Time
	}{{propStamp, was.Stamp, e.Stamp}, {propCreated, was.Created, e.Created}, {propModified, was.Modified, e.Modified}, {propCompleted, was.Completed, e.Completed}} {
		if !s.now.Equal(s.was) {
			writeStamp(c, s.name, s.now)
		}
	}
}

func (e *Entry) writeRepeats(c *contentline.Component, was Entry) {
	switch {
	case e.Rule == nil:
		c.Set(propRule)
	case was.Rule == nil || !e.Rule.Equal(*was.Rule):
		c.Set(propRule, contentline.Line{Name: propRule, Value: e.Rule.String()})
	}
	if !slices.EqualFunc(e.Dates, was.Dates, func(a, b Period) bool { return a.Start.same(b.Start) && a.End.same(b.End) }) {
		lines := make([]contentline.Line, len(e.Dates))
		for i, p := range e.Dates {
			lines[i] = p.Start.line(propDates)
			if !p.End.IsZero() {
				lines[i].Value += "/" + p.End.text()
				lines[i] = lines[i].WithParam(contentline.ParamValue, valuePeriod)
			}
		}
		c.Set(propDates, lines...)
	}
	if !slices.EqualFunc(e.Except, was.Except, Moment.same) {
		lines := make([]contentline.Line, len(e.Except))
		for i, m := range e.Except {
			lines[i] = m.line(propExcept)
		}
		c.Set(propExcept, lines...)
	}
}
