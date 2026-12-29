package client

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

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
	for keys, title := range map[string]string{"Ctrl+E": "Archive", "Delete": "Move to Trash", "Shift+Delete": "Delete for Good", "Ctrl+Shift+R": "Reply All", "F5": "Check for New Mail", "?": "Keyboard Shortcuts"} {
		if listed[keys] != title {
			t.Errorf("the sheet lists %s as %q, want %q", keys, listed[keys], title)
		}
	}
	var n int
	for _, s := range keySections {
		for _, a := range s.Actions {
			n += len(a.Keys)
		}
	}
	if len(listed) != n {
		t.Errorf("the sheet lists %d shortcuts, want every one of the %d bound", len(listed), n)
	}
}

func TestEveryIconButtonIsNamedAndNamesItsShortcut(t *testing.T) {
	hs := newHarness(t, withArchive(t))
	hs.start()
	hs.key(hs.c.messages.list, xkb.KeyHome, 0)
	named := func(want ...string) {
		t.Helper()
		var got []string
		hs.run(func() {
			hs.layout()
			seen := map[string]string{}
			for _, b := range treetest.All[*widget.Button](hs.c.messages.root) {
				icons := treetest.All[*widget.Icon](b)
				if len(treetest.Labels(b)) > 0 || !widget.IsVisible(b) || len(icons) != 1 {
					continue
				}
				tip := b.TooltipText()
				if tip == "" || b.AccessibleName() == "" {
					t.Errorf("a button with the icon %s has the tooltip %q and the name %q", icons[0].Name(), tip, b.AccessibleName())
				}
				if other, twice := seen[icons[0].Name()]; twice && other != tip {
					t.Errorf("the icon %s means %q and %q", icons[0].Name(), other, tip)
				}
				seen[icons[0].Name()] = tip
				got = append(got, tip)
			}
		})
		if !slices.Equal(got, want) {
			t.Errorf("the buttons are %q, want %q", got, want)
		}
	}
	named("Show the Sidebar (F9)", "Check for New Mail (F5)", "New Message (Ctrl+N)", "Archive (Ctrl+E)", "Move to Trash (Delete)", "More Actions")
	hs.do(func() { hs.c.messages.list.SelectAll() })
	named("Select One Message Only", "Archive (Ctrl+E)", "Move to Trash (Delete)", "Move to Folder… (Ctrl+M)", "More Actions")
}

func TestArchivingWithNothingPickedMovesNothing(t *testing.T) {
	f := twoAccounts(t)
	f.lists = map[Source][]mailapi.Summary{}
	hs := newHarness(t, f)
	hs.start()
	hs.key(nil, 'e', app.ModCtrl)
	if got := hs.mail.called("MoveTo"); len(got) != 0 {
		t.Errorf("Archive with nothing picked moved %v", got)
	}
}

func TestAnAccountFoldsAwayItsFoldersAndOpensAgain(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	hs.showSidebar(t)
	hs.pickSource(t, FolderOf("work", "Lists"))
	p := hs.pointer()
	var at widget.Point
	hs.run(func() {
		hs.layout()
		b := treetest.WithClass(hs.c.side.List.Children()[1], "mail-account-fold")[0].(widget.Boundser).Bounds()
		at = widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	})
	hs.do(func() {
		p.r.Move(at)
		p.r.Press(evdev.BTNLeft, at, 0, 0)
		p.r.Release(evdev.BTNLeft, at, 0)
	})
	if got, want := hs.sideLabels(), []string{"All Inboxes 3", "Work Inbox 2", "home Inbox 1"}; !slices.Equal(got, want) {
		t.Fatalf("folded sidebar %q, want %q", got, want)
	}
	if got := hs.c.side.cur; got != FolderOf("work", mailapi.Inbox) {
		t.Errorf("folding the account away from Lists left %+v open, want its inbox", got)
	}
	hs.key(hs.c.side.List, xkb.KeyRight, 0)
	if got := hs.sideLabels(); len(got) != 6 {
		t.Fatalf("Right on the folded account shows %q, want its folders back", got)
	}
	hs.key(hs.c.side.List, xkb.KeyLeft, 0)
	if got := hs.sideLabels(); len(got) != 3 {
		t.Fatalf("Left on the account shows %q, want it folded", got)
	}
	hs.key(hs.c.side.List, xkb.KeyRight, 0)
	hs.pickSource(t, FolderOf("work", "Sent"))
	hs.key(hs.c.side.List, xkb.KeyLeft, 0)
	if got := hs.sideLabels(); len(got) != 6 || hs.c.side.cur != FolderOf("work", "Sent") {
		t.Fatalf("Left on a folder folded the sidebar to %q at %+v, want nothing to change", got, hs.c.side.cur)
	}
}

func TestAFailedAccountShowsItsReasonWhenItsStateIsClicked(t *testing.T) {
	f := twoAccounts(t)
	f.accounts[0].State, f.accounts[0].Error = mailapi.StateFailed, "the server refused the password"
	hs := newHarness(t, f)
	hs.start()
	reads := func() string { return hs.sideLabels()[1] }
	if got := reads(); got != "Work Failed Inbox 2" {
		t.Fatalf("the failed account reads %q before its state is clicked", got)
	}
	var trouble []*widget.Button
	hs.run(func() {
		for _, b := range treetest.All[*widget.Button](hs.c.side.List) {
			if b.HasClass("mail-account-trouble") {
				trouble = append(trouble, b)
			}
		}
	})
	if len(trouble) != 1 {
		t.Fatalf("%d accounts say what is the matter, want the failed one and not the offline one", len(trouble))
	}
	if name := i18n.Unisolated(trouble[0].AccessibleName()); name != "Work, Failed, the server refused the password" {
		t.Errorf("the failed account's screen reader name is %q", name)
	}
	hs.do(trouble[0].OnClick)
	if got := reads(); !strings.Contains(got, "the server refused the password") {
		t.Fatalf("the failed account reads %q once its state is clicked, want the reason", got)
	}
}

func TestAFailedAccountsReasonShowsInFullAndMovesTheRowsBelow(t *testing.T) {
	f := twoAccounts(t)
	f.accounts[0].State, f.accounts[0].Error = mailapi.StateFailed, strings.Repeat("the server refused the password ", 6)
	hs := newHarness(t, f)
	hs.start()
	hs.showSidebar(t)
	rows := func() (out []render.Rect) {
		hs.run(func() {
			hs.layout()
			for _, w := range hs.c.side.List.Children() {
				out = append(out, w.(widget.Boundser).Bounds())
			}
		})
		return out
	}
	closed := rows()
	hs.do(func() { hs.c.side.explain("work") })
	open := rows()
	if len(open) < 3 || open[0] != closed[0] {
		t.Fatalf("the rows lie at %v with the reason open, %v without it", open, closed)
	}
	hs.run(func() {
		reasons := treetest.WithClass(hs.c.side.List, "mail-account-reason")
		if len(reasons) != 1 {
			t.Fatalf("%d reasons are on screen, want 1", len(reasons))
		}
		at := reasons[0].(widget.Boundser).Bounds()
		if need := reasons[0].Measure(widget.Column, at.W).Nat; at.H < need {
			t.Errorf("the reason is %d px tall, and needs %d", at.H, need)
		}
		if row := open[1]; at.Y < row.Y || at.Y+at.H > row.Y+row.H {
			t.Errorf("the reason at %v leaves its row at %v", at, row)
		}
	})
	if open[2].Y != open[1].Y+open[1].H+closed[2].Y-closed[1].Y-closed[1].H {
		t.Errorf("the row below the reason lies at %v, under a row at %v", open[2], open[1])
	}
	hs.do(func() { hs.c.side.explain("work") })
	if again := rows(); !slices.Equal(again, closed) {
		t.Errorf("with the reason closed again the rows lie at %v, want %v as before", again, closed)
	}
}

func TestAMessageRowReadsSenderSubjectStateAndDate(t *testing.T) {
	f := twoAccounts(t)
	f.lists[FolderOf("work", mailapi.Inbox)][1].Flags = []mailapi.Flag{mailapi.FlagSeen, mailapi.FlagFlagged}
	hs := newHarness(t, f)
	hs.start()
	got := map[string]bool{}
	for _, r := range hs.showsOwnMessages(t, "in the unified inbox") {
		got[i18n.Unisolated(r)] = true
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
	f.compose().envelopes[3] = mailapi.Envelope{
		ID: 3, Account: "work", Date: now.Unix(), Subject: "Re: Compilers",
		From: mailapi.Address{Name: "Grace", Addr: "grace@example.org"}, To: []mailapi.Address{{Name: "Ada", Addr: "ada@work.example"}}, Cc: []mailapi.Address{{Addr: "bob@example.org"}},
	}
	hs.start()
	hs.pickMessage(t, "Re: Compilers")
	r := hs.c.reader
	hs.run(func() {
		if !r.header.Visible() {
			t.Fatal("no header over a shown message")
		}
		labels := i18n.Unisolated(strings.Join(treetest.Labels(r.header), "\n"))
		for _, want := range []string{"Re: Compilers", "Grace <grace@example.org>", "To: Ada", "Cc: bob@example.org", "· Work", "Reply", "Reply All", "Forward"} {
			if !strings.Contains(labels, want) {
				t.Errorf("the header reads %q, want %q in it", labels, want)
			}
		}
		if got := treetest.All[*widget.Avatar](r.header); len(got) != 1 || got[0].Initials() != "G" {
			t.Errorf("the header's avatars %v, want Grace's initial", got)
		}
	})
	f.set(func() { f.shown[7] = shownMail{raw: "Subject: Lost\r\n\r\nlost"} })
	hs.do(func() { r.show(7, "Lost") })
	hs.run(func() {
		if r.header.Visible() || r.view.Document() != nil {
			t.Errorf("a message whose envelope is gone shows a header %v and a document %v", r.header.Visible(), r.view.Document() != nil)
		}
		if labels := treetest.Labels(r.empty); !slices.Contains(labels, "This message no longer exists") {
			t.Errorf("a message whose envelope is gone reads %q", labels)
		}
	})
}

// A short message starts at the top of the reading pane, its paper
// filling the pane below it with nothing to scroll.
func TestAShortMessageStartsAtTheTopOfTheReadingPane(t *testing.T) {
	_, hs := readingAccounts(t)
	hs.start()
	hs.pickMessage(t, "Re: Compilers")
	win := newFrameWindow(t, hs, 1280, 800)
	r := hs.c.reader
	win.settle(t, "the message", func() bool { return r.view.Document() != nil && r.view.Bounds().H > 0 })
	hs.run(func() {
		view, page, doc := r.view.Bounds(), r.page.Bounds(), r.view.Document().Height()*hs.c.cfg.Scale
		if doc >= float64(page.H) {
			t.Fatalf("the message is %v px tall in a pane %d tall, not a short one", doc, page.H)
		}
		if view.Y != page.Y || view.H != page.H {
			t.Errorf("a message %v px tall lies at %+v in a pane at %+v, want it at the pane's top, filling it", doc, view, page)
		}
		if rg := r.page.AxisRange(widget.Column); rg.Overflows() {
			t.Errorf("the pane scrolls %+v over a message that fits", rg)
		}
		if _, y := r.page.Offset(); y != 0 {
			t.Errorf("the pane opens scrolled %d px down", y)
		}
	})
}

// The name of an account is a heading over its folders, smaller than they are
// and apart from the account above.
func TestAnAccountHeadsItsFoldersWithAGapAboveIt(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	hs.showSidebar(t)
	hs.run(func() {
		hs.layout()
		headed := 0
		var folder, above int
		for _, w := range hs.c.side.List.Children() {
			names := treetest.All[*widget.Label](w)
			first, row := names[0], w.(widget.Boundser).Bounds()
			if !first.HasClass(css.CaptionHeading) {
				folder = first.Bounds().Y - row.Y
				continue
			}
			headed++
			above = first.Bounds().Y - row.Y
			if first.SizePx() >= names[1].SizePx() || names[1].HasClass(css.CaptionHeading) {
				t.Errorf("%q is %v px over %q at %v px, want it a smaller heading", first.Text(), first.SizePx(), names[1].Text(), names[1].SizePx())
			}
		}
		if headed != 2 || above <= folder {
			t.Errorf("%d accounts head their folders, a name %d px below its row's top where a folder's is %d", headed, above, folder)
		}
	})
}
