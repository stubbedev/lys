package client

import (
	"reflect"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// offered are the buttons on the rows in view, by the subject of the row.
func (hs *harness) offered() map[string][]*widget.Button {
	out := map[string][]*widget.Button{}
	hs.run(func() {
		hs.layout()
		for _, r := range treetest.All[*messageRow](hs.c.messages.list) {
			if r.controls.Visible() {
				out[r.r.Subject] = treetest.All[*widget.Button](r.controls)
			}
		}
	})
	return out
}

func (hs *harness) selectRows(rows ...int) {
	hs.do(func() { hs.c.messages.list.SelectRows(rows...) })
}

func (hs *harness) selectedSubjects() []string {
	var out []string
	hs.run(func() {
		for _, r := range hs.c.messages.targets() {
			out = append(out, r.Subject)
		}
	})
	return out
}

func TestOnlyTheRowUnderThePointerOrWithTheKeyboardOffersWhatIsDoneToIt(t *testing.T) {
	hs := newHarness(t, withArchive(t))
	hs.start()
	list := hs.c.messages.list
	offers := func(when, subject string) {
		t.Helper()
		got := hs.offered()
		if _, on := got[subject]; subject == "" && len(got) != 0 || subject != "" && (!on || len(got) != 1) {
			t.Errorf("%s the rows that offer something are %v, want %q alone", when, got, subject)
		}
	}
	offers("at the start", "")
	p := hs.pointer()
	p.hover(t, list, 1)
	offers("under the pointer", "Dinner")
	p.hover(t, list, 2)
	offers("once the pointer moved on", "Kernel")
	hs.do(func() { p.r.Move(widget.Point{X: 2, Y: 2}) })
	offers("once the pointer left", "")
	hs.key(list, xkb.KeyDown, 0)
	offers("with the keyboard on it", "Dinner")
	hs.selectRows(0, 1)
	offers("with several selected", "")
}

func TestAButtonOnARowIsForThatRowAndLeavesTheOneSelected(t *testing.T) {
	hs := newHarness(t, withArchive(t))
	hs.start()
	shown := len(hs.mail.called("Display"))
	p := hs.pointer()
	p.hover(t, hs.c.messages.list, 2)
	archive := hs.offered()["Kernel"][0]
	at := hs.bounds(archive)
	hs.do(func() {
		over := widget.Point{X: at.X + at.W/2, Y: at.Y + at.H/2}
		p.r.Move(over)
		p.r.Press(evdev.BTNLeft, over, 0, 0)
		p.r.Release(evdev.BTNLeft, over, 0)
	})
	if got := hs.mail.called("MoveTo"); !slices.Equal(got, []string{"MoveTo [2] archive"}) {
		t.Fatalf("the button moved %q", got)
	}
	if got := hs.selectedSubjects(); !slices.Equal(got, []string{"Re: Compilers"}) || len(hs.mail.called("Display")) != shown {
		t.Errorf("after it %q is selected, and %d messages opened", got, len(hs.mail.called("Display"))-shown)
	}
	if got := hs.messageSubjects(); slices.Contains(got, "Kernel") {
		t.Errorf("the message archived is still listed: %q", got)
	}
}

func TestMoreActionsOnARowIsItsMenu(t *testing.T) {
	hs := newHarness(t, withArchive(t))
	hs.start()
	m := hs.menus()
	m.p.hover(t, hs.c.messages.list, 2)
	buttons := hs.offered()["Kernel"]
	hs.do(buttons[len(buttons)-1].OnClick)
	if len(m.host.opened) != 1 {
		t.Fatalf("More Actions opened %d menus", len(m.host.opened))
	}
	if got := hs.selectedSubjects(); !slices.Equal(got, []string{"Kernel"}) {
		t.Errorf("its menu is about %q", got)
	}
	var want []menuEntry
	hs.run(func() { want = entries(hs.c.messages.menu()) })
	if got := entries(m.host.opened[0]); !slices.Equal(got, want) {
		t.Errorf("its menu is %v, want that of a right click %v", got, want)
	}
}

func TestSeveralMessagesAreSelectedAndActedOnTogether(t *testing.T) {
	hs := newHarness(t, withArchive(t))
	hs.start()
	hs.key(nil, 't', app.ModCtrl)
	shown := len(hs.mail.called("Display"))
	hs.key(hs.c.messages.list, xkb.KeyHome, 0)
	hs.key(hs.c.messages.list, xkb.KeyDown, app.ModShift)
	if got := hs.selectedSubjects(); !slices.Equal(got, []string{"Re: Compilers", "Dinner"}) {
		t.Fatalf("Shift+Down selects %q", got)
	}
	hs.run(func() {
		if m := hs.c.messages; m.bar.Visible() || !m.picks.Visible() || m.counted.Text() != locale.T().Get("mail-picked", i18n.Int("count", 2)) {
			t.Errorf("with two selected the bar shows %t, theirs %t and says %q", m.bar.Visible(), m.picks.Visible(), m.counted.Text())
		}
	})
	if got := len(hs.mail.called("Display")) - shown; got != 0 {
		t.Errorf("selecting a second message opened %d", got)
	}
	hs.key(hs.c.messages.list, xkb.KeyReturn, 0)
	if got := len(hs.mail.called("Display")) - shown; got != 0 {
		t.Errorf("Enter with several selected opened %d", got)
	}
	hs.key(nil, 'k', app.ModCtrl)
	if got := hs.mail.called("Flag"); !slices.Equal(got, []string{"Flag [3 4] true"}) {
		t.Fatalf("flagging both asked %q", got)
	}
	if got := hs.selectedSubjects(); len(got) != 2 {
		t.Errorf("after flagging both %q stay selected", got)
	}
	hs.key(nil, xkb.KeyDelete, 0)
	if got := hs.mail.called("MoveTo"); !slices.Equal(got, []string{"MoveTo [3 4] trash"}) {
		t.Fatalf("deleting both asked %q", got)
	}
	hs.run(func() {
		if m := hs.c.messages; !m.bar.Visible() || m.picks.Visible() || len(m.list.Selection()) != 1 {
			t.Errorf("once they are gone the bar shows %t, that of several %t, and %d are selected", m.bar.Visible(), m.picks.Visible(), len(m.list.Selection()))
		}
	})
}

func TestEscapeGoesBackToOneMessageAndThenDoesNothing(t *testing.T) {
	hs := newHarness(t, withArchive(t))
	hs.start()
	hs.selectRows(1, 2)
	for range 2 {
		hs.key(hs.c.messages.list, xkb.KeyEscape, 0)
		if got := hs.selectedSubjects(); !slices.Equal(got, []string{"Dinner"}) {
			t.Fatalf("after Escape %q is selected", got)
		}
	}
}

func TestNewMailLeavesSeveralSelected(t *testing.T) {
	hs := newHarness(t, withArchive(t))
	hs.start()
	hs.selectRows(1, 2)
	hs.arrives(summary(900, 900, -1, "Ada", "Engines"))
	if got := hs.selectedSubjects(); !slices.Equal(got, []string{"Dinner", "Kernel"}) {
		t.Fatalf("after new mail %q are selected", got)
	}
}

func TestMessagesOfAccountsWithNoFolderInCommonMoveNowhere(t *testing.T) {
	hs := newHarness(t, withArchive(t))
	hs.start()
	hs.selectRows(1, 2)
	hs.key(nil, 'm', app.ModCtrl)
	if hs.choice != nil || len(hs.toasts) == 0 || hs.toasts[len(hs.toasts)-1] != locale.T().Get("mail-move-nowhere") {
		t.Fatalf("moving them offers %+v and says %q", hs.choice, hs.toasts)
	}
}

func TestMessagesAreDroppedOnTheFoldersOfTheirAccount(t *testing.T) {
	hs := newHarness(t, withArchive(t))
	hs.start()
	hs.pickMessage(t, "Kernel")
	mimes := []string{mediatype.TitledLink, mediatype.URIList, mediatype.Text}
	hs.run(func() {
		if got := hs.c.takes(FolderOf("work", "Lists"), mimes); got != "" {
			t.Errorf("with nothing dragged a folder takes %q", got)
		}
		content := hs.c.messages.list.DragContent(hs.c.messages.list.Selection())
		for src, want := range map[Source]bool{
			FolderOf("work", "Lists"):       true,
			FolderOf("work", mailapi.Inbox): false,
			FolderOf("home", mailapi.Inbox): false,
			Unified():                       false,
		} {
			if takes := hs.c.takes(src, mimes) == mediatype.Text; takes != want {
				t.Errorf("%+v takes the message: %t, want %t", src, takes, want)
			}
		}
		content.OnDone(0)
		if hs.c.dragged != nil {
			t.Error("the drag is over and the message is still dragged")
		}
		hs.c.messages.list.DragContent(hs.c.messages.list.Selection())
	})
	hs.do(func() { hs.c.dropped(FolderOf("work", "Lists")) })
	if got := hs.mail.called("Move "); !slices.Equal(got, []string{"Move [2] Lists"}) || hs.undo == nil {
		t.Fatalf("dropping it asked %q", got)
	}
}

func TestAnEmptyListSaysWhyAndWhatToDo(t *testing.T) {
	state := func(s mailapi.State) func(*fakeMail) { return func(f *fakeMail) { f.accounts[0].State = s } }
	for _, tc := range []struct {
		name   string
		set    func(*fakeMail)
		terms  string
		title  string
		detail string
		offer  string
	}{
		{"online", state(mailapi.StateOnline), "", "No messages", "Mail that arrives here or is moved here shows in this list.", ""},
		{"offline", state(mailapi.StateOffline), "", "No messages", "Work is offline, so there may be newer mail. Check the network connection, then try again.", "Try Again"},
		{"signed out", state(mailapi.StateSignIn), "", "No messages", "Work needs you to sign in before it gets new mail. Sign in under Accounts in Settings.", "Open Settings"},
		{"failed", state(mailapi.StateFailed), "", "No messages", "Work cannot get its mail, so there may be newer mail. The sidebar says why.", "Try Again"},
		{"search", state(mailapi.StateOnline), "submarine", "No messages match “submarine”", "Try fewer words, or other ones.", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := twoAccounts(t)
			tc.set(f)
			hs := newHarness(t, f)
			hs.start()
			hs.pickSource(t, FolderOf("work", "Trash"))
			if tc.terms != "" {
				hs.do(func() { hs.c.search(tc.terms) })
			}
			want := []string{tc.title, tc.detail}
			if tc.offer != "" {
				want = append(want, tc.offer)
			}
			var says []string
			hs.run(func() { says = treetest.Labels(hs.c.messages.empty) })
			for i := range says {
				says[i] = i18n.Unisolated(says[i])
			}
			if !slices.Equal(says, want) {
				t.Fatalf("it says %q, want %q", says, want)
			}
			if tc.offer == "" {
				return
			}
			hs.do(treetest.Button(t, hs.c.messages.empty, tc.offer).OnClick)
			synced, signs := []string{"Sync work"}, []settingspage.Setting(nil)
			if tc.offer == "Open Settings" {
				synced, signs = nil, []settingspage.Setting{{Path: settingspage.AccountsPath}}
			}
			if got := hs.mail.called("Sync"); !slices.Equal(got, synced) || !reflect.DeepEqual(hs.settings, signs) {
				t.Errorf("%s asked %q and opened %+v", tc.offer, got, hs.settings)
			}
		})
	}
}

func TestTheAccountsAreAKeyAwayWithOrWithoutAny(t *testing.T) {
	for _, f := range []*fakeMail{twoAccounts(t), {}} {
		hs := newHarness(t, f)
		hs.start()
		hs.key(nil, ',', app.ModCtrl)
		if want := []settingspage.Setting{{Path: settingspage.AccountsPath}}; !reflect.DeepEqual(hs.settings, want) {
			t.Errorf("Ctrl+comma opened %+v, want %+v", hs.settings, want)
		}
	}
}

func TestAnEmptyFolderStopsAskingForASignInOnceTheAccountIsOnline(t *testing.T) {
	f := twoAccounts(t)
	f.accounts[0].State = mailapi.StateSignIn
	hs := newHarness(t, f)
	hs.start()
	hs.pickSource(t, FolderOf("work", "Trash"))
	offers := func() bool {
		var labels []string
		hs.run(func() { labels = treetest.Labels(hs.c.messages.empty) })
		return slices.Contains(labels, "Open Settings")
	}
	if !offers() {
		t.Fatal("an account that waits for a sign-in does not offer one")
	}
	hs.do(func() { hs.c.AccountChanged(mailapi.AccountEvent{Account: "work", State: mailapi.StateOnline}) })
	if offers() {
		t.Error("an account that is online still offers a sign-in")
	}
}

func TestTheReaderSaysHowManyMessagesArePickedInPlaceOfOne(t *testing.T) {
	hs := newHarness(t, withArchive(t))
	hs.start()
	reads := func(when string, id int64, want ...string) {
		t.Helper()
		hs.run(func() {
			r := hs.c.reader
			var got []string
			if r.empty.Visible() {
				for _, label := range treetest.Labels(r.empty) {
					got = append(got, i18n.Unisolated(label))
				}
			}
			if r.current != id || !slices.Equal(got, want) || r.header.Visible() != (id != 0) {
				t.Errorf("%s the reader shows message %d and says %q, its header %t; want %d and %q", when, r.current, got, r.header.Visible(), id, want)
			}
		})
	}
	reads("at the start", 3)
	hs.selectRows(0, 2)
	reads("with two picked", 0, "2 selected")
	hs.selectRows(0, 1, 2)
	reads("with three picked", 0, "3 selected")
	for _, sym := range []xkb.Keysym{'r', 'l'} {
		hs.key(nil, sym, app.ModCtrl)
	}
	if hs.c.composer != nil {
		t.Error("with several picked one of them is answered")
	}
	hs.key(hs.c.messages.list, xkb.KeyEscape, 0)
	reads("with one again", 3)
	hs.do(func() { hs.c.messages.list.SelectAll() })
	hs.key(nil, xkb.KeyDelete, 0)
	reads("with every one gone", 0, "No message selected")
}
