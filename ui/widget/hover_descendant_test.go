package widget

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

var (
	nestedRest = render.RGB(0xff, 0, 0)
	nestedOn   = render.RGB(0, 0xff, 0)
)

type nestedStateTree struct {
	root, btn  Widget
	title      *Label
	plain      *Symbol
	sibling    *Box
	sibTitle   *Label
	underBtn   Widget
	setOn      func(bool)
	stateLabel string
}

func newNestedStateTree(t *testing.T, state string, depth int) *nestedStateTree {
	t.Helper()
	face := goldenFace(t)
	loadCSS(t, fmt.Sprintf(`button.trigger:%s label.title { color: #00ff00; } label, image { color: #ff0000; }`, state))
	title := NewLabel(TextFace{Font: face, Px: 14}, "title", 0)
	title.AddClass("title")
	plain := NewSymbol(SymbolChevronDown, 16)
	row := NewBox(Row, 0, 0)
	row.Append(title, false).Append(plain, false)
	var content Widget = row
	for range depth - 2 {
		wrap := NewBox(Column, 0, 0)
		wrap.Append(content, false)
		content = wrap
	}
	btn := NewButton(content, 4, 0)
	btn.AddClass("trigger")
	sibTitle := NewLabel(TextFace{Font: face, Px: 14}, "elsewhere", 0)
	sibTitle.AddClass("title")
	sibling := NewBox(Row, 0, 0)
	sibling.Append(sibTitle, false).Append(NewLabel(TextFace{Font: face, Px: 14}, "more", 0), false)
	root := NewBox(Row, 0, 0)
	root.Append(btn, false).Append(sibling, false)
	arrangeTree(t, root, 400, 60)
	tr := &nestedStateTree{root: root, btn: btn, title: title, plain: plain, sibling: sibling, sibTitle: sibTitle, underBtn: content, stateLabel: state}
	r := &Router{Root: root}
	switch state {
	case "hover":
		tr.setOn = btn.SetHovered
	case "active":
		tr.setOn = btn.SetPressed
	case "focus":
		tr.setOn = func(on bool) {
			if on {
				if err := r.SetFocus(btn); err != nil {
					t.Fatalf("focusing the button: %v", err)
				}
				return
			}
			if err := r.SetFocus(nil); err != nil {
				t.Fatalf("clearing the focus: %v", err)
			}
		}
	default:
		t.Fatalf("no setter for :%s", state)
	}
	return tr
}

func (tr *nestedStateTree) colors() (title, plain, sib render.Color) {
	CollectDamage(tr.root)
	return tr.title.style(tr.title).Color, tr.plain.style(tr.plain).Color, tr.sibTitle.style(tr.sibTitle).Color
}

func TestAncestorStateRestylesNestedDescendant(t *testing.T) {
	for _, state := range []string{"hover", "active", "focus"} {
		for _, depth := range []int{2, 3} {
			t.Run(fmt.Sprintf("%s/depth%d", state, depth), func(t *testing.T) {
				tr := newNestedStateTree(t, state, depth)
				if title, plain, sib := tr.colors(); title != nestedRest || plain != nestedRest || sib != nestedRest {
					t.Fatalf("resting colors %08x %08x %08x", uint32(title), uint32(plain), uint32(sib))
				}
				for _, on := range []bool{true, false, true, false} {
					tr.setOn(on)
					want := nestedRest
					if on {
						want = nestedOn
					}
					title, plain, sib := tr.colors()
					if title != want {
						t.Errorf(":%s=%v: the nested title is %08x, want %08x", state, on, uint32(title), uint32(want))
					}
					if plain != nestedRest || sib != nestedRest {
						t.Errorf(":%s=%v: an unmatched widget moved: plain %08x, sibling %08x", state, on, uint32(plain), uint32(sib))
					}
				}
			})
		}
	}
}

func TestAncestorStateRestylesOnlyMatchedDescendants(t *testing.T) {
	for _, state := range []string{"hover", "active", "focus"} {
		for _, depth := range []int{2, 3} {
			t.Run(fmt.Sprintf("%s/depth%d", state, depth), func(t *testing.T) {
				tr := newNestedStateTree(t, state, depth)
				tr.colors()
				for _, on := range []bool{true, false} {
					below, sib, plain := RestyleCount(tr.underBtn), RestyleCount(tr.sibling), RestyleCount(tr.plain)
					tr.setOn(on)
					tr.colors()
					if got := RestyleCount(tr.underBtn) - below; got != 1 {
						t.Errorf(":%s=%v restyled %d widgets below the button, want the matched title alone", state, on, got)
					}
					if got := RestyleCount(tr.plain) - plain; got != 0 {
						t.Errorf(":%s=%v restyled the unmatched icon %d times", state, on, got)
					}
					if got := RestyleCount(tr.sibling) - sib; got != 0 {
						t.Errorf(":%s=%v restyled %d widgets of the sibling subtree", state, on, got)
					}
				}
			})
		}
	}
}

func TestHoverChainRestylesNestedDescendant(t *testing.T) {
	face := goldenFace(t)
	loadCSS(t, `.outer:hover label.title { color: #00ff00; } label { color: #ff0000; }`)
	title := NewLabel(TextFace{Font: face, Px: 14}, "hi", 0)
	title.AddClass("title")
	row := NewBox(Row, 0, 0)
	row.Append(title, false)
	wrap := NewBox(Column, 0, 0)
	wrap.Append(row, false)
	btn := NewButton(wrap, 4, 0)
	outer := NewBox(Row, 0, 0)
	outer.AddClass("outer")
	outer.Append(btn, false)
	root := NewBox(Row, 0, 0)
	root.Append(outer, false).Append(NewSpacer(40, 20), false)
	arrangeTree(t, root, 200, 40)
	r := &Router{Root: root}
	CollectDamage(root)
	if got := title.style(title).Color; got != nestedRest {
		t.Fatalf("resting color %08x", uint32(got))
	}
	for range 2 {
		r.Move(Point{X: btn.Bounds().X + 2, Y: 5})
		CollectDamage(root)
		if got := title.style(title).Color; got != nestedOn {
			t.Errorf("entering: %08x, want %08x", uint32(got), uint32(nestedOn))
		}
		r.Leave()
		CollectDamage(root)
		if got := title.style(title).Color; got != nestedRest {
			t.Errorf("leaving: %08x, want %08x", uint32(got), uint32(nestedRest))
		}
	}
}

func TestAccordionTriggerHoverUnderlinesTitle(t *testing.T) {
	face := goldenFace(t)
	a := NewAccordion(AccordionMultiple)
	it := NewAccordionItem(face, "Work", NewLabel(TextFace{Font: face, Px: 14}, "body", 0))
	a.Append(it)
	arrangeStill(t, a, 300, 200)
	underlined := func() bool {
		CollectDamage(a)
		return cssDecoration(it.title.style(it.title)).Lines&render.Underline != 0
	}
	if underlined() {
		t.Fatal("the resting title is underlined")
	}
	for range 2 {
		it.trigger.SetHovered(true)
		if !underlined() {
			t.Error("hovering the trigger did not underline its title")
		}
		it.trigger.SetHovered(false)
		if underlined() {
			t.Error("leaving the trigger kept its title underlined")
		}
	}
}
