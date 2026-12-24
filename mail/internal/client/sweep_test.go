package client

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/tokens"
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
		for _, a := range s.actions {
			n += len(a.keys)
		}
	}
	if len(listed) != n {
		t.Errorf("the sheet lists %d shortcuts, want every one of the %d bound", len(listed), n)
	}
}

func TestToolbarButtonsNameTheirShortcutInTheTooltip(t *testing.T) {
	f := twoAccounts(t)
	f.lists = map[Source][]mailapi.Summary{}
	hs := newHarness(t, f)
	hs.start()
	hs.run(func() {
		for _, name := range []string{"Archive (Ctrl+E)", "Move to Trash (Delete)", "Check for New Mail (F5)"} {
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

func TestNewMessageIsAToolbarIconButtonSetApartFromTheSearchField(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	hs.run(func() {
		hs.layout()
		compose := treetest.Button(t, hs.c.messages.root, "New Message")
		if compose != hs.c.messages.compose {
			t.Fatal("the button named New Message is not the search row's compose button")
		}
		if got := compose.TooltipText(); got != "New Message (Ctrl+N)" {
			t.Errorf("the New Message button's tooltip reads %q", got)
		}
		if got := treetest.Labels(compose); len(got) != 0 {
			t.Errorf("the New Message button reads %q, want its icon alone", got)
		}
		if widget.HasClass(compose, css.SuggestedAction) {
			t.Error("the New Message button keeps the accent fill of a labelled button")
		}
		archive := treetest.Button(t, hs.c.messages.root, "Archive (Ctrl+E)")
		if got, want := compose.Bounds(), archive.Bounds(); got.W != want.W || got.H != want.H {
			t.Errorf("the New Message button is %dx%d, want the toolbar's %dx%d", got.W, got.H, want.W, want.H)
		}
		search := hs.c.messages.search.Bounds()
		if got, want := compose.Bounds().X-(search.X+search.W), hs.c.cfg.space(tokens.SpaceSM); got != want {
			t.Errorf("New Message sits %dpx right of the search field, want %dpx", got, want)
		}
	})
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
		b := treetest.WithClass(hs.c.side.list.Children()[1], "mail-account-folder")[0].(widget.Boundser).Bounds()
		at = widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	})
	hs.do(func() {
		p.r.Move(at)
		p.r.Press(evdev.BTNLeft, at, 0, 0)
		p.r.Release(evdev.BTNLeft, at, 0)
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
	if i18n.Unisolated(name) != "Work, Failed, the server refused the password, 2 unread" {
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

func TestAFailedAccountsReasonShowsInFullAndMovesTheRowsBelow(t *testing.T) {
	f := twoAccounts(t)
	f.accounts[0].State, f.accounts[0].Error = mailapi.StateFailed, strings.Repeat("the server refused the password ", 6)
	hs := newHarness(t, f)
	hs.start()
	hs.showSidebar(t)
	rows := func() (out []render.Rect) {
		hs.run(func() {
			hs.layout()
			for _, w := range hs.c.side.list.Children() {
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
		reasons := treetest.WithClass(hs.c.side.list, "mail-account-reason")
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

func TestDatesReadRelativeToTodayAndThisWeek(t *testing.T) {
	at := func(d time.Duration) time.Time { return now.Add(d) }
	shell := shelllocale.Desktop()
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

// An account reads as the head of its folders: smaller than a folder,
// set in the caption heading style, and sat at the foot of its row so
// a gap parts it from the account above; a folder sits in its row's
// middle.
func TestAnAccountRowHeadsItsFoldersWithAGapAboveIt(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	hs.showSidebar(t)
	type placed struct {
		px  float64
		gap int
	}
	place := map[sideKind]placed{}
	hs.run(func() {
		hs.layout()
		for i, w := range hs.c.side.list.Children() {
			row := hs.c.side.rows[i]
			name := treetest.All[*widget.Label](w)[0]
			if want := row.kind == sideAccount; name.HasClass(css.CaptionHeading) != want {
				t.Errorf("row %q in the caption heading style: %v, want %v", name.Text(), !want, want)
			}
			top := w.(widget.Boundser).Bounds().Y
			b := name.Bounds()
			place[row.kind] = placed{px: name.SizePx(), gap: b.Y - top}
		}
	})
	account, folder := place[sideAccount], place[sideFolder]
	if account.px >= folder.px {
		t.Errorf("an account's name is %v px, a folder's %v px; want the account's smaller", account.px, folder.px)
	}
	if account.gap <= folder.gap {
		t.Errorf("an account's name sits %d px below its row's top, a folder's %d px; want the account's lower", account.gap, folder.gap)
	}
}
