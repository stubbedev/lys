package widget

import (
	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/ui/widget/css"
)

// patchContext is how many unchanged lines show around the changes of a
// Patch.
const patchContext = 3

// PatchText is what edits did to a file, made ready to show off the loop.
type PatchText struct {
	edits          [][]*DiffText
	added, removed int
}

// NewPatchText makes ready the pieces that each of the edits changed, one
// after the other, their lines styled by hl; nil for plain text.
func NewPatchText(hl Highlighter, edits ...[]diff.Piece) *PatchText {
	t := &PatchText{}
	for _, pieces := range edits {
		var edit []*DiffText
		for _, p := range pieces {
			one := NewDiffPiece(p.Around(patchContext), hl)
			removed, added := one.diff.Counts()
			t.added, t.removed = t.added+added, t.removed+removed
			edit = append(edit, one)
		}
		t.edits = append(t.edits, edit)
	}
	return t
}

// Lines is about how many lines a Patch of t shows at most.
func (t *PatchText) Lines() int {
	n := t.added
	for _, edit := range t.edits {
		for _, piece := range edit {
			n += len(piece.diff.Old) + 1
		}
	}
	return n
}

// PatchConfig is what stands around the lines of a Patch.
type PatchConfig struct {
	// Name is the file, and Path where it is, told in a tooltip.
	Name, Path string
	Words      DiffWords
	// End stands at the end of the line with the name, as a button that
	// copies the patch does.
	End []Widget
}

// Patch shows what edits did to a file on a plate of its own: under a line
// with its name and how many lines came and went the changed pieces, with a
// line between them for the unchanged ones they leave out. Those the pieces
// hold fold there and unfold at a press.
//
// It styles as the node patch, with the classes head, subject, added, removed
// and gap in it and a node diff for each piece.
type Patch struct {
	composite
	views []*DiffView
}

// DiffAdded and DiffRemoved style what came and what went: the classes of the
// counts of a Patch and the nodes of the lines of a DiffView.
const (
	DiffAdded   = "added"
	DiffRemoved = "removed"
)

const (
	patchHeadClass = "head"
	patchNameClass = "subject"
	patchGapClass  = "gap"
)

// NewPatch shows t, sized by tf until the stylesheet says otherwise.
func NewPatch(tf TextFace, t *PatchText, c PatchConfig) *Patch {
	requireFace("widget.NewPatch", tf.Font)
	words := c.Words.filled()
	column := NewBox(Column, 0, 0)
	p := &Patch{}
	p.initComposite(p, column)
	p.boxed = true

	head := NewBox(Row, lengths().Px(diffGap), 0)
	head.AddClass(patchHeadClass)
	label := func(text string, classes ...string) *Label {
		l := NewLabel(tf, text, 0)
		l.AddClass(classes...)
		return l
	}
	name := label(c.Name, patchNameClass)
	name.SetEllipsize(EllipsizeStart)
	name.SetTooltip(c.Path)
	plus, minus := words.Counts(t.added, t.removed)
	head.AppendAligned(name, true, AlignCenter)
	head.AppendAligned(label(plus, DiffAdded, css.Numeric), false, AlignCenter)
	head.AppendAligned(label(minus, DiffRemoved, css.Numeric), false, AlignCenter)
	for _, w := range c.End {
		head.AppendAligned(w, false, AlignCenter)
	}
	column.Append(head, false)

	gap := func(text string) {
		column.Append(label(text, patchGapClass, css.Muted), false)
	}
	for i, edit := range t.edits {
		if i > 0 {
			column.Append(NewSeparator(Horizontal), false)
		}
		for k, piece := range edit {
			if k > 0 {
				if n := piece.above[DiffOld] - edit[k-1].above[DiffOld] - len(edit[k-1].diff.Old); n > 0 {
					gap(words.Unchanged(n))
				}
			}
			view := NewDiffView(tf, piece, DiffConfig{Context: patchContext, Headless: true, Words: words})
			p.views = append(p.views, view)
			column.Append(view, false)
		}
	}
	return p
}

func (p *Patch) elementName() (Widget, string) { return p, "patch" }

// SetScheme colors the highlighter's spans through scheme.
func (p *Patch) SetScheme(scheme TextScheme) {
	for _, v := range p.views {
		v.SetScheme(scheme)
	}
}

// SetFocusOnClick has a press on the lines take the keyboard focus or leave it
// where it is.
func (p *Patch) SetFocusOnClick(on bool) {
	for _, v := range p.views {
		v.SetFocusOnClick(on)
	}
}
