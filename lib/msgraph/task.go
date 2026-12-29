package msgraph

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/restsync"
	"github.com/stubbedev/lys/lib/itemsync/restsync/resttodo"
)

// task is a To Do task as Microsoft Graph has it, as far as it is read here.
type task struct {
	identity

	Title        string    `json:"title"`
	Body         body      `json:"body"`
	Status       string    `json:"status"`
	Importance   string    `json:"importance"`
	Categories   []string  `json:"categories"`
	Start        *dateTime `json:"startDateTime"`
	Due          *dateTime `json:"dueDateTime"`
	Completed    *dateTime `json:"completedDateTime"`
	IsReminderOn bool      `json:"isReminderOn"`
	Reminder     *dateTime `json:"reminderDateTime"`
}

// statuses of a task. What waits for others or was put off is to be done
// all the same.
var statuses = words[ical.Status]{{ical.StatusNeedsAction, "notStarted"}, {ical.StatusInProcess, "inProgress"}, {ical.StatusCompleted, "completed"}}

// TaskList is the To Do list list, as TaskLists has it.
func (c *Client) TaskList(list Collection) itemsync.Partial {
	path := func(more ...string) []string {
		return append([]string{pathMe, pathToDo, pathLists, list.ID, pathTasks}, more...)
	}
	f := &folder{
		client: c, delta: c.at(nil, path(pathDelta)...),
		Client: c.http, URL: c.at(nil, path()...), Header: preferences(), ETag: fieldETag,
		Shape: resttodo.New(product, c.zones.reader, func(r task) ical.Entry {
			return ical.Entry{UID: r.ID, Stamp: r.Modified, Created: r.Created, Modified: r.Modified}
		}, c.zones.taskFields()),
	}
	// Tasks cannot be filtered by the properties of a program, so all are
	// gone through.
	f.find = func(ctx context.Context, name itemsync.Name) (found json.RawMessage, err error) {
		query := url.Values{}
		withName(query)
		_, err = c.each(ctx, c.at(query, path()...), func(value json.RawMessage) error {
			var m marked
			if err := json.Unmarshal(value, &m); err != nil {
				return fmt.Errorf("read a task: %w", err)
			}
			if m.name() == string(name) {
				found = value
			}
			return nil
		})
		return found, err
	}
	return f
}

type taskField = restsync.Field[ical.Entry, task]

// taskFields are what both a todo of a calendar and a task of Microsoft's
// say. Microsoft has days for a task, not times. How a task repeats is told
// to neither side: of a todo that repeats here Microsoft has the first time that
// is not done, and of a task that repeats there each time is a task of its own,
// the next made once one is done.
func (z *zones) taskFields() restsync.Fields[ical.Entry, task] {
	return restsync.Fields[ical.Entry, task]{
		restsync.Text("title", func(e *ical.Entry) *string { return &e.Summary }, func(r task) string { return r.Title }),
		{
			Write: func(e ical.Entry) (restsync.Props, error) {
				return restsync.Props{fieldBody: textBody(e.Description)}, nil
			},
			Read: func(e *ical.Entry, r task) error {
				e.Description = restsync.Plain(r.Body.Content)
				return nil
			},
		},
		{Write: z.writeStatus, Read: z.readStatus},
		{
			Write: func(e ical.Entry) (restsync.Props, error) {
				return restsync.Props{"importance": importance(e.Priority)}, nil
			},
			Read: func(e *ical.Entry, r task) error {
				e.Priority = priorities.meant(r.Importance)
				return nil
			},
		},
		{
			Write: func(e ical.Entry) (restsync.Props, error) {
				return restsync.Props{"categories": sorted(e.Categories)}, nil
			},
			Read: func(e *ical.Entry, r task) error {
				e.Categories = r.Categories
				return nil
			},
		},
		z.dayField("startDateTime", func(e *ical.Entry) *ical.Moment { return &e.Start }, func(r task) *dateTime { return r.Start }),
		z.dayField("dueDateTime", func(e *ical.Entry) *ical.Moment { return &e.End }, func(r task) *dateTime { return r.Due }),
		{Write: z.writeAlert, Read: z.readAlert},
	}
}

func (z *zones) writeStatus(e ical.Entry) (restsync.Props, error) {
	props := restsync.Props{"status": statuses.say(e.Status)}
	if e.Status != ical.StatusCompleted || e.Completed.IsZero() {
		return props, nil
	}
	done, err := z.clock(ical.At(e.Completed.UTC()))
	props["completedDateTime"] = done
	return props, err
}

func (z *zones) readStatus(e *ical.Entry, r task) error {
	if e.Status = statuses.meant(r.Status); e.Status != ical.StatusCompleted {
		e.Percent, e.Completed = 0, time.Time{}
		return nil
	}
	var done time.Time
	if r.Completed != nil {
		var err error
		if done, err = z.instant(*r.Completed); err != nil {
			return err
		}
	}
	e.Finish(done)
	return nil
}

// dayField is a day of a task. A time is one on its day, whose midnight is
// the reader's.
func (z *zones) dayField(name string, of func(*ical.Entry) *ical.Moment, from func(task) *dateTime) taskField {
	return taskField{
		Write: func(e ical.Entry) (restsync.Props, error) {
			m := *of(&e)
			if m.IsZero() {
				return restsync.Props{name: nil}, nil
			}
			day, err := z.clock(m.On(z.reader))
			return restsync.Props{name: day}, err
		},
		Read: func(e *ical.Entry, r task) (err error) {
			*of(e) = ical.Moment{}
			if d := from(r); d != nil {
				*of(e), err = z.day(*d)
			}
			return err
		},
	}
}

// alerts reports an alarm of e of the kind that Microsoft has a place for:
// one whose time can be told.
func (z *zones) alerts(e ical.Entry, a ical.Alarm) (time.Time, bool) {
	from := e.Start
	if from.IsZero() || a.FromEnd {
		from = e.End
	}
	if a.Action == ical.Email || a.At.IsZero() && from.IsZero() {
		return time.Time{}, false
	}
	for when := range a.Times(from.In(z.reader), from.In(z.reader)) {
		return when.UTC(), true
	}
	return time.Time{}, false
}

// alerting is which alarm of e is its reminder at Microsoft, the first, and
// when it goes off; -1 for none.
func (z *zones) alerting(e ical.Entry) (at int, when time.Time) {
	for i, a := range e.Alarms {
		if when, ok := z.alerts(e, a); ok {
			return i, when
		}
	}
	return -1, time.Time{}
}

func (z *zones) writeAlert(e ical.Entry) (restsync.Props, error) {
	at, when := z.alerting(e)
	if at < 0 {
		return restsync.Props{"isReminderOn": false}, nil
	}
	clock, err := z.clock(ical.At(when))
	return restsync.Props{"isReminderOn": true, "reminderDateTime": clock}, err
}

func (z *zones) readAlert(e *ical.Entry, r task) error {
	if !r.IsReminderOn || r.Reminder == nil {
		silence(e, func(a ical.Alarm) bool {
			_, ok := z.alerts(*e, a)
			return ok
		})
		return nil
	}
	when, err := z.instant(*r.Reminder)
	if err != nil {
		return err
	}
	at, _ := z.alerting(*e)
	remind(e, at, when.UTC(), ical.Span{})
	return nil
}
