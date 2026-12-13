package widget

import (
	"strconv"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// varTree is a column of rows of a plain label, a label reading the
// accent, and every fourth row a box coloured from it whose label
// inherits the colour; the last row is hidden.
func varTree(t *testing.T, rows int) (root *Box, readers, inheritors, plain []*Label, hidden *Box) {
	t.Helper()
	face := testFace(t)
	root = NewBox(Column, 0, 0)
	root.AddClass("col")
	for i := range rows {
		row := NewBox(Row, 4, 0)
		p := NewLabel(TextFace{Font: face, Px: 14}, "Option "+strconv.Itoa(i), 0)
		p.AddClass("plain")
		r := NewLabel(TextFace{Font: face, Px: 14}, "accent", 0)
		r.AddClass("reads")
		row.Append(p, false)
		row.Append(r, false)
		if i%4 == 0 {
			tint := NewBox(Row, 0, 0)
			tint.AddClass("tint")
			in := NewLabel(TextFace{Font: face, Px: 14}, "inherits", 0)
			tint.Append(in, false)
			row.Append(tint, false)
			inheritors = append(inheritors, in)
		}
		root.Append(row, false)
		readers, plain = append(readers, r), append(plain, p)
		hidden = row
	}
	hidden.SetVisible(false)
	return root, readers, inheritors, plain, hidden
}

func varSheet(accent string) string {
	return ".col { --accent: " + accent + "; --ring: var(--accent); } .reads { color: var(--ring); } .tint { color: var(--accent); } .plain { color: #888888; }"
}

func TestAVariableOnlyChangeRestylesOnlyWhatReadsIt(t *testing.T) {
	sheet := AddStylesheet(varSheet("#ff0000"), StylePriorityUser)
	t.Cleanup(sheet.Remove)
	const rows = 40
	root, readers, inheritors, plain, hidden := varTree(t, rows)
	arrangeTree(t, root, 600, rows*24)
	relaidOut(root, 600, rows*24)
	before := treeRestyles(root)

	sheet.Load(varSheet("#00ff00"))
	misses, _ := relaidOut(root, 600, rows*24)
	if misses != 0 {
		t.Errorf("a variable change measured %d widgets anew, want none", misses)
	}
	restyled := treeRestyles(root) - before
	green := render.RGB(0, 0xff, 0)
	for _, l := range append(readers, inheritors...) {
		if got := l.style(l).Color; got != green {
			t.Fatalf("a label reading or inheriting the accent is %v, want green", got)
		}
	}
	for _, l := range plain {
		if got := l.style(l).Color; got != render.RGB(0x88, 0x88, 0x88) {
			t.Fatalf("a plain label is %v, want its own grey", got)
		}
	}
	if limit := 1 + len(readers) + 2*len(inheritors); restyled > limit {
		t.Errorf("the variable change restyled %d widgets of %d, want at most the %d that read or inherit it", restyled, 1+rows*3+len(inheritors)*2, limit)
	}

	hidden.SetVisible(true)
	relaidOut(root, 600, rows*24)
	if l := readers[len(readers)-1]; l.style(l).Color != green {
		t.Error("a hidden row shown after the change kept the old accent")
	}
	added := NewLabel(TextFace{Font: testFace(t), Px: 14}, "late", 0)
	added.AddClass("reads")
	root.Append(added, false)
	relaidOut(root, 600, rows*24+24)
	if got := added.style(added).Color; got != green {
		t.Errorf("a row added after the change is %v, want green: it shared a style from before", got)
	}
}

func TestAChangeBeyondVariablesRestylesEverything(t *testing.T) {
	sheet := AddStylesheet(varSheet("#ff0000"), StylePriorityUser)
	t.Cleanup(sheet.Remove)
	root, _, _, plain, _ := varTree(t, 8)
	arrangeTree(t, root, 600, 8*24)
	CollectDamage(root)
	sheet.Load(varSheet("#ff0000") + " .plain { color: #123456; }")
	relaidOut(root, 600, 8*24)
	for _, l := range plain[:len(plain)-1] {
		if got := l.style(l).Color; got != render.RGB(0x12, 0x34, 0x56) {
			t.Fatalf("a plain label is %v after a rule changed, want #123456", got)
		}
	}
}

func TestAnAccentChangeRestylesOnlyTheAccentsReaders(t *testing.T) {
	sheet := AddStylesheet(`.reads { color: @accent_color; } .plain { color: #888888; } .system { color: Highlight; }`, StylePriorityUser)
	t.Cleanup(sheet.Remove)
	prev := Current()
	t.Cleanup(func() { SetTheme(prev) })
	const rows = 30
	root, readers, _, _, _ := varTree(t, rows)
	system := NewLabel(TextFace{Font: testFace(t), Px: 14}, "highlighted", 0)
	system.AddClass("system")
	root.Append(system, false)
	arrangeTree(t, root, 600, rows*24)
	relaidOut(root, 600, rows*24)
	before := treeRestyles(root)
	next := *prev
	next.Accent = render.RGB(0x12, 0x34, 0x56)
	SetTheme(&next)
	relaidOut(root, 600, rows*24)
	if got := readers[0].style(readers[0]).Color; got != next.Accent {
		t.Errorf("a label reading @accent_color is %v after the accent changed, want %v", got, next.Accent)
	}
	if got := system.style(system).Color; got != next.Accent {
		t.Errorf("a label in the Highlight system color is %v after the accent changed, want %v", got, next.Accent)
	}
	if restyled, limit := treeRestyles(root)-before, 2+rows; restyled > limit {
		t.Errorf("an accent change restyled %d widgets, want at most the %d that read it", restyled, limit)
	}

	before = treeRestyles(root)
	flipped := *LightTheme()
	SetTheme(&flipped)
	relaidOut(root, 600, rows*24)
	if restyled := treeRestyles(root) - before; restyled < rows*3 {
		t.Errorf("a switch to a light theme restyled %d widgets, want every one: light-dark() and prefers-color-scheme read it", restyled)
	}
}
