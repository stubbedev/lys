package ical

import (
	"errors"
	"strings"
	"testing"
	"time"
)

const undated = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VTODO\r\nUID:u\r\nSUMMARY:milk\r\nRELATED-TO;RELTYPE=SIBLING:s\r\nRELATED-TO:p\r\nX-KEEP:1\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"

func undatedTodo(t *testing.T) (*Calendar, Entry) {
	t.Helper()
	c, err := Read([]byte(undated), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	return c, c.Todos()[0]
}

func TestATodoOfNoTimeIsChanged(t *testing.T) {
	at := time.Date(2026, 6, 1, 9, 0, 0, 0, location(t, "Europe/Copenhagen"))
	for name, tt := range map[string]struct {
		change      func(*Entry)
		has, hasNot []string
	}{
		"renamed":      {func(e *Entry) { e.Summary = "oat milk" }, []string{"SUMMARY:oat milk", "RELATED-TO:p", "X-KEEP:1"}, []string{"DTSTART", "DUE"}},
		"due":          {func(e *Entry) { e.End = At(at) }, []string{"DUE;TZID=Europe/Copenhagen:20260601T090000", "TZID:Europe/Copenhagen"}, []string{"DTSTART;"}},
		"planned":      {func(e *Entry) { e.Start, e.End = DayOf(at), DayOf(at.AddDate(0, 0, 1)) }, []string{"DTSTART;VALUE=DATE:20260601", "DUE;VALUE=DATE:20260602"}, nil},
		"a parent":     {func(e *Entry) { e.Parent = "q" }, []string{"RELATED-TO;RELTYPE=PARENT:q", "RELATED-TO;RELTYPE=SIBLING:s"}, []string{"RELATED-TO:p"}},
		"no parent":    {func(e *Entry) { e.Parent = "" }, []string{"RELATED-TO;RELTYPE=SIBLING:s"}, []string{"RELATED-TO:p"}},
		"put in order": {func(e *Entry) { e.Order = 7 }, []string{"X-APPLE-SORT-ORDER:7"}, nil},
	} {
		c, e := undatedTodo(t)
		tt.change(&e)
		edited, err := c.Change(Edit{UID: "u", Now: at}, e)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		text := string(edited.Calendar.Encode())
		for _, want := range tt.has {
			if !strings.Contains(text, want+"\r\n") {
				t.Errorf("%s: no %s in\n%s", name, want, text)
			}
		}
		for _, not := range tt.hasNot {
			if strings.Contains(text, not) {
				t.Errorf("%s: %s in\n%s", name, not, text)
			}
		}
	}
}

func TestATodoLosesItsTime(t *testing.T) {
	c, e := undatedTodo(t)
	e.End = At(time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC))
	due, err := c.Change(Edit{UID: "u"}, e)
	if err != nil {
		t.Fatal(err)
	}
	e = due.Calendar.Todos()[0]
	id := e.End
	e.End = Moment{}
	bare, err := due.Calendar.Change(Edit{UID: "u", ID: id}, e)
	if err != nil {
		t.Fatal(err)
	}
	if got := bare.Calendar.Todos()[0]; !got.End.IsZero() || !got.Start.IsZero() || got.Summary != "milk" {
		t.Errorf("without its time it is %+v", got)
	}
}

func TestATodoIsDueOnTheDayItIsMovedTo(t *testing.T) {
	day := func(n int) Moment { return DayOf(time.Date(2026, 6, n, 0, 0, 0, 0, time.UTC)) }
	for name, was := range map[string]Moment{"a day": day(1), "a time": At(time.Date(2026, 6, 1, 0, 30, 0, 0, location(t, "Europe/Copenhagen")))} {
		c, e := undatedTodo(t)
		e.End = was
		due, err := c.Change(Edit{UID: "u"}, e)
		if err != nil {
			t.Fatal(err)
		}
		e = due.Calendar.Todos()[0]
		e.End = day(5)
		moved, err := due.Calendar.Change(Edit{UID: "u", ID: was}, e)
		if err != nil {
			t.Fatal(err)
		}
		if got := moved.Calendar.Todos()[0].End; !got.Equal(day(5)) {
			t.Errorf("%s is moved to %v, want %v", name, got, day(5))
		}
	}
}

func TestATodoOfNoTimeIsDeleted(t *testing.T) {
	c, _ := undatedTodo(t)
	if edited, err := c.Delete(Edit{UID: "u"}); err != nil || edited.Calendar != nil {
		t.Errorf("deleted: %+v, %v; want nothing left", edited, err)
	}
	if _, err := c.Delete(Edit{UID: "u", ID: DayOf(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC))}); !errors.Is(err, ErrNoOccurrence) {
		t.Errorf("a time it does not have: %v, want ErrNoOccurrence", err)
	}
}
