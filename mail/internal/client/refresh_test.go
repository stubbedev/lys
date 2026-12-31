package client

import (
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/widget"
)

var workInbox = FolderOf("work", mailapi.Inbox)

// inView are the rows on screen by the widget each shows as, and where the
// first whole one lies.
func (hs *harness) inView() (rows []widget.Widget, reading string, top int) {
	hs.run(func() {
		hs.layout()
		view := hs.c.messages.root.Bounds()
		rows = hs.c.messages.list.Children()
		for _, w := range rows {
			if b := w.(widget.Boundser).Bounds(); reading == "" && b.Y >= view.Y+view.H/2 {
				reading, top = rowReading(w), b.Y
			}
		}
	})
	return rows, reading, top
}

func (hs *harness) arrives(list ...mailapi.Summary) {
	hs.mail.set(func() { hs.mail.lists[workInbox] = append(hs.mail.lists[workInbox], list...) })
	hs.do(func() { hs.c.NewMail(mailapi.NewMailEvent{Account: "work", Folder: mailapi.Inbox}) })
}

func (hs *harness) scrollTo(t *testing.T, row int) {
	t.Helper()
	for range 4 {
		hs.do(func() {
			hs.layout()
			hs.c.messages.choose(min(row, len(hs.c.messages.rows.All())-1))
			hs.layout()
		})
	}
	hs.run(func() {
		if at := hs.c.messages.list.Selected(); at != row {
			t.Fatalf("row %d is selected, want %d", at, row)
		}
	})
}

func TestNewMailLeavesAScrolledListWhereItIs(t *testing.T) {
	hs := newHarness(t, withLongInbox(t))
	hs.start()
	hs.pickSource(t, workInbox)
	hs.scrollTo(t, 150)
	before, reading, top := hs.inView()
	pages, shown := len(hs.mail.called("Page")), len(hs.mail.called("Display"))
	hs.arrives(summary(900, 900, -1, "Ada", "Engines"))
	after, now, at := hs.inView()
	if reading == "" || now != reading || at != top {
		t.Errorf("%q at %d is now %q at %d", reading, top, now, at)
	}
	for _, w := range after {
		if !slices.Contains(before, w) {
			t.Errorf("the row %q was built again", rowReading(w))
		}
	}
	if got := len(hs.mail.called("Page")) - pages; got != 1 {
		t.Errorf("new mail fetched %d pages, want 1", got)
	}
	if got := len(hs.mail.called("Display")) - shown; got != 0 {
		t.Errorf("new mail opened %d messages", got)
	}
	subjects := hs.messageSubjects()
	hs.run(func() {
		if at := hs.c.messages.list.Selected(); subjects[0] != "Engines" || at != 151 || subjects[at] != "Message 151" {
			t.Errorf("the list starts with %q and row %d is selected", subjects[0], at)
		}
	})
}

func TestNewMailAtTheTopOfTheListShows(t *testing.T) {
	hs := newHarness(t, withLongInbox(t))
	hs.start()
	hs.pickSource(t, workInbox)
	hs.arrives(summary(900, 900, -1, "Ada", "Engines"))
	rows, _, _ := hs.inView()
	hs.run(func() {
		if off := hs.c.messages.list.AxisRange(widget.Column).Offset; off != 0 || rowReading(rows[0]) != rowReading(hs.c.messages.row(hs.c.messages.rows.All()[0])) || hs.c.messages.rows.All()[0].Subject != "Engines" {
			t.Errorf("scrolled to %d the list shows %q first", off, rowReading(rows[0]))
		}
	})
}

func TestAMessageGoneFromTheFolderLeavesTheList(t *testing.T) {
	hs := newHarness(t, withLongInbox(t))
	hs.start()
	hs.pickSource(t, workInbox)
	hs.scrollTo(t, 150)
	_, reading, top := hs.inView()
	hs.mail.set(func() {
		hs.mail.lists[workInbox] = slices.DeleteFunc(hs.mail.lists[workInbox], func(m mailapi.Summary) bool { return m.ID == 5 })
	})
	hs.arrives(summary(900, 900, -1, "Ada", "Engines"))
	if _, now, at := hs.inView(); now != reading || at != top {
		t.Errorf("%q at %d is now %q at %d", reading, top, now, at)
	}
	if got := hs.messageSubjects(); slices.Contains(got, "Message 5") || len(got) != 2*pageSize {
		t.Errorf("%d rows, one of them the message gone: %v", len(got), slices.Contains(got, "Message 5"))
	}
}

// More new messages than a page holds leave none out: the list goes on from
// the page fetched, not from the messages it held.
func TestMoreNewMailThanAPageLeavesNoGap(t *testing.T) {
	hs := newHarness(t, withLongInbox(t))
	hs.start()
	hs.pickSource(t, workInbox)
	var burst []mailapi.Summary
	for i := range int64(pageSize + 20) {
		burst = append(burst, summary(1000+i, 1000+i, int(-1-i), "Ada", fmt.Sprintf("New %d", i)))
	}
	hs.arrives(burst...)
	hs.scrollTo(t, pageSize+30)
	want := []string{"New 1", "New 0", "Message 1"}
	if got := hs.messageSubjects(); !slices.Equal(got[pageSize+18:pageSize+21], want) {
		t.Errorf("after the new messages come %q, want %q", got[pageSize+18:pageSize+21], want)
	}
}

func TestAReplyMovesItsThreadUpAndKeepsWhatIsRead(t *testing.T) {
	hs := newHarness(t, withLongInbox(t))
	hs.start()
	hs.pickSource(t, workInbox)
	hs.pickMessage(t, "Message 30")
	shown := len(hs.mail.called("Display"))
	hs.arrives(summary(900, 30, -1, "Ada", "Re: Message 30"))
	hs.run(func() {
		m := hs.c.messages
		if at := m.list.Selected(); at != 0 || m.rows.All()[0].Subject != "Re: Message 30" || m.rows.All()[0].count != 2 {
			t.Errorf("row %d is selected and the first is %q of %d messages", at, m.rows.All()[0].Subject, m.rows.All()[0].count)
		}
		if m.lists(30) {
			t.Error("the message the reply answers keeps a row of its own")
		}
	})
	if got := len(hs.mail.called("Display")) - shown; got != 0 {
		t.Errorf("the reply opened %d messages in place of the one read", got)
	}
}

func TestAFailedRefreshLeavesTheListAndSaysSo(t *testing.T) {
	hs := newHarness(t, withLongInbox(t))
	hs.start()
	hs.pickSource(t, workInbox)
	was := hs.messageSubjects()
	hs.mail.set(func() { hs.mail.err = errors.New("lys-mail: offline") })
	hs.arrives()
	if got := hs.messageSubjects(); !slices.Equal(got, was) || len(hs.toasts) != 1 {
		t.Errorf("%d rows of %d after a failure, told %q", len(got), len(was), hs.toasts)
	}
	hs.mail.set(func() { hs.mail.err = nil })
	hs.arrives(summary(900, 900, -1, "Ada", "Engines"))
	if got := hs.messageSubjects(); got[0] != "Engines" {
		t.Errorf("after a failure new mail leaves %q first", got[0])
	}
}

// Whatever leaves and joins, the list shows the rows it is given, and those it
// had keep their widgets.
func TestTheListBecomesAnyOther(t *testing.T) {
	hs := newHarness(t, withLongInbox(t))
	hs.start()
	hs.pickSource(t, workInbox)
	rng := rand.New(rand.NewPCG(1, 2))
	for range 200 {
		var now []msgRow
		var want []string
		for id := int64(60); id > 0; id-- {
			if rng.IntN(3) == 0 {
				continue
			}
			r := msgRow{Summary: summary(id, id, 0, "Sender", fmt.Sprintf("Row %d.", id)), count: 1}
			now = append(now, r)
			if rng.IntN(4) == 0 {
				r.child, r.Subject = true, fmt.Sprintf("In %d.", id)
				now = append(now, r)
			}
		}
		hs.run(func() {
			m := hs.c.messages
			for _, r := range now {
				want = append(want, rowReading(m.row(r)))
			}
			hs.layout()
			had := map[string]widget.Widget{}
			for _, w := range m.list.Children() {
				had[rowReading(w)] = w
			}
			m.rows.Answer(m.of, slices.Clone(now))
			hs.layout()
			rows := m.list.Children()
			first := slices.Index(want, rowReading(rows[0]))
			for i, w := range rows {
				reading := rowReading(w)
				if first < 0 || reading != want[first+i] {
					t.Fatalf("row %d shows %q, want %q", first+i, reading, want[first+i])
				}
				if was := had[reading]; was != nil && was != w {
					t.Fatalf("the row %q was built again", reading)
				}
			}
			m.list.SetAxisOffset(widget.Column, rng.IntN(2000))
		})
	}
}

// listRows are the rows on screen, by the messages they are of.
func (hs *harness) listRows() map[int64]widget.Widget {
	out := map[int64]widget.Widget{}
	hs.run(func() {
		hs.layout()
		widget.CollectDamage(hs.c.Root())
		for _, w := range hs.c.messages.list.Children() {
			at, _ := w.(widget.AccessibleItem).AccessibleItem()
			out[hs.c.messages.rows.All()[at-1].ID] = w
		}
	})
	return out
}

func TestASearchDrawsOnlyWhatItChanges(t *testing.T) {
	hs := newHarness(t, withLongInbox(t))
	hs.start()
	hs.do(func() { hs.c.search("mess") })
	was := hs.listRows()
	if len(was) == 0 {
		t.Fatal("nothing is found")
	}
	hs.do(func() { hs.c.search("message") })
	hs.run(func() {
		hs.layout()
		rects, _ := widget.CollectDamage(hs.c.Root())
		for _, r := range rects {
			if !r.Intersect(hs.c.messages.list.Bounds()).Empty() {
				t.Errorf("a search that finds the same draws %+v of the list", r)
			}
		}
	})
	if now := hs.listRows(); !maps.Equal(now, was) {
		t.Error("a search that finds the same makes rows again")
	}
	for _, terms := range []string{"message 2", "message"} {
		was := hs.listRows()
		hs.do(func() { hs.c.search(terms) })
		now, stay := hs.listRows(), 0
		for id, w := range now {
			if before, stood := was[id]; stood {
				stay++
				if before != w {
					t.Errorf("the search for %q makes the row of %d again", terms, id)
				}
			}
		}
		if stay == 0 {
			t.Errorf("the search for %q keeps none of %d rows", terms, len(was))
		}
	}
}

func TestAnotherFolderStartsAtItsTop(t *testing.T) {
	hs := newHarness(t, withLongInbox(t))
	lists := FolderOf("work", "Lists")
	hs.mail.folders["work"] = append(hs.mail.folders["work"], mailapi.Folder{Name: "Lists"})
	for id := range int64(60) {
		hs.mail.lists[lists] = append(hs.mail.lists[lists], summary(1000+id, 1000+id, int(id), "List", fmt.Sprintf("Digest %d", id), mailapi.FlagSeen))
	}
	hs.start()
	hs.pickSource(t, workInbox)
	hs.scrollTo(t, 50)
	hs.do(func() { hs.c.messages.list.SelectRows(48, 50) })
	hs.pickSource(t, lists)
	hs.listRows()
	hs.run(func() {
		m := hs.c.messages
		if y := m.list.AxisRange(widget.Column).Offset; y != 0 || !slices.Equal(m.list.Selection(), []int{0}) {
			t.Errorf("the list is at %d with %v selected", y, m.list.Selection())
		}
	})
}

func TestTheListShowsTheLastAnswerUntilTheNext(t *testing.T) {
	hs := newHarness(t, withLongInbox(t))
	hs.start()
	hs.pickSource(t, workInbox)
	was := len(hs.messageSubjects())
	page := func() (first widget.Widget, says []string) {
		hs.run(func() {
			if m := hs.c.messages; m.empty.Visible() {
				first, says = m.empty.Children()[0], treetest.Labels(m.empty)
			}
		})
		return first, says
	}
	hs.do(func() {
		hs.c.search("zebra")
		m := hs.c.messages
		m.relist()
		if got := len(m.rows.All()); got != was || m.empty.Visible() {
			t.Errorf("before the answer the list has %d rows of %d", got, was)
		}
	})
	first, says := page()
	if want := locale.T().Get("mail-search-empty", i18n.Str("terms", "zebra")); len(hs.messageSubjects()) != 0 || !slices.Contains(says, want) {
		t.Errorf("nothing is found and it says %q", says)
	}
	hs.do(func() {
		hs.c.search("zebras")
		if m := hs.c.messages; m.empty.Children()[0] != first {
			t.Error("before the answer the list says something else")
		}
	})
	hs.do(func() { hs.c.search("") })
	hs.mail.set(func() { hs.mail.err = errors.New("lys-mail: offline") })
	hs.do(func() { hs.c.search("message") })
	if _, says := page(); len(hs.messageSubjects()) != 0 || !slices.Contains(says, locale.T().Get("mail-load-failed")) {
		t.Errorf("a search that fails leaves %d rows and says %q", len(hs.messageSubjects()), says)
	}
	hs.mail.set(func() { hs.mail.err = nil })
	hs.do(hs.c.messages.reload)
	if len(hs.messageSubjects()) == 0 {
		t.Error("the search is not made again")
	}
}
