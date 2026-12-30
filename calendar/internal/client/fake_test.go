package client

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/contactstest"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/mail/mailapi"
)

// diary is what the fake service keeps. A series has a Details for each of its
// times, with one entry.
type diary struct {
	calendars []calendarapi.Calendar
	events    []calendarapi.Details
	todos     []calendarapi.Task
	problems  []calendarapi.Problem
}

func (d diary) clone() diary {
	return diary{calendars: slices.Clone(d.calendars), events: slices.Clone(d.events), todos: slices.Clone(d.todos), problems: slices.Clone(d.problems)}
}

// fakeCalendar is lys-calendar with everything in memory.
type fakeCalendar struct {
	contacts *contactstest.Book
	desk     contactstest.Desk
	mu       sync.Mutex
	diary
	accounts []accountsapi.Account
	next     int64
	undos    map[calendarapi.Token]diary
	// refused has the calls that fail, by name.
	refused map[string]error
	// meant has what is searched for instead of words.
	meant map[string]string
	// busy is when people are, by their address; of others it is not known.
	busy  map[string][]calendarapi.Taken
	calls []string
	// usual is what new todos remind by.
	usual config.CalendarReminder
}

func (f *fakeCalendar) call(name string, args ...any) error {
	said := make([]string, len(args))
	for i, a := range args {
		said[i] = fmt.Sprint(a)
	}
	f.calls = append(f.calls, strings.TrimSpace(name+" "+strings.Join(said, " ")))
	return f.refused[name]
}

// Compose implements MailWindow.
func (f *fakeCalendar) Compose(_ context.Context, m mailapi.NewMessage, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.call("Compose", strings.Join(m.To, ", "))
}

// asked is how many calls there were.
func (f *fakeCalendar) asked() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func (f *fakeCalendar) called(name string) (out []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if c == name || strings.HasPrefix(c, name+" ") {
			out = append(out, c)
		}
	}
	return out
}

func (f *fakeCalendar) refuse(name string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err == nil {
		delete(f.refused, name)
		return
	}
	f.refused[name] = err
}

// before is the token that brings back what there is now.
func (f *fakeCalendar) before() calendarapi.Token {
	f.next++
	t := calendarapi.Token("undo-" + strconv.FormatInt(f.next, 10))
	f.undos[t] = f.clone()
	return t
}

func (f *fakeCalendar) Undo(_ context.Context, t calendarapi.Token) (calendarapi.Token, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("Undo", t); err != nil {
		return "", err
	}
	was, ok := f.undos[t]
	if !ok {
		return "", calendarapi.ErrNoUndo
	}
	back := f.before()
	delete(f.undos, t)
	f.diary = was
	return back, nil
}

func (f *fakeCalendar) Problems(context.Context) ([]calendarapi.Problem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.problems), f.call("Problems")
}

// settled takes a problem away, and gives it.
func (f *fakeCalendar) settled(id int64) (was calendarapi.Problem) {
	f.problems = slices.DeleteFunc(f.problems, func(p calendarapi.Problem) bool {
		if p.ID == id {
			was = p
		}
		return p.ID == id
	})
	return was
}

func (f *fakeCalendar) Settle(_ context.Context, id int64) (calendarapi.Token, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("Settle", id); err != nil {
		return "", err
	}
	undo := f.before()
	if f.settled(id).Kind != calendarapi.Refused {
		return "", nil
	}
	return undo, nil
}

func (f *fakeCalendar) Retry(_ context.Context, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("Retry", id); err != nil {
		return err
	}
	f.settled(id)
	return nil
}

func (f *fakeCalendar) Accounts(context.Context) ([]accountsapi.Account, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.accounts), f.call("Accounts")
}

func (f *fakeCalendar) Calendars(context.Context) ([]calendarapi.Calendar, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calendars), f.call("Calendars")
}

func (f *fakeCalendar) SetLook(_ context.Context, id calendarapi.CalendarID, _, to calendarapi.Look) (calendarapi.Token, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("SetLook", id, to.Name, to.Color, to.Shown); err != nil {
		return "", err
	}
	undo := f.before()
	at := slices.IndexFunc(f.calendars, func(k calendarapi.Calendar) bool { return k.ID == id })
	if at < 0 {
		return "", calendarapi.ErrNoSuchCalendar
	}
	f.calendars[at].Look = to
	return undo, nil
}

func (f *fakeCalendar) Sync(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.call("Sync")
}

func (f *fakeCalendar) calendar(id calendarapi.CalendarID) calendarapi.Calendar {
	at := slices.IndexFunc(f.calendars, func(k calendarapi.Calendar) bool { return k.ID == id })
	return f.calendars[at]
}

func (f *fakeCalendar) occurrence(d calendarapi.Details) calendarapi.Occurrence {
	e := d.Event
	return calendarapi.Occurrence{
		Key: d.Key, Calendar: d.Calendar, UID: d.UID, Summary: e.Summary, Location: e.Location,
		Color: cmp.Or(e.Color, f.calendar(d.Calendar).Look.Color), Start: e.Start, End: e.End, Status: e.Status, Answer: d.Answer,
		Guests: int64(len(e.Guests)), Free: e.Free, Private: e.Privacy != "" && e.Privacy != ical.Public, Repeats: d.Repeats, Call: d.Call,
	}
}

func within(start, end calendarapi.Moment, from, to time.Time) bool {
	return start.In(zone).Before(to) && end.In(zone).After(from)
}

func (f *fakeCalendar) Occurrences(_ context.Context, from, to time.Time) ([]calendarapi.Occurrence, error) {
	if err := calendarapi.CheckRange(from, to); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("Occurrences", from.Format(time.DateOnly), to.Format(time.DateOnly)); err != nil {
		return nil, err
	}
	var out []calendarapi.Occurrence
	for _, d := range f.events {
		if f.calendar(d.Calendar).Look.Shown && within(d.Event.Start, d.Event.End, from, to) {
			out = append(out, f.occurrence(d))
		}
	}
	slices.SortStableFunc(out, func(a, b calendarapi.Occurrence) int { return a.Start.In(zone).Compare(b.Start.In(zone)) })
	return out, nil
}

func (f *fakeCalendar) at(k calendarapi.Key) (int, error) {
	at := slices.IndexFunc(f.events, func(d calendarapi.Details) bool { return d.Key == k })
	if at < 0 {
		return 0, calendarapi.ErrNoSuchEntry
	}
	return at, nil
}

func (f *fakeCalendar) Details(_ context.Context, keys []calendarapi.Key) ([]calendarapi.Details, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("Details"); err != nil {
		return nil, err
	}
	var out []calendarapi.Details
	for _, d := range f.events {
		if slices.Contains(keys, d.Key) {
			out = append(out, d)
		}
	}
	return out, nil
}

func (f *fakeCalendar) AddEvent(_ context.Context, to calendarapi.CalendarID, e calendarapi.Event, tell calendarapi.Tell) (calendarapi.Changed, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("AddEvent", to, e.Summary, tell); err != nil {
		return calendarapi.Changed{}, err
	}
	undo := f.before()
	f.event(to, e.Summary, e.Start, e.End, func(d *calendarapi.Details) { d.Event, d.Repeats = e, e.Rule != "" })
	return calendarapi.Changed{Key: f.events[len(f.events)-1].Key, Undo: undo}, nil
}

// inScope reports whether o is of the times of d's series that a change is of.
func inScope(d, o calendarapi.Details, s calendarapi.Scope) bool {
	if d.Key.Entry != o.Key.Entry {
		return false
	}
	switch s {
	case calendarapi.This:
		return o.Key == d.Key
	case calendarapi.Later:
		return o.Key.Time.Seconds >= d.Key.Time.Seconds
	default:
		return true
	}
}

func (f *fakeCalendar) ChangeEvent(_ context.Context, k calendarapi.Key, s calendarapi.Scope, from, to calendarapi.Event, tell calendarapi.Tell) (calendarapi.Changed, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("ChangeEvent", s, tell, to.Summary); err != nil {
		return calendarapi.Changed{}, err
	}
	at, err := f.at(k)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	undo, was := f.before(), f.events[at]
	for i, o := range f.events {
		if !inScope(was, o, s) {
			continue
		}
		e := to
		e.Start.Seconds = o.Event.Start.Seconds + to.Start.Seconds - from.Start.Seconds
		e.End.Seconds = o.Event.End.Seconds + to.End.Seconds - from.End.Seconds
		f.events[i].Event = e
	}
	return calendarapi.Changed{Key: k, Undo: undo}, nil
}

func (f *fakeCalendar) MoveEntry(_ context.Context, k calendarapi.Key, to calendarapi.CalendarID) (calendarapi.Changed, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("MoveEntry", to); err != nil {
		return calendarapi.Changed{}, err
	}
	undo := f.before()
	for i, o := range f.events {
		if o.Key.Entry == k.Entry {
			f.events[i].Calendar = to
		}
	}
	return calendarapi.Changed{Key: k, Undo: undo}, nil
}

func (f *fakeCalendar) DeleteEvent(_ context.Context, k calendarapi.Key, s calendarapi.Scope, tell calendarapi.Tell) (calendarapi.Token, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("DeleteEvent", s, tell); err != nil {
		return "", err
	}
	at, err := f.at(k)
	if err != nil {
		return "", err
	}
	undo, was := f.before(), f.events[at]
	f.events = slices.DeleteFunc(f.events, func(o calendarapi.Details) bool { return inScope(was, o, s) })
	return undo, nil
}

func (f *fakeCalendar) Answer(_ context.Context, k calendarapi.Key, s calendarapi.Scope, a ical.Answer, _ string) (calendarapi.Changed, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("Answer", s, a); err != nil {
		return calendarapi.Changed{}, err
	}
	at, err := f.at(k)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	undo, was := f.before(), f.events[at]
	for i, o := range f.events {
		if inScope(was, o, s) {
			f.events[i].Answer = a
		}
	}
	return calendarapi.Changed{Key: k, Undo: undo}, nil
}

func (f *fakeCalendar) Busy(_ context.Context, people []string, from, to time.Time) ([]calendarapi.Busy, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("Busy", len(people), from.Format(time.DateOnly), to.Format(time.DateOnly)); err != nil {
		return nil, err
	}
	out := make([]calendarapi.Busy, len(people))
	for i, address := range people {
		out[i] = calendarapi.Busy{Address: address, Taken: f.busy[address]}
		if _, known := f.busy[address]; !known && address != "" {
			out[i].Error = "nobody knows"
		}
	}
	return out, nil
}

func (f *fakeCalendar) Invitation(_ context.Context, message []byte) (calendarapi.Invitation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("Invitation"); err != nil {
		return calendarapi.Invitation{}, err
	}
	read, err := ical.Read(message, zone)
	if err != nil {
		return calendarapi.Invitation{}, err
	}
	e := read.Events()[0]
	var out calendarapi.Invitation
	out.Method, out.Event.Organizer = read.Method(), calendarapi.Person{Name: "Grace Hopper", Address: "grace@example.org"}
	out.Event.Event = calendarapi.Event{Summary: e.Summary, Start: calendarapi.MomentOf(e.Start), End: calendarapi.MomentOf(e.End)}
	return out, nil
}

func (f *fakeCalendar) Receive(context.Context, []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.call("Receive")
}

func (f *fakeCalendar) AnswerMessage(_ context.Context, _ []byte, _ calendarapi.CalendarID, a ical.Answer, _ string) (calendarapi.Changed, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return calendarapi.Changed{Undo: f.before()}, f.call("AnswerMessage", a)
}

func (f *fakeCalendar) Import(_ context.Context, to calendarapi.CalendarID, file []byte) (calendarapi.Imported, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("Import", to); err != nil {
		return calendarapi.Imported{}, err
	}
	read, err := ical.Read(file, zone)
	if err != nil {
		return calendarapi.Imported{}, err
	}
	undo := f.before()
	for _, e := range read.Events() {
		f.event(to, e.Summary, calendarapi.MomentOf(e.Start), calendarapi.MomentOf(e.End))
	}
	return calendarapi.Imported{Entries: int64(len(read.Events())), Undo: undo}, nil
}

func (f *fakeCalendar) Export(_ context.Context, id calendarapi.CalendarID) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return []byte("all of " + id), f.call("Export", id)
}

func (f *fakeCalendar) AddCalendar(_ context.Context, n calendarapi.NewCalendar) (calendarapi.AddedCalendar, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("AddCalendar", n.Kind, n.Place); err != nil {
		return calendarapi.AddedCalendar{}, err
	}
	undo := f.before()
	id := calendarapi.CalendarID(n.Place)
	f.calendars = append(f.calendars, calendarapi.Calendar{ID: id, Kind: n.Kind, Look: calendarapi.Look{Name: n.Place, Shown: true}, Holds: calendarapi.Holds{Events: true}, ReadOnly: true})
	return calendarapi.AddedCalendar{ID: id, Undo: undo}, nil
}

func (f *fakeCalendar) ByUID(_ context.Context, uid string) ([]calendarapi.Key, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []calendarapi.Key
	for _, d := range f.events {
		if d.UID == uid {
			out = append(out, d.Key)
		}
	}
	for _, t := range f.todos {
		if t.UID == uid {
			out = append(out, t.Key)
		}
	}
	return out, f.call("ByUID", uid)
}

func (f *fakeCalendar) Find(_ context.Context, words string, limit uint32) (calendarapi.Found, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := calendarapi.Found{Instead: f.meant[words]}
	has := func(text string) bool {
		return strings.Contains(strings.ToLower(text), strings.ToLower(cmp.Or(out.Instead, words)))
	}
	for _, d := range f.events {
		if has(d.Event.Summary) && len(out.Events) < int(limit) {
			out.Events = append(out.Events, f.occurrence(d))
		}
	}
	for _, t := range f.todos {
		if has(t.Todo.Summary) && len(out.Todos) < int(limit) {
			out.Todos = append(out.Todos, t)
		}
	}
	return out, f.call("Find", words)
}

func taken(from, to calendarapi.Moment) calendarapi.Taken {
	return calendarapi.Taken{Start: from.Seconds, End: to.Seconds, How: ical.Busy}
}

func (f *fakeCalendar) TodosWithin(_ context.Context, from, to time.Time) ([]calendarapi.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("TodosWithin"); err != nil {
		return nil, err
	}
	var out []calendarapi.Task
	for _, t := range f.todos {
		at := t.Todo.Planned()
		if !at.IsZero() && within(at, calendarapi.At(at.In(zone).Add(time.Minute)), from, to) {
			out = append(out, t)
		}
	}
	return out, nil
}

func (f *fakeCalendar) SetDone(_ context.Context, keys []calendarapi.Key, done bool) (calendarapi.Token, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.call("SetDone", len(keys), done); err != nil {
		return "", err
	}
	undo := f.before()
	for i, t := range f.todos {
		if slices.Contains(keys, t.Key) {
			f.todos[i].Done = 0
			if done {
				f.todos[i].Done = now.Unix()
			}
		}
	}
	return undo, nil
}

var (
	zone = func() *time.Location {
		z, err := ical.LoadZone("Europe/Copenhagen")
		if err != nil {
			panic(err)
		}
		return z
	}()
	// now is a Wednesday in the middle of a morning.
	now = time.Date(2026, time.October, 21, 10, 20, 0, 0, zone)
)

func at(day, hour, minute int) calendarapi.Moment {
	return calendarapi.Moment{Kind: calendarapi.Instant, Seconds: time.Date(2026, time.October, day, hour, minute, 0, 0, zone).Unix()}
}

func onDay(day int) calendarapi.Moment {
	return calendarapi.DayOf(time.Date(2026, time.October, day, 0, 0, 0, 0, time.UTC))
}

func (f *fakeCalendar) event(in calendarapi.CalendarID, summary string, start, end calendarapi.Moment, change ...func(*calendarapi.Details)) {
	f.next++
	d := calendarapi.Details{
		Key: calendarapi.Key{Entry: f.next, Time: start}, Calendar: in, UID: "event-" + strconv.FormatInt(f.next, 10), Mine: true,
		Event: calendarapi.Event{Summary: summary, Start: start, End: end}, ReadOnly: f.calendar(in).ReadOnly,
	}
	for _, c := range change {
		c(&d)
	}
	f.events = append(f.events, d)
}

// daily adds the times of a series on each of the days.
func (f *fakeCalendar) daily(in calendarapi.CalendarID, summary string, days []int, hour, minute, minutes int, change ...func(*calendarapi.Details)) {
	entry := f.next + 1
	for _, day := range days {
		f.event(in, summary, at(day, hour, minute), at(day, hour, minute+minutes), append(change, func(d *calendarapi.Details) {
			d.Key.Entry, d.UID, d.Repeats, d.Event.Rule = entry, "event-"+strconv.FormatInt(entry, 10), true, "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR"
		})...)
	}
}

func (f *fakeCalendar) todo(in calendarapi.CalendarID, summary string, change ...func(*calendarapi.Task)) int64 {
	f.next++
	t := calendarapi.Task{Key: calendarapi.Key{Entry: f.next}, List: in, UID: "todo-" + strconv.FormatInt(f.next, 10), Todo: calendarapi.Todo{Summary: summary}}
	for _, c := range change {
		c(&t)
	}
	f.todos = append(f.todos, t)
	return f.next
}

func place(where string) func(*calendarapi.Details) {
	return func(d *calendarapi.Details) { d.Event.Location = where }
}

func answered(a ical.Answer) func(*calendarapi.Details) {
	return func(d *calendarapi.Details) {
		d.Mine, d.Answer, d.Organizer = false, a, calendarapi.Person{Name: "Grace Hopper", Address: "grace@example.org"}
	}
}

func due(m calendarapi.Moment) func(*calendarapi.Task) {
	return func(t *calendarapi.Task) { t.Todo.Due = m }
}

func doneAt(m calendarapi.Moment) func(*calendarapi.Task) {
	return func(t *calendarapi.Task) { t.Done = m.Seconds }
}

const (
	workCalendar     calendarapi.CalendarID = "work"
	teamCalendar     calendarapi.CalendarID = "team"
	homeCalendar     calendarapi.CalendarID = "home"
	familyCalendar   calendarapi.CalendarID = "family"
	localCalendar    calendarapi.CalendarID = "local"
	holidaysCalendar calendarapi.CalendarID = "holidays"
	workTodos        calendarapi.CalendarID = "work-todos"
	groceries        calendarapi.CalendarID = "groceries"
)

func newFake() *fakeCalendar {
	return &fakeCalendar{
		usual:    config.CalendarReminderNone,
		contacts: contactstest.NewBook(contactsapi.Mailbox{Name: "Bea Smith", Address: bea}, contactsapi.Mailbox{Name: "Alan Turing", Address: "alan@example.net"}),
		next:     100, undos: map[calendarapi.Token]diary{}, refused: map[string]error{},
	}
}

// aWeek is the week of somebody who has a job and a family.
func aWeek(*testing.T) *fakeCalendar {
	f := newFake()
	f.accounts = []accountsapi.Account{
		{ID: "acme", Name: "Acme", Identity: accountsapi.Identity{Name: "Ada Lovelace", Address: "ada@acme.example"}},
		{ID: "ada", Identity: accountsapi.Identity{Name: "Ada Lovelace", Address: "ada@example.org"}},
	}
	calendar := func(id calendarapi.CalendarID, kind calendarapi.Kind, account, name, color string, holds calendarapi.Holds) calendarapi.Calendar {
		return calendarapi.Calendar{ID: id, Kind: kind, Account: account, Look: calendarapi.Look{Name: name, Color: color, Shown: true}, Holds: holds, State: calendarapi.Ready}
	}
	events, todos := calendarapi.Holds{Events: true}, calendarapi.Holds{Todos: true}
	f.calendars = []calendarapi.Calendar{
		calendar(workCalendar, calendarapi.Online, "acme", "Work", "#2b7fff", events),
		calendar(teamCalendar, calendarapi.Online, "acme", "Team", "#00a6a6", events),
		calendar(workTodos, calendarapi.Online, "acme", "Work", "#2b7fff", todos),
		calendar(homeCalendar, calendarapi.Online, "ada", "Personal", "#00a63e", events),
		calendar(familyCalendar, calendarapi.Online, "ada", "Family", "#ff6900", events),
		calendar(groceries, calendarapi.Online, "ada", "Groceries", "#ad46ff", todos),
		calendar(localCalendar, calendarapi.Local, "", "Private", "#e7000b", calendarapi.Holds{Events: true, Todos: true}),
		calendar(holidaysCalendar, calendarapi.Subscription, "", "Holidays", "#71717b", events),
	}
	f.calendars[0].ForEvents, f.calendars[2].ForTodos, f.calendars[7].ReadOnly = true, true, true

	f.daily(workCalendar, "Standup", []int{19, 20, 21, 22, 23}, 9, 30, 15)
	f.event(workCalendar, "Quarterly planning", at(19, 10, 0), at(19, 12, 0), place("Room 4"))
	f.event(workCalendar, "Design review", at(20, 11, 0), at(20, 12, 0), place("Room 2"))
	f.event(workCalendar, "Interview: Alan", at(20, 11, 30), at(20, 12, 30), answered(ical.AnswerNeeded))
	f.event(homeCalendar, "Lunch with Ana", at(21, 12, 30), at(21, 13, 30), place("Noma"))
	f.event(workCalendar, "Write the report", at(21, 14, 0), at(21, 16, 30))
	f.event(teamCalendar, "Demo", at(21, 15, 0), at(21, 16, 0), func(d *calendarapi.Details) {
		d.Call = calendarapi.Call{URL: "https://meet.example.org/demo", Service: "Jitsi Meet"}
	})
	f.event(workCalendar, "One on one", at(22, 13, 0), at(22, 13, 45), place("Room 1"))
	f.event(teamCalendar, "Company all hands", at(22, 15, 0), at(22, 16, 0), answered(ical.Declined))
	f.event(homeCalendar, "Dentist", at(23, 8, 30), at(23, 9, 15), place("Main Street 12"))
	f.event(teamCalendar, "Release", at(23, 14, 0), at(23, 15, 0))
	f.event(familyCalendar, "Swimming", at(24, 9, 0), at(24, 10, 30))
	f.event(familyCalendar, "Dinner at the parents'", at(25, 17, 30), at(25, 20, 0))
	f.event(teamCalendar, "Conference", onDay(22), onDay(24), place("Berlin"))
	f.event(holidaysCalendar, "Autumn holidays", onDay(17), onDay(26))
	f.event(familyCalendar, "Ida's birthday", onDay(20), onDay(21))
	f.event(homeCalendar, "Run", at(12, 7, 0), at(12, 8, 0))
	f.event(homeCalendar, "Concert", at(30, 20, 0), at(30, 23, 0))
	f.event(workCalendar, "Offsite", onDay(28), onDay(31))

	f.todo(workTodos, "Send the invoice", due(onDay(21)))
	f.todo(workTodos, "Call the printer", due(at(22, 10, 30)))
	f.todo(groceries, "Order the cake", due(onDay(20)), doneAt(at(20, 9, 0)))
	return f
}

// calendarNames are those of all calendars, sorted.
func (f *fakeCalendar) shown() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	names := map[string]bool{}
	for _, k := range f.calendars {
		if k.Look.Shown {
			names[k.Look.Name] = true
		}
	}
	return slices.Sorted(maps.Keys(names))
}
