package editing

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

const (
	// offeredNotes is how many notes are offered to link to.
	offeredNotes = 8
	// linkedFrom is how many of the notes that link to one are under it.
	linkedFrom = 50

	titleNotFound = "notes-no-page-title"
)

// noteTrigger is what the notes to link to are offered after.
const noteTrigger = "[["

// Called is what a note is shown by that has a title, or none for "".
func Called(title string) string {
	if title == "" {
		return locale.T().Get("notes-untitled")
	}
	return title
}

// AddressOf is the link by which any program opens a note.
func AddressOf(id notesapi.ID) string { return link.Address{Kind: link.Note, ID: string(id)}.String() }

// blockStart is how many letters of a block a link to it has.
const blockStart = 60

// AddressIn is the link to the block of a note that begins with text.
func AddressIn(id notesapi.ID, text string) string {
	runes := []rune(text)
	return link.Address{Kind: link.Note, ID: string(id), At: string(runes[:min(len(runes), blockStart)])}.String()
}

// Reveal goes to the first block that begins with start, which a link to it had,
// and nowhere where none does any more.
func (n *Note) Reveal(start string) {
	doc := n.Text.Document()
	for i := range doc.Len() {
		if start != "" && strings.HasPrefix(doc.Block(i).Text(), start) {
			n.Text.Reveal(richtext.Pos{Block: i})
			return
		}
	}
}

// offerNotes offers the notes that have what was typed, or the last ones
// written in, to link to.
func (n *Note) offerNotes(typed string, show func([]widget.CommandGroup)) {
	notes := n.desk.cfg.Notes
	ask(n.desk, func(ctx context.Context) ([]notesapi.Entry, error) {
		if typed == "" {
			return notes.List(ctx, notesapi.View{Kind: notesapi.All}, notesapi.Place{}, offeredNotes)
		}
		return notes.Search(ctx, typed, offeredNotes)
	}, func(found []notesapi.Entry, err error) {
		if err != nil {
			n.desk.cfg.Log.Printf("notes: offer the notes to link to: %v", err)
		}
		var items []widget.CommandItem
		for _, e := range found {
			if e.ID != n.id {
				items = append(items, widget.CommandItem{Icon: n.desk.IconOf(e), Label: Called(e.Title), Trailing: n.inFolder(e.ID), OnSelect: func() { n.linkTo(e) }})
			}
		}
		show([]widget.CommandGroup{{Items: items}})
	})
}

// inFolder tells the folder of a note, nil for none.
func (n *Note) inFolder(id notesapi.ID) widget.Widget {
	if id.Folder() == "" {
		return nil
	}
	l := widget.NewLabel(n.desk.cfg.Face(styling.Caption), id.Folder(), 0)
	l.AddClass(css.Caption, css.DimLabel)
	return l
}

func (n *Note) linkTo(e notesapi.Entry) {
	l, err := richtext.LinkTo(e.ID.Address(n.Folder()))
	if err != nil {
		n.desk.cfg.Log.Printf("notes: link to the note %s: %v", e.ID, err)
		return
	}
	n.Text.InsertLink(l, Called(e.Title))
}

// offerTitle offers to have the title of a page in place of its address, which
// was pasted, and where it stands alone on its line a card with it. The page is
// not asked for before.
func (n *Note) offerTitle(l richtext.Link) {
	offer := widget.CommandItem{Label: locale.T().Get("notes-use-page-title"), OnSelect: func() { n.askTitle(l) }}
	if b, _ := n.Text.CaretBlock(); isLink(b) {
		offer = widget.CommandItem{Label: locale.T().Get("notes-show-page-card"), OnSelect: func() {
			if card, ok := n.Text.ShowCard(); ok {
				n.askTitle(card)
			}
		}}
	}
	n.Text.Suggest(utf8.RuneCountInString(l.Shown()), offer)
}

func isLink(b richtext.Block) bool {
	_, ok := b.LinkAlone()
	return ok
}

// askTitle asks the page l leads to for its title and has l show that.
func (n *Note) askTitle(l richtext.Link) {
	ask(n.desk, func(ctx context.Context) (string, error) { return n.desk.cfg.PageTitle(ctx, l.String()) }, func(title string, err error) {
		if err != nil {
			n.desk.cfg.Log.Printf("notes: %v", err)
			n.say(titleNotFound)
			return
		}
		n.Text.SetLinkText(l, title)
	})
}

// links has the notes that link to the one on the desk under its text.
type links struct {
	root *widget.Box
	row  *widget.FlowBox
	from []notesapi.Entry
}

func (n *Note) newLinks() links {
	cfg := n.desk.cfg
	name := locale.T().Get("notes-linked-from")
	title := widget.NewLabel(cfg.Face(styling.Caption), name, 0)
	title.AddClass(css.Caption, css.DimLabel)
	row := widget.NewWrapBox(cfg.Space(tokens.SpaceMD), 0, widget.JustifyStart)
	row.SetAccessibleName(name)
	root := widget.NewBox(widget.Column, cfg.Space(tokens.SpaceXS), 0).Append(title, false).Append(row, false)
	root.AddClass("note-links")
	root.SetVisible(false)
	return links{root: root, row: row}
}

// readLinks looks for the notes that link to this one.
func (n *Note) readLinks() {
	id := n.id
	if id == "" {
		return
	}
	ask(n.desk, func(ctx context.Context) ([]notesapi.Entry, error) {
		return n.desk.cfg.Notes.LinksTo(ctx, id, linkedFrom)
	},
		func(from []notesapi.Entry, err error) {
			switch {
			case n.closed || n.id != id:
			case err != nil:
				n.desk.cfg.Log.Printf("notes: %v", err)
			default:
				n.showLinks(from)
			}
		})
}

func (n *Note) showLinks(from []notesapi.Entry) {
	if slices.EqualFunc(from, n.links.from, func(a, b notesapi.Entry) bool { return a.ID == b.ID && a.Title == b.Title && a.Icon == b.Icon }) {
		return
	}
	n.links.from = from
	n.links.row.Clear()
	for _, e := range from {
		n.links.row.Append(n.linkButton(e))
	}
	n.links.root.SetVisible(len(from) > 0)
}

func (n *Note) linkButton(e notesapi.Entry) *widget.Button {
	label := widget.NewLabel(n.desk.cfg.Face(styling.Body), Called(e.Title), 0)
	label.SetEllipsize(widget.EllipsizeEnd)
	line := widget.NewBox(widget.Row, n.desk.cfg.Space(tokens.SpaceXS), 0)
	line.AppendAligned(n.desk.IconOf(e), false, widget.AlignCenter)
	line.AppendAligned(label, false, widget.AlignCenter)
	b := widget.NewButton(line, 0, 0)
	b.AddClass(css.Link, "note-link")
	b.SetAccessibleName(locale.T().Get("notes-open-note", i18n.Str("title", Called(e.Title))))
	b.OnClick = func() {
		l, err := richtext.LinkTo(AddressOf(e.ID))
		if err != nil {
			n.desk.cfg.Log.Printf("notes: open the note %s: %v", e.ID, err)
			return
		}
		n.place.Follow(l, n.id)
	}
	return b
}

// dropLinks puts links at the place they were dropped at, each in a line of its
// own by its title. Of one that a note may not open there is the title alone.
func (n *Note) dropLinks(links []transfer.Link, at widget.Point) {
	n.Text.CaretTo(at)
	for i, l := range links {
		if i > 0 {
			n.Text.Insert("\n")
		}
		to, err := richtext.LinkTo(l.Address)
		if err != nil || !link.Safe(l.Address) {
			n.Text.Insert(l.Title)
			continue
		}
		n.Text.InsertLink(to, l.Title)
	}
	n.focus(n.Text)
}
