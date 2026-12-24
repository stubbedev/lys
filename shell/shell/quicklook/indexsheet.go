package quicklook

import (
	"context"
	"path/filepath"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/thumbnail"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/internal/thumbset"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// The index sheet's cells, in logical pixels at scale 1: the thumbnail
// or icon (sheetThumbPx square) over a name of two lines, in a cell
// sheetCellW by sheetCellH; and the most bytes of thumbnails it keeps.
const (
	sheetThumbPx     = 96
	sheetCellW       = 136
	sheetCellH       = 152
	sheetThumbBudget = 32 << 20
)

const (
	sheetIcon    = symbolic.LayoutGrid
	oneItemIcon  = symbolic.Square
	toggleIconPx = 16
)

// indexSheet is the index sheet, as macOS calls it: the items of a
// selection as a grid of thumbnails with their names, under a strip
// saying how many there are with the button back to one item. Only the
// cells in view exist, and only theirs look their thumbnails up, off
// the loop; an item without a thumbnail shows its icon.
type indexSheet struct {
	q      *QuickLook
	root   *widget.Box
	strip  *widget.Box
	count  *widget.Label
	grid   *widget.GridView
	items  []Item
	thumbs *thumbset.Set
}

func newIndexSheet(q *QuickLook) *indexSheet {
	th := widget.Current()
	s := &indexSheet{q: q}
	s.count = widget.NewLabel(widget.TextFace{Font: q.d.Font, Px: widgets.TextPx(styling.Body, 1)}, "", 0)
	s.count.AddClass("preview-name")
	s.strip = widget.NewBox(widget.Row, th.Spacing, th.Padding)
	s.strip.AddClass("preview-title")
	s.strip.Append(s.count, true)
	s.strip.Append(q.toggleButton(oneItemIcon, "quick-look-show-item", q.showItem), false)
	s.grid = widget.NewGridView[widget.Widget](cells{s}, q.px(sheetCellW), q.px(sheetCellH))
	s.grid.AddClass("quick-look-index-sheet")
	s.grid.SetAccessibleName(shelllocale.T("quick-look-index-sheet"))
	s.grid.SetSelectionMode(widget.SelectionBrowse)
	s.grid.SetSingleClickActivate(true)
	s.grid.SetMaxColumns(0)
	s.grid.SetColumnSpacing(th.Spacing)
	s.grid.SetRowSpacing(th.Spacing)
	s.grid.OnSelect = q.selected
	s.grid.OnActivate = func(i int) {
		q.selected(i)
		q.showItem()
	}
	s.root = widget.NewBox(widget.Column, 0, 0)
	s.root.AddClass(contentClass)
	s.root.Append(s.strip, false)
	s.root.Append(s.grid, true)
	s.root.SetVisible(false)
	return s
}

// show shows items as the sheet, at the item at: its title the count,
// its thumbnails looked up anew.
func (s *indexSheet) show(items []Item, at int) {
	s.release()
	s.items = items
	if s.q.d.Thumbnails != nil {
		s.thumbs = thumbset.New(thumbset.Deps{
			Thumbnailer: s.q.d.Thumbnails, Invoke: s.q.d.Invoke, Spawn: s.q.d.Spawn, Work: &s.q.thumbWork,
			ForgetImage: s.q.d.ForgetImage, Shown: s.shown, Class: "quick-look-thumb",
			DevicePx: func(px int) int { return thumbset.DevicePx(s.grid, px) },
		}, sheetThumbBudget)
	}
	s.count.SetText(s.title())
	s.grid.Reset()
	s.grid.Select(at)
	s.root.SetVisible(true)
}

func (s *indexSheet) hide() {
	s.root.SetVisible(false)
	s.release()
	s.items = nil
	s.grid.Reset()
}

func (s *indexSheet) release() {
	if s.thumbs != nil {
		s.thumbs.Release()
		s.thumbs = nil
	}
}

func (s *indexSheet) title() string {
	n := int64(len(s.items))
	return shelllocale.T("preview-folder-items", i18n.Int("count", n), i18n.Str("shown", shelllocale.Desktop().Integer(n)))
}

func (s *indexSheet) drags(over widget.Widget) bool {
	return over == widget.Widget(s.strip) || over == widget.Widget(s.count)
}

func (s *indexSheet) shown() []thumbset.Key {
	px := s.q.px(sheetThumbPx)
	return thumbset.InView(&s.grid.List, func(i int) (thumbset.Key, bool) {
		if i < 0 || i >= len(s.items) || s.items[i].Path == "" {
			return thumbset.Key{}, false
		}
		return thumbset.Key{Path: s.items[i].Path, Px: px}, true
	})
}

type cells struct{ s *indexSheet }

func (m cells) Len() int { return len(m.s.items) }

func (m cells) Row(i int) widget.Widget { return m.s.cell(m.s.items[i]) }

func (s *indexSheet) cell(it Item) widget.Widget {
	th := widget.Current()
	cell := widget.NewBox(widget.Column, th.Spacing/2, th.Padding/2)
	cell.AddClass("quick-look-sheet-cell")
	cell.Append(widgets.Center(s.picture(it, func(w widget.Widget) {
		cell.RemoveAt(0)
		cell.InsertAt(0, widgets.Center(w), false)
	})), false)
	name := widget.NewLabel(widget.TextFace{Font: s.q.d.Font, Px: widgets.TextPx(styling.Caption, 1)}, itemName(it), 0)
	name.AddClass("quick-look-sheet-name", css.Caption)
	name.SetAlignment(render.AlignCenter)
	name.SetWrap(true)
	name.SetMaxLines(2)
	name.SetEllipsize(widget.EllipsizeEnd)
	cell.Append(name, false)
	cell.SetAccessibleName(itemName(it))
	return cell
}

// picture is it's thumbnail once it lands, which set puts in place of
// its icon; its icon alone for an item that is not a file, or without
// Deps.Thumbnails.
func (s *indexSheet) picture(it Item, set func(widget.Widget)) widget.Widget {
	px := s.q.px(sheetThumbPx)
	icon := s.icon(it)
	if s.thumbs == nil || it.Path == "" {
		return widget.NewThemeIcon(icon, px)
	}
	path, mimeType := it.Path, s.q.d.MIME.TypeByName(it.Path)
	return s.thumbs.Thumb(thumbset.Key{Path: path, Px: px}, icon, set, func(ctx context.Context, th *thumbnail.Thumbnailer, px int) (thumbnail.Raster, error) {
		return th.Square(ctx, path, mimeType, px)
	})
}

func (s *indexSheet) icon(it Item) string {
	if it.Message != nil {
		return messageIcon
	}
	return s.q.d.MIME.FileIcon(s.q.d.MIME.TypeByName(itemName(it)))
}

func itemName(it Item) string {
	switch {
	case it.Message != nil:
		return it.Message.Subject
	case it.Picture != nil:
		return it.Picture.Name
	}
	return filepath.Base(it.Path)
}
