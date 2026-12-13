package widget

import (
	"strconv"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// focusRoot is a window root that takes focus itself, as a settings
// window's does between its controls.
type focusRoot struct{ *Box }

func (focusRoot) KeyAction(KeyAction, Mods) {}

// Focus moving onto the root and off it again flips the root's :focus
// and :focus-within, which the sheet reads on an ancestor of a title
// and a hint alone: the move restyles the root, the old and new focus
// and those two, never the rows below, however many there are.
func TestFocusOnTheRootRestylesOnlyWhatItsRulesMatch(t *testing.T) {
	sheet := AddStylesheet(`
		.win:focus .title { color: #ff0000; }
		.win:focus-within .hint { color: #00ff00; }
		.win:hover .title { color: #0000ff; }
	`, StylePriorityUser)
	t.Cleanup(sheet.Remove)
	face := testFace(t)
	const bound = 8
	var most [2]int
	for k, rows := range [2]int{20, 400} {
		root := focusRoot{NewBox(Column, 0, 0)}
		root.AddClass("win")
		title := NewLabel(TextFace{Font: face, Px: 14}, "Title", 0)
		title.AddClass("title")
		hint := NewLabel(TextFace{Font: face, Px: 14}, "Hint", 0)
		hint.AddClass("hint")
		root.Append(title, false)
		root.Append(hint, false)
		var first *Button
		for i := range rows {
			row := NewBox(Row, 4, 0)
			row.AddClass("row")
			row.Append(NewLabel(TextFace{Font: face, Px: 14}, "Option "+strconv.Itoa(i), 0), true)
			b := NewButton(NewLabel(TextFace{Font: face, Px: 14}, "Go", 0), 4, 2)
			if first == nil {
				first = b
			}
			row.Append(b, false)
			root.Append(row, false)
		}
		arrangeTree(t, root, 400, rows*40)
		r := &Router{Root: root}
		step := func(to Widget) {
			before := treeRestyles(root)
			if err := r.SetFocus(to); err != nil {
				t.Fatal(err)
			}
			root.Arrange(render.Rect{W: 400, H: rows * 40})
			CollectDamage(root)
			most[k] = max(most[k], treeRestyles(root)-before)
		}
		step(first)
		step(root)
		if got := title.style(title).Color; got != render.RGB(0xff, 0, 0) {
			t.Errorf("%d rows: the focused root's title is %v, want red", rows, got)
		}
		if got := hint.style(hint).Color; got != render.RGB(0, 0xff, 0) {
			t.Errorf("%d rows: the hint under the focused root is %v, want green", rows, got)
		}
		step(first)
		if got := title.style(title).Color; got == render.RGB(0xff, 0, 0) {
			t.Errorf("%d rows: the title stays red once focus left the root", rows)
		}
		if got := hint.style(hint).Color; got != render.RGB(0, 0xff, 0) {
			t.Errorf("%d rows: the hint is %v while focus is within the root, want green", rows, got)
		}
		if most[k] > bound {
			t.Errorf("%d rows: focus moving onto or off the root restyled up to %d widgets, bound %d", rows, most[k], bound)
		}
	}
	if most[0] != most[1] {
		t.Errorf("focus onto the root restyled up to %d widgets on 20 rows and %d on 400", most[0], most[1])
	}
}
