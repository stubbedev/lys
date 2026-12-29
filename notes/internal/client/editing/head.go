package editing

import (
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/iconpicker"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// The room over the title of a note at scale 1, without an icon and with one,
// and how large that is.
const (
	headH     = 64
	iconHeadH = 104
	iconPx    = 48
)

// shownClass is on what shows only while the pointer is near it, as it does.
const shownClass = "shown"

// head is what stands over the title of a note: its icon, or what gives it one
// while the pointer is near.
type head struct {
	root      *widget.Box
	icon, add *widget.Button
	// drawn has the icon, in icon.
	drawn *widget.Box
	// shows is the icon of the note.
	shows string
	// over is that the pointer is on it, and title that it is on the title.
	over, title bool
}

func (n *Note) newHead() head {
	cfg := n.desk.cfg
	name := locale.T().Get("notes-icon-add")
	h := head{root: widget.NewBox(widget.Row, 0, 0), drawn: widget.NewBox(widget.Row, 0, 0)}
	h.add = widget.NewButton(widget.NewButtonContent(cfg.Face(styling.Caption), symbolic.Smile, name), 0, 0)
	h.add.AddClass(css.Flat, "note-add-icon")
	h.add.OnClick = func() { n.place.ChooseIcon(h.add) }
	h.icon = widget.NewButton(h.drawn, 0, 0)
	h.icon.AddClass(css.Flat, "note-icon")
	h.icon.SetAccessibleName(locale.T().Get("notes-icon-change"))
	h.icon.SetTooltip(locale.T().Get("notes-icon-change"))
	h.icon.OnClick = func() { n.place.ChooseIcon(h.icon) }
	h.root.AddClass("note-head")
	h.root.AppendAligned(h.icon, false, widget.AlignEnd)
	h.root.AppendAligned(h.add, false, widget.AlignEnd)
	return h
}

// followPointer offers an icon while the pointer is over the title.
func (n *Note) followPointer() {
	n.head.root.SetOnHoverWithin(func(on bool) {
		n.head.over = on
		n.head.settle()
	})
	n.Text.OnBlockHovered = func(i int) {
		n.head.title = i == 0
		n.head.settle()
	}
}

func (h *head) settle() { h.add.SetClass(shownClass, h.over || h.title) }

// showIcon has icon over the title.
func (n *Note) showIcon(icon string) {
	h, cfg := &n.head, n.desk.cfg
	h.shows = icon
	h.drawn.Clear()
	drawn := iconpicker.Show(cfg.Metrics, icon, cfg.Px(iconPx))
	height := headH
	if drawn != nil {
		h.drawn.AppendAligned(drawn, false, widget.AlignCenter)
		height = iconHeadH
	}
	h.icon.SetVisible(drawn != nil)
	h.add.SetVisible(drawn == nil)
	h.root.SetSizeRequest(0, cfg.Px(height))
}

// Icon is the note's icon, "" for none.
func (n *Note) Icon() string { return n.head.shows }

// IconOf is what leads a note where its title is a link or a line: its icon, or
// that of all notes.
func (d *Desk) IconOf(e notesapi.Entry) widget.Widget {
	if icon := iconpicker.Show(d.cfg.Metrics, e.Icon, int(d.cfg.IconPx())); icon != nil {
		return icon
	}
	return d.cfg.Icon(symbolic.FileText)
}

// OnceKept runs do once the note is one that is kept.
func (n *Note) OnceKept(do func()) {
	if n.id != "" {
		do()
		return
	}
	n.born = append(n.born, do)
	n.save()
}

// Small has the note show without what a small window has no room for.
func (n *Note) Small() {
	n.head.root.SetVisible(false)
	n.Text.SetHandles(false)
}
