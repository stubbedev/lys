package client

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

func rowReading(w widget.Widget) string {
	var name string
	treetest.Walk(w, func(x widget.Widget) {
		if n, ok := x.(interface{ AccessibleName() string }); ok && name == "" {
			name = n.AccessibleName()
		}
	})
	return name
}

func (hs *harness) showsOwnRows(t *testing.T, when string, list *widget.List, build func(i int) widget.Widget) []string {
	t.Helper()
	var shown, want []string
	hs.run(func() {
		hs.layout()
		for i, w := range list.Children() {
			shown = append(shown, rowReading(w))
			want = append(want, rowReading(build(i)))
		}
	})
	if len(shown) == 0 || !slices.Equal(shown, want) {
		t.Fatalf("%s the list shows %q, want %q", when, shown, want)
	}
	return shown
}

func (hs *harness) showsOwnFolders(t *testing.T, when string) []string {
	t.Helper()
	var want []string
	hs.run(func() {
		heading := ""
		for _, r := range hs.c.side.rows {
			p := hs.c.side.place(r)
			reads := p.Title
			if p.Heading != heading {
				reads = p.Heading + " " + reads
				if r.account.State == mailapi.StateFailed {
					reads = p.Heading + " Failed " + p.Title
				}
			}
			heading = p.Heading
			want = append(want, reads)
		}
	})
	if shown := hs.sideLabels(); len(shown) == 0 || !slices.Equal(shown, want) {
		t.Fatalf("%s the sidebar shows %q, want %q", when, shown, want)
	}
	return want
}

func (hs *harness) showsOwnMessages(t *testing.T, when string) []string {
	t.Helper()
	return hs.showsOwnRows(t, when, hs.c.messages.list, func(i int) widget.Widget { return hs.c.messages.row(hs.c.messages.rows.All()[i]) })
}

func TestTheSidebarShowsEachAccountOnceWithItsStateAndFoldersAsTheyComeOnline(t *testing.T) {
	f := newFakeMail(t)
	ids := []string{"kontainer", "gmail", "stubbe"}
	for _, id := range ids {
		f.accounts = append(f.accounts, mailapi.Account{ID: id, State: mailapi.StateFailed})
	}
	hs := newHarness(t, f)
	hs.start()
	hs.showSidebar(t)
	if got := hs.showsOwnFolders(t, "with the accounts failed"); len(got) != 4 {
		t.Fatalf("with the accounts failed the sidebar shows %q", got)
	}
	online := slices.Clone(f.accounts)
	f.set(func() {
		for i, id := range ids {
			online[i].State = mailapi.StateOnline
			f.folders[id] = []mailapi.Folder{{Name: mailapi.Inbox, Role: "inbox"}, {Name: id + "-sent", Role: "sent"}, {Name: id + "-notes"}}
		}
	})
	hs.do(func() { hs.c.AccountsChanged(online) })
	got := hs.showsOwnFolders(t, "with the accounts online")
	want := []string{"All Inboxes", "kontainer Inbox", "Sent", "kontainer-notes", "gmail Inbox", "Sent", "gmail-notes", "stubbe Inbox", "Sent", "stubbe-notes"}
	if !slices.Equal(got, want) {
		t.Fatalf("with the accounts online the sidebar shows %q, want %q", got, want)
	}
}

func TestMessagesArrivingAtTheTopOrArchivedFromTheMiddleLeaveEachRowShowingItsOwn(t *testing.T) {
	f := withArchive(t)
	hs := newHarness(t, f)
	hs.start()
	hs.pickSource(t, FolderOf("work", mailapi.Inbox))
	hs.key(nil, 't', app.ModCtrl)
	hs.showsOwnMessages(t, "in the flat inbox")
	f.set(func() {
		inbox := FolderOf("work", mailapi.Inbox)
		f.lists[inbox] = append(f.lists[inbox], summary(9, 90, 0, "Ada", "Engines"))
	})
	hs.do(func() { hs.c.NewMail(mailapi.NewMailEvent{Account: "work", Folder: mailapi.Inbox}) })
	if got := hs.messageSubjects(); !slices.Equal(got, []string{"Engines", "Re: Compilers", "Kernel", "Compilers"}) {
		t.Fatalf("after new mail the inbox lists %q", got)
	}
	hs.showsOwnMessages(t, "after a message arrived at the top")
	hs.pickMessage(t, "Kernel")
	hs.key(nil, 'e', app.ModCtrl)
	if got := hs.messageSubjects(); !slices.Equal(got, []string{"Engines", "Re: Compilers", "Compilers"}) {
		t.Fatalf("after archiving Kernel the inbox lists %q", got)
	}
	hs.showsOwnMessages(t, "after archiving from the middle")
}

// A message that carries files is marked with a paper clip on its row,
// and its row says so to a screen reader; one that carries none is not.
func TestAMessageWithAttachmentsIsMarkedOnItsRow(t *testing.T) {
	f := twoAccounts(t)
	f.lists[FolderOf("home", mailapi.Inbox)][0].Attachments = true
	hs := newHarness(t, f)
	hs.start()
	hs.run(func() {
		for _, r := range hs.c.messages.rows.All() {
			row := hs.c.messages.row(r)
			marks := treetest.WithClass(row, "mail-attachments-mark")
			says := strings.Contains(rowReading(row), "Has attachments")
			if want := r.Subject == "Dinner"; (len(marks) == 1) != want || says != want {
				t.Errorf("%q is marked %d times, reads as carrying files: %v; want marked: %v", r.Subject, len(marks), says, want)
			}
		}
	})
}

func TestMarkingOneMessageReadRebuildsItsRowAlone(t *testing.T) {
	hs := newHarness(t, withArchive(t))
	hs.start()
	hs.pickSource(t, FolderOf("work", mailapi.Inbox))
	hs.key(nil, 't', app.ModCtrl)
	hs.pickMessage(t, "Kernel")
	var before []widget.Widget
	hs.run(func() {
		hs.layout()
		before = hs.c.messages.list.Children()
	})
	hs.key(nil, 'u', app.ModCtrl)
	shown := hs.showsOwnMessages(t, "after marking one message unread")
	var after []widget.Widget
	hs.run(func() { after = hs.c.messages.list.Children() })
	if len(after) != len(before) {
		t.Fatalf("%d rows before, %d after", len(before), len(after))
	}
	for i := range after {
		changed := strings.Contains(shown[i], "Kernel")
		if rebuilt := after[i] != before[i]; rebuilt != changed {
			t.Errorf("row %d %q rebuilt %v, want %v", i, shown[i], rebuilt, changed)
		}
	}
}
