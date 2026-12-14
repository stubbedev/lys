package client

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	"github.com/stubbedev/lys/mail/mailapi"
)

// busyMailbox is a mailbox as one is used: three accounts, a provider's
// own folder names, nested folders, and long subjects.
func busyMailbox(t *testing.T) *fakeMail {
	f := readingMessages(twoAccounts(t))
	f.accounts = []mailapi.Account{
		{ID: "work", Name: "Kontainer", Address: "ada@work.example", State: mailapi.StateOnline},
		{ID: "gmail", Name: "Gmail", Address: "ada@gmail.example", State: mailapi.StateOnline},
		{ID: "home", Name: "Stubbe", Address: "ada@home.example", State: mailapi.StateOnline},
	}
	f.folders["work"] = []mailapi.Folder{
		{Name: mailapi.Inbox, Role: "inbox", Unread: 12},
		{Name: "Drafts", Role: "drafts"},
		{Name: "Sent Items", Role: "sent"},
		{Name: "Archive", Role: "archive"},
		{Name: "Junk Email", Role: "junk"},
		{Name: "Deleted Items", Role: "trash", Unread: 4},
		{Name: "Mailspring", Delim: "/"},
		{Name: "Mailspring/Snoozed", Delim: "/"},
		{Name: "Scheduled"},
	}
	f.folders["gmail"] = []mailapi.Folder{
		{Name: mailapi.Inbox, Role: "inbox", Unread: 3, Delim: "/"},
		{Name: "[Gmail]/Drafts", Role: "drafts", Delim: "/"},
		{Name: "[Gmail]/Sent Mail", Role: "sent", Delim: "/"},
		{Name: "[Gmail]/All Mail", Role: "archive", Unread: 4, Delim: "/"},
		{Name: "[Gmail]/Spam", Role: "junk", Unread: 29, Delim: "/"},
		{Name: "[Gmail]/Trash", Role: "trash", Delim: "/"},
		{Name: "[Gmail]/Important", Delim: "/"},
		{Name: "[Gmail]/Starred", Delim: "/"},
		{Name: "Unread", Delim: "/"},
	}
	f.folders["home"] = []mailapi.Folder{{Name: mailapi.Inbox, Role: "inbox"}, {Name: "Drafts", Role: "drafts"}, {Name: "Sent", Role: "sent"}, {Name: "Junk", Role: "junk"}, {Name: "Trash", Role: "trash"}}
	long := []string{
		readingSubject,
		"KONFORM/kontainer laravel - Pull request #14863: Leave the archive open while the export runs",
		"Re: [nginx-modules/ngx_cache_purge] Label pull requests by the paths they touch",
		"Test Email",
	}
	var inbox []mailapi.Summary
	for i := range 24 {
		s := summary(int64(100+i), int64(100+i), i, []string{"Alexander Stage", "Konform Bitbucket", "coderabbitai[bot]", "Alexander Bugge Stage"}[i%4], long[i%len(long)])
		if i%3 == 0 {
			s.Flags = []mailapi.Flag{"seen"}
		}
		s.Attachments = i%5 == 1
		inbox = append(inbox, s)
	}
	f.lists[FolderOf("work", mailapi.Inbox)] = append(inbox, f.lists[FolderOf("work", mailapi.Inbox)]...)
	f.shown[inbox[0].ID] = shownMail{raw: "Subject: " + long[0] + "\r\n\r\n" + strings.Repeat(runReport, 6)}
	f.compose().envelopes[inbox[0].ID] = mailapi.Envelope{
		ID: inbox[0].ID, Account: "work", Folder: mailapi.Inbox, Date: inbox[0].Date, Subject: long[0],
		From: mailapi.Address{Name: "Alexander Stage", Addr: "notifications@github.example"},
		To:   []mailapi.Address{{Name: "Kontainer-Dam-and-Pim/nginx_cache_purge", Addr: "nginx_cache_purge@noreply.github.example"}},
		Cc:   []mailapi.Address{{Name: "Alexander Bugge Stage", Addr: "abs@kontainer.example"}, {Name: "Ci activity", Addr: "ci_activity@noreply.github.example"}},
	}
	return f
}

// readingSubject is the message the review reads: a long subject from a
// long sender, its body plain text.
const readingSubject = "[Kontainer-Dam-and-Pim/nginx_cache_purge] Run failed: Build, Test & Release - dev/4.1/93-shared-memory-key-index (a481ad3)"

// runReport is a paragraph of a plain-text notification, long enough to
// run across any pane unless the reader caps its measure.
const runReport = "The Build, Test & Release workflow run for the dev/4.1/93-shared-memory-key-index branch failed at the integration step, " +
	"after the shared memory zone was resized and the cache key index rebuilt; the purge requests that followed found no entry to remove.\r\n\r\n"

// The panes keep the widths they were given after the window was laid
// out too narrow for them, as a tiling window manager's first
// configure does; with LYS_TEST_SHOTS set the window is saved reading
// and writing, for a person to look at.
func TestTheWindowKeepsItsPanesAfterANarrowFirstLayoutAndShowsReadingAndWriting(t *testing.T) {
	for _, l := range looks {
		for _, size := range []render.Rect{{W: 1440, H: 900}, {W: 2560, H: 1080}} {
			t.Run(fmt.Sprintf("%s-%dx%d", l.name, size.W, size.H), func(t *testing.T) {
				f := busyMailbox(t)
				f.compose().identities = []mailapi.Identity{{Account: "work", Name: "Alexander Bugge Stage", Address: "abs@kontainer.example", Signature: "Alexander"}}
				hs := newHarnessStyled(t, f, func(s *config.StylingConfig) { l.style(s) })
				hs.start()
				hs.pickMessage(t, readingSubject)
				win := newFrameWindow(t, hs, 400, 300)
				for range 3 {
					hs.run(func() { win.d.Frame(t) })
				}
				hs.run(func() { win.d.Resize(size.W, size.H) })
				r := hs.c.reader
				win.settle(t, "the message", func() bool { return r.view.Document() != nil })
				for range 10 {
					hs.run(func() { win.d.Frame(t) })
				}
				hs.run(func() {
					if got, want := hs.c.side.root.Bounds().W, hs.c.cfg.px(sidebarW); got != want {
						t.Errorf("the sidebar is %d wide after a narrow first layout, want %d", got, want)
					}
					if got, want := hs.c.messages.root.Bounds().W, hs.c.cfg.px(listW); got != want {
						t.Errorf("the message list is %d wide after a narrow first layout, want %d", got, want)
					}
				})
				suffix := fmt.Sprintf("-%s-%dx%d.png", l.name, size.W, size.H)
				win.shot(t, "review-reading"+suffix, size)
				hs.key(nil, 'n', app.ModCtrl)
				m := hs.composing(t)
				hs.do(func() { m.to.input.SetText("Grace Hopper <grace@navy.example>, alan@example.net, gr") })
				hs.do(func() { m.subject.SetText("Re: the cache purge run") })
				for range 10 {
					hs.run(func() { win.d.Frame(t) })
				}
				win.shot(t, "review-writing"+suffix, size)
			})
		}
	}
}

// A long message's header gives its subject the pane's whole width
// above the sender and the actions, shows the sender whole while the
// pane has room for it, and its actions are buttons; its text runs at
// most the reading measure wide, and as wide as a narrower pane.
func TestTheReaderHeadsALongMessageWholeAndCapsItsMeasure(t *testing.T) {
	for _, size := range []render.Rect{{W: 1440, H: 900}, {W: 2560, H: 1080}} {
		t.Run(fmt.Sprintf("%dx%d", size.W, size.H), func(t *testing.T) {
			hs := newHarness(t, busyMailbox(t))
			hs.start()
			hs.pickMessage(t, readingSubject)
			win := newFrameWindow(t, hs, size.W, size.H)
			r := hs.c.reader
			win.settle(t, "the message", func() bool { return r.view.Document() != nil })
			for range 3 {
				hs.run(func() { win.d.Frame(t) })
			}
			hs.run(func() {
				if title, about := r.title.Bounds(), r.about.Bounds(); title.W <= about.W {
					t.Errorf("the subject is %d wide, no wider than the sender's %d beside the actions", title.W, about.W)
				}
				for _, l := range treetest.All[*widget.Label](r.about) {
					if !strings.Contains(l.Text(), "notifications@github.example") {
						continue
					}
					if got, want := l.Bounds().W, l.Measure(widget.Row, -1).Nat; got < want {
						t.Errorf("the sender %q is cut to %d of its %d px", l.Text(), got, want)
					}
				}
				for _, name := range []string{"Reply", "Reply All", "Forward"} {
					if b := treetest.Button(t, r.header, name); b.HasClass(css.Flat) || !b.HasClass(css.Outline) {
						t.Errorf("%s is drawn flat, not as a button", name)
					}
				}
				page, view, most := r.page.Bounds().W, r.view.Bounds().W, hs.c.cfg.space(measure)
				if want := min(page, most); view != want {
					t.Errorf("the text runs %d wide in a %d pane, want %d", view, page, want)
				}
			})
		})
	}
}
