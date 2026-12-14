package client

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/mail/mailapi"
)

func plainText(s string) string { return strings.NewReplacer("⁨", "", "⁩", "").Replace(s) }

func TestQuestionMarkOpensASheetListingEveryShortcut(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	hs.key(hs.c.messages.search, '?', app.ModShift)
	if len(hs.sheets) != 0 {
		t.Fatalf("? typed in the search box opened %d sheets", len(hs.sheets))
	}
	hs.key(hs.c.messages.list, '?', app.ModShift)
	if len(hs.sheets) != 1 || hs.sheets[0].title != "Keyboard Shortcuts" {
		t.Fatalf("? opened %+v, want one Keyboard Shortcuts sheet", hs.sheets)
	}
	listed := map[string]string{}
	for _, s := range hs.sheets[0].sections {
		for _, it := range s.Items {
			listed[it.Keys] = it.Title
		}
	}
	for keys, title := range map[string]string{"Ctrl+E": "Archive", "Delete": "Move to Trash", "Shift+Delete": "Delete for Good", "Ctrl+Shift+R": "Reply All", "F5": "Check for New Mail", "question": "Keyboard Shortcuts"} {
		if listed[keys] != title {
			t.Errorf("the sheet lists %s as %q, want %q", keys, listed[keys], title)
		}
	}
	var n int
	for _, s := range keySections {
		for _, a := range s.actions {
			n += len(a.keys)
		}
	}
	if len(listed) != n {
		t.Errorf("the sheet lists %d shortcuts, want every one of the %d bound", len(listed), n)
	}
}

func TestToolbarButtonsNameTheirShortcutInTheTooltip(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	hs.run(func() {
		for _, name := range []string{"Archive (Ctrl+E)", "Move to Trash (Delete)", "New Message (Ctrl+N)", "Check for New Mail (F5)"} {
			if b := treetest.Button(t, hs.c.messages.root, name); b.TooltipText() != name {
				t.Errorf("the %q button's tooltip reads %q", name, b.TooltipText())
			}
		}
		if got := hs.c.messages.toggle.TooltipText(); got != "Show Messages One by One (Ctrl+T)" {
			t.Errorf("the view toggle reads %q", got)
		}
	})
	hs.do(func() { treetest.Button(t, hs.c.messages.root, "Archive (Ctrl+E)").OnClick() })
	if got := hs.mail.called("MoveTo"); len(got) != 0 {
		t.Errorf("Archive with nothing picked moved %v", got)
	}
}

func TestAnAccountFoldsAwayItsFoldersAndOpensAgain(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	hs.pickSource(t, FolderOf("work", "Lists"))
	p := hs.pointer()
	var at widget.Point
	hs.run(func() {
		hs.layout()
		b := treetest.WithClass(hs.c.side.list.Children()[1], "mail-account-folder")[0].(widget.Boundser).Bounds()
		at = widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	})
	hs.do(func() {
		p.r.Move(at)
		p.r.Press(widget.BTNLeft, at, 0, 0)
		p.r.Release(widget.BTNLeft, at, 0)
	})
	if got, want := hs.sideLabels(), []string{"All Inboxes 3", "Work 2", "home 1"}; !slices.Equal(got, want) {
		t.Fatalf("folded sidebar %q, want %q", got, want)
	}
	if got := hs.c.side.cur; got != FolderOf("work", mailapi.Inbox) {
		t.Errorf("folding the account away from Lists left %+v open, want its inbox", got)
	}
	hs.key(hs.c.side.list, xkb.KeyRight, 0)
	if got := hs.sideLabels(); len(got) != 6 {
		t.Fatalf("Right on the folded account shows %q, want its folders back", got)
	}
	hs.key(hs.c.side.list, xkb.KeyLeft, 0)
	if got := hs.sideLabels(); len(got) != 3 {
		t.Fatalf("Left on the account shows %q, want it folded", got)
	}
	hs.key(hs.c.side.list, xkb.KeyRight, 0)
	hs.pickSource(t, FolderOf("work", "Sent"))
	hs.key(hs.c.side.list, xkb.KeyLeft, 0)
	if got := hs.sideLabels(); len(got) != 6 || hs.c.side.cur != FolderOf("work", "Sent") {
		t.Fatalf("Left on a folder folded the sidebar to %q at %+v, want nothing to change", got, hs.c.side.cur)
	}
}

func TestAFailedAccountShowsItsReasonWhenItsStateIsClicked(t *testing.T) {
	f := twoAccounts(t)
	f.accounts[0].State, f.accounts[0].Error = mailapi.StateFailed, "the server refused the password"
	hs := newHarness(t, f)
	hs.start()
	reads := func() string {
		var out string
		hs.run(func() { out = strings.Join(treetest.Labels(hs.c.side.row(hs.c.side.rows[1])), " ") })
		return out
	}
	if got := reads(); strings.Contains(got, "refused") {
		t.Fatalf("the failed account reads %q before its state is clicked", got)
	}
	var name string
	hs.run(func() { name = hs.c.side.row(hs.c.side.rows[1]).(*sideLine).AccessibleName() })
	if plainText(name) != "Work, Failed, the server refused the password, 2 unread" {
		t.Errorf("the failed account's screen reader name is %q", name)
	}
	hs.do(func() { hs.c.side.explain("work") })
	if got := reads(); !strings.Contains(got, "the server refused the password") {
		t.Fatalf("the failed account reads %q once its state is clicked, want the reason", got)
	}
	hs.do(func() { hs.c.side.explain("home") })
	hs.run(func() {
		if got := treetest.Labels(hs.c.side.row(hs.c.side.rows[len(hs.c.side.rows)-1])); slices.ContainsFunc(got, func(l string) bool { return strings.Contains(l, "refused") }) {
			t.Errorf("an offline account without a reason reads %q", got)
		}
	})
}

func TestDatesReadRelativeToTodayAndThisWeek(t *testing.T) {
	at := func(d time.Duration) time.Time { return now.Add(d) }
	shell := i18n.Shell()
	for _, tc := range []struct {
		name string
		t    time.Time
		want string
	}{
		{"this morning", at(-3 * time.Hour), shell.Time(at(-3 * time.Hour))},
		{"just after midnight", time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC), shell.Time(time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC))},
		{"yesterday", at(-24 * time.Hour), shell.Weekday(at(-24 * time.Hour))},
		{"six days ago", at(-6 * 24 * time.Hour), shell.Weekday(at(-6 * 24 * time.Hour))},
		{"a week ago", at(-7 * 24 * time.Hour), shell.Date(at(-7 * 24 * time.Hour))},
		{"tomorrow", at(24 * time.Hour), shell.Date(at(24 * time.Hour))},
	} {
		if got := when(tc.t, now); got != tc.want {
			t.Errorf("%s reads %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestAMessageRowReadsSenderSubjectStateAndDate(t *testing.T) {
	f := twoAccounts(t)
	f.lists[FolderOf("work", mailapi.Inbox)][1].Flags = []mailapi.Flag{mailapi.FlagSeen, mailapi.FlagFlagged}
	hs := newHarness(t, f)
	hs.start()
	got := map[string]bool{}
	for _, r := range hs.showsOwnMessages(t, "in the unified inbox") {
		got[plainText(r)] = true
	}
	for _, want := range []string{"Grace, Re: Compilers, Unread, 2 messages, 11:00 AM", "Linus, Kernel, Flagged, 9:00 AM"} {
		if !got[strings.ReplaceAll(want, " AM", " AM")] {
			t.Errorf("no row reads %q among %v", want, got)
		}
	}
	hs.run(func() {
		dots := treetest.WithClass(hs.c.messages.list, "status-dot")
		if len(dots) != 2 {
			t.Errorf("%d unread dots, want one on each of the two unread rows", len(dots))
		}
	})
}

func TestTheReaderHeadsAMessageWithItsSenderRecipientsDateAndAccount(t *testing.T) {
	f, hs := readingAccounts(t)
	f.compose().envelopes[3] = mailapi.Envelope{ID: 3, Account: "work", Date: now.Unix(), Subject: "Re: Compilers",
		From: mailapi.Address{Name: "Grace", Addr: "grace@example.org"}, To: []mailapi.Address{{Name: "Ada", Addr: "ada@work.example"}}, Cc: []mailapi.Address{{Addr: "bob@example.org"}}}
	hs.start()
	hs.pickMessage(t, "Re: Compilers")
	r := hs.c.reader
	hs.run(func() {
		if !r.header.Visible() {
			t.Fatal("no header over a shown message")
		}
		labels := plainText(strings.Join(treetest.Labels(r.header), "\n"))
		for _, want := range []string{"Re: Compilers", "Grace <grace@example.org>", "To: Ada", "Cc: bob@example.org", "· Work", "Reply", "Reply All", "Forward"} {
			if !strings.Contains(labels, want) {
				t.Errorf("the header reads %q, want %q in it", labels, want)
			}
		}
		if got := treetest.All[*widget.Avatar](r.header); len(got) != 1 || got[0].Initials() != "G" {
			t.Errorf("the header's avatars %v, want Grace's initial", got)
		}
	})
	f.set(func() { f.shown[7] = shownMail{text: "Subject: Lost\r\n\r\nlost"} })
	hs.do(func() { r.show(7, "Lost") })
	hs.run(func() {
		if r.header.Visible() || r.view.Path() != "" {
			t.Errorf("a message whose envelope is gone shows a header %v and %q", r.header.Visible(), r.view.Path())
		}
		if labels := treetest.Labels(r.empty); !slices.Contains(labels, "This message no longer exists") {
			t.Errorf("a message whose envelope is gone reads %q", labels)
		}
	})
}

func TestAShortMessageStartsAtTheTopOfTheReadingPane(t *testing.T) {
	_, hs := readingAccounts(t)
	hs.start()
	hs.pickMessage(t, "Re: Compilers")
	win := newFrameWindow(t, hs, 1280, 800)
	r := hs.c.reader
	win.settle(t, "the message", func() bool { return r.view.Renderer() == preview.Document && r.view.PageDrawn(0) })
	hs.run(func() {
		view, slots := r.view.Root().Bounds(), r.pageSlots()
		if len(slots) == 0 {
			t.Fatal("no page shows")
		}
		if b := slots[0].Bounds(); b.H >= view.H || b.Y != view.Y {
			t.Errorf("a %d px tall message lies at %+v in a view at %+v, want it at the view's top", b.H, b, view)
		}
		if got := r.view.Opened().Heading; got != dochelper.HeadingOmitted {
			t.Errorf("the reader opened the message with heading %d, want its own header block omitted", got)
		}
	})
}
