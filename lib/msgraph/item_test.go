package msgraph_test

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/msgraph"
	"github.com/stubbedev/lys/lib/msgraph/graphtest"
	"github.com/stubbedev/lys/lib/vcard"
)

func vtodo(lines ...string) itemsync.Content {
	return file("BEGIN:VTODO\nUID:u1\nDTSTAMP:20260101T000000Z\n" + strings.Join(lines, "\n") + "\nEND:VTODO")
}

// step is a change of an item by another client, and what the item is then.
type step struct {
	put  graphtest.Props
	want itemsync.Content
}

// synced makes c, checks what the server has of it, and has it follow each
// step.
func synced(t *testing.T, r itemsync.Partial, held *graphtest.Folder, rules itemsync.Rules, c itemsync.Content, want string, steps ...step) {
	t.Helper()
	made, err := r.Create(t.Context(), "one", c)
	if err != nil {
		t.Fatal(err)
	}
	if made.Content != c {
		t.Fatalf("what was made came back as\n%s\nwant\n%s", made.Data, c.Data)
	}
	has(t, held.Items()[string(made.Ref)], want)
	now := made.Content
	for _, s := range steps {
		held.Put(string(made.Ref), s.put)
		now = fetched(t, r, made.Ref, now).Content
		if !rules.Same(now, s.want) {
			t.Fatalf("after %v it is\n%s\nwant\n%s", s.put, now.Data, s.want.Data)
		}
	}
}

func TestATaskSaysTheSameOnBothSides(t *testing.T) {
	alarm := func(trigger string) string {
		return "BEGIN:VALARM\nACTION:DISPLAY\nDESCRIPTION:x\nTRIGGER" + trigger + "\nEND:VALARM"
	}
	at := func(clock string) graphtest.Props { return graphtest.Props{"dateTime": clock, "timeZone": "UTC"} }
	for _, tc := range []struct {
		name  string
		todo  itemsync.Content
		held  string
		steps []step
	}{
		{
			"what Microsoft has no place for",
			vtodo("SUMMARY:Paint", "DESCRIPTION:Twice", "STATUS:NEEDS-ACTION", "PRIORITY:7", "CATEGORIES:Home", "X-OTHER:kept", "PERCENT-COMPLETE:30"),
			`{"title": "Paint", "body": {"contentType": "text", "content": "Twice"}, "status": "notStarted", "importance": "low", "categories": ["Home"], "isReminderOn": false}`,
			[]step{
				{graphtest.Props{"title": "Paint it"}, vtodo("SUMMARY:Paint it", "DESCRIPTION:Twice", "STATUS:NEEDS-ACTION", "PRIORITY:7", "CATEGORIES:Home", "X-OTHER:kept", "PERCENT-COMPLETE:30")},
				{graphtest.Props{"status": "waitingOnOthers", "importance": "high"}, vtodo("SUMMARY:Paint it", "DESCRIPTION:Twice", "STATUS:NEEDS-ACTION", "PRIORITY:1", "CATEGORIES:Home", "X-OTHER:kept", "PERCENT-COMPLETE:30")},
				{
					graphtest.Props{"status": "completed", "completedDateTime": at("2026-12-02T10:00:00.0000000")},
					vtodo("SUMMARY:Paint it", "DESCRIPTION:Twice", "STATUS:COMPLETED", "COMPLETED:20261202T100000Z", "PRIORITY:1", "CATEGORIES:Home", "X-OTHER:kept", "PERCENT-COMPLETE:100"),
				},
			},
		},
		{
			"a time it is due at, which Microsoft has the day of",
			vtodo("SUMMARY:x", "DTSTART;TZID=Europe/Berlin:20261201T080000", "DUE;TZID=Europe/Berlin:20261203T000500", alarm(":-PT10M")),
			`{"startDateTime": {"dateTime": "2026-12-01T00:00:00", "timeZone": "UTC"}, "dueDateTime": {"dateTime": "2026-12-03T00:00:00", "timeZone": "UTC"},
				"isReminderOn": true, "reminderDateTime": {"dateTime": "2026-12-01T06:50:00", "timeZone": "UTC"}}`,
			[]step{
				{graphtest.Props{"reminderDateTime": at("2026-12-03T06:00:00")}, vtodo("SUMMARY:x", "DTSTART;TZID=Europe/Berlin:20261201T080000", "DUE;TZID=Europe/Berlin:20261203T000500", alarm(";VALUE=DATE-TIME:20261203T060000Z"))},
				{graphtest.Props{"isReminderOn": false, "startDateTime": nil}, vtodo("SUMMARY:x", "DUE;TZID=Europe/Berlin:20261203T000500")},
				{graphtest.Props{"dueDateTime": at("2026-12-04T23:00:00.0000000")}, vtodo("SUMMARY:x", "DUE;VALUE=DATE:20261205")},
				{graphtest.Props{"dueDateTime": nil}, vtodo("SUMMARY:x")},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := graphtest.Start(t, graphtest.Behaviour{})
			held := s.AddTaskList("chores")
			synced(t, client(t, s, always).TaskList(msgraph.Collection{ID: "chores"}), held, ical.Rules{}, tc.todo, tc.held, tc.steps...)
		})
	}
	s := graphtest.Start(t, graphtest.Behaviour{})
	s.AddTaskList("chores")
	r := client(t, s, always).TaskList(msgraph.Collection{ID: "chores"})
	if _, err := r.Create(t.Context(), "one", file(vevent("DTSTART:20261203T100000Z"))); !errors.Is(err, itemsync.ErrRefused) {
		t.Errorf("an event was made: %v", err)
	}
}

func card(lines ...string) itemsync.Content {
	text := "BEGIN:VCARD\nVERSION:3.0\nUID:u1\n" + strings.Join(lines, "\n") + "\nEND:VCARD\n"
	return itemsync.Content{Type: mediatype.VCard, Data: strings.ReplaceAll(text, "\n", "\r\n")}
}

func TestAContactSaysTheSameOnBothSides(t *testing.T) {
	const name = "FN:Dr. Bo B. Berg\nN:Berg;Bo;B.;Dr.;"
	for _, tc := range []struct {
		name  string
		card  itemsync.Content
		held  string
		steps []step
	}{
		{
			"a name and a job",
			card(name, "NICKNAME:Bob,B", "ORG:Noma;Kitchen;Pastry", "TITLE:Chef", "NOTE:Left-handed", "CATEGORIES:Friends", "BDAY:1974-07-22", "X-OTHER:kept", "PHOTO;VALUE=uri:https://example.org/bo.png"),
			`{"displayName": "Dr. Bo B. Berg", "givenName": "Bo", "surname": "Berg", "middleName": "B.", "title": "Dr.", "generation": "", "nickName": "Bob, B",
				"companyName": "Noma", "department": "Kitchen, Pastry", "jobTitle": "Chef", "personalNotes": "Left-handed", "categories": ["Friends"], "birthday": "1974-07-22T00:00:00Z"}`,
			[]step{
				{
					graphtest.Props{"jobTitle": "Owner", "birthday": "1974-07-23T11:59:00Z"},
					card(name, "NICKNAME:Bob,B", "ORG:Noma;Kitchen;Pastry", "TITLE:Owner", "NOTE:Left-handed", "CATEGORIES:Friends", "BDAY:1974-07-23", "X-OTHER:kept", "PHOTO;VALUE=uri:https://example.org/bo.png"),
				},
			},
		},
		{
			"mail and numbers, each with what it is for",
			card(name, "item1.EMAIL;TYPE=INTERNET:bo@example.org", "item1.X-ABLabel:Boat", "EMAIL;TYPE=WORK:bo@noma.example", "TEL;TYPE=CELL:1", "TEL;TYPE=WORK:2", "TEL:3", "TEL;TYPE=WORK,FAX:4", "TEL;TYPE=CELL:5"),
			`{"emailAddresses": [{"address": "bo@example.org"}, {"address": "bo@noma.example"}], "mobilePhone": "1", "businessPhones": ["2"], "homePhones": ["3", "5"]}`,
			[]step{
				{
					graphtest.Props{"emailAddresses": []graphtest.Props{{"name": "Bo", "address": "bo@example.org"}, {"address": "b@example.net"}}, "businessPhones": []string{"2", "6"}},
					card(name, "item1.EMAIL;TYPE=INTERNET:bo@example.org", "item1.X-ABLabel:Boat", "EMAIL:b@example.net", "TEL;TYPE=CELL:1", "TEL;TYPE=WORK:2", "TEL:3", "TEL;TYPE=WORK,FAX:4", "TEL;TYPE=CELL:5", "TEL;TYPE=WORK:6"),
				},
				{
					graphtest.Props{"mobilePhone": nil, "homePhones": []string{"3"}},
					card(name, "item1.EMAIL;TYPE=INTERNET:bo@example.org", "item1.X-ABLabel:Boat", "EMAIL:b@example.net", "TEL;TYPE=WORK:2", "TEL:3", "TEL;TYPE=WORK,FAX:4", "TEL;TYPE=WORK:6"),
				},
			},
		},
		{
			"places and links",
			card(name, "ADR;TYPE=HOME:;;Refshalevej 96;Copenhagen;;1432;Denmark", "ADR;TYPE=WORK:Box 1;;Quay 1;Oslo;;0150;Norway", "URL;TYPE=WORK:https://noma.example", "URL:https://bo.example", "BDAY:--07-22"),
			`{"homeAddress": {"street": "Refshalevej 96", "city": "Copenhagen", "state": "", "postalCode": "1432", "countryOrRegion": "Denmark"},
				"otherAddress": {"street": "", "city": "", "state": "", "postalCode": "", "countryOrRegion": ""}, "businessHomePage": "https://noma.example"}`,
			[]step{
				{
					graphtest.Props{"businessAddress": graphtest.Props{"street": "Quay 2", "city": "Oslo", "postalCode": "0150", "countryOrRegion": "Norway"}, "homeAddress": graphtest.Props{}, "businessHomePage": nil},
					card(name, "ADR;TYPE=WORK:Box 1;;Quay 2;Oslo;;0150;Norway", "URL:https://bo.example", "BDAY:--07-22"),
				},
				{
					graphtest.Props{"otherAddress": graphtest.Props{"city": "Lund"}, "businessHomePage": "https://b.example"},
					card(name, "ADR;TYPE=WORK:Box 1;;Quay 2;Oslo;;0150;Norway", "ADR:;;;Lund;;;", "URL:https://bo.example", "URL;TYPE=WORK:https://b.example", "BDAY:--07-22"),
				},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := graphtest.Start(t, graphtest.Behaviour{})
			held := s.AddContactFolder("friends")
			synced(t, client(t, s, always).ContactFolder(msgraph.Collection{ID: "friends"}), held, vcard.Rules{}, tc.card, tc.held, tc.steps...)
		})
	}
	s := graphtest.Start(t, graphtest.Behaviour{})
	s.AddContactFolder("friends")
	if _, err := client(t, s, always).ContactFolder(msgraph.Collection{ID: "friends"}).Create(t.Context(), "one", card("FN:All", "X-ADDRESSBOOKSERVER-KIND:group")); !errors.Is(err, itemsync.ErrRefused) {
		t.Errorf("a group was made: %v", err)
	}
}

func TestATextReplacesFormattingOnlyWhereItChanged(t *testing.T) {
	const markup = `{"body": {"contentType": "html", "content": "<p>With <b>Bo</b></p>"}}`
	for _, k := range kinds {
		if k.note != "body" {
			continue
		}
		t.Run(k.name, func(t *testing.T) {
			r, held := k.open(t, graphtest.Start(t, graphtest.Behaviour{}))
			props := graphtest.Props{k.title: "Lunch", k.note: graphtest.Props{"contentType": "html", "content": "<p>With <b>Bo</b></p>"}}
			maps.Copy(props, k.more)
			held.Put("i", props)
			for _, tc := range []struct{ was, is, want string }{
				{"Lunch", "Dinner", markup},
				{"With Bo", "With Cy", `{"body": {"contentType": "text", "content": "With Cy"}}`},
			} {
				now := fetched(t, r, "i", itemsync.Content{})
				c := now.Content
				c.Data = strings.Replace(c.Data, tc.was, tc.is, 1)
				if _, err := r.Replace(t.Context(), itemsync.Stamp{Ref: now.Ref, ETag: now.ETag}, c); err != nil {
					t.Fatal(err)
				}
				has(t, held.Items()["i"], tc.want)
			}
		})
	}
}

func TestTheNamesBesideMailAddressesStay(t *testing.T) {
	s := graphtest.Start(t, graphtest.Behaviour{})
	held, r := s.AddContactFolder("friends"), client(t, s, always).ContactFolder(msgraph.Collection{ID: "friends"})
	held.Put("bo", graphtest.Props{"displayName": "Bo", "emailAddresses": []graphtest.Props{
		{"name": "Bo at home", "address": "bo@example.org"}, {"name": "Bo at work", "address": "bo@noma.example"},
	}})
	now := fetched(t, r, "bo", itemsync.Content{})
	c := now.Content
	c.Data = strings.Replace(c.Data, "bo@noma.example", "bo@geranium.example", 1)
	if _, err := r.Replace(t.Context(), itemsync.Stamp{Ref: now.Ref, ETag: now.ETag}, c); err != nil {
		t.Fatal(err)
	}
	has(t, held.Items()["bo"], `{"emailAddresses": [{"name": "Bo at home", "address": "bo@example.org"}, {"address": "bo@geranium.example"}]}`)
}

// Microsoft has one time of a todo that repeats here, and the next once that is
// done there.
func TestATodoThatRepeatsGoesOn(t *testing.T) {
	s := graphtest.Start(t, graphtest.Behaviour{})
	held, store := s.AddTaskList("chores"), itemsynctest.NewStore()
	e, err := itemsync.New(itemsync.Config{
		Store: store, Remote: client(t, s, always).TaskList(msgraph.Collection{ID: "chores"}), Rules: ical.Rules{}, Events: itemsynctest.Quiet{},
		NewID: itemsynctest.Counter("id"), Now: always, After: time.After, Retry: itemsynctest.Retry(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Create(t.Context(), vtodo("SUMMARY:Water", "DUE;VALUE=DATE:20261203", "RRULE:FREQ=WEEKLY")); err != nil {
		t.Fatal(err)
	}
	for _, due := range []string{"2026-12-03", "2026-12-10", "2026-12-17"} {
		itemsynctest.Sync(t, e)
		items := held.Items()
		if len(items) != 1 {
			t.Fatalf("there are %d tasks", len(items))
		}
		for id, task := range items {
			has(t, task, `{"status": "notStarted", "dueDateTime": {"dateTime": "`+due+`T00:00:00", "timeZone": "UTC"}}`)
			if task["recurrence"] != nil {
				t.Errorf("it was told how it repeats: %v", task["recurrence"])
			}
			held.Put(id, graphtest.Props{"status": "completed"})
		}
	}
}

func TestTheCollectionsOfAnAccount(t *testing.T) {
	s := graphtest.Start(t, graphtest.Behaviour{})
	s.AddCalendar("home", true)
	s.AddCalendar("work", false)
	s.AddTaskList("chores")
	s.AddContactFolder("")
	s.AddContactFolder("friends")
	c := client(t, s, always)
	home := msgraph.Collection{ID: "home", Name: "home", Color: "#0a64c8", Default: true, Owner: graphtest.Owner}
	for name, tt := range map[string]struct {
		of    msgraph.Collections
		first msgraph.Collection
		ids   []string
	}{
		"calendars": {c.Calendars(), home, []string{"home", "work"}},
		"lists":     {c.TaskLists(), msgraph.Collection{ID: "chores", Name: "chores"}, []string{"chores"}},
		"folders":   {c.ContactFolders(), msgraph.Collection{ID: "friends", Name: "friends"}, []string{"friends"}},
	} {
		t.Run(name, func(t *testing.T) {
			ids := func() (out []string) {
				t.Helper()
				all, err := tt.of.List(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				for _, one := range all {
					out = append(out, one.ID)
				}
				return out
			}
			if got := ids(); !slices.Equal(got, tt.ids) {
				t.Errorf("there are %q", got)
			}
			if got, err := tt.of.Get(t.Context(), tt.first.ID); err != nil || got != tt.first {
				t.Errorf("the first is %+v, %v", got, err)
			}
			made, err := tt.of.Make(t.Context(), "New")
			if err != nil || made.Name != "New" || made.ID == "" {
				t.Fatalf("it made %+v, %v", made, err)
			}
			if err := tt.of.Rename(t.Context(), made.ID, "Other"); err != nil {
				t.Fatal(err)
			}
			if got, err := tt.of.Get(t.Context(), made.ID); err != nil || got.Name != "Other" {
				t.Errorf("renamed it is %+v, %v", got, err)
			}
			if err := tt.of.Remove(t.Context(), made.ID); err != nil {
				t.Fatal(err)
			}
			if err := tt.of.Remove(t.Context(), made.ID); !errors.Is(err, dav.ErrNotFound) {
				t.Errorf("removed twice: %v", err)
			}
			if got := ids(); !slices.Equal(got, tt.ids) {
				t.Errorf("left are %q", got)
			}
		})
	}
	if err := c.Calendars().Remove(t.Context(), "home"); err == nil {
		t.Error("the user's own calendar was removed")
	}
}
