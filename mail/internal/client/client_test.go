package client

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

func twoAccounts(t *testing.T) *fakeMail {
	f := newFakeMail(t)
	f.accounts = []mailapi.Account{
		{ID: "work", Name: "Work", Address: "ada@work.example", State: mailapi.StateOnline},
		{ID: "home", Address: "ada@home.example", State: mailapi.StateOffline},
	}
	f.folders["work"] = []mailapi.Folder{{Name: "Lists"}, {Name: "Trash", Role: "trash"}, {Name: mailapi.Inbox, Role: "inbox", Unread: 2}, {Name: "Sent", Role: "sent"}}
	f.folders["home"] = []mailapi.Folder{{Name: mailapi.Inbox, Role: "inbox", Unread: 1}}
	f.lists[FolderOf("work", mailapi.Inbox)] = []mailapi.Summary{
		summary(1, 10, 5, "Grace", "Compilers"),
		summary(2, 20, 3, "Linus", "Kernel", "seen"),
		summary(3, 10, 1, "Grace", "Re: Compilers"),
	}
	f.lists[FolderOf("home", mailapi.Inbox)] = []mailapi.Summary{summary(4, 40, 2, "Mum", "Dinner")}
	f.lists[FolderOf("work", "Lists")] = []mailapi.Summary{summary(5, 50, 4, "List", "Digest", "seen")}
	f.threads[10] = []mailapi.Summary{summary(1, 10, 5, "Grace", "Compilers"), summary(6, 10, 4, "Ada", "Re: Compilers", "seen"), summary(3, 10, 1, "Grace", "Re: Compilers")}
	f.shown[3] = shownMail{raw: compilers, pictures: []body.Resource{{URL: remotePicture, Type: mediatype.PNG, Data: pngIn(red)}}, attachments: []mailapi.Attachment{{Part: "2", Type: mediatype.PDF, Name: "notes.pdf", Size: 9}}}
	f.shown[5] = shownMail{raw: "Subject: Digest\r\n\r\nlist"}
	f.parts["3/2"] = "%PDF-1.4\n"
	return f
}

func TestTheSidebarListsEveryInboxThenEachAccountWithItsFoldersAndUnreadCounts(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	want := []string{"All Inboxes 3", "Work Inbox 2", "Sent", "Trash", "Lists", "home Inbox 1"}
	if got := hs.sideLabels(); !slices.Equal(got, want) {
		t.Fatalf("sidebar %q, want %q", got, want)
	}
	hs.run(func() {
		reads := hs.sideReads()
		for _, want := range []string{"home, Offline", "Inbox, One unread", "Work, Hide Folders"} {
			if !slices.Contains(reads, want) {
				t.Errorf("a screen reader hears %q, want %q among it", reads, want)
			}
		}
	})
	if hs.title != "Re: Compilers" {
		t.Errorf("title %q", hs.title)
	}
}

func TestTheUnifiedInboxShowsEveryInboxNewestFirstAndThreaded(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	if got, want := hs.messageSubjects(), []string{"Re: Compilers", "Dinner", "Kernel"}; !slices.Equal(got, want) {
		t.Fatalf("threaded unified inbox %q, want %q", got, want)
	}
	var count int
	var unread bool
	hs.run(func() { count, unread = hs.c.messages.rows.All()[0].count, hs.c.messages.rows.All()[0].unread })
	if count != 2 || !unread {
		t.Errorf("the conversation row counts %d, unread %v", count, unread)
	}
	hs.key(nil, 't', app.ModCtrl)
	if got, want := hs.messageSubjects(), []string{"Re: Compilers", "Dinner", "Kernel", "Compilers"}; !slices.Equal(got, want) {
		t.Fatalf("flat unified inbox %q, want %q", got, want)
	}
	hs.key(nil, 't', app.ModCtrl)
	if got := hs.messageSubjects(); len(got) != 3 {
		t.Fatalf("back to threaded: %q", got)
	}
}

func TestAConversationExpandsWithRightAndFoldsWithLeft(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	hs.pickMessage(t, "Re: Compilers")
	list := hs.c.messages.list
	hs.key(list, xkb.KeyRight, 0)
	if got, want := hs.messageSubjects(), []string{"Re: Compilers", "Compilers", "Re: Compilers", "Re: Compilers", "Dinner", "Kernel"}; !slices.Equal(got, want) {
		t.Fatalf("expanded %q, want %q", got, want)
	}
	if calls := hs.mail.called("Thread"); !slices.Equal(calls, []string{"Thread 10"}) {
		t.Errorf("thread calls %v", calls)
	}
	hs.key(list, xkb.KeyLeft, 0)
	if got := hs.messageSubjects(); len(got) != 3 {
		t.Fatalf("folded %q", got)
	}
	hs.pickMessage(t, "Kernel")
	hs.key(list, xkb.KeyRight, 0)
	if got := hs.mail.called("Thread"); len(got) != 1 {
		t.Errorf("a message alone in its conversation expanded: %v", got)
	}
}

func TestPagesLoadAsTheListNearsItsEndAndVisitEachMessageOnce(t *testing.T) {
	f := newFakeMail(t)
	f.accounts = []mailapi.Account{{ID: "work", State: mailapi.StateOnline}}
	f.folders["work"] = []mailapi.Folder{{Name: mailapi.Inbox, Role: "inbox"}}
	var all []mailapi.Summary
	for i := range 2*pageSize + 30 {
		all = append(all, summary(int64(i+1), int64(i+1), i/3, "S", fmt.Sprintf("m%d", i+1), "seen"))
	}
	f.lists[FolderOf("work", mailapi.Inbox)] = all
	hs := newHarness(t, f)
	hs.start()
	if got := hs.messageSubjects(); len(got) != pageSize {
		t.Fatalf("first page %d rows", len(got))
	}
	for range 5 {
		hs.do(func() {
			hs.layout()
			hs.c.messages.list.RevealRow(len(hs.c.messages.rows.All()) - 1)
			hs.layout()
		})
	}
	got := hs.messageSubjects()
	if len(got) != len(all) || len(slices.Compact(slices.Sorted(slices.Values(got)))) != len(all) {
		t.Fatalf("paged through %d rows, %d distinct, want %d", len(got), len(slices.Compact(slices.Sorted(slices.Values(got)))), len(all))
	}
	if calls := hs.mail.called("Inboxes"); len(calls) != 3 || calls[0] != "Inboxes 0" {
		t.Fatalf("pages asked %v, want three, the first from the start", calls)
	}
}

// remotePicture is the picture from the internet message 3 shows.
const remotePicture = "https://pics.example/a.png"

// compilers is message 3: a line of HTML over its picture from the
// internet, drawn 40 CSS px square.
const compilers = "Subject: Re: Compilers\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" +
	`<body style="margin:0"><p style="margin:0;height:20px">hello</p><img src="` + remotePicture + `" style="display:block;width:40px;height:40px">`

// pictureShows is whether the reader's document draws message 3's
// picture where it lies.
func (hs *harness) pictureShows(t *testing.T) bool {
	t.Helper()
	var shows bool
	hs.run(func() {
		doc := hs.c.reader.view.Document()
		if doc == nil {
			return
		}
		if err := doc.Settle(context.Background(), image.Rect(0, 0, 1, 1)); err != nil {
			t.Fatal(err)
		}
		tile, err := doc.Tile(0)
		if err != nil {
			t.Fatal(err)
		}
		dpr := doc.Viewport().DPR
		shows = tile.RGBAAt(int(20*dpr), int(40*dpr)) == red
	})
	return shows
}

func TestSelectingAMessageShowsItAndThenItsPicturesFromTheInternet(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	hs.pickMessage(t, "Re: Compilers")
	if calls := hs.mail.called("Display", "RemotePictures"); !slices.Equal(calls, []string{"Display 3", "RemotePictures 3"}) {
		t.Fatalf("display calls %v, want the message and then its remote pictures", calls)
	}
	if !hs.pictureShows(t) {
		t.Error("the picture from the internet does not show")
	}
	if hs.title != "Re: Compilers" {
		t.Errorf("title %q", hs.title)
	}
	hs.pickSource(t, FolderOf("work", "Lists"))
	hs.pickMessage(t, "Digest")
	if calls := hs.mail.called("Display", "RemotePictures"); calls[len(calls)-1] != "Display 5" {
		t.Fatalf("a message without remote pictures: display calls %v, want no fetch of pictures", calls)
	}
	before := len(hs.mail.called("Display", "RemotePictures"))
	hs.do(func() { hs.c.reader.show(3, "Re: Compilers") })
	if calls := hs.mail.called("Display", "RemotePictures"); len(calls) != before {
		t.Fatalf("going back asked the service again: %v", calls[before:])
	}
	if !hs.pictureShows(t) {
		t.Error("going back, the picture from the internet does not show")
	}
}

// The pictures go in the document that is open, which keeps what is selected
// in it, and those that could not be fetched are asked for again.
func TestPicturesFromTheInternetGoInTheMessageThatIsOpen(t *testing.T) {
	f := twoAccounts(t)
	f.set(func() { f.failingRemote = errors.New("pics.example: no route to host") })
	hs := newHarness(t, f)
	hs.start()
	hs.pickMessage(t, "Re: Compilers")
	var open *htmlview.Document
	hs.run(func() {
		open = hs.c.reader.view.Document()
		if err := open.SelectAll(); err != nil {
			t.Fatal(err)
		}
	})
	if hs.pictureShows(t) {
		t.Error("a picture that could not be fetched shows")
	}
	f.set(func() { f.failingRemote = nil })
	hs.do(func() { hs.c.reader.show(3, "Re: Compilers") })
	if !hs.pictureShows(t) {
		t.Error("the picture from the internet does not show")
	}
	hs.run(func() {
		now := hs.c.reader.view.Document()
		if selected, _ := now.SelectedText(); now != open || strings.TrimSpace(selected) != "hello" {
			t.Errorf("another document is open %v, with %q selected; want the same one and hello", now != open, selected)
		}
	})
	if calls := hs.mail.called("Display", "RemotePictures"); !slices.Equal(calls, []string{"Display 3", "RemotePictures 3", "RemotePictures 3"}) {
		t.Errorf("display calls %v, want the message shown once and its pictures asked for twice", calls)
	}
}

func TestAMessageWhosePicturesCannotBeFetchedStillShows(t *testing.T) {
	f := twoAccounts(t)
	hs := newHarness(t, f)
	f.set(func() { f.failingRemote = errors.New("pics.example: no route to host") })
	hs.start()
	hs.pickMessage(t, "Re: Compilers")
	var doc bool
	hs.run(func() {
		doc = hs.c.reader.view.Document() != nil && hs.c.reader.page.Visible() && !hs.c.reader.failure.Visible()
	})
	if !doc {
		t.Fatal("the message does not show when its pictures cannot be fetched")
	}
	if hs.pictureShows(t) {
		t.Error("a picture that could not be fetched shows")
	}
	if logged := hs.logged.String(); !strings.Contains(logged, "no route to host") {
		t.Errorf("logged %q, want why the pictures did not come", logged)
	}
}

func TestAnAttachmentOpensAndQuickLooksFromItsOwnCopy(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	hs.pickMessage(t, "Re: Compilers")
	var open, look *widget.Button
	hs.run(func() {
		open = treetest.Button(t, hs.c.reader.files, locale.T().Get("mail-attachment-open", i18n.Str("name", "notes.pdf"), i18n.Str("size", shelllocale.Desktop().ByteSize(9))))
		look = treetest.Button(t, hs.c.reader.files, locale.T().Get("mail-attachment-look", i18n.Str("name", "notes.pdf")))
	})
	hs.do(open.OnClick)
	hs.do(look.OnClick)
	if len(hs.opened) != 1 || len(hs.looked) != 1 || filepath.Base(hs.opened[0]) != "notes.pdf" {
		t.Fatalf("opened %v, looked at %v", hs.opened, hs.looked)
	}
	if data, err := os.ReadFile(hs.opened[0]); err != nil || string(data) != "%PDF-1.4\n" {
		t.Fatalf("the attachment's copy %q %v", data, err)
	}
	hs.mail.set(func() { delete(hs.mail.parts, "3/2") })
	hs.do(open.OnClick)
	if len(hs.opened) != 1 || !slices.Contains(hs.toasts, locale.T().Get("mail-attachment-failed", i18n.Str("name", "notes.pdf"))) {
		t.Fatalf("a part that cannot be read opened %v, toasts %v", hs.opened, hs.toasts)
	}
}

func (hs *harness) readerLabels() []string {
	var out []string
	hs.run(func() {
		if hs.c.reader.empty.Visible() {
			out = treetest.Labels(hs.c.reader.empty)
		}
	})
	return out
}

func TestWhyAMessageIsNotLaidOutStaysInTheLog(t *testing.T) {
	for want, err := range map[string]error{
		"":                                 fmt.Errorf("show: %w", &unshown{id: 7, err: &undrawn{errors.New("htmlview: laying the document out")}}),
		"The message is too large to show": &unshown{id: 7, err: &undrawn{fmt.Errorf("bodyview: %w", body.ErrTooLarge)}},
		"offline":                          &unshown{id: 7, err: errors.New("offline")},
	} {
		if got := said(err); got != want {
			t.Errorf("%v is said as %q, want %q", err, got, want)
		}
	}
}

func TestAMessageThatIsGoneOrFailsSaysSo(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	hs.pickMessage(t, "Dinner")
	if labels := hs.readerLabels(); !slices.Equal(labels, []string{"This message no longer exists"}) || len(hs.toasts) != 0 || hs.title != "This message no longer exists" {
		t.Fatalf("a vanished message: reader %q, toasts %v, title %q", labels, hs.toasts, hs.title)
	}
	hs.mail.set(func() { hs.mail.err = errors.New("lys-mail: offline") })
	hs.pickMessage(t, "Kernel")
	var failure []string
	hs.run(func() {
		if hs.c.reader.failure.Visible() {
			failure = treetest.Labels(hs.c.reader.failure)
		}
	})
	if !slices.Contains(failure, "The message could not be shown") || !slices.Contains(failure, "lys-mail: offline") {
		t.Fatalf("a failed message: the reader reads %q, want the failure and its reason in place", failure)
	}
	var shown bool
	hs.run(func() { shown = hs.c.reader.view.Document() != nil })
	if shown {
		t.Error("the reader shows a document after failures")
	}
}

func TestWithoutTheServiceOrAnAccountTheWindowSaysWhy(t *testing.T) {
	down := newFakeMail(t)
	down.err = errors.New(dbusx.NameServiceUnknown)
	hs := newHarness(t, down)
	hs.start()
	if labels := treetest.Labels(hs.c.messages.empty); !slices.Contains(labels, "Mail is not running") || !slices.Contains(hs.toasts, "Mail is not running") {
		t.Fatalf("without the service: %q, toasts %v", labels, hs.toasts)
	}
	none := newHarness(t, newFakeMail(t))
	none.start()
	if labels := treetest.Labels(none.c.messages.empty); !slices.Contains(labels, "No mail accounts") || len(none.toasts) != 0 {
		t.Fatalf("without accounts: %q, toasts %v", labels, none.toasts)
	}
}

func TestCountsAndNewMailFollowTheService(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	hs.do(func() { hs.c.CountsChanged(mailapi.CountsEvent{Account: "work", Folder: mailapi.Inbox, Unread: 7}) })
	if got := hs.sideLabels(); got[0] != "All Inboxes 8" || got[1] != "Work Inbox 7" {
		t.Fatalf("after a count changed: %q", got)
	}
	before := len(hs.mail.called("Inboxes"))
	hs.do(func() { hs.c.NewMail(mailapi.NewMailEvent{Account: "work", Folder: "Lists"}) })
	if after := len(hs.mail.called("Inboxes")); after != before {
		t.Fatalf("new mail in another folder reloaded the inboxes")
	}
	hs.mail.set(func() {
		hs.mail.lists[FolderOf("home", mailapi.Inbox)] = append(hs.mail.lists[FolderOf("home", mailapi.Inbox)], summary(9, 90, 0, "Mum", "Lunch"))
	})
	hs.do(func() { hs.c.NewMail(mailapi.NewMailEvent{Account: "home", Folder: mailapi.Inbox}) })
	if got := hs.messageSubjects(); got[0] != "Lunch" {
		t.Fatalf("new mail in an inbox: %q", got)
	}
	hs.do(func() {
		hs.c.AccountsChanged([]mailapi.Account{{ID: "work", Name: "Work", State: mailapi.StateOnline}})
	})
	if got := hs.sideLabels(); slices.ContainsFunc(got, func(l string) bool { return strings.HasPrefix(l, "home") }) {
		t.Fatalf("a removed account stays: %q", got)
	}
}

func TestOpeningAMessageThatIsGoneShowsSoInPlaceOfTheMessage(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	var first int64
	hs.run(func() { first = hs.c.reader.current })
	if first != 3 {
		t.Fatalf("before a message: the reader shows %d, want the first message", first)
	}
	hs.do(func() { hs.c.Reveal(mailapi.Envelope{ID: 5, Account: "work", Folder: "Lists", Subject: "Digest"}) })
	hs.do(hs.c.Gone)
	var visible bool
	var current int64
	hs.run(func() {
		visible, current = hs.c.reader.page.Visible() || hs.c.reader.header.Visible(), hs.c.reader.current
	})
	if labels := hs.readerLabels(); !slices.Equal(labels, []string{"This message no longer exists"}) || visible || current != 0 || hs.title != "This message no longer exists" {
		t.Fatalf("opened a message that is gone: reader %q, message still visible %t, replies answer %d, title %q", labels, visible, current, hs.title)
	}
	hs.do(func() { hs.c.Reveal(mailapi.Envelope{ID: 5, Account: "work", Folder: "Lists", Subject: "Digest"}) })
	if labels := hs.readerLabels(); labels != nil || hs.title != "Digest" {
		t.Fatalf("a message after one that was gone: reader %q, title %q", labels, hs.title)
	}
}

func TestRevealOpensTheMessagesFolderAndShowsIt(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	hs.do(func() { hs.c.Reveal(mailapi.Envelope{ID: 5, Account: "work", Folder: "Lists", Subject: "Digest"}) })
	var src Source
	var selected int64
	var shown bool
	hs.run(func() {
		src, selected, shown = hs.c.messages.source(), hs.c.messages.selectedID(), hs.c.reader.view.Document() != nil && hs.c.reader.current == 5
	})
	if src != FolderOf("work", "Lists") || selected != 5 || !shown {
		t.Fatalf("revealed in %+v, selected %d, showing it %v", src, selected, shown)
	}
}

func TestRevealOpensADraftToWriteOn(t *testing.T) {
	f := composingMail(t)
	f.folders["work"] = append(f.folders["work"], mailapi.Folder{Name: "Drafts", Role: mailapi.RoleDrafts})
	f.lists[FolderOf("work", "Drafts")] = []mailapi.Summary{summary(7, 70, 1, "Ada", "Plans", "seen", "draft")}
	f.compose().drafts[7] = mailapi.Resumed{Draft: mailapi.Draft{Account: "work", From: "ada@work.example", Subject: "Plans", Text: "So far", Replaces: 7}}
	hs := newHarness(t, f)
	hs.start()
	hs.do(func() {
		hs.c.Reveal(mailapi.Envelope{ID: 7, Account: "work", Folder: "Drafts", Subject: "Plans", Flags: []mailapi.Flag{mailapi.FlagSeen, mailapi.FlagDraft}})
	})
	m := hs.composing(t)
	if _, _, _, _, subject, text := fields(hs, m); subject != "Plans" || text != "So far" {
		t.Fatalf("a draft revealed is written on as %q, %q", subject, text)
	}
}

func TestOpeningMailSelectsTheFirstMessageAndRendersIt(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	wait := func(want int64) {
		t.Helper()
		waittest.Until(t, func() bool {
			var selected, current int64
			var rendered bool
			hs.run(func() {
				selected = hs.c.messages.selectedID()
				current = hs.c.reader.current
				rendered = hs.c.reader.view.Document() != nil
			})
			return selected == want && current == want && rendered
		}, "the first message selected and rendered")
	}
	wait(3)
	hs.pickSource(t, FolderOf("work", "Lists"))
	wait(5)
}

func TestF5ChecksEveryAccountOfTheUnifiedInboxAndF6MovesBetweenTheLists(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	hs.key(nil, xkb.KeyF5, 0)
	if got := slices.Sorted(slices.Values(hs.mail.called("Sync"))); !slices.Equal(got, []string{"Sync home", "Sync work"}) {
		t.Fatalf("F5 synced %v", got)
	}
	hs.pickSource(t, FolderOf("home", mailapi.Inbox))
	hs.key(nil, xkb.KeyF5, 0)
	if got := hs.mail.called("Sync"); got[len(got)-1] != "Sync home" || len(got) != 3 {
		t.Fatalf("F5 in one account synced %v", got)
	}
	hs.key(hs.c.messages.list, xkb.KeyF6, 0)
	if hs.focus != widget.Widget(hs.c.messages.list) {
		t.Fatalf("F6 from the messages with the sidebar hidden focused %T", hs.focus)
	}
	hs.showSidebar(t)
	hs.key(hs.c.messages.list, xkb.KeyF6, 0)
	if hs.focus != widget.Widget(hs.c.side.List) {
		t.Fatalf("F6 from the messages focused %T", hs.focus)
	}
	hs.key(hs.c.side.List, xkb.KeyF6, 0)
	if hs.focus != widget.Widget(hs.c.messages.list) {
		t.Fatalf("F6 from the folders focused %T", hs.focus)
	}
}

func syncingAccount(t *testing.T) *fakeMail {
	f := newFakeMail(t)
	f.accounts = []mailapi.Account{{ID: "gmail", Name: "Gmail", State: mailapi.StateSyncing}}
	return f
}

func (hs *harness) emptyLabels() []string {
	var out []string
	hs.run(func() { out = treetest.Labels(hs.c.messages.empty) })
	return out
}

func TestAnInboxBeforeTheFirstSyncShowsSyncingAndLogsNothing(t *testing.T) {
	hs := newHarnessIn(t, syncingAccount(t), remembering(t, Remembered{Opened: place{Account: "gmail", Folder: mailapi.Inbox}}))
	hs.start()
	if labels := hs.emptyLabels(); !slices.Contains(labels, "Syncing…") {
		t.Fatalf("an inbox not synced yet shows %q", labels)
	}
	for range 3 {
		hs.do(func() { hs.c.AccountChanged(mailapi.AccountEvent{Account: "gmail", State: mailapi.StateSyncing}) })
		hs.do(func() { hs.c.AccountChanged(mailapi.AccountEvent{Account: "gmail", State: mailapi.StateOffline}) })
	}
	if pages := hs.mail.called("Page"); len(pages) != 1 {
		t.Fatalf("the inbox not synced yet was asked for %d times: %v", len(pages), pages)
	}
	if logged := hs.logged.String(); logged != "" || len(hs.toasts) != 0 {
		t.Fatalf("an inbox not synced yet logged %q and toasted %v", logged, hs.toasts)
	}
}

func TestTheInboxLoadsOnceTheServiceSaysItExists(t *testing.T) {
	for name, appear := range map[string]func(c *Client){
		"counts": func(c *Client) {
			c.CountsChanged(mailapi.CountsEvent{Account: "gmail", Folder: mailapi.Inbox, Unread: 1})
		},
		"account": func(c *Client) { c.AccountChanged(mailapi.AccountEvent{Account: "gmail", State: mailapi.StateOnline}) },
	} {
		t.Run(name, func(t *testing.T) {
			hs := newHarnessIn(t, syncingAccount(t), remembering(t, Remembered{Opened: place{Account: "gmail", Folder: mailapi.Inbox}}))
			hs.start()
			hs.do(func() { hs.c.CountsChanged(mailapi.CountsEvent{Account: "gmail", Folder: "Lists"}) })
			if pages := hs.mail.called("Page"); len(pages) != 1 {
				t.Fatalf("another folder's count reloaded the inbox not synced yet: %v", pages)
			}
			hs.mail.set(func() {
				hs.mail.folders["gmail"] = []mailapi.Folder{{Name: mailapi.Inbox, Role: mailapi.RoleInbox, Unread: 1}}
				hs.mail.lists[FolderOf("gmail", mailapi.Inbox)] = []mailapi.Summary{summary(1, 1, 0, "Grace", "Welcome")}
				hs.mail.shown[1] = shownMail{raw: "Subject: Welcome\r\n\r\nhi"}
			})
			hs.do(func() { appear(hs.c) })
			if got := hs.messageSubjects(); !slices.Equal(got, []string{"Welcome"}) {
				t.Fatalf("once the inbox exists the list shows %q", got)
			}
			if logged := hs.logged.String(); logged != "" || len(hs.toasts) != 0 {
				t.Fatalf("loading the inbox logged %q and toasted %v", logged, hs.toasts)
			}
		})
	}
}

func TestAFolderThatIsGoneIsStillReported(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	hs.mail.set(func() {
		hs.mail.folders["work"] = slices.DeleteFunc(hs.mail.folders["work"], func(f mailapi.Folder) bool { return f.Name == "Lists" })
	})
	hs.pickSource(t, FolderOf("work", "Lists"))
	if labels := hs.emptyLabels(); !slices.Contains(labels, "The messages could not be loaded") {
		t.Fatalf("a folder that is gone shows %q", labels)
	}
	if logged := hs.logged.String(); !strings.Contains(logged, `"Lists"`) || !slices.Contains(hs.toasts, "The messages could not be loaded") {
		t.Fatalf("a folder that is gone logged %q and toasted %v", logged, hs.toasts)
	}
	hs.do(func() { hs.c.CountsChanged(mailapi.CountsEvent{Account: "work", Folder: mailapi.Inbox, Unread: 3}) })
	if pages := hs.mail.called("Page work Lists"); len(pages) != 1 {
		t.Fatalf("a folder that is gone was asked for again: %v", pages)
	}
}

func TestNestedFoldersShowUnderTheirParents(t *testing.T) {
	f := newFakeMail(t)
	f.accounts = []mailapi.Account{{ID: "office", Name: "Office", State: mailapi.StateOnline}}
	exchange := func(name string, role mailapi.Role) mailapi.Folder {
		return mailapi.Folder{Name: name, Role: role, Delim: "/"}
	}
	f.folders["office"] = []mailapi.Folder{
		exchange("Archive", mailapi.RoleNone), exchange("Calendar", mailapi.RoleNone), exchange("Calendar/Birthdays", mailapi.RoleNone),
		exchange("Deleted Items", mailapi.RoleTrash), exchange("Deleted Items/Mailspring", mailapi.RoleNone),
		exchange("Deleted Items/Mailspring/Snoozed", mailapi.RoleNone), exchange("Drafts", mailapi.RoleDrafts),
		exchange(mailapi.Inbox, mailapi.RoleInbox), exchange("INBOX/Lists", mailapi.RoleNone), exchange("Junk Email", mailapi.RoleJunk),
		exchange("Scheduled", mailapi.RoleNone), exchange("Sent Items", mailapi.RoleSent), exchange("Shared/Team", mailapi.RoleNone),
	}
	hs := newHarness(t, f)
	hs.start()
	type shown struct {
		label string
		depth int
	}
	var got []shown
	hs.run(func() {
		for _, r := range hs.c.side.rows[2:] {
			got = append(got, shown{hs.c.side.place(r).Title, r.depth})
		}
	})
	want := []shown{
		{"Drafts", 0},
		{"Sent", 0},
		{"Junk", 0},
		{"Trash", 0},
		{"Mailspring", 1},
		{"Snoozed", 2},
		{"Archive", 0},
		{"Calendar", 0},
		{"Birthdays", 1},
		{"Lists", 0},
		{"Scheduled", 0},
		{"Shared/Team", 0},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("sidebar %v, want %v", got, want)
	}
	hs.pickSource(t, FolderOf("office", "Calendar/Birthdays"))
	if got := hs.mail.called("Page office"); !slices.Equal(got, []string{"Page office Calendar/Birthdays 0"}) {
		t.Fatalf("picking a nested folder paged %v", got)
	}
}

func TestADotInADovecotFoldersNameNestsOnlyUnderAFolderOfThatDelimiter(t *testing.T) {
	f := newFakeMail(t)
	f.accounts = []mailapi.Account{{ID: "home", State: mailapi.StateOnline}}
	f.folders["home"] = []mailapi.Folder{
		{Name: mailapi.Inbox, Role: mailapi.RoleInbox, Delim: "."},
		{Name: "Notes", Delim: "."},
		{Name: "Notes.2026", Delim: "."},
		{Name: "v1", Delim: "/"},
		{Name: "v1.2", Delim: "/"},
	}
	hs := newHarness(t, f)
	hs.start()
	want := []string{"All Inboxes", "home Inbox", "Notes", "2026", "v1", "v1.2"}
	if got := hs.sideLabels(); !slices.Equal(got, want) {
		t.Fatalf("sidebar %q, want %q", got, want)
	}
}

func TestAFolderInTheServersOwnNamespaceShowsWithoutIt(t *testing.T) {
	f := newFakeMail(t)
	f.accounts = []mailapi.Account{{ID: "gmail", Name: "Gmail", State: mailapi.StateOnline}}
	f.folders["gmail"] = []mailapi.Folder{
		{Name: mailapi.Inbox, Role: mailapi.RoleInbox, Delim: "/"},
		{Name: "[Gmail]/Starred", Delim: "/"},
		{Name: "[Gmail]/Important", Delim: "/"},
		{Name: "[Receipts]", Delim: "/"},
		{Name: "Team]/Notes", Delim: "/"},
		{Name: "[Old", Delim: "."},
	}
	hs := newHarness(t, f)
	hs.start()
	want := []string{"All Inboxes", "Gmail Inbox", "Important", "Starred", "Team]/Notes", "[Old", "[Receipts]"}
	if got := hs.sideLabels(); !slices.Equal(got, want) {
		t.Fatalf("sidebar %q, want %q", got, want)
	}
}

func TestOpeningMailPutsTheKeyboardOnTheMessagesSoTheArrowsReadThem(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	hs.settle()
	if hs.focus != widget.Widget(hs.c.messages.list) {
		t.Fatalf("opening mail focused %T, want the message list, not the folders", hs.focus)
	}
	var selected int
	hs.do(func() {
		r := &widget.Router{Root: hs.c.Root()}
		if err := r.SetFocus(hs.focus); err != nil {
			t.Fatalf("the window cannot focus the message list as it opens: %v", err)
		}
		hs.layout()
		hs.c.messages.list.KeyAction(widget.KeyDown, 0)
		selected = hs.c.messages.list.Selected()
	})
	if selected < 0 {
		t.Error("Down on the message list as mail opened selected no message")
	}
}
