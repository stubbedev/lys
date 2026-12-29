package source_test

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/service"
	"github.com/stubbedev/lys/calendar/source"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/dav/davtest"
	"github.com/stubbedev/lys/lib/gtasks"
	"github.com/stubbedev/lys/lib/gtasks/gtaskstest"
	"github.com/stubbedev/lys/lib/msgraph"
	"github.com/stubbedev/lys/lib/msgraph/graphtest"
)

func login(t *testing.T, front *davtest.Front, root *url.URL) *dav.Client {
	t.Helper()
	http, err := dav.New(dav.Config{URL: root, HTTP: front.Client(), Limits: dav.DefaultLimits})
	if err != nil {
		t.Fatal(err)
	}
	return http
}

// graph is a Microsoft account, whose client fails with missing.
func graph(t *testing.T, fill func(*graphtest.Server)) (s *graphtest.Server, client func(missing *error) func() (*msgraph.Client, error)) {
	t.Helper()
	s = graphtest.Start(t, graphtest.Behaviour{})
	fill(s)
	http := login(t, &s.Front, s.Root())
	return s, func(missing *error) func() (*msgraph.Client, error) {
		return func() (*msgraph.Client, error) {
			c, err := msgraph.New(msgraph.Config{HTTP: http, Root: s.Root(), Reader: time.UTC, Now: time.Now})
			return c, errors.Join(err, *missing)
		}
	}
}

func TestTheCollectionsOfAProviderAreCalendars(t *testing.T) {
	events, todos := calendarapi.Holds{Events: true}, calendarapi.Holds{Todos: true}
	for name, tt := range map[string]struct {
		of        func(t *testing.T, missing *error) service.Server
		holds     calendarapi.Holds
		tint      string
		schedules bool
	}{
		"Google's task lists": {func(t *testing.T, missing *error) service.Server {
			s := gtaskstest.Start(t, gtaskstest.Behaviour{})
			s.Add("a b")
			http := login(t, &s.Front, s.Root())
			return source.NewGoogleTasks(s.Root(), func() (*gtasks.Client, error) {
				return gtasks.New(gtasks.Config{HTTP: http, Root: s.Root(), Reader: time.UTC, Now: time.Now}), *missing
			})
		}, todos, "", false},
		"Microsoft's task lists": {func(t *testing.T, missing *error) service.Server {
			s, client := graph(t, func(s *graphtest.Server) { s.AddTaskList("a b") })
			return source.NewMicrosoftTasks(s.Root(), client(missing))
		}, todos, "", false},
		"Microsoft's calendars": {func(t *testing.T, missing *error) service.Server {
			s, client := graph(t, func(s *graphtest.Server) { s.AddCalendar("a b", true) })
			return source.NewMicrosoftCalendars(s.Root(), client(missing))
		}, events, "#0a64c8", true},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			var missing error
			on := tt.of(t, &missing)
			names := func() (out []string) {
				t.Helper()
				all, err := on.Collections(ctx)
				if err != nil {
					t.Fatal(err)
				}
				for _, c := range all {
					if c.Holds != tt.holds || c.Color != "" || c.Tint != tt.tint || !on.Has(c.Place) {
						t.Errorf("it is %+v", c)
					}
					out = append(out, c.Name)
				}
				slices.Sort(out)
				return out
			}
			if got := names(); !slices.Equal(got, []string{"a b"}) || on.Takes() != tt.holds {
				t.Fatalf("there are %q, of %+v", got, on.Takes())
			}
			if on.Has("https://calendars.example/lists/x") {
				t.Error("it has a place of another server")
			}
			if does, err := on.Schedules(ctx); err != nil || does != tt.schedules {
				t.Errorf("it writes to the guests: %v, %v", does, err)
			}
			if _, err := on.Busy(ctx, nil); !errors.Is(err, source.ErrNoAnswer) {
				t.Errorf("who is busy: %v", err)
			}
			made, err := on.Make(ctx, "New", "", tt.holds)
			if err != nil || made.Name != "New" || !on.Has(made.Place) {
				t.Fatalf("it made %+v, %v", made, err)
			}
			if _, err := on.Remote(made.Place).Changes(ctx, ""); err != nil {
				t.Errorf("read %q: %v", made.Place, err)
			}
			if err := on.Restyle(ctx, made.Place, "Home", "#ffffff"); err != nil {
				t.Fatal(err)
			}
			if got := names(); !slices.Equal(got, []string{"Home", "a b"}) {
				t.Errorf("renamed they are %q", got)
			}
			for range 2 {
				if err := on.Remove(ctx, made.Place); err != nil {
					t.Errorf("removed: %v", err)
				}
			}
			if got := names(); !slices.Equal(got, []string{"a b"}) {
				t.Errorf("left are %q", got)
			}

			missing = errors.New("no zone")
			for what, do := range map[string]func(context.Context) error{
				"read":   func(ctx context.Context) error { _, err := on.Remote(made.Place).Changes(ctx, ""); return err },
				"list":   func(ctx context.Context) error { _, err := on.Collections(ctx); return err },
				"make":   func(ctx context.Context) error { _, err := on.Make(ctx, "x", "", tt.holds); return err },
				"rename": func(ctx context.Context) error { return on.Restyle(ctx, made.Place, "x", "") },
				"remove": func(ctx context.Context) error { return on.Remove(ctx, made.Place) },
			} {
				if err := do(ctx); !errors.Is(err, missing) {
					t.Errorf("%s without a client: %v", what, err)
				}
			}
		})
	}
}

// Whose a calendar is decides how it is synced, and is asked for one that was
// not listed since the start.
func TestACalendarOfMicrosoftIsReadBeforeTheyAreListed(t *testing.T) {
	var none error
	s, client := graph(t, func(s *graphtest.Server) { s.AddCalendar("work", true) })
	place := s.Root().JoinPath("me", "calendars", "work").String()
	r := source.NewMicrosoftCalendars(s.Root(), client(&none)).Remote(place)
	for range 2 {
		if _, err := r.Changes(t.Context(), ""); err != nil {
			t.Fatal(err)
		}
	}
	asked := s.Requests()
	if n := len(slices.DeleteFunc(slices.Clone(asked), func(r string) bool { return r != "GET /v1.0/me/calendars/work" })); n != 1 {
		t.Errorf("it was looked for %d times in %q", n, asked)
	}
	if !slices.Contains(asked, "GET /v1.0/me/calendarView/delta") {
		t.Errorf("its changes were not followed: %q", asked)
	}
}
