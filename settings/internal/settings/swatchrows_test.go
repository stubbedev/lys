package settings

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
)

// A lys-wm colour without a default (a blur's tint) showed Custom… while
// unset, with no colour to edit. It lists None ahead of Custom…, shows it
// while the colour is unset, and choosing None unsets the colour again.
func TestAnUnsetWMColourWithoutADefaultReadsNone(t *testing.T) {
	k, _, _, _ := wmKit(t, "")
	var stored any
	s := memoryPlace(&stored, nil)
	c := wmColorEditor(k, slotOf[string](s), true)
	if got := c.ids[c.drop.Selected()]; got != colorUnset || c.swatch.root.Visible() {
		t.Fatalf("an unset tint shows row %q, the colour button %v", got, c.swatch.root.Visible())
	}
	if got := c.shown[c.drop.Selected()].label; got != locale.T().Get("settings-color-none") {
		t.Errorf("the unset row reads %q", got)
	}
	c.drop.SetSelected(slices.Index(c.ids, "blue"))
	if stored != "blue" {
		t.Fatalf("picking blue stored %v", stored)
	}
	c.drop.SetSelected(slices.Index(c.ids, colorUnset))
	if stored != nil || c.swatch.root.Visible() {
		t.Errorf("picking None left %v, the colour button %v", stored, c.swatch.root.Visible())
	}
	if withDefault := newWMColorEditor(k, slotOf[string](s)); slices.Contains(withDefault.ids, colorUnset) {
		t.Error("a colour with a default lists None")
	}
}

// The dropdowns' faces reserved an empty swatch slot for Auto, None and
// Custom…, so their text started a slot's width in and staggered against
// the fields around them. A row leads with a swatch only for a colour.
func TestOnlyAColourRowLeadsWithASwatch(t *testing.T) {
	k := testKit(t, "")
	c := mustPartAt[*swatchPicker](fieldControl(k, k.store, field("modules.clock.icon-color")).widget())
	for i, row := range c.dropdownRows(c.shown) {
		if has := row.Leading.Set(); has != c.shown[i].swatch {
			t.Errorf("the %q row leads with a swatch %v, has a colour %v", row.Label, has, c.shown[i].swatch)
		}
	}
}

// Filling the dropdown again with the colours it lists closes no open list
// and makes no swatch.
func TestTheSameColoursFillTheSameRows(t *testing.T) {
	k := testKit(t, "")
	c := mustPartAt[*swatchPicker](fieldControl(k, k.store, field("modules.clock.icon-color")).widget())
	c.widget().Arrange(render.Rect{W: 400, H: 40})
	fill := func(names []swatchName) func() {
		return func() { c.drop.SetRows(c.dropdownRows(names), 0) }
	}
	fill(c.shown)()
	if cost := costOf(c.drop, fill(c.shown)); cost != "" {
		t.Errorf("the same colours cost %s", cost)
	}
	others := slices.Clone(c.shown)
	at := slices.IndexFunc(others, func(n swatchName) bool { return n.swatch })
	others[at].color = render.RGBA(1, 2, 3, 255)
	if cost := costOf(c.drop, fill(others)); cost == "" {
		t.Error("another colour cost nothing")
	}
}

// Theme's Elevated swatch was the colour of the card it sat on, so it
// read as an empty square. A row's colour reads its hex before its
// button, and the hex follows the colour.
func TestARowsColourReadsItsHex(t *testing.T) {
	win := laidOutPage(t, "", "theme", sweepW)
	checked := 0
	for _, r := range win.page.rows {
		c, ok := partAt[*hexColorEditor](r.ctl.widget())
		if !ok {
			continue
		}
		checked++
		if want := render.FormatHex(c.button.root.Color()); c.hex.Text() != want || !shown(c.hex) || !treetest.Contains(r.widget(), c.hex) {
			t.Errorf("%s shows %q for %s", r.path, c.hex.Text(), want)
		}
	}
	if checked == 0 {
		t.Fatal("the Theme page shows no colour row")
	}
}
