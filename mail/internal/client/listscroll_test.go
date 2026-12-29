package client

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/widget"
)

const longInbox = 3 * pageSize

func withLongInbox(t *testing.T) *fakeMail {
	f := newFakeMail(t)
	f.accounts = []mailapi.Account{{ID: "work", State: mailapi.StateOnline}}
	f.folders["work"] = []mailapi.Folder{{Name: mailapi.Inbox, Role: "inbox"}}
	list := make([]mailapi.Summary, longInbox)
	for i := range list {
		id := int64(i + 1)
		list[i] = summary(id, id, i, "Sender", fmt.Sprintf("Message %d", id), mailapi.FlagSeen)
	}
	f.lists[FolderOf("work", mailapi.Inbox)] = list
	return f
}

func (hs *harness) selectedRowShows(t *testing.T) {
	t.Helper()
	hs.run(func() {
		hs.layout()
		l := hs.c.messages.list
		want := rowReading(hs.c.messages.row(hs.c.messages.rows.All()[l.Selected()]))
		view := hs.c.messages.root.Bounds()
		for _, w := range l.Children() {
			if rowReading(w) != want {
				continue
			}
			b := w.(widget.Boundser).Bounds()
			if b.Y < view.Y || b.Y+b.H > view.Y+view.H {
				t.Fatalf("the selected row %q lies at %v, outside the message pane %v", want, b, view)
			}
			return
		}
		t.Fatalf("the selected row %q is not among the rows on screen", want)
	})
}

func TestArrowingPastTheBottomOfTheMessageListScrollsTheSelectionIntoView(t *testing.T) {
	hs := newHarness(t, withLongInbox(t))
	hs.start()
	hs.pickSource(t, FolderOf("work", mailapi.Inbox))
	hs.do(func() {
		hs.layout()
		hs.c.messages.list.Select(0)
	})
	for range 40 {
		hs.do(func() { hs.c.messages.list.KeyAction(widget.KeyDown, 0) })
	}
	hs.selectedRowShows(t)
	for range 25 {
		hs.do(func() { hs.c.messages.list.KeyAction(widget.KeyUp, 0) })
	}
	hs.selectedRowShows(t)
}

func TestALongInboxFetchesOnlyThePagesItsViewReaches(t *testing.T) {
	f := withLongInbox(t)
	hs := newHarness(t, f)
	hs.start()
	hs.pickSource(t, FolderOf("work", mailapi.Inbox))
	hs.do(hs.layout)
	hs.do(hs.layout)
	if got := len(f.called("Page")); got != 1 {
		t.Fatalf("showing the top of a %d-message inbox fetched %d pages, want 1", longInbox, got)
	}
	hs.do(func() { hs.c.messages.list.Select(pageSize - 1) })
	hs.do(hs.layout)
	hs.do(hs.layout)
	if got := len(f.called("Page")); got != 2 {
		t.Fatalf("reaching the end of the first page fetched %d pages, want 2", got)
	}
}

// Scrolling the message list a row at a time builds only the row that
// scrolls in, and each page that arrives rebuilds at most the rows on
// screen: the rows still shown are kept, so a frame's work does not
// grow with the rows shown. A frame that neither scrolls nor loads
// builds nothing.
func TestScrollingTheMessageListBuildsOnlyTheRowsThatScrollIn(t *testing.T) {
	f := withLongInbox(t)
	hs := newHarness(t, f)
	hs.start()
	hs.pickSource(t, FolderOf("work", mailapi.Inbox))
	l := hs.c.messages.list
	on := map[widget.Widget]bool{}
	built := func() int {
		n := 0
		now := map[widget.Widget]bool{}
		for _, w := range l.Children() {
			now[w] = true
			if !on[w] {
				n++
			}
		}
		on = now
		return n
	}
	var pitch, shown int
	hs.do(hs.layout)
	hs.run(func() {
		hs.layout()
		rows := l.Children()
		pitch, shown = rows[1].(widget.Boundser).Bounds().Y-rows[0].(widget.Boundser).Bounds().Y, len(rows)
		built()
	})
	if pitch <= 0 || shown < 3 {
		t.Fatalf("the list shows %d rows %d px apart", shown, pitch)
	}
	const steps = 2 * pageSize
	pages, total := len(f.called("Page")), 0
	for step := range steps {
		hs.do(func() {
			l.SetAxisOffset(widget.Column, (step+1)*pitch)
			hs.layout()
		})
		var n, still int
		hs.run(func() {
			hs.layout()
			n = built()
			hs.layout()
			still = built()
		})
		if still != 0 {
			t.Fatalf("a frame that neither scrolled nor loaded built %d rows", still)
		}
		total += n
	}
	loaded := len(f.called("Page")) - pages
	if budget := steps + loaded*shown; total > budget {
		t.Errorf("scrolling %d rows down, %d pages arriving, built %d rows, want at most %d", steps, loaded, total, budget)
	}
	if total < steps {
		t.Errorf("scrolling %d rows down built only %d rows", steps, total)
	}
}
