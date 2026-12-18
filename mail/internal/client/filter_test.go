package client

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/app"
)

func (hs *harness) choose(t *testing.T, name string, on bool) {
	t.Helper()
	at := slices.IndexFunc(filterChoices, func(c filterChoice) bool { return c.name == name })
	if at < 0 {
		t.Fatalf("no filter %s", name)
	}
	hs.do(func() { hs.c.messages.filters.choices[at].SetActive(on) })
}

func (hs *harness) chosen() []string {
	var out []string
	hs.run(func() {
		for i, c := range filterChoices {
			if hs.c.messages.filters.choices[i].Active() {
				out = append(out, c.name)
			}
		}
	})
	return out
}

func TestFiltersNarrowTheListOneChoiceOfAKindAtATimeAndClosingShowsEverything(t *testing.T) {
	f := twoAccounts(t)
	f.shown[4] = shownMail{raw: "Subject: Dinner\r\n\r\nd"}
	hs := newHarness(t, f)
	hs.start()
	hs.key(nil, 't', app.ModCtrl)
	var visible bool
	hs.key(nil, 'f', app.ModCtrl|app.ModShift)
	hs.run(func() { visible = hs.c.messages.filters.root.Visible() })
	if !visible || hs.focus != hs.c.messages.filters.choices[0] {
		t.Fatalf("Ctrl+Shift+F: the filters show %v, focus on %T", visible, hs.focus)
	}
	hs.choose(t, "mail-filter-unread", true)
	if got := hs.messageSubjects(); !slices.Equal(got, []string{"Dinner", "Compilers"}) {
		t.Fatalf("unread, with the message opened at the start read, lists %q", got)
	}
	hs.pickMessage(t, "Dinner")
	if r, listed := hs.rowOf("Dinner"); !listed || r.unread {
		t.Fatalf("a message read under the unread filter: listed %v, unread %v", listed, r.unread)
	}
	hs.choose(t, "mail-filter-read", true)
	if got, chosen := hs.messageSubjects(), hs.chosen(); !slices.Equal(got, []string{"Re: Compilers", "Dinner", "Kernel"}) || !slices.Equal(chosen, []string{"mail-filter-read"}) {
		t.Fatalf("read after unread lists %q with %q chosen", got, chosen)
	}
	hs.choose(t, "mail-filter-flagged", true)
	if got := hs.messageSubjects(); len(got) != 0 {
		t.Fatalf("read and flagged lists %q", got)
	}
	var title string
	hs.run(func() { title, _ = hs.c.messages.emptyText() })
	if title != locale.T().Get("mail-filter-empty") {
		t.Fatalf("an empty filtered list reads %q", title)
	}
	hs.key(nil, 'f', app.ModCtrl|app.ModShift)
	hs.run(func() { visible = hs.c.messages.filters.root.Visible() })
	if got := hs.messageSubjects(); visible || len(got) != 4 || len(hs.chosen()) != 0 {
		t.Fatalf("after closing the filters: shown %v, listing %q, chosen %q", visible, got, hs.chosen())
	}
	calls := hs.mail.called("Inboxes")
	if last := calls[len(calls)-1]; last != "Inboxes 0" {
		t.Fatalf("the list after closing the filters asked %q", last)
	}
}

func TestADateChoiceBoundsTheListByTheDaysOfTheZone(t *testing.T) {
	zone := time.FixedZone("UTC+2", 2*60*60)
	at := time.Date(2026, 3, 10, 1, 30, 0, 0, zone)
	midnight := time.Date(2026, 3, 10, 0, 0, 0, 0, zone).Unix()
	weekAgo := time.Date(2026, 3, 4, 0, 0, 0, 0, zone).Unix()
	for _, tc := range []struct {
		p    period
		want mailapi.Filter
	}{
		{anyTime, mailapi.Filter{}},
		{today, mailapi.Filter{Since: midnight}},
		{lastWeek, mailapi.Filter{Since: weekAgo}},
		{older, mailapi.Filter{Before: weekAgo}},
	} {
		if got := (listFilter{period: tc.p}).at(at); got != tc.want {
			t.Errorf("period %d: %+v, want %+v", tc.p, got, tc.want)
		}
	}
}

func TestFiltersHoldForAFolderAndForASearch(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	hs.key(nil, 't', app.ModCtrl)
	hs.key(nil, 'f', app.ModCtrl|app.ModShift)
	hs.choose(t, "mail-filter-unread", true)
	hs.pickSource(t, FolderOf("work", mailapi.Inbox))
	if got := hs.messageSubjects(); !slices.Equal(got, []string{"Compilers"}) {
		t.Fatalf("the work inbox unread lists %q", got)
	}
	hs.choose(t, "mail-filter-today", true)
	hs.do(func() { hs.c.search("compilers") })
	calls := hs.mail.called("Search")
	want := mailapi.Filter{Read: mailapi.ReadUnread, Since: daysOf(now).today.Unix()}
	if len(calls) != 1 || calls[0] != "Search compilers 0"+filtered(want) {
		t.Fatalf("search calls %q", calls)
	}
}
