package client

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

func filterAt(t *testing.T, name string) int {
	t.Helper()
	at := slices.IndexFunc(filterChoices, func(c filterChoice) bool { return c.name == name })
	if at < 0 {
		t.Fatalf("no filter %s", name)
	}
	return at
}

func (hs *harness) choose(t *testing.T, name string, on bool) {
	t.Helper()
	at := filterAt(t, name)
	hs.do(func() { hs.c.messages.filters.toggles[at].SetActive(on) })
}

func (hs *harness) chosen() []string {
	var out []string
	hs.run(func() {
		for i, c := range filterChoices {
			if hs.c.messages.filters.toggles[i].Active() {
				out = append(out, c.name)
			}
		}
	})
	return out
}

func (hs *harness) clearShows() bool {
	var on bool
	hs.run(func() { on = hs.c.messages.filters.clear.Visible() })
	return on
}

func TestFiltersNarrowTheListOneChoiceOfAKindAtATimeAndClearingShowsEverything(t *testing.T) {
	f := twoAccounts(t)
	f.shown[4] = shownMail{raw: "Subject: Dinner\r\n\r\nd"}
	hs := newHarness(t, f)
	hs.start()
	hs.key(nil, 't', app.ModCtrl)
	if hs.clearShows() {
		t.Fatal("with no filter on, clearing the filters is offered")
	}
	hs.key(nil, 'f', app.ModCtrl|app.ModShift)
	if hs.focus != hs.c.messages.filters.toggles[0] {
		t.Fatalf("Ctrl+Shift+F left the keyboard on %T", hs.focus)
	}
	hs.choose(t, "mail-filter-unread", true)
	if got := hs.messageSubjects(); !slices.Equal(got, []string{"Dinner", "Compilers"}) {
		t.Fatalf("unread, with the message opened at the start read, lists %q", got)
	}
	if !hs.clearShows() {
		t.Fatal("with a filter on, clearing the filters is not offered")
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
	hs.do(hs.c.messages.filters.clear.OnClick)
	if got := hs.messageSubjects(); len(got) != 4 || len(hs.chosen()) != 0 || hs.clearShows() {
		t.Fatalf("after clearing the filters: listing %q, chosen %q, clearing offered %t", got, hs.chosen(), hs.clearShows())
	}
	calls := hs.mail.called("Inboxes")
	if last := calls[len(calls)-1]; last != "Inboxes 0" {
		t.Fatalf("the list after clearing the filters asked %q", last)
	}
}

func TestEachFilterIsAnIconToggleNamedForWhatItKeepsThatAClickTurnsOnAndOff(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	for i, c := range filterChoices {
		t.Run(c.name, func(t *testing.T) {
			b := hs.c.messages.filters.toggles[i]
			name := locale.T().Get(c.name)
			var icons []*widget.Icon
			hs.run(func() { icons = treetest.All[*widget.Icon](b) })
			if b.AccessibleName() != name || b.TooltipText() != name || len(icons) != 1 || icons[0].Name() != c.icon || !b.HasClass(css.Icon) {
				t.Fatalf("named %q, tipped %q, icons %d, icon class %t; want %q and the one icon %s", b.AccessibleName(), b.TooltipText(), len(icons), b.HasClass(css.Icon), name, c.icon)
			}
			hs.do(b.OnClick)
			var held bool
			hs.run(func() { held = c.holds(hs.c.messages.filters.cur) })
			if !b.Active() || !held || !slices.Equal(hs.chosen(), []string{c.name}) {
				t.Fatalf("a click left the toggle on %t, the filter holding it %t, chosen %q", b.Active(), held, hs.chosen())
			}
			hs.do(b.OnClick)
			if b.Active() || len(hs.chosen()) != 0 || hs.c.messages.filters.cur.on() {
				t.Fatalf("a second click left the toggle on %t, chosen %q", b.Active(), hs.chosen())
			}
		})
	}
	var named string
	hs.run(func() { named = hs.c.messages.filters.clear.AccessibleName() })
	if want := locale.T().Get("mail-filters-clear"); named != want {
		t.Errorf("the button clearing the filters is named %q, want %q", named, want)
	}
}

func TestEveryFilterOutlivesARestart(t *testing.T) {
	for _, c := range filterChoices {
		t.Run(c.name, func(t *testing.T) {
			memory := remembering(t, Remembered{})
			hs := newHarnessIn(t, twoAccounts(t), memory)
			hs.start()
			hs.choose(t, c.name, true)
			want := c.set(listFilter{}, true)
			again := newHarnessIn(t, twoAccounts(t), memory)
			again.start()
			if got := again.chosen(); !slices.Equal(got, []string{c.name}) || again.c.messages.filters.cur != want || !again.clearShows() {
				t.Fatalf("after a restart the filters chosen are %q, the filter %+v, clearing offered %t; want %s alone", got, again.c.messages.filters.cur, again.clearShows(), c.name)
			}
			calls := again.mail.called("Inboxes")
			if wanted := "Inboxes 0" + filtered(want.at(now)); len(calls) == 0 || calls[0] != wanted {
				t.Fatalf("after a restart the list asked %q first, want %q", calls, wanted)
			}
		})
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
		if got := (listFilter{Period: tc.p}).at(at); got != tc.want {
			t.Errorf("period %d: %+v, want %+v", tc.p, got, tc.want)
		}
	}
}

func TestFiltersHoldForAFolderAndForASearch(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	hs.key(nil, 't', app.ModCtrl)
	hs.choose(t, "mail-filter-unread", true)
	hs.pickSource(t, FolderOf("work", mailapi.Inbox))
	if got := hs.messageSubjects(); !slices.Equal(got, []string{"Compilers"}) {
		t.Fatalf("the work inbox unread lists %q", got)
	}
	hs.choose(t, "mail-filter-today", true)
	hs.do(func() { hs.c.search("compilers") })
	calls := hs.mail.called("Search")
	midnight, _ := i18n.RecentDays(now)
	want := mailapi.Filter{Read: mailapi.ReadUnread, Since: midnight.Unix()}
	if len(calls) != 1 || calls[0] != "Search compilers 0"+filtered(want) {
		t.Fatalf("search calls %q", calls)
	}
}
