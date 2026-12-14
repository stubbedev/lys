package client

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/mail/mailapi"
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
		want := rowReading(hs.c.messages.row(hs.c.messages.rows[l.Selected()]))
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
