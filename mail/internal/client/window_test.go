package client

import (
	"fmt"
	"image"
	"image/draw"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/i18ntest"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/app"
)

// postbox is the mail of someone with two accounts: folders in folders, one
// account that waits for its password, and a week of messages.
func postbox(t *testing.T) *fakeMail {
	f := newFakeMail(t)
	f.accounts = []mailapi.Account{
		{ID: "work", Name: "Harbour Office", Address: "ada@harbour.example", State: mailapi.StateOnline},
		{ID: "home", Name: "Home", Address: "ada@home.example", State: mailapi.StateSignIn, Error: "The server refused the password."},
	}
	f.folders["work"] = []mailapi.Folder{
		{Name: mailapi.Inbox, Role: mailapi.RoleInbox, Unread: 4, Delim: "/"},
		{Name: "Drafts", Role: mailapi.RoleDrafts, Delim: "/"},
		{Name: "Sent", Role: mailapi.RoleSent, Delim: "/"},
		{Name: "Archive", Role: mailapi.RoleArchive, Delim: "/"},
		{Name: "Junk", Role: mailapi.RoleJunk, Unread: 12, Delim: "/"},
		{Name: "Trash", Role: mailapi.RoleTrash, Delim: "/"},
		{Name: "Projects", Delim: "/"},
		{Name: "Projects/Lighthouse", Unread: 2, Delim: "/"},
		{Name: "Projects/Ferry", Delim: "/"},
		{Name: "Receipts", Delim: "/"},
	}
	f.folders["home"] = []mailapi.Folder{
		{Name: mailapi.Inbox, Role: mailapi.RoleInbox, Unread: 1, Delim: "/"},
		{Name: "Sent", Role: mailapi.RoleSent, Delim: "/"},
		{Name: "Trash", Role: mailapi.RoleTrash, Delim: "/"},
	}
	message := func(id, thread int64, hoursAgo int, from, subj, snippet string, flags ...mailapi.Flag) mailapi.Summary {
		s := summary(id, thread, hoursAgo, from, subj, flags...)
		s.Snippet = snippet
		return s
	}
	files := func(s mailapi.Summary) mailapi.Summary {
		s.Attachments = true
		return s
	}
	f.lists[FolderOf("work", mailapi.Inbox)] = []mailapi.Summary{
		message(101, 1, 0, "Noor Lind", "Train on Friday", "Two tickets are left on the one at 13:12. Shall I take them?"),
		message(102, 2, 1, "Tomás Vega", "Re: The lamp in the lighthouse", "It turns again. The new bearing holds, and the log is attached.", mailapi.FlagFlagged),
		message(103, 2, 3, "Ada Moss", "The lamp in the lighthouse", "It stopped twice last night.", mailapi.FlagSeen),
		files(message(104, 4, 4, "Harbour Master", "Berths for the spring, and the list of who has asked for one so far", "Please look through the list before Monday.", mailapi.FlagSeen)),
		message(105, 5, 27, "Ines Falk", "Minutes of the meeting", "Three things were decided. The rest waits for the summer.", mailapi.FlagSeen),
		message(106, 6, 29, "Print Shop", "Your posters are ready", "They can be picked up from nine to five."),
		files(message(107, 7, 52, "Ines Falk", "Chart of the bay", "The depth at the north pier is new.", mailapi.FlagSeen, mailapi.FlagFlagged)),
		message(108, 8, 80, "Ferry Line", "Timetable from April", "The first boat leaves at six.", mailapi.FlagSeen),
	}
	f.lists[FolderOf("home", mailapi.Inbox)] = []mailapi.Summary{
		message(201, 21, 2, "Jonas Moss", "Dinner on Sunday", "Bring the big pot, and tell me who is coming."),
		message(202, 22, 100, "Library", "A book is due", "Give it back or keep it another month.", mailapi.FlagSeen),
	}
	f.threads[2] = f.lists[FolderOf("work", mailapi.Inbox)][1:3]
	const letter = "Subject: Train on Friday\r\n\r\nHello Ada,\r\n\r\ntwo tickets are left on the train at 13:12. Shall I take them?\r\n\r\nNoor\r\n"
	for id, who := range map[int64]string{101: "Noor Lind", 102: "Tomás Vega", 104: "Harbour Master", 106: "Print Shop", 108: "Ferry Line", 201: "Jonas Moss", 202: "Library"} {
		f.shown[id] = shownMail{raw: letter}
		f.compose().envelopes[id] = mailapi.Envelope{
			ID: id, Account: "work", Folder: mailapi.Inbox, Date: now.Unix(), Subject: "Train on Friday",
			From: mailapi.Address{Name: who, Addr: "noor@harbour.example"}, To: []mailapi.Address{{Name: "Ada Moss", Addr: "ada@harbour.example"}},
		}
	}
	return f
}

func scaled(l look, scale config.ScaleFactor) func(*config.StylingConfig) {
	return func(s *config.StylingConfig) {
		l.style(s)
		s.Scale = scale
	}
}

func (win *frameWindow) draw(t *testing.T) {
	t.Helper()
	for range 8 {
		win.hs.run(func() { win.d.Frame(t) })
		win.hs.settle()
	}
}

// held compares the sidebar and the list with the golden name; the reader beside
// them is in the fonts of the machine.
func (win *frameWindow) held(t *testing.T, name string) {
	t.Helper()
	win.draw(t)
	var img *image.NRGBA
	win.hs.run(func() {
		list := win.hs.c.messages.root.Bounds()
		img = image.NewNRGBA(image.Rect(0, 0, list.X+list.W, list.Y+list.H))
		draw.Draw(img, img.Bounds(), win.d.Shown(t, render.Rect{W: list.X + list.W, H: list.Y + list.H}), image.Point{}, draw.Src)
	})
	golden.Check(t, filepath.Join("testdata", "golden"), name, img, golden.Tolerance{})
}

func inGerman(t *testing.T) {
	t.Helper()
	i18ntest.Speak(t, "de", i18ntest.Messages{T: &locale.T, Assets: locale.Assets()}, i18ntest.Messages{T: &shelllocale.Desktop, Assets: shelllocale.Assets()})
}

var windowSizes = []struct {
	w, h  int
	scale config.ScaleFactor
}{{1300, 760, 1}, {1120, 760, 1}, {720, 760, 1}, {420, 760, 1}, {1625, 950, 1.25}, {2600, 1520, 2}}

func TestTheWindowLaysOut(t *testing.T) {
	treetest.BundledIcons(t)
	goldens := map[string]bool{"window-dark-1120": true, "window-light-1120": true, "window-dark-420": true, "window-light-1625": true}
	for _, l := range looks {
		for _, size := range windowSizes {
			name := fmt.Sprintf("window-%s-%d", l.name, size.w)
			t.Run(name, func(t *testing.T) {
				hs := newHarnessRemembering(t, postbox(t), scaled(l, size.scale), remembering(t, Remembered{Sidebar: SidebarShown}))
				hs.start()
				win := newFrameWindow(t, hs, size.w, size.h)
				win.draw(t)
				win.shot(t, name+".png", render.Rect{W: size.w, H: size.h})
				if goldens[name] {
					win.held(t, name)
				}
			})
		}
	}
}

// What the window says while something is on, picked, folded or empty is whole in
// long words too.
func TestWhatTheWindowSaysLaysOutInGerman(t *testing.T) {
	treetest.BundledIcons(t)
	inGerman(t)
	for _, tc := range []struct {
		name string
		do   func(t *testing.T, hs *harness)
	}{
		{"pointed", func(t *testing.T, hs *harness) {
			hs.run(func() { hs.c.messages.hovered = hs.c.messages.rows.All()[3].rowID(); hs.c.messages.offer() })
		}},
		{"picked", func(t *testing.T, hs *harness) { hs.selectRows(1, 2, 4) }},
		{"narrowed", func(t *testing.T, hs *harness) {
			hs.choose(t, "mail-filter-unread")
			hs.choose(t, "mail-filter-week")
			hs.key(nil, 't', app.ModCtrl)
		}},
		{"nothing", func(t *testing.T, hs *harness) {
			hs.choose(t, "mail-filter-attachments")
			hs.choose(t, "mail-filter-unread")
		}},
		{"empty", func(t *testing.T, hs *harness) {
			hs.do(func() { hs.c.side.explain("home") })
			hs.pickSource(t, FolderOf("home", "Sent"))
		}},
		{"folded", func(t *testing.T, hs *harness) { hs.do(func() { hs.c.side.fold("work", true) }) }},
	} {
		for _, l := range looks {
			name := tc.name + "-" + l.name
			t.Run(name, func(t *testing.T) {
				hs := newHarnessRemembering(t, postbox(t), l.style, remembering(t, Remembered{Sidebar: SidebarShown}))
				hs.start()
				win := newFrameWindow(t, hs, 720, 760)
				tc.do(t, hs)
				win.draw(t)
				win.shot(t, name+".png", render.Rect{W: 720, H: 760})
				if l.name == "dark" {
					win.held(t, name)
				}
			})
		}
	}
}
