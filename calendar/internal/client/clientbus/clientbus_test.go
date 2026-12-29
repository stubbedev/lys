package clientbus

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

const known = 7

type host struct {
	mu    sync.Mutex
	err   error
	asked []string
}

func (h *host) say(format string, args ...any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.asked = append(h.asked, fmt.Sprintf(format, args...))
}

func (h *host) look(k calendarapi.Key) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.err == nil && k.Entry != known {
		return calendarapi.ErrNoSuchEntry
	}
	return h.err
}

func (h *host) Event(_ context.Context, k calendarapi.Key) (calendarapi.Details, error) {
	return calendarapi.Details{Key: k}, h.look(k)
}

func (h *host) Todo(_ context.Context, k calendarapi.Key) (calendarapi.Task, error) {
	return calendarapi.Task{Key: k}, h.look(k)
}

func (h *host) ShowDay(day calendarapi.Moment, token string) {
	h.say("day %s %d %s", day.Kind, day.Seconds, token)
}

func (h *host) ShowEvent(d calendarapi.Details, token string) {
	h.say("event %d %s", d.Key.Entry, token)
}

func (h *host) ShowTodo(t calendarapi.Task, token string) { h.say("todo %d %s", t.Key.Entry, token) }

func (h *host) Begin(d calendarapi.Draft, token string) {
	h.say("new %q %q %q %d %d %s", d.Words, d.Title, d.Link, d.Start.Seconds, len(d.People), token)
}

func (h *host) BeginTodo(d calendarapi.TodoDraft, token string) {
	h.say("new todo %q %q %s", d.Title, d.Link, token)
}

func TestTheWindowIsAskedOverTheBus(t *testing.T) {
	h := &host{}
	bus := dbustest.Start(t)
	release, err := Serve(bus.Conn(t), h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	app := calendarapi.NewApp(bus.Conn(t))
	ctx := t.Context()
	day := calendarapi.Moment{Kind: calendarapi.Day, Seconds: 86400}
	odd := calendarapi.Moment{Kind: "never"}
	for _, tc := range []struct {
		name string
		ask  func() error
		want string
		// fails is what a refusal is or says.
		fails   error
		says    string
		service error
	}{
		{name: "a day", ask: func() error { return app.OpenDay(ctx, day, "tok") }, want: "day day 86400 tok"},
		{name: "today", ask: func() error { return app.OpenDay(ctx, calendarapi.Moment{}, "") }, want: "day  0 "},
		{name: "a day there is none of", ask: func() error { return app.OpenDay(ctx, odd, "") }, says: "never"},
		{name: "an event", ask: func() error { return app.OpenEvent(ctx, calendarapi.Key{Entry: known}, "tok") }, want: "event 7 tok"},
		{name: "an event that is gone", ask: func() error { return app.OpenEvent(ctx, calendarapi.Key{Entry: 8}, "") }, fails: calendarapi.ErrNoSuchEntry},
		{name: "an event while the service is down", ask: func() error { return app.OpenEvent(ctx, calendarapi.Key{Entry: known}, "") }, service: errors.New("it is down"), says: "it is down"},
		{name: "a todo", ask: func() error { return app.OpenTodo(ctx, calendarapi.Key{Entry: known}, "tok") }, want: "todo 7 tok"},
		{name: "a todo that is gone", ask: func() error { return app.OpenTodo(ctx, calendarapi.Key{Entry: 8}, "") }, fails: calendarapi.ErrNoSuchEntry},
		{name: "a new event", ask: func() error {
			return app.NewEvent(ctx, calendarapi.Draft{Words: "Lunch", Start: day, People: []calendarapi.Person{{Address: "bea@example.org"}}}, "tok")
		}, want: `new "Lunch" "" "" 86400 1 tok`},
		{name: "a new event about a message", ask: func() error {
			return app.NewEvent(ctx, calendarapi.Draft{Title: "Lunch", Link: "lys:message/work/a@x"}, "tok")
		}, want: `new "" "Lunch" "lys:message/work/a@x" 0 0 tok`},
		{name: "a new event about a program", ask: func() error {
			return app.NewEvent(ctx, calendarapi.Draft{Title: "Lunch", Link: "file:///usr/bin/true"}, "")
		}, says: "file:///usr/bin/true"},
		{name: "a new todo", ask: func() error {
			return app.NewTodo(ctx, calendarapi.TodoDraft{Title: "Pay", Link: "lys:message/work/a@x"}, "tok")
		}, want: `new todo "Pay" "lys:message/work/a@x" tok`},
		{name: "a new todo about nothing", ask: func() error { return app.NewTodo(ctx, calendarapi.TodoDraft{Title: "Pay"}, "") }, want: `new todo "Pay" "" `},
		{name: "a new todo about a program", ask: func() error {
			return app.NewTodo(ctx, calendarapi.TodoDraft{Title: "Pay", Link: "file:///usr/bin/true"}, "")
		}, says: "file:///usr/bin/true"},
		{name: "a new todo of too many words", ask: func() error {
			return app.NewTodo(ctx, calendarapi.TodoDraft{Title: strings.Repeat("a", maxWords+1)}, "")
		}, says: "at most"},
		{name: "a new event at no time there is", ask: func() error { return app.NewEvent(ctx, calendarapi.Draft{End: odd}, "") }, says: "never"},
		{name: "a new event of too many words", ask: func() error {
			return app.NewEvent(ctx, calendarapi.Draft{Words: strings.Repeat("a", maxWords+1)}, "")
		}, says: "at most"},
		{name: "a new event of too many people", ask: func() error {
			return app.NewEvent(ctx, calendarapi.Draft{People: make([]calendarapi.Person, maxPeople+1)}, "")
		}, says: "at most"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h.mu.Lock()
			h.asked, h.err = nil, tc.service
			h.mu.Unlock()
			err := tc.ask()
			var want []string
			switch {
			case tc.want != "":
				want = []string{tc.want}
				if err != nil {
					t.Error(err)
				}
			case tc.fails != nil && !errors.Is(err, tc.fails), err == nil, !strings.Contains(err.Error(), tc.says):
				t.Errorf("got %v", err)
			}
			h.mu.Lock()
			defer h.mu.Unlock()
			if !slices.Equal(h.asked, want) {
				t.Errorf("the window was asked %q, want %q", h.asked, want)
			}
		})
	}
}
