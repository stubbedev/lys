package msgraph

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync/restsync"
)

// event is an event as Microsoft Graph has it, as far as it is read here.
type event struct {
	identity

	Type           string `json:"type"`
	SeriesMasterID string `json:"seriesMasterId"`
	ICalUID        string `json:"iCalUId"`

	Subject     string       `json:"subject"`
	Body        body         `json:"body"`
	Start       dateTime     `json:"start"`
	End         dateTime     `json:"end"`
	StartZone   string       `json:"originalStartTimeZone"`
	EndZone     string       `json:"originalEndTimeZone"`
	IsAllDay    bool         `json:"isAllDay"`
	Recurrence  *recurrence  `json:"recurrence"`
	Location    location     `json:"location"`
	Categories  []string     `json:"categories"`
	ShowAs      string       `json:"showAs"`
	Sensitivity string       `json:"sensitivity"`
	Importance  string       `json:"importance"`
	IsCancelled bool         `json:"isCancelled"`
	IsOnline    bool         `json:"isOnlineMeeting"`
	Meeting     *joinAddress `json:"onlineMeeting"`

	IsReminderOn bool `json:"isReminderOn"`
	Reminder     int  `json:"reminderMinutesBeforeStart"`

	Organizer *recipient     `json:"organizer"`
	Attendees []attendee     `json:"attendees"`
	Response  responseStatus `json:"responseStatus"`

	// OriginalStart is when an exception of a series would be.
	OriginalStart time.Time `json:"originalStart"`
	Exceptions    []event   `json:"exceptionOccurrences"`
	// Cancelled are the IDs of the times that a series is not, which end
	// in the day.
	Cancelled []string `json:"cancelledOccurrences"`
}

// The types of event.
const (
	occurrence   = "occurrence"
	exception    = "exception"
	seriesMaster = "seriesMaster"
)

// identity is what every resource has.
type identity struct {
	ID       string    `json:"id"`
	ETag     string    `json:"@odata.etag"`
	Created  time.Time `json:"createdDateTime"`
	Modified time.Time `json:"lastModifiedDateTime"`
}

// fieldBody is the property that has what a resource says at length.
const fieldBody = "body"

type body struct {
	ContentType string `json:"contentType"`
	Content     string `json:"content"`
}

type location struct {
	DisplayName string `json:"displayName"`
}

type joinAddress struct {
	JoinURL string `json:"joinUrl"`
}

type emailAddress struct {
	Name    string `json:"name,omitempty"`
	Address string `json:"address"`
}

type recipient struct {
	Email emailAddress `json:"emailAddress"`
}

type responseStatus struct {
	Response string `json:"response"`
}

type attendee struct {
	recipient

	Type   string          `json:"type"`
	Status *responseStatus `json:"status,omitempty"`
}

var (
	privacies = words[ical.Privacy]{{"", "normal"}, {ical.Private, "private"}, {ical.Confidential, "confidential"}, {ical.Private, "personal"}}
	// priorities are the ones that stand for those near them.
	priorities = words[int]{{0, "normal"}, {1, "high"}, {9, "low"}}
	answers    = words[ical.Answer]{
		{ical.AnswerNeeded, "none"},
		{ical.Accepted, "accepted"},
		{ical.Declined, "declined"},
		{ical.Tentative, "tentativelyAccepted"},
		{ical.AnswerNeeded, "notResponded"},
		{ical.Accepted, organizing},
	}
)

// fieldAttendees is the property that has the guests of an event.
const fieldAttendees = "attendees"

// organizing is the response of who organises an event.
const organizing = "organizer"

// The ways an event shows in its owner's time, beside those that are Busy.
const (
	showFree      = "free"
	showTentative = "tentative"
	showBusy      = "busy"
)

// The types of attendee.
const (
	required = "required"
	optional = "optional"
	resource = "resource"
)

// textBody is a text as the body of a resource.
func textBody(text string) body { return body{asText, restsync.Plain(text)} }

// importance is a priority, 1 to 9, as one of Microsoft's three.
func importance(priority int) string {
	switch {
	case priority >= 1 && priority <= 4:
		priority = 1
	case priority >= 6:
		priority = 9
	}
	return priorities.say(priority)
}

// sorted are texts in order, never nil, so that JSON has a list.
func sorted(texts []string) []string {
	out := append([]string{}, texts...)
	slices.Sort(out)
	return slices.Compact(out)
}

type eventFields = restsync.Fields[ical.Entry, event]

// eventFields are what both an event of a calendar and one of Microsoft's
// say. owner is the address of who the calendar is of.
func (z *zones) eventFields(owner string) eventFields {
	return eventFields{
		restsync.Text("subject", func(e *ical.Entry) *string { return &e.Summary }, func(r event) string { return r.Subject }),
		{
			Write: func(e ical.Entry) (restsync.Props, error) {
				return restsync.Props{fieldBody: textBody(e.Description)}, nil
			},
			Read: func(e *ical.Entry, r event) error {
				e.Description = restsync.Plain(r.Body.Content)
				return nil
			},
		},
		{Write: z.writeTimes, Read: z.readTimes},
		{
			Write: func(e ical.Entry) (restsync.Props, error) {
				r, err := z.recurrenceOf(e)
				if r == nil || err != nil {
					return restsync.Props{"recurrence": nil}, err
				}
				return restsync.Props{"recurrence": r}, nil
			},
			Read: func(e *ical.Entry, r event) error { return readRule(e, r.Recurrence) },
		},
		{
			Write: func(e ical.Entry) (restsync.Props, error) {
				return restsync.Props{"location": location{restsync.Plain(e.Location)}}, nil
			},
			Read: func(e *ical.Entry, r event) error {
				e.Location = restsync.Plain(r.Location.DisplayName)
				return nil
			},
		},
		{
			Write: func(e ical.Entry) (restsync.Props, error) {
				return restsync.Props{"categories": sorted(e.Categories)}, nil
			},
			Read: func(e *ical.Entry, r event) error {
				e.Categories = r.Categories
				return nil
			},
		},
		{Write: writeShown, Read: readShown},
		{
			Write: func(e ical.Entry) (restsync.Props, error) {
				return restsync.Props{"sensitivity": privacies.say(e.Privacy)}, nil
			},
			Read: func(e *ical.Entry, r event) error {
				e.Privacy = privacies.meant(r.Sensitivity)
				return nil
			},
		},
		{
			Write: func(e ical.Entry) (restsync.Props, error) {
				return restsync.Props{"importance": importance(e.Priority)}, nil
			},
			Read: func(e *ical.Entry, r event) error {
				e.Priority = priorities.meant(r.Importance)
				return nil
			},
		},
		{Write: writeReminder, Read: readReminder},
		{
			Write: func(e ical.Entry) (restsync.Props, error) {
				return restsync.Props{fieldAttendees: invited(e, owner)}, nil
			},
			Read: func(*ical.Entry, event) error { return nil },
		},
		{
			ReadOnly: true,
			Write:    func(e ical.Entry) (restsync.Props, error) { return answered(e), nil },
			Read: func(e *ical.Entry, r event) error {
				readPeople(e, r, owner)
				return nil
			},
		},
		{
			ReadOnly: true,
			Write: func(e ical.Entry) (restsync.Props, error) {
				return restsync.Props{"isCancelled": e.Cancelled()}, nil
			},
			Read: func(e *ical.Entry, r event) error {
				if r.IsCancelled {
					e.Status = ical.StatusCancelled
				} else if e.Cancelled() {
					e.Status = ""
				}
				return nil
			},
		},
	}
}

var errNoStart = errors.New("an event without a start")

func (z *zones) writeTimes(e ical.Entry) (restsync.Props, error) {
	if e.Start.IsZero() {
		return nil, errNoStart
	}
	start, err := z.clock(e.Start)
	if err != nil {
		return nil, err
	}
	end, err := z.clock(endOf(e))
	if err != nil {
		return nil, err
	}
	return restsync.Props{"start": start, "end": end, "isAllDay": e.Start.Kind == ical.Day}, nil
}

// endOf is when e is over: where it does not say, at the end of its day or
// at once (RFC 5545 section 3.6.1).
func endOf(e ical.Entry) ical.Moment {
	switch {
	case !e.End.IsZero():
		return e.End
	case e.Start.Kind == ical.Day:
		return ical.DayOf(e.Start.Time.AddDate(0, 0, 1))
	}
	return e.Start
}

func (z *zones) readTimes(e *ical.Entry, r event) (err error) {
	was := *e
	if r.IsAllDay {
		if e.Start, err = z.day(r.Start); err != nil {
			return err
		}
		e.End, err = z.day(r.End)
		return err
	}
	if e.Start, err = z.moment(r.Start, cmp.Or(r.StartZone, r.Start.TimeZone), was.Start); err != nil {
		return err
	}
	e.End, err = z.moment(r.End, cmp.Or(r.EndZone, r.End.TimeZone), was.End)
	return err
}

// readRule has e repeat as r says.
func readRule(e *ical.Entry, r *recurrence) error {
	e.Rule = nil
	if r == nil {
		return nil
	}
	rule, err := r.rule(e.Start)
	e.Rule = &rule
	return err
}

func writeShown(e ical.Entry) (restsync.Props, error) {
	show := showBusy
	switch {
	case e.Free:
		show = showFree
	case e.Status == ical.StatusTentative:
		show = showTentative
	}
	return restsync.Props{"showAs": show}, nil
}

func readShown(e *ical.Entry, r event) error {
	e.Free = r.ShowAs == showFree
	switch {
	case r.ShowAs == showTentative:
		e.Status = ical.StatusTentative
	case e.Status == ical.StatusTentative:
		e.Status = ""
	}
	return nil
}

// reminds reports an alarm of the kind that Microsoft has a place for: one
// that goes off when an event starts, or before.
func reminds(a ical.Alarm) bool {
	return a.Action != ical.Email && a.At.IsZero() && !a.FromEnd && beforeStart(a) >= 0
}

func beforeStart(a ical.Alarm) time.Duration {
	return -(time.Duration(a.Offset.Days)*24*time.Hour + a.Offset.Clock)
}

// reminding is which alarm of e is its reminder at Microsoft, the first,
// and how many minutes before that is; -1 for none.
func reminding(e ical.Entry) (at, minutes int) {
	at = slices.IndexFunc(e.Alarms, reminds)
	if at < 0 {
		return at, 0
	}
	return at, int(beforeStart(e.Alarms[at]) / time.Minute)
}

func writeReminder(e ical.Entry) (restsync.Props, error) {
	at, minutes := reminding(e)
	if at < 0 {
		return restsync.Props{"isReminderOn": false}, nil
	}
	return restsync.Props{"isReminderOn": true, "reminderMinutesBeforeStart": minutes}, nil
}

func readReminder(e *ical.Entry, r event) error {
	if !r.IsReminderOn {
		silence(e, reminds)
		return nil
	}
	at, _ := reminding(*e)
	remind(e, at, time.Time{}, ical.Span{Clock: -time.Duration(r.Reminder) * time.Minute})
	return nil
}

// remind has the alarm at go off at a time, or an offset from the start.
// It is a new one for -1.
func remind(e *ical.Entry, alarm int, at time.Time, offset ical.Span) {
	e.Alarms = slices.Clone(e.Alarms)
	if alarm < 0 {
		e.Alarms = append(e.Alarms, ical.Alarm{Action: ical.Display})
		alarm = len(e.Alarms) - 1
	}
	a := &e.Alarms[alarm]
	a.At, a.Offset, a.FromEnd = at, offset, false
}

// silence takes the alarms of a kind away: the one that Microsoft was told
// of stood for them.
func silence(e *ical.Entry, kind func(ical.Alarm) bool) {
	e.Alarms = slices.DeleteFunc(slices.Clone(e.Alarms), kind)
}

// apart reports a person of e that Microsoft does not have among its
// guests: one of no address, or who organises it.
func apart(e ical.Entry, a ical.Attendee) bool {
	return a.Address == "" || e.Organizer != nil && a.Is(*e.Organizer)
}

// guests are the people of e that Microsoft has a place for.
func guests(e ical.Entry) []attendee {
	out := []attendee{}
	for _, a := range e.Attendees {
		if apart(e, a) {
			continue
		}
		one := attendee{recipient: recipientOf(a.Person), Type: required}
		switch {
		case a.Type == ical.Resource || a.Type == ical.Room:
			one.Type = resource
		case a.Role == ical.RoleOptional || a.Role == ical.RoleInformed:
			one.Type = optional
		}
		out = append(out, one)
	}
	return out
}

func recipientOf(p ical.Person) recipient {
	r := recipient{emailAddress{Address: p.Address}}
	if p.Name != p.Address {
		r.Email.Name = p.Name
	}
	return r
}

func (r recipient) person() ical.Person {
	return ical.Person{Name: cmp.Or(r.Email.Name, r.Email.Address), Address: r.Email.Address}
}

// invited are the people that Microsoft is to write to about e: none for
// one that somebody else organises, who wrote to them, and none for a copy.
func invited(e ical.Entry, owner string) []attendee {
	if e.Silent() || e.Organizer != nil && !strings.EqualFold(e.Organizer.Address, owner) {
		return []attendee{}
	}
	return guests(e)
}

// answered are the people of e with what each of them answered.
func answered(e ical.Entry) restsync.Props {
	out := []attendee{}
	if !e.Silent() {
		out = guests(e)
	}
	for i := range out {
		at := slices.IndexFunc(e.Attendees, func(a ical.Attendee) bool { return a.Address == out[i].Email.Address })
		out[i].Status = &responseStatus{answers.say(e.Attendees[at].Answer)}
	}
	props := restsync.Props{fieldAttendees: out, "organizer": nil}
	if len(out) > 0 && e.Organizer != nil {
		props["organizer"] = recipientOf(*e.Organizer)
	}
	return props
}

// readPeople has e be of the people of r, those it has already with what
// else it says of them, and of those that Microsoft has no place for. It leaves them alone
// where there are none on the server, which was not told of any.
func readPeople(e *ical.Entry, r event, owner string) {
	if len(r.Attendees) == 0 && len(invited(*e, owner)) == 0 {
		return
	}
	known := e.Attendees
	e.Attendees = slices.DeleteFunc(slices.Clone(known), func(a ical.Attendee) bool { return !apart(*e, a) })
	take := func(who recipient, kind string, answer ical.Answer) {
		a := ical.Attendee{Person: who.person(), Role: ical.RoleRequired, Type: ical.Individual, Asked: true}
		if i := slices.IndexFunc(known, func(k ical.Attendee) bool { return k.Is(a.Person) }); i >= 0 {
			a = known[i]
		}
		switch {
		case kind == resource && a.Type != ical.Room:
			a.Type = ical.Resource
		case kind == optional && a.Role != ical.RoleInformed:
			a.Role = ical.RoleOptional
		case kind == required && a.Role == ical.RoleOptional:
			a.Role = ical.RoleRequired
		}
		if a.Answer != answer {
			a.Answer, a.Answered = answer, time.Time{}
		}
		e.Attendees = append(e.Attendees, a)
	}
	mine := r.Response.Response
	listed := false
	for _, a := range r.Attendees {
		answer := ""
		if a.Status != nil {
			answer = a.Status.Response
		}
		if owner != "" && strings.EqualFold(a.Email.Address, owner) {
			listed, answer = true, cmp.Or(mine, answer)
		}
		take(a.recipient, a.Type, answers.meant(answer))
	}
	if !listed && owner != "" && len(r.Attendees) > 0 && mine != "" && mine != organizing {
		take(recipient{emailAddress{Address: owner}}, required, answers.meant(mine))
	}
	if r.Organizer != nil && len(r.Attendees) > 0 {
		p := r.Organizer.person()
		if e.Organizer == nil || !e.Organizer.Is(p) {
			e.Organizer = &p
		}
	}
}

// answerOf is what the person at address answers, "" for one that e is not
// for.
func answerOf(e ical.Entry, address string) ical.Answer {
	for _, a := range e.Attendees {
		if address != "" && strings.EqualFold(a.Address, address) {
			return a.Answer
		}
	}
	return ""
}
