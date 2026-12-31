package client

import (
	"errors"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/notes/internal/client/editing"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// page has the note that is written in: an editing.Place.
type page struct {
	c    *Client
	root *widget.Box
	// bar is over the note, and body has it.
	bar *widget.Box
	// where is the folder the note is in and when it changed.
	where *widget.Label
	// titled is what the window is titled.
	titled string
	back   *widget.Button
	alone  *widget.Button
	pin    *widget.Button
	more   *widget.Button
	body   *widget.Box
	note   *editing.Note
	// versions is in the place of the note while it is compared with what it was.
	versions *versions
	// coming is the note that is being read, "" for none, and gen counts them.
	coming notesapi.ID
	gen    int
	// at is what the block begins with that the note goes to as it comes, "" for
	// none.
	at string
	// keyboard is that the note gets it as it comes.
	keyboard bool
}

func newPage(c *Client) *page {
	cfg, t := c.cfg, locale.T()
	p := &page{c: c, root: widget.NewBox(widget.Column, 0, 0)}
	p.back, p.alone, p.pin = c.iconButton(backAction), c.iconButton(aloneAction), c.iconButton(pinAction)
	p.where = widget.NewLabel(cfg.Face(styling.Caption), "", 0)
	p.where.AddClass(css.Caption, css.DimLabel)
	p.where.SetEllipsize(widget.EllipsizeEnd)
	p.where.SetAlignment(render.AlignCenter)
	p.bar = c.toolbar()
	center := func(w widget.Widget) { p.bar.AppendAligned(w, false, widget.AlignCenter) }
	center(p.back)
	center(p.alone)
	p.bar.AppendAligned(p.where, true, widget.AlignCenter)
	center(p.pin)
	center(c.iconButton(findAction))
	p.more = keymap.MenuButton(cfg.Metrics, symbolic.Ellipsis, t.Get("notes-more-actions"), func(*widget.Button) []widget.MenuItem { return p.menu() })
	center(p.more)
	p.body = widget.NewBox(widget.Column, 0, 0)
	p.root.AddClass("notes-page")
	p.root.Append(p.bar, false)
	p.root.Append(p.body, true)
	p.vacate()
	return p
}

// id is the note that is open or comes, "" for none.
func (p *page) id() notesapi.ID {
	if p.coming != "" {
		return p.coming
	}
	if p.note != nil {
		return p.note.ID()
	}
	return ""
}

// vacant reports a page without a note, and without one that comes.
func (p *page) vacant() bool { return p.note == nil && p.coming == "" }

// open shows a note.
func (p *page) open(id notesapi.ID) {
	if id == p.id() {
		return
	}
	p.gen++
	gen := p.gen
	p.coming, p.at = id, ""
	p.c.cfg.Desk.Save()
	p.c.cfg.Desk.Open(id, p, func(n *editing.Note, err error) {
		if gen != p.gen {
			if err == nil {
				n.Close()
			}
			return
		}
		switch p.coming = ""; {
		case errors.Is(err, notesapi.ErrNoSuchNote):
			p.clear()
			p.c.cfg.Host.Toast(locale.T().Get("notes-gone-elsewhere"), nil)
			p.c.list.refresh()
		case err != nil:
			p.clear()
			p.c.failed(locale.T().Get("notes-read-failed"), err, func() { p.open(id) })
		default:
			p.put(n)
		}
	})
}

// begin is a new note in folder.
func (p *page) begin(folder, text string) {
	p.gen++
	p.coming = ""
	n := p.c.cfg.Desk.Begin(folder, text, p)
	n.Text.SetCaret(0)
	if text != "" {
		n.Text.SetCaret(utf8.RuneCountInString(n.Text.Text()))
	}
	p.put(n)
	p.c.list.mark()
}

func (p *page) put(n *editing.Note) {
	p.close()
	p.note = n
	p.hold(nil)
	p.body.Append(n.Root, true)
	p.Renamed()
	if p.keyboard {
		p.takeKeyboard()
	}
	p.reveal(p.at)
}

// reveal goes to the block of the note that begins with at, once it is there.
func (p *page) reveal(at string) {
	p.at = ""
	switch {
	case p.coming != "":
		p.at = at
	case p.note != nil:
		p.note.Reveal(at)
	}
}

// compare shows v in the place of the note, or the note again for nil.
func (p *page) compare(v *versions) {
	if p.note == nil {
		return
	}
	p.hold(v)
	if v != nil {
		p.body.Append(v.root, true)
		return
	}
	p.body.Append(p.note.Root, true)
}

// hold empties the page for v, whose bar is in the place of the note's, or for a
// note.
func (p *page) hold(v *versions) {
	p.versions = v
	p.bar.SetVisible(v == nil)
	p.body.Clear()
}

// close takes the note off the page, which saves it.
func (p *page) close() {
	p.gen++
	p.coming = ""
	if p.note != nil {
		p.note.Close()
		p.note = nil
	}
}

// clear shows that no note is open.
func (p *page) clear() {
	p.close()
	p.vacate()
	p.Renamed()
}

func (p *page) vacate() {
	p.hold(nil)
	p.keyboard = false
	p.body.Append(widgets.EmptyState(p.c.cfg.Face(styling.Body), symbolic.SquarePen, locale.T().Get("notes-none-open"), locale.T().Get("notes-none-open-detail", i18n.Str("key", newKeys[0].Label()))), true)
}

// takeKeyboard has the keyboard in the note, or in the one that comes once it
// is there.
func (p *page) takeKeyboard() {
	p.keyboard = p.coming != ""
	switch {
	case p.keyboard || p.note == nil:
	case p.versions != nil:
		p.c.focus(p.versions.list)
	default:
		p.c.focus(p.note.Text)
	}
}

// Focus implements editing.Place.
func (p *page) Focus(w widget.Widget) error { return p.c.cfg.Host.Focus(w) }

// Renamed implements editing.Place: the window goes by the note's title, and
// tells the folder it is in.
func (p *page) Renamed() {
	title, where := locale.T().Get("notes-title"), ""
	if n := p.note; n != nil {
		p.c.list.markOpen()
		title = n.Title()
		where = n.Folder()
		if where == "" {
			where = locale.T().Get("notes-all")
		}
		if e, ok := p.c.list.entry(n.ID()); ok {
			at := time.Unix(0, e.Modified).In(p.c.cfg.Zone)
			where = locale.T().Get("notes-where", i18n.Str("folder", where), i18n.Str("when", shelllocale.Desktop().Recent(at, p.c.cfg.now())))
		}
	}
	p.where.SetText(where)
	if title != p.titled {
		p.titled = title
		p.c.cfg.Host.SetTitle(title)
	}
}

// ChooseIcon implements editing.Place.
func (p *page) ChooseIcon(anchor widget.Boundser) { p.c.chooseIcon(anchor) }

// CopyBlockLink implements editing.Place.
func (p *page) CopyBlockLink(text string) { p.c.copyBlockLink(p.note, text) }

// Follow implements editing.Place.
func (p *page) Follow(l richtext.Link, from notesapi.ID) { p.c.follow(l, from) }

// Toast implements editing.Place.
func (p *page) Toast(text string, undo func()) { p.c.cfg.Host.Toast(text, undo) }

// menu is the actions of the note.
func (p *page) menu() []widget.MenuItem {
	t := locale.T()
	items := func(groups ...[]action) []widget.MenuItem {
		return keymap.IconItems(p.c.cfg.Metrics, t, p.c, p.root, groups...)
	}
	first := []action{smallAction, moveAction, iconAction, versionsAction, replaceAction}
	if todoAction.AppliesTo(p.c, p.root) {
		first = append(first, todoAction)
	}
	out := items(first)
	out = append(out, widget.MenuSeparator(),
		widget.MenuItem{Label: t.Get("notes-copy"), Icon: p.c.cfg.Icon(symbolic.Copy), Items: items([]action{copyLinkAction, copyFormattedAction, copyMarkdownAction})},
		widget.MenuItem{Label: t.Get("notes-export"), Icon: p.c.cfg.Icon(symbolic.Download), Items: items([]action{exportPDFAction, exportPageAction, exportMarkdownAction})},
		widget.MenuSeparator())
	return append(out, items([]action{templateAction, saveTemplateAction}, []action{deleteAction}, []action{newFolderAction, settingsAction, helpAction})...)
}

// anchor is the button of the note's actions.
func (p *page) anchor() widget.Boundser {
	if p.c.panes.PageShows() {
		return p.more
	}
	return p.c.list.add
}
