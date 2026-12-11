package widget

import (
	"runtime"
	"slices"
	"strconv"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

const (
	lifetimeGCs    = 20
	collectedFonts = 200
	cachedLines    = 10000
)

func nthSheet() *Stylesheet {
	return NewStylesheet(".lifetime-probe box:nth-child(2) { min-width: 10px; }", StylePriorityApplication)
}

func probeSensed() bool {
	return cascadeOf().sens.ancestor.readsClass([]string{"lifetime-probe"})
}

func sheetInCascade(s *Stylesheet) bool {
	cascadeMu.Lock()
	defer cascadeMu.Unlock()
	return slices.Contains(scopedSheets, s)
}

func styledTree(s *Stylesheet) *Box {
	root := NewBox(Column, 0, 0)
	root.Append(NewBox(Row, 0, 0), false)
	root.Append(NewBox(Row, 0, 0), false)
	root.AttachStylesheet(s)
	SizeWithin(root, Size{W: 100, H: 100})
	return root
}

//go:noinline
func dropStyledTree(s *Stylesheet) {
	styledTree(s)
}

//go:noinline
func dropStyledTreeWithFonts(t *testing.T, s *Stylesheet) {
	kept := testFace(t)
	for i := range cachedLines {
		kept.Shape("a line of a font in use "+strconv.Itoa(i), 14)
	}
	t.Cleanup(func() { runtime.KeepAlive(kept) })
	fonts := make([]*render.Typeface, collectedFonts)
	for i := range fonts {
		fonts[i] = testFace(t)
		fonts[i].Shape("a font collected with the tree "+strconv.Itoa(i), 14)
	}
	dropStyledTree(s)
	runtime.KeepAlive(fonts)
}

func collectUntil(gone func() bool) int {
	for i := range lifetimeGCs {
		if gone() {
			return i
		}
		runtime.GC()
		runtime.Gosched()
	}
	return lifetimeGCs
}

func TestADroppedTreeTakesItsStylesheetOutOfTheCascade(t *testing.T) {
	s := nthSheet()
	dropStyledTree(s)
	if !sheetInCascade(s) || !probeSensed() {
		t.Fatal("a sheet attached to a tree is not in the cascade")
	}
	collectUntil(func() bool { return !sheetInCascade(s) && !probeSensed() })
	if sheetInCascade(s) {
		t.Fatalf("after %d collections the dropped tree's stylesheet is still in the cascade", lifetimeGCs)
	}
	if probeSensed() {
		t.Fatal("the dropped tree's selectors still make the cascade restyle what they read")
	}
}

func TestADroppedTreeLeavesTheCascadeWhileFontsCollectedWithItAreForgotten(t *testing.T) {
	s := nthSheet()
	dropStyledTreeWithFonts(t, s)
	collectUntil(func() bool { return !sheetInCascade(s) })
	if sheetInCascade(s) {
		t.Fatalf("after %d collections the stylesheet of a tree dropped with %d fonts is still in the cascade", lifetimeGCs, collectedFonts)
	}
}

func TestALiveTreeKeepsItsStylesheetThroughCollections(t *testing.T) {
	s := nthSheet()
	root := styledTree(s)
	t.Cleanup(func() { root.DetachStylesheet(s) })
	collectUntil(func() bool { return !sheetInCascade(s) })
	if !sheetInCascade(s) || !probeSensed() {
		t.Fatal("a stylesheet attached to a tree still referenced left the cascade")
	}
	runtime.KeepAlive(root)
}

func TestADetachedButHeldSubtreeKeepsItsStylesheet(t *testing.T) {
	s := nthSheet()
	root := NewBox(Column, 0, 0)
	sub := styledTree(s)
	root.Append(sub, false)
	SizeWithin(root, Size{W: 100, H: 100})
	root.Remove(sub)
	t.Cleanup(func() { sub.DetachStylesheet(s) })
	collectUntil(func() bool { return !sheetInCascade(s) })
	if !sheetInCascade(s) {
		t.Fatal("a subtree removed from its parent but still held lost its stylesheet")
	}
	runtime.KeepAlive(sub)
}

func TestASheetOnTwoTreesStaysWhileOneLives(t *testing.T) {
	s := nthSheet()
	dropStyledTree(s)
	kept := styledTree(s)
	collectUntil(func() bool { return !sheetInCascade(s) })
	if !sheetInCascade(s) {
		t.Fatal("dropping one of two trees took the sheet from the other")
	}
	kept.DetachStylesheet(s)
	if sheetInCascade(s) {
		t.Fatal("detaching the last live holder kept the sheet in the cascade")
	}
}

//go:noinline
func detachAndDropStyledTree(s *Stylesheet) {
	styledTree(s).DetachStylesheet(s)
}

func TestATreeASheetWasDetachedFromLeavesItWhenCollected(t *testing.T) {
	s := nthSheet()
	kept := styledTree(s)
	t.Cleanup(func() { kept.DetachStylesheet(s) })
	detachAndDropStyledTree(s)
	collectUntil(func() bool { return !sheetInCascade(s) })
	if !sheetInCascade(s) {
		t.Fatal("collecting a tree the sheet was detached from took it from a live tree")
	}
	runtime.KeepAlive(kept)
}
