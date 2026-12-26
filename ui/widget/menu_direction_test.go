package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

const (
	hebrewOpen   = "פתח"
	hebrewRecent = "אחרונים"
)

// A menu reads the way its stylesheet says, else the way it was set, else
// the way the first strong character of its labels asks for, and follows
// a live update of them.
func TestAMenuReadsTheWayOfItsText(t *testing.T) {
	const rtl, ltr = "popover { direction: rtl; }", "popover { direction: ltr; }"
	for name, tc := range map[string]struct {
		css    string
		set    Direction
		labels []string
		want   Direction
	}{
		"latin":                          {labels: []string{"Open", "Recent"}, want: DirectionLTR},
		"hebrew":                         {labels: []string{hebrewOpen, hebrewRecent}, want: DirectionRTL},
		"hebrew after neutral text":      {labels: []string{"12:30", "", hebrewOpen, "Open"}, want: DirectionRTL},
		"a hebrew entry in a latin menu": {labels: []string{"Open", hebrewRecent}, want: DirectionLTR},
		"no strong character":            {labels: []string{"1", "2"}, want: DirectionLTR},
		"set right to left":              {set: DirectionRTL, labels: []string{"Open"}, want: DirectionRTL},
		"set left to right":              {set: DirectionLTR, labels: []string{hebrewOpen}, want: DirectionLTR},
		"styled right to left":           {css: rtl, labels: []string{"Open"}, want: DirectionRTL},
		"styled over what was set":       {css: ltr, set: DirectionRTL, labels: []string{hebrewOpen}, want: DirectionLTR},
	} {
		t.Run(name, func(t *testing.T) {
			loadCSS(t, tc.css)
			items := make([]MenuItem, len(tc.labels))
			for i, label := range tc.labels {
				items[i].Label = label
			}
			m := NewMenu(TextFace{Font: testFace(t), Px: 13}, items...)
			m.SetDirection(tc.set)
			if got := m.ReadingDirection(); got != tc.want {
				t.Errorf("%q reads %v, want %v", tc.labels, got, tc.want)
			}
		})
	}
	m := NewMenu(TextFace{Font: testFace(t), Px: 13}, MenuItem{Label: "Open"})
	m.SetItems(MenuItem{Label: hebrewOpen})
	if m.ReadingDirection() != DirectionRTL {
		t.Error("the menu does not read the way of its new labels")
	}
}

// The arrow key pointing at a submenu opens it, and the one pointing back
// leaves it: right and left, exchanged in a right-to-left menu.
func TestTheArrowKeysFollowTheReadingDirection(t *testing.T) {
	for name, tc := range map[string]struct {
		label      string
		into, back KeyAction
	}{
		"left to right": {"Recent", KeyRight, KeyLeft},
		"right to left": {hebrewRecent, KeyLeft, KeyRight},
	} {
		t.Run(name, func(t *testing.T) {
			items := []MenuItem{{Label: tc.label, Items: []MenuItem{{Label: tc.label}}}}
			m := NewMenu(TextFace{Font: testFace(t), Px: 13}, items...)
			opened, dismissed := 0, 0
			m.OnSubmenu = func(int, []MenuItem) { opened++ }
			m.OnDismiss = func() { dismissed++ }
			m.KeyAction(KeyDown, 0)
			m.KeyAction(tc.into, 0)
			if opened != 1 || dismissed != 0 {
				t.Errorf("%v opened %d submenus and dismissed %d times, want one and none", tc.into, opened, dismissed)
			}
			m.KeyAction(tc.back, 0)
			if opened != 1 || dismissed != 1 {
				t.Errorf("%v opened %d more submenus and dismissed %d times, want none and once", tc.back, opened-1, dismissed)
			}

			s := NewMenuStack(TextFace{Font: testFace(t), Px: 13}, items...)
			s.KeyAction(KeyDown, 0)
			s.KeyAction(tc.into, 0)
			if s.Depth() != 2 {
				t.Fatalf("%v left the stack at depth %d, want 2", tc.into, s.Depth())
			}
			s.KeyAction(tc.back, 0)
			if s.Depth() != 1 {
				t.Errorf("%v left the stack at depth %d, want 1", tc.back, s.Depth())
			}
		})
	}
}

// A menu's margin lies around its card: its bounds, its rows and what a
// press reaches leave it out.
func TestAMenusMarginLiesOutsideItsCard(t *testing.T) {
	loadCSS(t, "popover { margin: 7px 3px 9px 11px; }")
	m := NewMenu(TextFace{Font: testFace(t), Px: 13}, MenuItem{Label: "Open"}, MenuItem{Label: "Quit"})
	size := SizeWithinAsChild(m, Size{W: 400, H: 400})
	ArrangeAsChild(m, render.Rect{W: size.W, H: size.H})
	card := render.Rect{X: 11, Y: 7, W: size.W - 14, H: size.H - 16}
	if m.Bounds() != card {
		t.Errorf("the card stands at %v in %v, want %v", m.Bounds(), size, card)
	}
	first, last := m.RowBounds(0), m.RowBounds(1)
	if above, below := first.Y-card.Y, card.Y+card.H-last.Y-last.H; above != below || above <= 0 {
		t.Errorf("the rows keep %d from the card's top and %d from its bottom", above, below)
	}
	if hit := m.HitTest(Point{X: 5, Y: first.Y}); hit != nil {
		t.Error("the margin takes a press")
	}
}

func TestGoldenMenuRTL(t *testing.T) {
	th := DarkTheme()
	m := NewMenu(TextFace{Font: bidiFace(t), Px: 14},
		MenuItem{Label: hebrewOpen, Accel: "Ctrl+O", OnClick: func() {}},
		MenuItem{Label: "Read-only", Icon: solidIcon(t, 14, render.RGB(0xcc, 0x44, 0x44)), OnClick: func() {}},
		MenuSeparator(),
		MenuItem{Kind: ItemCheck, Label: hebrewOpen, Checked: true, OnClick: func() {}},
		MenuItem{Label: hebrewRecent, Items: []MenuItem{{Label: hebrewOpen}}},
	)
	NewGolden(t, m, "menu-rtl", goldenTheme(th),
		goldenAfterArrange(func() { hoverMenuRow(m, 1) }))
}
