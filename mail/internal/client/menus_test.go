package client

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

type menuHost struct{ opened [][]widget.MenuItem }

func (h *menuHost) OpenMenu(_ widget.Boundser, _ widget.TextFace, items []widget.MenuItem, _ widget.MenuOptions) {
	h.opened = append(h.opened, items)
}

func (h *menuHost) OpenPopover(widget.Boundser, widget.Widget, widget.PopoverOptions) func() {
	return func() {}
}

func (h *menuHost) Focus(widget.Widget) error { return nil }

const menuRule = "—"

type menuEntry struct {
	label   string
	enabled bool
}

func entries(items []widget.MenuItem) []menuEntry {
	out := make([]menuEntry, len(items))
	for i, it := range items {
		out[i] = menuEntry{it.Label, it.Enabled()}
		if it.Kind == widget.ItemSeparator {
			out[i] = menuEntry{menuRule, false}
		}
	}
	return out
}

// titled are the entries of actions as they are called now.
func (hs *harness) titled(enabled bool, groups ...[]action) []menuEntry {
	var out []menuEntry
	for i, g := range groups {
		if i > 0 {
			out = append(out, menuEntry{menuRule, false})
		}
		for _, a := range g {
			out = append(out, menuEntry{a.TitleNow(locale.T(), hs.c), enabled})
		}
	}
	return out
}

type menus struct {
	hs   *harness
	p    *pointer
	host *menuHost
}

func (hs *harness) menus() *menus {
	m := &menus{hs: hs, p: hs.pointer(), host: &menuHost{}}
	hs.run(func() { widget.SetSurfaceHost(hs.c.Root(), m.host) })
	return m
}

func (m *menus) center(w widget.Boundser) widget.Point {
	var at widget.Point
	m.hs.run(func() {
		m.hs.layout()
		b := w.Bounds()
		at = widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	})
	return at
}

func (m *menus) rightClickAt(t *testing.T, at widget.Point) []widget.MenuItem {
	t.Helper()
	was := len(m.host.opened)
	m.hs.do(func() {
		m.p.r.Move(at)
		m.p.r.Press(evdev.BTNRight, at, 0, 0)
		m.p.r.Release(evdev.BTNRight, at, 0)
	})
	if len(m.host.opened) != was+1 {
		t.Fatalf("a right click at %+v opened %d menus", at, len(m.host.opened)-was)
	}
	return m.host.opened[was]
}

func (m *menus) rightClickRow(t *testing.T, list rows, row int) []widget.MenuItem {
	t.Helper()
	return m.rightClickAt(t, m.p.over(t, list, row))
}

func (m *menus) menuKey(t *testing.T, focus widget.Widget) []widget.MenuItem {
	t.Helper()
	was := len(m.host.opened)
	m.hs.do(func() {
		m.hs.layout()
		if err := m.p.r.SetFocus(focus); err != nil {
			t.Fatalf("focus %T: %v", focus, err)
		}
		m.p.r.KeyAction(widget.KeyContextMenu, 0)
	})
	if len(m.host.opened) != was+1 {
		t.Fatalf("the Menu key opened %d menus", len(m.host.opened)-was)
	}
	return m.host.opened[was]
}

func (m *menus) belowTheRows(t *testing.T, list rows) {
	t.Helper()
	b := m.hs.bounds(list.(widget.Boundser))
	at := widget.Point{X: b.X + b.W/2, Y: b.Y + b.H - 4}
	m.hs.run(func() {
		for i, row := range list.Children() {
			if row.(widget.Boundser).Bounds().Contains(at.X, at.Y) {
				t.Fatalf("the list's last pixel row is on row %d; the test needs empty space below the rows", i)
			}
		}
	})
	was, selected := len(m.host.opened), m.hs.selected(list)
	m.hs.do(func() {
		m.p.r.Move(at)
		m.p.r.Press(evdev.BTNRight, at, 0, 0)
		m.p.r.Release(evdev.BTNRight, at, 0)
	})
	if len(m.host.opened) != was || m.hs.selected(list) != selected {
		t.Fatalf("a right click below the rows opened %d menus and moved the selection from %d to %d", len(m.host.opened)-was, selected, m.hs.selected(list))
	}
}

func (hs *harness) selected(list rows) int {
	var i int
	hs.run(func() { i = list.Selected() })
	return i
}

func (hs *harness) pick(t *testing.T, items []widget.MenuItem, label string) {
	t.Helper()
	at := slices.IndexFunc(items, func(it widget.MenuItem) bool { return it.Label == label })
	if at < 0 {
		t.Fatalf("no entry %q in %v", label, entries(items))
	}
	if !items[at].Enabled() {
		t.Fatalf("the entry %q is disabled", label)
	}
	hs.do(items[at].Run())
}

var messageMenu = [][]action{
	{showAction, replyAction, replyAllAction, forwardAction},
	{readAction, flagAction},
	{copyLinkAction, eventAction, todoAction},
	{moveAction, archiveAction, trashAction, deleteAction},
}

func TestARightClickOnAMessagePicksItAndItsMenuRunsTheToolbarsActionsOnIt(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	m := hs.menus()
	list := hs.c.messages.list
	items := m.rightClickRow(t, list, 2)
	if got, want := entries(items), hs.titled(true, messageMenu...); !slices.Equal(got, want) {
		t.Fatalf("a message's menu is %v, want %v", got, want)
	}
	if got := hs.selected(list); got != 2 {
		t.Fatalf("the right click left row %d picked, want 2", got)
	}
	hs.pick(t, items, "Flag")
	if got := hs.mail.called("Flag"); !slices.Equal(got, []string{"Flag [2] true"}) {
		t.Fatalf("flagging from the menu asked %q", got)
	}
	if got := entries(m.rightClickRow(t, list, 2)); !slices.Contains(got, menuEntry{"Remove Flag", true}) || slices.Contains(got, menuEntry{"Flag", true}) {
		t.Errorf("the menu of a flagged message is %v", got)
	}
	items = m.rightClickRow(t, list, 0)
	hs.pick(t, items, replyAction.Title(locale.T()))
	if v := hs.composing(t); v.heading == nil {
		t.Fatal("replying from the menu wrote nothing")
	}
	if got := hs.mail.called("Envelope 3"); len(got) == 0 {
		t.Fatalf("the reply did not read the message right clicked: %q", hs.mail.called("Envelope"))
	}
	m.belowTheRows(t, list)
	if got := entries(m.menuKey(t, list)); !slices.Equal(got, hs.titled(true, messageMenu...)) {
		t.Fatalf("the Menu key opened %v", got)
	}
}

func TestAMessageMenuDisablesWhatDoesNotApply(t *testing.T) {
	f := twoAccounts(t)
	f.folders["work"] = append(f.folders["work"], mailapi.Folder{Name: "Archive", Role: mailapi.RoleArchive})
	f.lists[FolderOf("work", "Archive")] = []mailapi.Summary{summary(7, 70, 6, "Ada", "Kept")}
	hs := newHarness(t, f)
	hs.start()
	m := hs.menus()
	hs.pickSource(t, FolderOf("work", "Archive"))
	items := m.rightClickRow(t, hs.c.messages.list, 0)
	for _, e := range entries(items) {
		if want := e.label != menuRule && e.label != archiveAction.Title(locale.T()); e.enabled != want {
			t.Errorf("in the archive the entry %q is enabled %t", e.label, e.enabled)
		}
	}
	hs.choose(t, "mail-filter-flagged")
	if got := hs.messageSubjects(); len(got) != 0 {
		t.Fatalf("no message is flagged, yet the list shows %q", got)
	}
	var rows []*widget.ContextMenu
	hs.run(func() { rows = treetest.All[*widget.ContextMenu](hs.c.messages.root) })
	for _, e := range entries(rows[0].Items()) {
		if e.enabled {
			t.Errorf("with no message picked the entry %q is enabled", e.label)
		}
	}
}

func TestAFolderOrAccountMenuChecksItForMailAndFoldsTheAccount(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	hs.showSidebar(t)
	m := hs.menus()
	side := hs.c.side.List
	lists := rowOf(hs.c.side.rows, FolderOf("work", "Lists"))
	items := m.rightClickRow(t, side, lists)
	want := []menuEntry{{syncAction.Title(locale.T()), true}, {composeAction.Title(locale.T()), true}, {menuRule, false}, {showFoldersAction.Title(locale.T()), false}, {hideFoldersAction.Title(locale.T()), true}, {menuRule, false}, {accountsAction.Title(locale.T()), true}}
	if got := entries(items); !slices.Equal(got, want) {
		t.Fatalf("a folder's menu is %v, want %v", got, want)
	}
	var src Source
	hs.run(func() { src = hs.c.messages.source() })
	if src != FolderOf("work", "Lists") {
		t.Fatalf("the right click opened %+v", src)
	}
	hs.pick(t, items, syncAction.Title(locale.T()))
	if got := hs.mail.called("Sync"); !slices.Equal(got, []string{"Sync work"}) {
		t.Fatalf("checking the folder for mail asked %q", got)
	}
	work := rowOf(hs.c.side.rows, FolderOf("work", mailapi.Inbox))
	items = m.rightClickRow(t, side, work)
	want[3].enabled, want[4].enabled = false, true
	if got := entries(items); !slices.Equal(got, want) {
		t.Fatalf("an unfolded account's menu is %v, want %v", got, want)
	}
	hs.pick(t, items, hideFoldersAction.Title(locale.T()))
	var folded bool
	hs.run(func() { folded = hs.c.side.folded["work"] })
	if !folded || slices.Contains(hs.sideLabels(), "Lists") {
		t.Fatalf("hiding the account's folders left it folded %t, the sidebar %q", folded, hs.sideLabels())
	}
	want[3].enabled, want[4].enabled = true, false
	if got := entries(m.menuKey(t, side)); !slices.Equal(got, want) {
		t.Fatalf("a folded account's menu is %v, want %v", got, want)
	}
}

func writingTo(who string) string { return locale.T().Get("mail-write-to", i18n.Str("who", who)) }

func removing(name string) string {
	return locale.T().Get("mail-compose-remove", i18n.Str("name", name))
}

func copiedText(t *testing.T, c transfer.Content) string {
	t.Helper()
	b, err := c.Bytes(c.Mimes[0])
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestWhoAMessageIsOfHasACardOfTheirContact(t *testing.T) {
	mail := composingMail(t)
	hs := newHarness(t, mail)
	hs.start()
	hs.showMessage(t, "Re: Compilers")
	var cards []*widget.HoverCard
	hs.run(func() { cards = treetest.All[*widget.HoverCard](hs.c.reader.header) })
	if len(cards) != 3 {
		t.Fatalf("the header has %d names with a card, want 3", len(cards))
	}
	hs.do(func() { treetest.First[*widget.Button](t, cards[0]).OnClick() })
	if got := mail.desk.Asked(); len(got) != 1 || !strings.HasSuffix(got[0], "grace@navy.example") {
		t.Errorf("the contacts were asked to %q, want for grace@navy.example", got)
	}
}

func TestTheReadersAddressesAndAttachmentsOpenMenusOfWhatCanBeDoneWithThem(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.showMessage(t, "Re: Compilers")
	m := hs.menus()
	var addresses, files []*widget.ContextMenu
	hs.run(func() {
		addresses = treetest.All[*widget.ContextMenu](hs.c.reader.header)
		files = treetest.All[*widget.ContextMenu](hs.c.reader.files)
	})
	if len(addresses) != 3 || len(files) != 1 {
		t.Fatalf("the reader has %d address menus and %d attachment menus, want 3 and 1", len(addresses), len(files))
	}
	from := m.rightClickAt(t, m.center(addresses[0]))
	want := []menuEntry{{locale.T().Get("mail-copy-address"), true}, {writingTo("Grace"), true}}
	if got := entries(from); !slices.Equal(got, want) {
		t.Fatalf("the sender's menu is %v, want %v", got, want)
	}
	hs.pick(t, from, want[0].label)
	if len(hs.copied) != 1 || copiedText(t, hs.copied[0]) != "grace@navy.example" {
		t.Fatalf("copying the sender's address copied %d", len(hs.copied))
	}
	to := m.rightClickAt(t, m.center(addresses[1]))
	if got := entries(to); !slices.Equal(got, []menuEntry{{"Ada", true}, {"alan@example.net", true}}) {
		t.Fatalf("the recipients' menu is %v", got)
	}
	hs.pick(t, to[1].Items, writingTo("alan@example.net"))
	v := hs.composing(t)
	var written []mailapi.Address
	hs.run(func() { written, _ = v.to.Addresses() })
	if !slices.Equal(written, []mailapi.Address{{Addr: "alan@example.net"}}) {
		t.Fatalf("writing to a recipient addressed %v", written)
	}

	hs.copyFails = errors.New("no seat")
	hs.pick(t, from, want[0].label)
	if last := hs.toasts[len(hs.toasts)-1]; last != locale.T().Get("mail-copy-failed") || !strings.Contains(hs.logged.String(), "no seat") {
		t.Fatalf("a copy that failed toasted %q and logged %q", last, hs.logged.String())
	}
	hs.copyFails = nil

	t9n := locale.T()
	opening := t9n.Get("mail-attachment-open", i18n.Str("name", "notes.pdf"), i18n.Str("size", shelllocale.Desktop().ByteSize(9)))
	looking := t9n.Get("mail-attachment-look", i18n.Str("name", "notes.pdf"))
	copying := t9n.Get("mail-attachment-copy", i18n.Str("name", "notes.pdf"))
	attached := m.rightClickAt(t, m.center(files[0]))
	if got := entries(attached); !slices.Equal(got, []menuEntry{{opening, true}, {looking, true}, {copying, true}}) {
		t.Fatalf("the attachment's menu is %v", got)
	}
	hs.pick(t, attached, copying)
	hs.pick(t, attached, opening)
	hs.settle()
	if len(hs.copied) != 2 || len(hs.opened) != 1 {
		t.Fatalf("copying and opening the attachment copied %d and opened %q", len(hs.copied)-1, hs.opened)
	}
	got := transfer.FilePaths(transfer.ParseURIList([]byte(copiedText(t, hs.copied[1]))))
	if len(got) != 1 {
		t.Fatalf("the attachment copied is %q", got)
	}
	if data, err := os.ReadFile(got[0]); err != nil || string(data) != "%PDF-1.4\n" || filepath.Base(got[0]) != "notes.pdf" {
		t.Fatalf("the attachment copied is %s holding %q, %v", got[0], data, err)
	}
}

func TestARecipientsMenuCopiesItsAddressAndRemovesIt(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	hs.key(nil, 'n', app.ModCtrl)
	v := hs.composing(t)
	hs.do(func() { v.to.Input.SetText("Grace <grace@navy.example>, ") })
	m := hs.menus()
	var chips []*widget.ContextMenu
	hs.run(func() { chips = treetest.All[*widget.ContextMenu](v.to.Root) })
	if len(chips) != 1 {
		t.Fatalf("%d recipient menus, want 1", len(chips))
	}
	items := m.rightClickAt(t, m.center(chips[0]))
	if got := entries(items); !slices.Equal(got, []menuEntry{{locale.T().Get("mail-copy-address"), true}, {removing("Grace"), true}}) {
		t.Fatalf("a recipient's menu is %v", got)
	}
	hs.pick(t, items, locale.T().Get("mail-copy-address"))
	hs.pick(t, items, removing("Grace"))
	var left []mailapi.Address
	hs.run(func() { left, _ = v.to.Addresses() })
	if len(hs.copied) != 1 || copiedText(t, hs.copied[0]) != "grace@navy.example" || len(left) != 0 {
		t.Fatalf("copied %d, left %v", len(hs.copied), left)
	}
}

// Every action that had a button of its own before is done by its key and by the
// menu of the message, which shows that key.
func TestEveryActionOnAMessageIsReachedByKeyAndByMenu(t *testing.T) {
	wrote := func(hs *harness) string {
		if hs.c.composer == nil {
			return ""
		}
		m := hs.c.composer
		return strings.Join([]string{i18n.Unisolated(m.heading.Text()), m.to.Text(), m.cc.field.Text()}, " | ")
	}
	asked := func(calls ...string) func(*harness) string {
		return func(hs *harness) string { return strings.Join(hs.mail.called(calls...), " ") }
	}
	for _, tc := range []struct {
		label, keys string
		sym         xkb.Keysym
		mods        app.Mods
		done        func(*harness) string
	}{
		{"Archive", "Ctrl+E", 'e', app.ModCtrl, asked("MoveTo")},
		{"Move to Trash", "Delete", xkb.KeyDelete, 0, asked("MoveTo")},
		{"Delete for Good", "Shift+Delete", xkb.KeyDelete, app.ModShift, func(hs *harness) string { return strings.Repeat("asked", len(hs.asked)) }},
		{"Mark as Read", "Ctrl+U", 'u', app.ModCtrl, asked("MarkRead [1]")},
		{"Flag", "Ctrl+K", 'k', app.ModCtrl, asked("Flag")},
		{"Move to Folder…", "Ctrl+M", 'm', app.ModCtrl, func(hs *harness) string {
			if hs.choice == nil {
				return ""
			}
			return strings.Join(hs.choice.options, " ")
		}},
		{"Copy Link", "Ctrl+Shift+L", 'l', app.ModCtrl | app.ModShift, func(hs *harness) string { return strings.Join(hs.toasts, " ") }},
		{"Reply", "Ctrl+R", 'r', app.ModCtrl, wrote},
		{"Reply All", "Ctrl+Shift+R", 'r', app.ModCtrl | app.ModShift, wrote},
		{"Forward", "Ctrl+L", 'l', app.ModCtrl, wrote},
	} {
		t.Run(tc.label, func(t *testing.T) {
			fresh := func() *harness {
				f := composingMail(t)
				f.folders["work"] = append(f.folders["work"], mailapi.Folder{Name: "Archive", Role: mailapi.RoleArchive})
				hs := newHarness(t, f)
				hs.start()
				if got := tc.done(hs); got != "" {
					t.Fatalf("before it %q is done", got)
				}
				return hs
			}
			byKey := fresh()
			byKey.key(byKey.c.messages.list, tc.sym, tc.mods)
			byMenu := fresh()
			items := byMenu.menus().menuKey(t, byMenu.c.messages.list)
			at := slices.IndexFunc(items, func(it widget.MenuItem) bool { return it.Label == tc.label })
			if at < 0 || items[at].Accel != tc.keys {
				t.Fatalf("the menu is %+v, want %s with %s", items, tc.label, tc.keys)
			}
			byMenu.pick(t, items, tc.label)
			if key, menu := tc.done(byKey), tc.done(byMenu); key == "" || key != menu {
				t.Errorf("the key did %q and the menu %q", key, menu)
			}
		})
	}
}

// What had a button over the list is a key, and an entry of the filter menu or of
// the sidebar's.
func TestEveryActionOverTheListIsReachedByKeyAndByMenu(t *testing.T) {
	hs := newHarness(t, composingMail(t))
	hs.start()
	entry := func(items []widget.MenuItem, label, keys string) {
		t.Helper()
		if !slices.ContainsFunc(items, func(it widget.MenuItem) bool {
			return it.Label == label && it.Accel == keys && it.Enabled() && it.Run() != nil
		}) {
			t.Errorf("no entry %q with %q in %+v", label, keys, items)
		}
	}
	m := hs.menus()
	hs.key(nil, 'f', app.ModCtrl|app.ModShift)
	filters := m.host.opened[0]
	for _, label := range []string{"Unread", "Read", "Flagged", "With attachments", "Today", "Last 7 days", "Older"} {
		entry(filters, label, "")
	}
	entry(filters, "Group Messages by Conversation", "Ctrl+T")
	hs.showSidebar(t)
	places := m.menuKey(t, hs.c.side.List)
	entry(places, "Check for New Mail", "F5")
	entry(places, "New Message", "Ctrl+N")
	hs.key(nil, xkb.KeyF5, 0)
	if got := hs.mail.called("Sync"); len(got) != 2 {
		t.Errorf("F5 asked %q", got)
	}
	hs.key(nil, 'n', app.ModCtrl)
	hs.composing(t)
}
