package inspect

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"unicode"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/repaint"
	"github.com/stubbedev/lys/ui/internal/style"
	"github.com/stubbedev/lys/ui/widget"
)

// Row is one line of the inspector's text.
type Row struct {
	Text  string
	Color render.Color
}

var (
	textColor    = render.RGB(0xf0, 0xf0, 0xf0)
	dimColor     = render.RGB(0xa8, 0xa8, 0xa8)
	headingColor = render.RGB(0x8c, 0xd0, 0xff)
)

// PickHint says how a pick is worked, for as long as one is armed.
func PickHint() []Row {
	return []Row{
		{"picking: click or Enter selects,", pointedColor},
		{"arrows walk, Tab changes surface, Esc ends", pointedColor},
	}
}

// FrameRows is what the surface's last frame cost, in lines of up to
// columns characters where they can break.
func (v *View) FrameRows(columns int) []Row {
	f := v.frame
	rows := []Row{{fmt.Sprintf("%s: frame %d", v.name, f.number), headingColor}}
	for _, k := range kinds {
		rows = append(rows, Row{fmt.Sprintf("%s %s %d", k.letter, k.name, k.count(f.work)), k.color})
	}
	if !f.pass.Drawn {
		return append(rows, Row{"no pixel changed: nothing drawn", dimColor})
	}
	rows = append(rows,
		Row{fmt.Sprintf("damage %d px, rects %d", repaint.Area(f.pass.Damage), len(f.pass.Damage)), damageColor},
		Row{fmt.Sprintf("repainted %d px", f.pass.Pixels), textColor})
	if f.pass.GPU == nil {
		return append(rows, Row{"drawn on the CPU", dimColor})
	}
	for _, line := range pack(statItems(*f.pass.GPU), columns) {
		rows = append(rows, Row{line, textColor})
	}
	return rows
}

// statItems is every field of stats, a struct of counts, by its name in
// words: "texture uploads 3".
func statItems(stats any) []string {
	v := reflect.ValueOf(stats)
	items := make([]string, 0, v.NumField())
	for i := range v.NumField() {
		items = append(items, fmt.Sprintf("%s %v", words(v.Type().Field(i).Name), v.Field(i)))
	}
	return items
}

// words is a Go field name in lower-case words.
func words(name string) string {
	var b strings.Builder
	for i, r := range name {
		if i > 0 && unicode.IsUpper(r) {
			b.WriteByte(' ')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// pack joins items with commas into lines of up to columns characters, an
// item longer than that on a line of its own.
func pack(items []string, columns int) []string {
	const sep = ", "
	var lines []string
	for _, item := range items {
		if n := len(lines); n > 0 && len(lines[n-1])+len(sep)+len(item) <= columns {
			lines[n-1] += sep + item
			continue
		}
		lines = append(lines, item)
	}
	return lines
}

// SelectionRows describes the selected widget: where it is in the tree
// and on the surface, what it answers when measured, what it cost in the
// last frame and the style it computed, its own properties before those
// it inherited, in lines of up to columns characters where they can break.
// Nil without a selection.
func (v *View) SelectionRows(columns int) []Row {
	at := v.index(v.selected)
	if at < 0 {
		return nil
	}
	in := v.widgets[at]
	rows := []Row{
		{"selected " + title(in.Widget), headingColor},
		{"in " + v.path(at), dimColor},
		{"node " + widget.CSSNode(in.Widget), textColor},
		{"bounds " + rectText(in.Bounds) + shownText(in), textColor},
	}
	for _, line := range pack(costItems(in.Work), columns) {
		rows = append(rows, Row{line, textColor})
	}
	for _, m := range widget.CachedMeasures(in.Widget) {
		rows = append(rows, Row{measureText(m), textColor})
	}
	own, inherited := widget.ComputedStyle(in.Widget)
	rows = append(rows, styleRows("style", own, textColor)...)
	return append(rows, styleRows("inherited", inherited, dimColor)...)
}

// path is the widgets around the one at, outermost first.
func (v *View) path(at int) string {
	var up []string
	for i := v.parentIndex(at); i >= 0; i = v.parentIndex(i) {
		up = append(up, nameOf(v.widgets[i].Widget))
	}
	if len(up) == 0 {
		return v.name
	}
	slices.Reverse(up)
	return strings.Join(up, " > ")
}

// title is w's type and, when it has one, its debug name.
func title(w widget.Widget) string {
	t, name := typeOf(w), nameOf(w)
	if t == name {
		return t
	}
	return fmt.Sprintf("%s %q", t, name)
}

func rectText(r render.Rect) string { return fmt.Sprintf("%d,%d %dx%d", r.X, r.Y, r.W, r.H) }

func shownText(in widget.Inspected) string {
	switch {
	case in.Shown == in.Bounds:
		return ""
	case in.Shown.Empty():
		return ", not shown"
	}
	return ", shown " + rectText(in.Shown)
}

func costItems(w widget.Work) []string {
	items := make([]string, 0, len(kinds))
	for _, k := range kinds {
		items = append(items, fmt.Sprintf("%s %d", k.name, k.count(w)))
	}
	return items
}

func measureText(m widget.Measured) string {
	along, across := "width", "height"
	if m.Axis == widget.Column {
		along, across = across, along
	}
	given := ""
	if m.ForSize != widget.Unknown {
		given = fmt.Sprintf(" for %s %d", across, m.ForSize)
	}
	return fmt.Sprintf("%s%s: min %d, natural %d", along, given, m.Sizes.Min, m.Sizes.Nat)
}

func styleRows(heading string, props []style.Computed, col render.Color) []Row {
	if len(props) == 0 {
		return nil
	}
	rows := []Row{{heading, headingColor}}
	for _, p := range props {
		rows = append(rows, Row{"  " + p.Name + ": " + p.Value, col})
	}
	return rows
}
