package widget

import "testing"

func TestFirstFocusableSkipsWhatCannotTakeFocus(t *testing.T) {
	face := testFace(t)
	disabled := NewButton(NewLabel(TextFace{Font: face, Px: 12}, "off", 0), 0, 0)
	disabled.SetEnabled(false)
	hidden := NewSwitch(false)
	hidden.SetVisible(false)
	target := NewSwitch(true)
	inner := NewBox(Row, 0, 0)
	inner.Append(hidden, false)
	inner.Append(target, false)
	root := NewBox(Column, 0, 0)
	root.Append(NewLabel(TextFace{Font: face, Px: 12}, "title", 0), false)
	root.Append(disabled, false)
	root.Append(inner, false)
	root.Append(NewSwitch(false), false)
	if got := FirstFocusable(root); got != Widget(target) {
		t.Fatalf("FirstFocusable = %T %p, want the enabled, shown switch %p", got, got, target)
	}
}

func TestFirstFocusableOfATreeWithoutControlsIsNil(t *testing.T) {
	face := testFace(t)
	root := NewBox(Column, 0, 0)
	root.Append(NewLabel(TextFace{Font: face, Px: 12}, "a", 0), false)
	root.Append(NewSeparator(Horizontal), false)
	if got := FirstFocusable(root); got != nil {
		t.Fatalf("FirstFocusable = %T, want nil", got)
	}
}

func TestFirstFocusableEntersAGroupAtItsStop(t *testing.T) {
	g := NewToggleGroup(NewBox(Row, 0, 0), NewBox(Row, 0, 0), NewBox(Row, 0, 0))
	g.SetActive(2)
	if got, want := FirstFocusable(g), Widget(g.tabSegment()); got != want {
		t.Fatalf("FirstFocusable = %T %p, want the active segment %p", got, got, want)
	}
	g.SetActive(0)
	if got, want := FirstFocusable(g), Widget(g.tabSegment()); got != want {
		t.Fatalf("FirstFocusable after choosing the first = %T %p, want it %p", got, got, want)
	}
}

func TestTabStopOfNamesTheStopAMemberStandsFor(t *testing.T) {
	g := NewToggleGroup(NewBox(Row, 0, 0), NewBox(Row, 0, 0))
	g.SetActive(1)
	stop := g.tabSegment()
	for _, seg := range g.buttons {
		if got := TabStopOf(seg); got != Widget(stop) {
			t.Errorf("TabStopOf(%p) = %p, want the active segment %p", seg, got, stop)
		}
	}
	lone := NewBox(Row, 0, 0)
	if TabStopOf(lone) != Widget(lone) {
		t.Error("a widget standing for itself names another stop")
	}
}
