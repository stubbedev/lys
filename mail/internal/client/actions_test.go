package client

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

func withArchive(t *testing.T) *fakeMail {
	f := twoAccounts(t)
	f.folders["work"] = append(f.folders["work"], mailapi.Folder{Name: "Archive", Role: "archive"})
	f.shown[2] = shownMail{raw: "Subject: Kernel\r\n\r\nk"}
	return f
}

func (hs *harness) rowOf(subject string) (msgRow, bool) {
	var out msgRow
	found := false
	hs.run(func() {
		at := slices.IndexFunc(hs.c.messages.rows.All(), func(r msgRow) bool { return r.Subject == subject })
		if at >= 0 {
			out, found = hs.c.messages.rows.All()[at], true
		}
	})
	return out, found
}

func TestOpeningAnUnreadMessageMarksItReadAndAReadOneIsLeftAlone(t *testing.T) {
	hs := newHarness(t, withArchive(t))
	hs.start()
	hs.key(nil, 't', app.ModCtrl)
	hs.pickMessage(t, "Re: Compilers")
	if got := hs.mail.called("MarkRead"); !slices.Equal(got, []string{"MarkRead [3] true"}) {
		t.Fatalf("mark read calls %v", got)
	}
	if r, _ := hs.rowOf("Re: Compilers"); r.unread {
		t.Fatal("the message opened still reads unread")
	}
	hs.pickMessage(t, "Kernel")
	if got := hs.mail.called("MarkRead"); len(got) != 1 {
		t.Fatalf("opening a read message marked it: %v", got)
	}
}

func TestArchivingAConversationCanBeUndoneOnceFromTheToastOrCtrlZ(t *testing.T) {
	hs := newHarness(t, withArchive(t))
	hs.start()
	hs.pickMessage(t, "Re: Compilers")
	hs.key(nil, 'e', app.ModCtrl)
	if got := hs.mail.called("MoveTo"); !slices.Equal(got, []string{"MoveTo [3 1] archive"}) {
		t.Fatalf("archive calls %v", got)
	}
	if _, ok := hs.rowOf("Re: Compilers"); ok {
		t.Fatal("the archived conversation stays in the list")
	}
	if want := locale.T().Get("mail-archived", i18n.Int("count", 2)); hs.toasts[len(hs.toasts)-1] != want || hs.undo == nil {
		t.Fatalf("toasts %q, want %q with an undo", hs.toasts, want)
	}
	undo := hs.undo
	hs.do(undo)
	if got := hs.mail.called("Move "); len(got) != 1 || got[0] != "Move [1003 1001] INBOX" {
		t.Fatalf("undo calls %v", got)
	}
	if _, ok := hs.rowOf("Re: Compilers"); !ok {
		t.Fatalf("the conversation is not back after the undo: %q", hs.messageSubjects())
	}
	hs.do(undo)
	hs.key(nil, 'z', app.ModCtrl)
	if got := hs.mail.called("Move "); len(got) != 1 {
		t.Fatalf("an undone archive was undone again: %v", got)
	}
}

func TestReadAndFlagToggleOnTheServerAndCtrlZUndoesTheLast(t *testing.T) {
	hs := newHarness(t, withArchive(t))
	hs.start()
	hs.key(nil, 't', app.ModCtrl)
	hs.do(func() { hs.c.messages.list.Select(1) })
	hs.key(nil, 'u', app.ModCtrl)
	hs.key(nil, 'k', app.ModCtrl)
	hs.key(nil, 'z', app.ModCtrl)
	r, _ := hs.rowOf("Dinner")
	want := []string{"MarkRead [3] true", "MarkRead [4] true", "Flag [4] true", "Flag [4] false"}
	got := append(hs.mail.called("MarkRead"), hs.mail.called("Flag")...)
	if !slices.Equal(got, want) || slices.Contains(r.Flags, mailapi.FlagFlagged) || r.unread {
		t.Fatalf("calls %v, want %v; flags %v", got, want, r.Flags)
	}
}

func TestDeletingMovesToTheTrashAndOnlyAskedDeletesForGood(t *testing.T) {
	hs := newHarness(t, withArchive(t))
	hs.start()
	hs.pickMessage(t, "Kernel")
	hs.key(nil, xkb.KeyDelete, 0)
	if got := hs.mail.called("MoveTo"); !slices.Equal(got, []string{"MoveTo [2] trash"}) || hs.undo == nil {
		t.Fatalf("delete calls %v", got)
	}
	hs.pickSource(t, FolderOf("work", "Trash"))
	hs.pickMessage(t, "Kernel")
	hs.key(nil, xkb.KeyDelete, 0)
	if len(hs.asked) != 1 || len(hs.mail.called("Delete")) != 0 {
		t.Fatalf("deleting in the trash asked %v and deleted %v", hs.asked, hs.mail.called("Delete"))
	}
	hs.do(hs.asked[0].Yes)
	if got := hs.mail.called("Delete"); !slices.Equal(got, []string{"Delete [1002]"}) || hs.undo != nil {
		t.Fatalf("delete for good: %v, undo offered %v", got, hs.undo != nil)
	}
}

func TestMoveOffersTheAccountsOtherFolders(t *testing.T) {
	hs := newHarness(t, withArchive(t))
	hs.start()
	hs.pickMessage(t, "Kernel")
	hs.key(nil, 'm', app.ModCtrl)
	if hs.choice == nil || !slices.Equal(hs.choice.options, []string{"Sent", "Archive", "Trash", "Lists"}) {
		t.Fatalf("the choice %+v", hs.choice)
	}
	hs.do(func() { hs.choice.chose(3) })
	if got := hs.mail.called("Move "); !slices.Equal(got, []string{"Move [2] Lists"}) {
		t.Fatalf("move calls %v", got)
	}
}

func TestAnActionThatFailsKeepsTheMessageAndSaysSo(t *testing.T) {
	hs := newHarness(t, withArchive(t))
	hs.start()
	hs.pickMessage(t, "Kernel")
	hs.mail.set(func() { hs.mail.refused = map[string]error{"MoveTo": errors.New("lys-mail: account work: offline")} })
	hs.key(nil, 'e', app.ModCtrl)
	if _, ok := hs.rowOf("Kernel"); !ok || hs.toasts[len(hs.toasts)-1] != locale.T().Get("mail-action-failed") {
		t.Fatalf("after a failed archive: rows %q, toasts %q", hs.messageSubjects(), hs.toasts)
	}
}

func TestSearchListsWhatTheStoreFindsAndClearingGoesBack(t *testing.T) {
	hs := newHarness(t, withArchive(t))
	hs.start()
	hs.do(func() { hs.c.search("compilers") })
	if got := hs.messageSubjects(); !slices.Equal(got, []string{"Re: Compilers"}) || hs.title != i18n.Unisolated(locale.T().Get("mail-search-title", i18n.Str("terms", "compilers"))) {
		t.Fatalf("search shows %q, titled %q", got, hs.title)
	}
	if got := hs.mail.called("Find"); !slices.Equal(got, []string{"Find compilers 0"}) {
		t.Fatalf("search calls %v", got)
	}
	hs.do(func() { hs.c.search("") })
	if got := hs.messageSubjects(); len(got) != 3 || hs.title != "All Inboxes" {
		t.Fatalf("after clearing the search: %q, titled %q", got, hs.title)
	}
}

func TestAMistypedSearchSaysWhatItSearchedFor(t *testing.T) {
	hs := newHarness(t, withArchive(t))
	hs.start()
	hs.mail.set(func() {
		hs.mail.meant = map[string]string{"comiplers": "compilers"}
		for _, list := range hs.mail.lists {
			for _, m := range list {
				hs.mail.shown[m.ID] = shownMail{raw: "Subject: " + m.Subject + "\r\nContent-Type: text/plain\r\n\r\nHello\r\n"}
			}
		}
	})
	onLoop := func(fn func()) {
		hs.Invoke(fn)
		hs.settle()
	}
	said := func() (line string, heard []widget.Announcement) {
		onLoop(func() {
			if hs.c.messages.instead.Visible() {
				line = strings.Join(treetest.Labels(hs.c.messages.instead), " ")
			}
			heard = widget.TakeAnnouncements(nil)
		})
		return line, heard
	}
	onLoop(func() { widget.SetAnnouncementsHeard(true) })
	defer onLoop(func() { widget.SetAnnouncementsHeard(false) })
	hs.do(func() { hs.c.search("comiplers") })
	want := shelllocale.InsteadOf("compilers")
	line, heard := said()
	if line != want || !slices.ContainsFunc(heard, func(a widget.Announcement) bool { return a.Text == want }) {
		t.Errorf("the line is %q and what is heard %+v, want %q", line, heard, want)
	}
	if title := i18n.Unisolated(locale.T().Get("mail-search-title", i18n.Str("terms", "comiplers"))); hs.title != title || !slices.Equal(hs.messageSubjects(), []string{"Re: Compilers"}) {
		t.Errorf("titled %q it lists %q, want what was typed as the title", hs.title, hs.messageSubjects())
	}
	if labels := hs.readerLabels(); len(labels) > 0 {
		t.Errorf("the message found is not shown: %q", labels)
	}
	hs.do(func() { hs.c.search("compilers") })
	if line, _ := said(); line != "" {
		t.Errorf("what was typed is found and the line says %q", line)
	}
	hs.do(func() { hs.c.search("comiplers") })
	hs.do(func() { hs.c.search("") })
	if line, _ := said(); line != "" {
		t.Errorf("without a search the line says %q", line)
	}
}

func TestMarkingUnreadTogglesBackAndItsUndoRestoresIt(t *testing.T) {
	hs := newHarness(t, withArchive(t))
	hs.start()
	hs.pickMessage(t, "Kernel")
	hs.key(nil, 'u', app.ModCtrl)
	if r, _ := hs.rowOf("Kernel"); !r.unread {
		t.Fatal("a read message did not turn unread")
	}
	hs.do(hs.undo)
	if r, _ := hs.rowOf("Kernel"); r.unread {
		t.Fatal("the undo left it unread")
	}
	if got := hs.mail.called("MarkRead"); !slices.Equal(got, []string{"MarkRead [3] true", "MarkRead [2] false", "MarkRead [2] true"}) {
		t.Fatalf("calls %v", got)
	}
}

func TestMarkingReadShowsBeforeTheServiceAnswersAndAFailureTurnsItBack(t *testing.T) {
	hs := newHarness(t, withArchive(t))
	hs.start()
	hs.pickMessage(t, "Kernel")
	hold := make(chan struct{})
	release := sync.OnceFunc(func() { close(hold) })
	t.Cleanup(release)
	hs.mail.set(func() { hs.mail.hold = hold })
	hs.run(hs.c.toggleRead)
	if r, _ := hs.rowOf("Kernel"); !r.unread {
		t.Fatal("the row waited for the service before it turned unread")
	}
	release()
	hs.settle()
	if r, _ := hs.rowOf("Kernel"); !r.unread || hs.toasts[len(hs.toasts)-1] == locale.T().Get("mail-action-failed") {
		t.Fatalf("after the service agreed: unread %v, toasts %q", r.unread, hs.toasts)
	}
	hs.mail.set(func() { hs.mail.hold, hs.mail.err = nil, errors.New("lys-mail: account work: the store is read-only") })
	hs.key(nil, 'u', app.ModCtrl)
	if r, _ := hs.rowOf("Kernel"); !r.unread || hs.toasts[len(hs.toasts)-1] != locale.T().Get("mail-action-failed") {
		t.Fatalf("after a failed mark read: unread %v, toasts %q", r.unread, hs.toasts)
	}
}

func TestArchivingAndDeletingTakeTheRowAtOnceAndAFailureBringsItBack(t *testing.T) {
	for _, tc := range []struct {
		name string
		do   func(hs *harness)
		call string
	}{
		{"archive", func(hs *harness) { hs.run(hs.c.archive) }, "MoveTo"},
		{"delete", func(hs *harness) {
			hs.run(hs.c.deleteForever)
			hs.run(hs.asked[len(hs.asked)-1].Yes)
		}, "Delete"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hs := newHarness(t, withArchive(t))
			hs.start()
			hs.key(nil, 't', app.ModCtrl)
			hs.pickMessage(t, "Kernel")
			hold := make(chan struct{})
			release := sync.OnceFunc(func() { close(hold) })
			t.Cleanup(release)
			hs.mail.set(func() { hs.mail.hold = hold })
			tc.do(hs)
			if _, ok := hs.rowOf("Kernel"); ok {
				t.Fatalf("the row waited for the service's %s", tc.call)
			}
			release()
			hs.settle()
			if _, ok := hs.rowOf("Kernel"); ok || len(hs.mail.called(tc.call)) != 1 {
				t.Fatalf("after the service agreed: listed %v, calls %q", ok, hs.mail.called(tc.call))
			}
			hs.mail.set(func() {
				hs.mail.hold, hs.mail.refused = nil, map[string]error{tc.call: errors.New("lys-mail: account work: offline")}
			})
			hs.pickMessage(t, "Re: Compilers")
			tc.do(hs)
			hs.settle()
			if _, ok := hs.rowOf("Re: Compilers"); !ok || hs.toasts[len(hs.toasts)-1] != locale.T().Get("mail-action-failed") {
				t.Fatalf("after a failed %s: rows %q, toasts %q", tc.call, hs.messageSubjects(), hs.toasts)
			}
		})
	}
}
