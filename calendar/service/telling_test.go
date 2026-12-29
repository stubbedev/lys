package service_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
	"github.com/stubbedev/lys/lib/mediatype"
)

// toldBy is a calendar on a server that tells guests as teller has it.
func (w *world) toldBy(teller calendarapi.Teller) (calendarapi.CalendarID, *itemsynctest.Remote) {
	w.t.Helper()
	held := itemsynctest.NewRemote(false)
	s := &server{names: map[string]string{"/a": "Team"}, remotes: map[string]*itemsynctest.Remote{"/a": held}, teller: teller}
	if err := w.SetAccounts(w.t.Context(), w.account(s)); err != nil {
		w.t.Fatal(err)
	}
	w.pass(time.Second)
	all := check[[]calendarapi.Calendar](w.t)(w.Service.Calendars(w.t.Context()))
	at := slices.IndexFunc(all, func(c calendarapi.Calendar) bool { return c.Account == "work" })
	if all[at].Teller != teller {
		w.t.Fatalf("its guests are told by %q, want %q", all[at].Teller, teller)
	}
	return all[at].ID, held
}

// kept reports whether the one item of a server is kept from its people.
func (w *world) kept(held *itemsynctest.Remote) bool {
	w.t.Helper()
	w.pass(time.Minute)
	contents := held.Contents()
	if len(contents) != 1 {
		w.t.Fatalf("the server has %v", contents)
	}
	for _, c := range contents {
		file, err := ical.Read([]byte(c.Data), w.zone)
		if err != nil {
			w.t.Fatal(err)
		}
		return file.Entries()[0].Silent()
	}
	return false
}

func refused(t *testing.T, what string, err error, want bool) {
	t.Helper()
	if errors.Is(err, calendarapi.ErrTold) != want || err != nil && !want {
		t.Errorf("%s: %v, refused is to be %v", what, err, want)
	}
}

func TestNobodyIsToldOnlyWhereThatCanBe(t *testing.T) {
	for _, tc := range []struct {
		teller calendarapi.Teller
		// never is a server that tells guests from the first, and later one
		// that does once it was to.
		never, later bool
		// said are the letters of a change and a deletion.
		said, off string
	}{
		{calendarapi.Asked, false, false, "REQUEST plan bea@example.com", "CANCEL plan bea@example.com"},
		{calendarapi.ServerUnlessKept, false, true, "", ""},
		{calendarapi.Server, true, true, "", ""},
	} {
		t.Run(string(tc.teller), func(t *testing.T) {
			bubble(t, func(t *testing.T, w *world) {
				ctx := t.Context()
				in, held := w.toldBy(tc.teller)
				plan := w.event("plan", 3, 9, with("bea"))
				_, err := w.AddEvent(ctx, in, plan, false)
				refused(t, "a new event", err, tc.never)
				if tc.never {
					alone := check[calendarapi.Changed](t)(w.AddEvent(ctx, in, w.event("plan", 3, 9), false))
					_, err = w.ChangeEvent(ctx, alone.Key, ical.All, w.details(alone.Key).Event, plan, false)
					refused(t, "a first guest", err, true)
					check[calendarapi.Changed](t)(w.ChangeEvent(ctx, alone.Key, ical.All, w.details(alone.Key).Event, plan, true))
				} else {
					w.want("nobody is told of it", w.told(), "")
					if tc.teller != calendarapi.Asked && !w.kept(held) {
						t.Error("the server tells its guests")
					}
				}
				k := check[[]calendarapi.Occurrence](t)(w.Occurrences(ctx, w.at(1, 0, 0), w.at(9, 0, 0)))[0].Key
				change := func(place string, tell bool) (calendarapi.Changed, error) {
					from := w.details(k).Event
					to := from
					to.Location = place
					return w.ChangeEvent(ctx, k, ical.All, from, to, tell)
				}
				if d := w.details(k); d.Told != tc.never {
					t.Errorf("before anybody was told it says %v", d.Told)
				}
				_, err = change("Noma", false)
				refused(t, "a change", err, tc.never)
				if tc.teller == calendarapi.ServerUnlessKept && !w.kept(held) {
					t.Error("the server tells its guests of the change")
				}
				w.pass(time.Minute)
				w.told()

				check[calendarapi.Changed](t)(change("Barr", true))
				if w.kept(held) {
					t.Error("the server keeps from its guests what they are to be told")
				}
				w.want("told of a change", w.told(), tc.said)
				if d := w.details(k); d.Told != tc.later {
					t.Errorf("once they were told it says %v", d.Told)
				}
				_, err = change("Alo", false)
				refused(t, "a change after that", err, tc.later)
				w.pass(time.Minute)
				w.want("nobody is told of a change", w.told(), "")
				if w.kept(held) {
					t.Error("the server calls it off for its guests")
				}
				if tc.later {
					_, err = w.DeleteEvent(ctx, k, ical.All, false)
					refused(t, "deleting it", err, true)
				}
				check[calendarapi.Token](t)(w.DeleteEvent(ctx, k, ical.All, true))
				w.pass(time.Minute)
				w.want("deleted", w.told(), tc.off)
			})
		})
	}
}

// What a server told guests of is told again as it was, and newer than that.
func TestUndoingWhatAServerToldIsNewer(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		in, held := w.toldBy(calendarapi.Server)
		added := check[calendarapi.Changed](t)(w.AddEvent(t.Context(), in, w.event("plan", 3, 9, with("bea")), true))
		sequence := func() int {
			w.pass(time.Minute)
			for _, c := range held.Contents() {
				return check[*ical.Calendar](t)(ical.Read([]byte(c.Data), w.zone)).Entries()[0].Sequence
			}
			t.Fatal("the server has nothing")
			return 0
		}
		from := w.details(added.Key).Event
		to := from
		to.Start, to.End = calendarapi.At(w.at(4, 9, 0)), calendarapi.At(w.at(4, 10, 0))
		changed := check[calendarapi.Changed](t)(w.ChangeEvent(t.Context(), added.Key, ical.All, from, to, true))
		moved := sequence()
		check[calendarapi.Token](t)(w.Undo(t.Context(), changed.Undo))
		if back := sequence(); back <= moved {
			t.Errorf("brought back it is the version %d, after %d", back, moved)
		}
		w.want("sent beside the server", w.told(), "")
	})
}

func TestAnOrganizerHearsOnce(t *testing.T) {
	const yes, no = "REPLYACCEPTED theirs ann@example.com", "REPLYDECLINED theirs ann@example.com"
	for _, tc := range []struct {
		teller calendarapi.Teller
		// server is an invitation that came through the server.
		server bool
		// answer and off are the letters of an answer and of a deletion, and
		// told a server that tells of the deletion whatever is asked.
		answer, off string
		told        bool
	}{
		{calendarapi.Asked, false, yes, no, false},
		{calendarapi.ServerUnlessKept, false, "", "", true},
		{calendarapi.ServerUnlessKept, true, "", "", true},
		{calendarapi.Server, false, yes, no, false},
		{calendarapi.Server, true, "", no, false},
	} {
		name := string(tc.teller)
		if tc.server {
			name += ", through the server"
		}
		t.Run(name, func(t *testing.T) {
			bubble(t, func(t *testing.T, w *world) {
				ctx := t.Context()
				in, held := w.toldBy(tc.teller)
				own, message := w.invitation("theirs", 1, 5, 10, "me", "bea")
				var k calendarapi.Key
				if tc.server {
					held.Put("i", itemsync.Content{Type: mediatype.Calendar, Data: string(own.Encode())})
					if err := w.Sync(ctx); err != nil {
						t.Fatal(err)
					}
					w.pass(time.Minute)
					k = check[[]calendarapi.Occurrence](t)(w.Unanswered(ctx))[0].Key
					check[calendarapi.Changed](t)(w.Answer(ctx, k, ical.All, ical.Accepted, ""))
				} else {
					k = check[calendarapi.Changed](t)(w.AnswerMessage(ctx, message, in, ical.Accepted, "")).Key
				}
				w.pass(time.Minute)
				w.want("the answer", w.told(), tc.answer)
				if d := w.details(k); d.Told != tc.told {
					t.Errorf("it says %v", d.Told)
				}
				back, err := w.DeleteEvent(ctx, k, ical.All, false)
				refused(t, "deleting it quietly", err, tc.told)
				if err == nil {
					check[calendarapi.Token](t)(w.Undo(ctx, back))
					k = check[[]calendarapi.Occurrence](t)(w.Occurrences(ctx, w.at(1, 0, 0), w.at(9, 0, 0)))[0].Key
				}
				w.pass(time.Minute)
				w.want("deleted quietly", w.told(), "")
				check[calendarapi.Token](t)(w.DeleteEvent(ctx, k, ical.All, true))
				w.pass(time.Minute)
				w.want("deleted", w.told(), tc.off)
			})
		})
	}
}

// Guests are not written to about what is brought from elsewhere.
func TestWhatIsBroughtToAServerIsKeptFromItsGuests(t *testing.T) {
	for _, teller := range []calendarapi.Teller{calendarapi.ServerUnlessKept, calendarapi.Server} {
		for name, bring := range map[string]func(*testing.T, *world, calendarapi.CalendarID){
			"moved": func(t *testing.T, w *world, in calendarapi.CalendarID) {
				added := check[calendarapi.Changed](t)(w.AddEvent(t.Context(), "", w.event("plan", 3, 9, with("bea")), false))
				check[calendarapi.Changed](t)(w.MoveEntry(t.Context(), added.Key, in))
			},
			"imported": func(t *testing.T, w *world, in calendarapi.CalendarID) {
				file := strings.ReplaceAll("BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:x\nBEGIN:VEVENT\nUID:u\nDTSTAMP:20000101T000000Z\nDTSTART:20000103T090000Z\n"+
					"ORGANIZER:mailto:me@example.com\nATTENDEE:mailto:bea@example.com\nEND:VEVENT\nEND:VCALENDAR\n", "\n", "\r\n")
				check[calendarapi.Imported](t)(w.Import(t.Context(), in, []byte(file)))
			},
		} {
			t.Run(name+" "+string(teller), func(t *testing.T) {
				bubble(t, func(t *testing.T, w *world) {
					in, held := w.toldBy(teller)
					bring(t, w, in)
					if !w.kept(held) {
						t.Error("the server tells its guests")
					}
				})
			})
		}
	}
}
