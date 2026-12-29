package msgraph_test

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/dav/davtest"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/msgraph"
	"github.com/stubbedev/lys/lib/msgraph/graphtest"
)

// today is when the tests are.
var today = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func berlin(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// token is an access token that does not end.
type token string

func (t token) Access(context.Context) (string, error) { return string(t), nil }

func (t token) Refresh(context.Context) (string, error) { return string(t), nil }

// client talks to s, signed in, at the time now tells.
func client(t *testing.T, s *graphtest.Server, now func() time.Time) *msgraph.Client {
	t.Helper()
	http, err := dav.New(dav.Config{URL: s.Root(), HTTP: s.Client(), Auth: &dav.Bearer{Tokens: token("t")}, Limits: dav.DefaultLimits})
	if err != nil {
		t.Fatal(err)
	}
	c, err := msgraph.New(msgraph.Config{HTTP: http, Root: s.Root(), Reader: berlin(t), Now: now})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func always() time.Time { return today }

// kind is a kind of collection, and how Fields are an item of it.
type kind struct {
	name string
	// open makes a collection, and what syncs it.
	open func(*testing.T, *graphtest.Server) (itemsync.Partial, *graphtest.Folder)
	// title and note are the properties the fields are in, and text how
	// the note is there.
	title, note string
	text        func(string) any
	// more is what an item of the kind has to have besides.
	more graphtest.Props
	// before and after are the content around the lines for the fields.
	contentType, before, after string
	uid, titleLine, noteLine   string
}

func asBody(text string) any { return graphtest.Props{"contentType": "text", "content": text} }

func calendarKind(name string, main bool) kind {
	return kind{
		name: name, title: "subject", note: "body", text: asBody,
		open: func(t *testing.T, s *graphtest.Server) (itemsync.Partial, *graphtest.Folder) {
			held := s.AddCalendar("work=", main)
			return client(t, s, always).Calendar(msgraph.Collection{ID: "work=", Default: main, Owner: graphtest.Owner}), held
		},
		more: graphtest.Props{
			"start": graphtest.Props{"dateTime": "2026-12-03T10:00:00", "timeZone": "W. Europe Standard Time"},
			"end":   graphtest.Props{"dateTime": "2026-12-03T11:00:00", "timeZone": "W. Europe Standard Time"},
		},
		contentType: mediatype.Calendar,
		before:      "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:test\r\nBEGIN:VEVENT\r\nDTSTAMP:20260101T000000Z\r\nDTSTART:20261203T090000Z\r\nDTEND:20261203T100000Z\r\n",
		after:       "END:VEVENT\r\nEND:VCALENDAR\r\n",
		uid:         "UID:", titleLine: "SUMMARY:", noteLine: "DESCRIPTION:",
	}
}

func contactKind(name, folder string) kind {
	return kind{
		name: name, title: "displayName", note: "personalNotes", text: func(s string) any { return s },
		open: func(t *testing.T, s *graphtest.Server) (itemsync.Partial, *graphtest.Folder) {
			held := s.AddContactFolder(folder)
			return client(t, s, always).ContactFolder(msgraph.Collection{ID: folder}), held
		},
		contentType: mediatype.VCard, before: "BEGIN:VCARD\r\nVERSION:3.0\r\n", after: "END:VCARD\r\n",
		uid: "UID:", titleLine: "FN:", noteLine: "NOTE:",
	}
}

var kinds = []kind{
	calendarKind("the user's calendar", true),
	calendarKind("another calendar", false),
	{
		name: "a task list", title: "title", note: "body", text: asBody,
		open: func(t *testing.T, s *graphtest.Server) (itemsync.Partial, *graphtest.Folder) {
			held := s.AddTaskList("chores")
			return client(t, s, always).TaskList(msgraph.Collection{ID: "chores"}), held
		},
		contentType: mediatype.Calendar,
		before:      "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:test\r\nBEGIN:VTODO\r\nDTSTAMP:20260101T000000Z\r\n",
		after:       "END:VTODO\r\nEND:VCALENDAR\r\n",
		uid:         "UID:", titleLine: "SUMMARY:", noteLine: "DESCRIPTION:",
	},
	contactKind("a folder of contacts", "friends"),
	contactKind("the contacts in no folder", ""),
}

func (k kind) content(f itemsynctest.Fields) itemsync.Content {
	text := k.before + k.uid + f[itemsynctest.UID] + "\r\n" + k.titleLine + f[itemsynctest.Title] + "\r\n"
	if f[itemsynctest.Note] != "" {
		text += k.noteLine + f[itemsynctest.Note] + "\r\n"
	}
	return itemsync.Content{Type: k.contentType, Data: text + k.after}
}

func (k kind) fields(c itemsync.Content) itemsynctest.Fields {
	out := itemsynctest.Fields{itemsynctest.Title: "", itemsynctest.Note: ""}
	for line := range strings.Lines(c.Data) {
		for prefix, name := range map[string]string{k.uid: itemsynctest.UID, k.titleLine: itemsynctest.Title, k.noteLine: itemsynctest.Note} {
			if value, ok := strings.CutPrefix(line, prefix); ok {
				out[name] = strings.TrimRight(value, "\r\n")
			}
		}
	}
	return out
}

// other is another client of a folder.
type other struct {
	*graphtest.Folder

	kind kind
}

func (o other) Contents() map[string]itemsync.Content {
	out := map[string]itemsync.Content{}
	for id, p := range o.Items() {
		f := itemsynctest.Fields{itemsynctest.Title: "", itemsynctest.Note: ""}
		if title, ok := p[o.kind.title].(string); ok {
			f[itemsynctest.Title] = title
		}
		switch note := p[o.kind.note].(type) {
		case string:
			f[itemsynctest.Note] = note
		case map[string]any:
			f[itemsynctest.Note], _ = note["content"].(string)
		}
		out[id] = f.Content()
	}
	return out
}

func (o other) Put(id string, c itemsync.Content) {
	f := itemsynctest.ParseFields(c)
	props := graphtest.Props{o.kind.title: f[itemsynctest.Title], o.kind.note: o.kind.text(f[itemsynctest.Note])}
	maps.Copy(props, o.kind.more)
	o.Folder.Put(id, props)
}

func (o other) Remove(id string) { o.Delete(id) }

// world is a server and what syncs with it.
func (k kind) world(t *testing.T, s *graphtest.Server) itemsynctest.World {
	t.Helper()
	r, held := k.open(t, s)
	return itemsynctest.World{
		Store: itemsynctest.NewStore(), Remote: itemsynctest.Translated{Remote: r, To: k.content, From: k.fields}, Server: other{held, k},
		Restarted: s.ForgetTokens, Nameless: true,
	}
}

func TestNoChangeIsLostWhateverIsSynced(t *testing.T) {
	for _, k := range kinds {
		for name, b := range map[string]graphtest.Behaviour{
			"": {}, ", in pages": {Page: 1}, ", minding the version": {HeedsIfMatch: true},
		} {
			t.Run(k.name+name, func(t *testing.T) {
				itemsynctest.OneOrderOfEach(t, func() itemsynctest.World { return k.world(t, graphtest.Start(t, b)) })
			})
		}
	}
}

// A link in an answer is followed with the user's token, so it is not followed
// to anywhere.
func TestALinkToAnotherServerIsNotFollowed(t *testing.T) {
	for _, k := range kinds {
		t.Run(k.name, func(t *testing.T) {
			other := graphtest.Start(t, graphtest.Behaviour{})
			k.open(t, other)
			r, held := k.open(t, graphtest.Start(t, graphtest.Behaviour{Page: 1, Astray: other.Root()}))
			for _, id := range []string{"a", "b"} {
				props := graphtest.Props{k.title: id}
				maps.Copy(props, k.more)
				held.Put(id, props)
			}
			first, err := r.Changes(t.Context(), "")
			if err == nil {
				_, err = r.Changes(t.Context(), first.Next)
			}
			if _, ok := errors.AsType[*dav.OriginError](err); !ok {
				t.Errorf("a link to another server: %v", err)
			}
			if asked := other.Requests(); len(asked) != 0 {
				t.Errorf("the other server was asked %q", asked)
			}
		})
	}
}

func TestAnAnswerThatIsLostSendsNothingTwice(t *testing.T) {
	methods := []string{itemsynctest.Creation: http.MethodPost, itemsynctest.Replacement: http.MethodPatch, itemsynctest.Deletion: http.MethodDelete}
	for _, k := range kinds {
		t.Run(k.name, func(t *testing.T) {
			itemsynctest.LostAnswers(t, func(t *testing.T) (itemsynctest.World, func(itemsynctest.Write, bool)) {
				s := graphtest.Start(t, graphtest.Behaviour{})
				return k.world(t, s), func(on itemsynctest.Write, done bool) {
					s.Decide(davtest.Once(func(r *http.Request) bool {
						return r.Method == methods[on] && !strings.HasSuffix(r.URL.Path, "$batch")
					}, davtest.Fate{Lose: done, Drop: !done}))
				}
			})
		})
	}
}

func TestWhatTheServerSaysTellsWhetherToTryAgain(t *testing.T) {
	for _, k := range kinds {
		t.Run(k.name, func(t *testing.T) {
			s := graphtest.Start(t, graphtest.Behaviour{})
			r, held := k.open(t, s)
			c := k.content(itemsynctest.Fields{itemsynctest.UID: "u", itemsynctest.Title: "a"})
			made, err := r.Create(t.Context(), "one", c)
			if err != nil {
				t.Fatal(err)
			}
			if made.Content != c {
				t.Errorf("what was made came back as\n%s\nwant\n%s", made.Data, c.Data)
			}
			at := itemsync.Stamp{Ref: made.Ref, ETag: made.ETag}
			held.Put(string(made.Ref), graphtest.Props{k.title: "b"})
			changed := k.content(itemsynctest.Fields{itemsynctest.UID: "u", itemsynctest.Title: "c"})
			if _, err := r.Replace(t.Context(), at, changed); !errors.Is(err, itemsync.ErrConflict) {
				t.Errorf("written over another version: %v", err)
			}
			if err := r.Delete(t.Context(), at); !errors.Is(err, itemsync.ErrConflict) {
				t.Errorf("another version deleted: %v", err)
			}
			found, err := r.Find(t.Context(), "one")
			if err != nil || found == nil || found.Ref != made.Ref {
				t.Fatalf("looked for one: %+v, %v", found, err)
			}
			if none, err := r.Find(t.Context(), "two"); none != nil || err != nil {
				t.Errorf("looked for two: %+v, %v", none, err)
			}
			at.ETag = found.ETag
			held.SetReadOnly(true)
			if _, err := r.Replace(t.Context(), at, changed); !errors.Is(err, itemsync.ErrRefused) {
				t.Errorf("written to a collection of another: %v", err)
			}
			held.SetReadOnly(false)
			if err := r.Delete(t.Context(), at); err != nil {
				t.Fatal(err)
			}
			if err := r.Delete(t.Context(), at); !errors.Is(err, itemsync.ErrGone) {
				t.Errorf("deleted twice: %v", err)
			}
			if items, err := r.Fetch(t.Context(), []itemsync.Ref{at.Ref}); err != nil || len(items) != 0 {
				t.Errorf("fetched what is gone: %v, %v", items, err)
			}
			for code, refused := range map[int]bool{400: true, 403: true, 401: false, 429: false, 500: false, 503: false} {
				for _, wait := range []time.Duration{0, 7 * time.Second} {
					s.Decide(func(*http.Request) davtest.Fate {
						return davtest.Fate{Status: code, Header: http.Header{"Retry-After": {strconv.Itoa(int(wait.Seconds()))}}}
					})
					_, err := r.Create(t.Context(), "c", c)
					if errors.Is(err, itemsync.ErrRefused) != (refused && wait == 0) {
						t.Errorf("%d with a wait of %v: %v", code, wait, err)
					}
					if asked, ok := errors.AsType[itemsync.RetryAfter](err); !ok || asked.RetryAfter() != wait {
						t.Errorf("%d does not say to wait %v: %v", code, wait, err)
					}
				}
			}
			s.Decide(func(*http.Request) davtest.Fate { return davtest.Fate{Status: http.StatusNotFound} })
			if _, err := r.Create(t.Context(), "d", c); !errors.Is(err, itemsync.ErrRefused) {
				t.Errorf("made in a collection that is gone: %v", err)
			}
		})
	}
}
