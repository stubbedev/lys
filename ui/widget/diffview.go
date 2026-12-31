package widget

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/widget/css"
)

// DiffText is two versions of a text compared and made ready to show, off
// the loop.
type DiffText struct {
	diff *diff.Diff
	// side is the text of each DiffSide, and mates the line each of its
	// lines became or was, diff.Alone for none.
	side  [2]*CodeText
	mates [2][]int
	pairs [][]diff.Pair
	// above is how many lines of each version stand over the first.
	above [2]int
}

// NewDiffText compares before with after, both styled by hl; nil for
// plain text.
func NewDiffText(before, after string, hl Highlighter) *DiffText {
	d := diff.Lines(before, after)
	t := &DiffText{diff: d, side: [2]*CodeText{NewCodeText(before, hl), NewCodeText(after, hl)}}
	for side, lines := range [2][]string{d.Old, d.New} {
		t.mates[side] = slices.Repeat([]int{diff.Alone}, len(lines))
	}
	for _, c := range d.Changes {
		pairs := d.Pairs(c)
		for _, p := range pairs {
			if p.Old != diff.Alone && p.New != diff.Alone {
				t.mates[DiffOld][p.Old], t.mates[DiffNew][p.New] = p.New, p.Old
			}
		}
		t.pairs = append(t.pairs, pairs)
	}
	return t
}

// NewDiffPiece compares the lines a hunk of a patch shows, numbered as they
// stand in the texts it is of.
func NewDiffPiece(p diff.Piece, hl Highlighter) *DiffText {
	t := NewDiffText(p.Old, p.New, hl)
	t.above = [2]int{DiffOld: p.OldAbove, DiffNew: p.NewAbove}
	return t
}

// Diff is the comparison.
func (t *DiffText) Diff() *diff.Diff { return t.diff }

// DiffSide is one of the versions a diff compares.
type DiffSide uint8

const (
	// DiffOld is the text before.
	DiffOld DiffSide = iota
	// DiffNew is the text after.
	DiffNew
)

// DiffLine is a line of one version, counted from zero.
type DiffLine struct {
	Side DiffSide
	Line int
}

// DiffAction is a button on each hunk, as one that takes the hunk back.
type DiffAction struct {
	Label string
	Do    func(diff.Hunk)
}

// DiffConfig is how a DiffView shows its text and what it offers.
type DiffConfig struct {
	// Context is how many unchanged lines show around the changes; those
	// farther off fold, and unfold at a press.
	Context int
	// SideBySide sets the versions beside each other where the view is
	// wide enough for it (diffSplitColumns), instead of the lines removed
	// above the ones that came.
	SideBySide bool
	// Headless leaves out the line over each hunk that tells which lines it
	// holds, and the Actions there.
	Headless bool
	// Actions are the buttons heading each hunk.
	Actions []DiffAction
	// Words say what the view names; the toolkit's own (Tr) where it has
	// none.
	Words DiffWords
	// OnLine runs with the line whose number is pressed, or that Return
	// is pressed on.
	OnLine func(DiffLine)
}

// DiffWords are the words of a DiffView in the reader's language.
type DiffWords struct {
	// Unchanged tells of n unchanged lines, folded or not.
	Unchanged func(n int) string
	// Lines names the lines from first to last, counted from one.
	Lines func(first, last int) string
	// Counts are how many lines came and how many went, in signs.
	Counts func(added, removed int) (plus, minus string)
}

func (w DiffWords) filled() DiffWords {
	if w.Unchanged == nil {
		w.Unchanged = func(n int) string {
			return fmt.Sprintf(TrN("%d unchanged line", "%d unchanged lines", n), n)
		}
	}
	if w.Lines == nil {
		w.Lines = func(first, last int) string {
			if first == last {
				return fmt.Sprintf(Tr("Line %d"), first)
			}
			return fmt.Sprintf(Tr("Lines %d–%d"), first, last)
		}
	}
	if w.Counts == nil {
		w.Counts = func(added, removed int) (plus, minus string) {
			return fmt.Sprintf("+%d", added), fmt.Sprintf("−%d", removed)
		}
	}
	return w
}

// diffSplitColumns is the width in columns from which the versions fit
// side by side.
const diffSplitColumns = 80

// DiffView shows how a text changed: the lines removed and added in
// their places, colored, with the words that changed within a line
// marked, both versions' line numbers beside them, and the unchanged
// lines far from any change folded. It is as tall as its lines and
// scrolls in what holds it; a line wider than the view pans sideways,
// and a paint costs what the lines it reaches cost. What is selected
// copies as the text's own, without numbers and marks.
//
// It styles as the node diff, over a node lines for each run of lines,
// whose nodes added and removed take the colors of a changed line, and
// under each a mark for the words changed in it.
type DiffView struct {
	composite
	column *Box
	face   TextFace
	config DiffConfig
	scheme TextScheme
	text   *DiffText
	cursor [2]codeCursor
	blocks []*diffLines
	pan    sidePan
	words  map[diff.Pair][2][]diff.Span
	// digits is the number being painted.
	digits []rune
	inks   legibleInks

	selection diffSelection
	edge      EdgeScroll
	dragAt    Point
	dragging  bool
}

// NewDiffView shows t, nothing for nil, sized by tf until the stylesheet
// says otherwise.
func NewDiffView(tf TextFace, t *DiffText, c DiffConfig) *DiffView {
	requireFace("widget.NewDiffView", tf.Font)
	c.Words = c.Words.filled()
	v := &DiffView{column: NewBox(Column, 0, 0), face: tf, config: c, inks: legibleInks{}}
	v.initComposite(v, v.column)
	v.boxed = true
	v.SetText(t)
	return v
}

func (v *DiffView) elementName() (Widget, string) { return v, "diff" }

// Text is what the view shows.
func (v *DiffView) Text() *DiffText { return v.text }

// SetScheme colors the highlighter's spans through scheme.
func (v *DiffView) SetScheme(scheme TextScheme) {
	if maps.Equal(scheme, v.scheme) {
		return
	}
	v.scheme = scheme
	for _, b := range v.blocks {
		b.Invalidate()
	}
}

// SetFocusOnClick has a press on the lines take the keyboard focus or leave
// it where it is.
func (v *DiffView) SetFocusOnClick(on bool) {
	for _, b := range v.blocks {
		b.SetFocusOnClick(on)
	}
}

// SetSideBySide sets DiffConfig.SideBySide.
func (v *DiffView) SetSideBySide(on bool) {
	if v.config.SideBySide == on {
		return
	}
	v.config.SideBySide = on
	v.selection = diffSelection{side: DiffNew}
	for _, b := range v.blocks {
		b.InvalidateLayout()
	}
}

// SetText shows t, its unchanged lines folded again.
func (v *DiffView) SetText(t *DiffText) {
	if t == nil {
		t = NewDiffText("", "", nil)
	}
	if t == v.text {
		return
	}
	v.text, v.blocks, v.pan = t, nil, sidePan{}
	v.words = map[diff.Pair][2][]diff.Span{}
	v.selection = diffSelection{side: DiffNew}
	for side := range v.cursor {
		v.cursor[side].show(t.side[side])
	}
	v.column.Clear()
	hunks := t.diff.Hunks(v.config.Context)
	at, change := diff.Hunk{}, 0
	for _, h := range hunks {
		v.fold(diff.Span{From: at.Old.To, To: h.Old.From}, h.New.From-h.Old.From)
		name := v.linesOf(h)
		if !v.config.Headless {
			v.column.Append(v.header(h, name), false)
		}
		lines := v.block(h, change)
		lines.SetAccessibleName(name)
		v.column.Append(lines, false)
		change += len(h.Changes)
		at = h
	}
	v.fold(diff.Span{From: at.Old.To, To: len(t.diff.Old)}, at.New.To-at.Old.To)
	v.InvalidateLayout()
}

func (v *DiffView) block(h diff.Hunk, change int) *diffLines {
	b := newDiffLines(v, h, change)
	v.blocks = append(v.blocks, b)
	return b
}

// fold adds the unchanged lines old, by further on in the new text,
// under a button that shows and hides them.
func (v *DiffView) fold(old diff.Span, by int) {
	if old.Empty() {
		return
	}
	same := v.block(diff.Hunk{Old: old, New: diff.Span{From: old.From + by, To: old.To + by}}, 0)
	unchanged := v.config.Words.Unchanged(old.Len())
	same.SetAccessibleName(unchanged)
	lines := NewRevealer(same)
	lines.SetTransition(RevealSlideDown)
	lines.SetCollapse(true)
	same.folded = lines
	button := NewFoldButton(NewLabel(v.face, unchanged, 0), lengths().Px(diffGap), v.face.Px, true)
	button.Button.AddClass(css.Flat, diffFoldClass)
	button.Button.OnClick = func() {
		show := !lines.Revealed()
		button.SetFolded(!show)
		lines.SetRevealed(show)
	}
	v.column.Append(button.Button, false)
	v.column.Append(lines, false)
}

const (
	diffFoldClass = "fold"
	diffHunkClass = "hunk"
	diffGap       = 6
)

// linesOf names the lines of h, by the text after where it has any.
func (v *DiffView) linesOf(h diff.Hunk) string {
	lines, side := h.New, DiffNew
	if lines.Empty() {
		lines, side = h.Old, DiffOld
	}
	above := v.text.above[side]
	return v.config.Words.Lines(above+lines.From+1, above+lines.To)
}

// header heads h with name, the lines it holds, and the function or heading they stand in.
func (v *DiffView) header(h diff.Hunk, name string) *Box {
	head := NewBox(Row, lengths().Px(diffGap), 0)
	head.AddClass(diffHunkClass)
	where := NewLabel(v.face, name, 0)
	where.AddClass(css.Muted)
	head.AppendAligned(where, false, AlignCenter)
	within := NewLabel(v.face, v.text.diff.Enclosing(h), 0)
	within.SetEllipsize(EllipsizeEnd)
	within.AddClass(css.Monospace)
	head.AppendAligned(within, true, AlignCenter)
	for _, a := range v.config.Actions {
		b := NewButton(NewLabel(v.face, a.Label, 0), 0, 0)
		b.SetAccessibleName(a.Label + ", " + name)
		b.AddClass(css.Flat)
		b.OnClick = func() { a.Do(h) }
		head.AppendAligned(b, false, AlignCenter)
	}
	return head
}

// changedWords are the words of the line at p that changed, on each side,
// in the columns shown; none where the lines have too little in common.
func (v *DiffView) changedWords(p diff.Pair) [2][]diff.Span {
	if w, ok := v.words[p]; ok {
		return w
	}
	if len(v.words) >= codeHeld {
		clear(v.words)
	}
	var w [2][]diff.Span
	removed, added, ok := diff.Words(
		string(v.text.side[DiffOld].appendLine(nil, p.Old)), string(v.text.side[DiffNew].appendLine(nil, p.New)))
	if ok {
		w = [2][]diff.Span{removed, added}
	}
	v.words[p] = w
	return w
}

// diffPlace is a place between two characters: of a row of a block.
type diffPlace struct{ block, row, column int }

func (p diffPlace) before(q diffPlace) bool {
	if p.block != q.block {
		return p.block < q.block
	}
	if p.row != q.row {
		return p.row < q.row
	}
	return p.column < q.column
}

// diffSelection is what is selected, in one version where they stand side
// by side.
type diffSelection struct {
	side         DiffSide
	anchor, head diffPlace
	unit         selectUnit
	on           bool
}

// selected is what is selected, in order and in whole units.
func (v *DiffView) selected() (from, to diffPlace, ok bool) {
	s := v.selection
	if !s.on {
		return from, to, false
	}
	from, to = s.anchor, s.head
	if to.before(from) {
		from, to = to, from
	}
	switch s.unit {
	case selectWords:
		from.column, _ = v.wordAt(from)
		_, to.column = v.wordAt(to)
	case selectLines:
		from.column, to.column = 0, len(v.runesAt(to))
	case selectCells:
	}
	return from, to, from.before(to)
}

func (v *DiffView) wordAt(p diffPlace) (from, to int) {
	rs := v.runesAt(p)
	if len(rs) == 0 {
		return 0, 0
	}
	return text.WordRun(rs, min(p.column, len(rs)-1))
}

func (v *DiffView) runesAt(p diffPlace) []rune {
	b := v.blocks[p.block]
	at, ok := b.lineAt(b.rows()[p.row], v.selection.side)
	if !ok {
		return nil
	}
	return v.text.side[at.Side].appendLine(nil, at.Line)
}

// shown reports whether block i is unfolded.
func (v *DiffView) shown(i int) bool {
	f := v.blocks[i].folded
	return f == nil || f.Revealed()
}

// SelectedText implements SelectedTexter: the lines selected as the text
// has them, tabs and all.
func (v *DiffView) SelectedText() (string, bool) {
	from, to, ok := v.selected()
	if !ok {
		return "", false
	}
	var lines []string
	for i := from.block; i <= to.block; i++ {
		if !v.shown(i) {
			continue
		}
		b := v.blocks[i]
		for n, row := range b.rows() {
			at := diffPlace{block: i, row: n}
			if at.before(diffPlace{block: from.block, row: from.row}) || to.before(at) {
				continue
			}
			line, ok := b.lineAt(row, v.selection.side)
			if !ok {
				continue
			}
			lo, hi := 0, -1
			if i == from.block && n == from.row {
				lo = from.column
			}
			if i == to.block && n == to.row {
				hi = to.column
			}
			lines = append(lines, v.text.side[line.Side].cut(line.Line, lo, hi))
		}
	}
	return strings.Join(lines, "\n"), true
}

// SelectAll implements SelectAller: every line shown.
func (v *DiffView) SelectAll() {
	last := -1
	for i := range v.blocks {
		if v.shown(i) {
			last = i
		}
	}
	if last < 0 {
		return
	}
	row := len(v.blocks[last].rows()) - 1
	end := diffPlace{block: last, row: row}
	end.column = len(v.runesAt(end))
	v.selection = diffSelection{side: v.selection.side, head: end, on: true}
	v.repaint()
}

func (v *DiffView) repaint() {
	for _, b := range v.blocks {
		b.Invalidate()
	}
}

// placeAt is the place nearest p among the blocks shown.
func (v *DiffView) placeAt(p Point) diffPlace {
	at := diffPlace{}
	for i, b := range v.blocks {
		if !v.shown(i) {
			continue
		}
		at = b.placeAt(i, p)
		if p.Y < b.bounds.Y+b.bounds.H {
			break
		}
	}
	return at
}

func (v *DiffView) press(p Point, side DiffSide, unit selectUnit) {
	had := v.selection.on
	v.selection.side = side
	at := v.placeAt(p)
	v.selection = diffSelection{side: side, anchor: at, head: at, unit: unit, on: unit != selectCells}
	v.dragging = true
	if had || v.selection.on {
		v.repaint()
	}
}

func (v *DiffView) drag(b *diffLines, p Point) {
	v.dragAt = p
	v.extend(p)
	v.edge.Drag(b, p)
}

func (v *DiffView) extend(p Point) {
	if at := v.placeAt(p); at != v.selection.head || !v.selection.on {
		v.selection.head, v.selection.on = at, true
		v.repaint()
	}
}

func (v *DiffView) release() {
	v.edge.Stop()
	v.dragging = false
}

// Arrange lays the lines out, a selection being dragged going on under
// the resting pointer.
func (v *DiffView) Arrange(r render.Rect) {
	v.composite.Arrange(r)
	if v.dragging && v.selection.on {
		v.extend(v.dragAt)
	}
}

// OpenContextMenu implements ContextMenuOpener.
func (v *DiffView) OpenContextMenu(at Point) {
	clip, ok := clipboardOf(v, "a DiffView's clipboard")
	s, selected := v.SelectedText()
	OpenContextMenuAt(v, v.face.Font, at, []MenuItem{
		{Label: Tr("Copy"), Accel: AccelLabel(xkb.Keysym('c'), ModCtrl), Disabled: !ok || !selected, OnClick: func() { clip.CopyText(s) }},
		{Label: Tr("Select All"), Accel: AccelLabel(xkb.Keysym('a'), ModCtrl), OnClick: v.SelectAll},
	})
}

// NavigateFocus implements FocusNavigator: the arrows go on from the last
// line of a block to the next, and back.
func (v *DiffView) NavigateFocus(target Widget, a KeyAction) Widget {
	i := slices.IndexFunc(v.blocks, func(b *diffLines) bool { return Widget(b) == target })
	if i < 0 {
		return nil
	}
	b, step := v.blocks[i], 0
	switch {
	case a == KeyDown && b.at >= len(b.rows())-1:
		step = 1
	case a == KeyUp && b.at <= 0:
		step = -1
	default:
		return nil
	}
	for i += step; i >= 0 && i < len(v.blocks); i += step {
		if !v.shown(i) {
			continue
		}
		next := v.blocks[i]
		next.at = 0
		if step < 0 {
			next.at = len(next.rows()) - 1
		}
		next.showLine()
		return next
	}
	return nil
}
