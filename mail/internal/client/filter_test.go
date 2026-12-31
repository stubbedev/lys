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
)

// choose picks name in the menu of the filters.
func (hs *harness) choose(t *testing.T, name string) {
	t.Helper()
	var items []widget.MenuItem
	hs.run(func() { items = hs.c.messages.narrow.menu() })
	hs.pick(t, items, locale.T().Get(name))
}

// chosen are the entries of that menu which are checked.
func (hs *harness) chosen() []string {
	var out []string
	hs.run(func() {
		for _, it := range hs.c.messages.narrow.menu() {
			if it.Checked {
				out = append(out, it.Label)
			}
		}
	})
	return out
}

// told is what the list says is on, nothing while everything is as usual, and
// whether it offers to clear the filters.
func (hs *harness) told() (words string, clears bool) {
	hs.run(func() {
		if n := hs.c.messages.narrow; n.line.Visible() {
			words, clears = n.says.Text(), n.clear.Visible()
		}
	})
	return words, clears
}

// narrowed are the filters with a name that do narrow the list.
func narrowed() []filterChoice {
	var out []filterChoice
	for _, g := range filterGroups {
		for _, c := range g.choices {
			if !c.holds(listFilter{}) {
				out = append(out, c)
			}
		}
	}
	return out
}

func TestFiltersNarrowTheListOneChoiceOfAKindAtATimeAndClearingShowsEverything(t *testing.T) {
	f := twoAccounts(t)
	f.shown[4] = shownMail{raw: "Subject: Dinner\r\n\r\nd"}
	hs := newHarness(t, f)
	hs.start()
	m := hs.menus()
	usual := []string{"Read and unread", "Any time", "Group Messages by Conversation"}
	if words, clears := hs.told(); words != "" || clears || !slices.Equal(hs.chosen(), usual) {
		t.Fatalf("with nothing changed the list says %q, clearing offered %t, checked %q", words, clears, hs.chosen())
	}
	hs.key(nil, 'f', app.ModCtrl|app.ModShift)
	if len(m.host.opened) != 1 {
		t.Fatalf("Ctrl+Shift+F opened %d menus", len(m.host.opened))
	}
	if items := m.host.opened[0]; items[len(items)-1].Label != clearAction.Title(locale.T()) || items[len(items)-1].Enabled() {
		t.Fatalf("with no filter on the menu is %v, want clearing last and disabled", entries(items))
	}
	hs.key(nil, 't', app.ModCtrl)
	if words, clears := hs.told(); words != "Messages one by one" || clears {
		t.Fatalf("one by one the list says %q, clearing offered %t", words, clears)
	}
	hs.choose(t, "mail-filter-unread")
	if got := hs.messageSubjects(); !slices.Equal(got, []string{"Dinner", "Compilers"}) {
		t.Fatalf("unread, with the message opened at the start read, lists %q", got)
	}
	hs.pickMessage(t, "Dinner")
	if r, listed := hs.rowOf("Dinner"); !listed || r.unread {
		t.Fatalf("a message read under the unread filter: listed %v, unread %v", listed, r.unread)
	}
	hs.choose(t, "mail-filter-week")
	if words, clears := hs.told(); words != "Unread · Last 7 days · Messages one by one" || !clears {
		t.Fatalf("the list says %q, clearing offered %t", words, clears)
	}
	hs.choose(t, "mail-filter-read")
	if got, chosen := hs.messageSubjects(), hs.chosen(); !slices.Equal(got, []string{"Re: Compilers", "Dinner", "Kernel"}) || !slices.Equal(chosen, []string{"Read", "Last 7 days"}) {
		t.Fatalf("read after unread lists %q with %q chosen", got, chosen)
	}
	hs.choose(t, "mail-filter-flagged")
	if got := hs.messageSubjects(); len(got) != 0 {
		t.Fatalf("read and flagged lists %q", got)
	}
	var says []string
	hs.run(func() { says = treetest.Labels(hs.c.messages.empty) })
	if !slices.Contains(says, locale.T().Get("mail-filter-empty")) {
		t.Fatalf("an empty filtered list says %q", says)
	}
	hs.do(treetest.Button(t, hs.c.messages.empty, clearAction.Title(locale.T())).OnClick)
	if words, clears := hs.told(); len(hs.messageSubjects()) != 4 || words != "Messages one by one" || clears {
		t.Fatalf("after clearing the filters: listing %q, saying %q, clearing offered %t", hs.messageSubjects(), words, clears)
	}
	calls := hs.mail.called("Inboxes")
	if last := calls[len(calls)-1]; last != "Inboxes 0" {
		t.Fatalf("the list after clearing the filters asked %q", last)
	}
}

func TestACheckedFilterIsTurnedOffByChoosingItAgain(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	for _, name := range []string{"mail-filter-flagged", "mail-filter-attachments"} {
		hs.choose(t, name)
		if words, _ := hs.told(); words != locale.T().Get(name) {
			t.Errorf("%s says %q", name, words)
		}
		hs.choose(t, name)
		if words, _ := hs.told(); words != "" || hs.c.messages.narrow.cur.on() {
			t.Errorf("%s chosen again still says %q", name, words)
		}
	}
}

func TestEveryFilterOutlivesARestart(t *testing.T) {
	for _, c := range narrowed() {
		t.Run(c.name, func(t *testing.T) {
			memory := remembering(t, Remembered{})
			hs := newHarnessIn(t, twoAccounts(t), memory)
			hs.start()
			hs.choose(t, c.name)
			want := c.pick(listFilter{})
			again := newHarnessIn(t, twoAccounts(t), memory)
			again.start()
			if words, clears := again.told(); words != locale.T().Get(c.name) || again.c.messages.narrow.cur != want || !clears {
				t.Fatalf("after a restart the list says %q, the filter is %+v, clearing offered %t; want %s alone", words, again.c.messages.narrow.cur, clears, c.name)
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
	hs.choose(t, "mail-filter-unread")
	hs.pickSource(t, FolderOf("work", mailapi.Inbox))
	if got := hs.messageSubjects(); !slices.Equal(got, []string{"Compilers"}) {
		t.Fatalf("the work inbox unread lists %q", got)
	}
	hs.choose(t, "mail-filter-today")
	hs.do(func() { hs.c.search("compilers") })
	calls := hs.mail.called("Find")
	midnight, _ := i18n.RecentDays(now)
	want := mailapi.Filter{Read: mailapi.ReadUnread, Since: midnight.Unix()}
	if len(calls) != 1 || calls[0] != "Find compilers 0"+filtered(want) {
		t.Fatalf("search calls %q", calls)
	}
}
