package settings

import (
	"log"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

type gridRow struct {
	key   string
	cells []rowSpec
}

func gridCells(paths []string, opts ...rowOpt) []rowSpec {
	cells := make([]rowSpec, len(paths))
	for i, p := range paths {
		if p != "" {
			cells[i] = field(p, opts...)
		}
	}
	return cells
}

func (r gridRow) withHeader() bool { return r.key != "" }

func cellGridRow(key string, columns []string, rows ...gridRow) rowSpec {
	var paths []string
	for _, r := range rows {
		if len(r.cells) != len(columns) {
			log.Panicf("settings: the grid %s row %q has %d cells for %d columns", key, r.key, len(r.cells), len(columns))
		}
		for _, c := range r.cells {
			if c.path != "" {
				paths = append(paths, c.path)
			}
		}
	}
	return field(paths[0], withKey(key), func(r *rowSpec) {
		r.fullWidth = true
		r.also = paths[1:]
		r.composed = func(k *kit, be backend, _ config.FieldMeta) control {
			return newCellGrid(k, be, columns, rows)
		}
	})
}

// cellGrid is controls under their columns' headings. A strip, one row
// with no heading of its own, gives its columns one width, so a column
// starts where it would whatever its heading reads, and strips of as
// many columns line up across pages. A table, rows headed by the kind
// of thing each is, reads as rows do: the heading at the start, the
// controls packed at the end, each column as wide as its widest cell.
// Its spins join its page's, one width with the page's other number
// fields, capped as theirs are.
type cellGrid struct {
	*widget.Box
	k     *kit
	be    backend
	cells []cellOfGrid
}

type cellOfGrid struct {
	ctl  control
	spec rowSpec
}

func newCellGrid(k *kit, be backend, columns []string, rows []gridRow) *cellGrid {
	g := &cellGrid{Box: widget.NewBox(widget.Column, choiceCardGap, 0), k: k, be: be}
	g.AddClass("cell-grid")
	if slices.ContainsFunc(rows, gridRow.withHeader) {
		g.table(k, columns, rows)
		return g
	}
	g.strip(k, columns, rows)
	return g
}

// columnHeading is a column's heading.
func columnHeading(k *kit, key string) *widget.Label {
	return k.label(locale.T().Get(key), css.Caption, css.DimLabel)
}

// control is the cell's control, refreshed with the grid.
func (g *cellGrid) control(k *kit, spec rowSpec) control {
	cell := fieldControl(k, g.be, spec)
	k.spinOf(cell.widget())
	g.cells = append(g.cells, cellOfGrid{cell, spec})
	return cell
}

// stripHeadingChars caps a strip heading's line, so a long one
// ("Spinning Disc Icon") breaks onto a second line within a picture
// card's width instead of widening its strip's columns past every other
// strip's.
const stripHeadingChars = 12

// strip lays the cells out as a newStrip, an empty cell keeping its
// place.
func (g *cellGrid) strip(k *kit, columns []string, rows []gridRow) {
	g.Append(newStrip(k, columns, len(rows), func(c, i int) widget.Widget {
		if spec := rows[i].cells[c]; spec.path != "" {
			return g.control(k, spec).widget()
		}
		return widget.NewBox(widget.Row, 0, 0)
	}), false)
}

// newStrip lays out a strip of cells under the headings the keys of
// headings title: columns of one width, a picture card's or the widest
// cell's or heading's past it, each column its heading over its rows'
// cells, packed at the start of the line and wrapping onto the next where
// the line runs out. Strips of as many columns start them at one x on
// every page, whether they hold icon pickers or the colours of a bar
// item.
func newStrip(k *kit, headings []string, rows int, cell func(column, row int) widget.Widget) *widget.FlowBox {
	tiles := widget.NewWrapBox(choiceCardGap*2, choiceCardGap, widget.JustifyStart)
	tiles.SetMaxChildrenPerLine(len(headings))
	width := widget.NewSizeGroup(widget.SizeGroupHorizontal)
	headingHeight := widget.NewSizeGroup(widget.SizeGroupVertical)
	heights := make([]*widget.SizeGroup, rows)
	for i := range heights {
		heights[i] = widget.NewSizeGroup(widget.SizeGroupVertical)
	}
	for c, key := range headings {
		heading := wrapped(columnHeading(k, key))
		heading.SetMaxWidthChars(stripHeadingChars)
		heading.SetSizeRequest(choiceCardW, 0)
		tile := widget.NewBox(widget.Column, choiceCardGap, 0)
		tile.Append(headingHeight.Add(heading), false)
		for i := range rows {
			tile.Append(heights[i].Add(cell(c, i)), false)
		}
		tiles.Append(width.Add(tile))
	}
	return tiles
}

// table lays the rows out as a foldTable: each row its heading, then
// its cells packed at the end, each column as wide as its widest cell,
// its heading and a narrower cell (an icon picker beside a column of
// dropdowns) centred in it; a column of sizes ends its heading where
// their fields end, over the field rather than the Scale or Pixels
// choice before it. A folded row's cells carry their column's heading
// as their caption.
// fieldAtEnd is a control whose field ends it, after a choice: a size's
// spin after its Scale or Pixels choice.
type fieldAtEnd interface{ fieldAtEnd() }

func (g *cellGrid) table(k *kit, columns []string, rows []gridRow) {
	sized := make([]bool, len(columns))
	cells := make([][]aligned, len(rows))
	for i, r := range rows {
		cells[i] = make([]aligned, len(columns))
		for c, spec := range r.cells {
			if spec.path == "" {
				continue
			}
			cell := alignedOf(g.control(k, spec).widget())
			cell.SetHAlign(widget.AlignCenter)
			_, endsField := partAt[fieldAtEnd](cell)
			sized[c] = sized[c] || endsField
			cells[i][c] = cell
		}
	}
	t := newFoldTable(len(columns), func(c int) aligned {
		l := columnHeading(k, columns[c])
		l.SetAlignment(render.AlignCenter)
		if sized[c] {
			l.SetAlignment(render.AlignEnd)
		}
		return l
	}, foldGaps{column: choiceCardGap, row: choiceCardGap}, headsBeside)
	for i, r := range rows {
		head := widget.Widget(widget.NewBox(widget.Row, 0, 0))
		if r.withHeader() {
			head = rowHeading(k, locale.T().Get(r.key))
		}
		t.addRow(head, cells[i])
	}
	g.Append(t, false)
}

// rowHeading is a table row's heading: it wraps between words, and a
// word wider than what the cells leave it ends in an ellipsis, the whole
// heading in its tooltip, so the cells always show their values whole.
func rowHeading(k *kit, text string) *widget.Label {
	l := wrapped(k.label(text))
	l.SetEllipsize(widget.EllipsizeEnd)
	l.SetTooltip(text)
	return l
}

func (g *cellGrid) widget() widget.Widget { return g }

func (g *cellGrid) refresh() {
	for _, c := range g.cells {
		c.ctl.refresh()
	}
}

func (g *cellGrid) OpenContextMenu(at widget.Point) {
	widget.OpenContextMenuAt(g, g.k.face, at, g.itemsAt(at))
}

func (g *cellGrid) Gesture(gesture widget.Gesture) bool {
	return openOnLongPress(g, g.k, gesture, func() []widget.MenuItem { return g.itemsAt(gesture.At) })
}

func (g *cellGrid) itemsAt(at widget.Point) []widget.MenuItem {
	i := slices.IndexFunc(g.cells, func(c cellOfGrid) bool { return c.ctl.widget().HitTest(at) != nil })
	if i < 0 {
		return nil
	}
	c := g.cells[i]
	var items []widget.MenuItem
	if e, ok := commandEntry(c.ctl.widget(), func() string { return locale.T().Get(c.spec.labelKey()) }); ok {
		if it, ok := e(); ok {
			items = append(items, it)
		}
	}
	reset := widget.MenuItem{Label: locale.T().Get("settings-reset-setting"), OnClick: func() { restoreOn(g, g.be.reset(c.spec.path)) }, Disabled: !g.be.source(c.spec.path).reset}
	return append(items, reset)
}
