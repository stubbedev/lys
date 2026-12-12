package settings

import (
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// belowLineKey titles the rows these tests build on their own.
const belowLineKey = "settings-login-lock-fingerprint"

// gapUnder is how far w stands under the bottom of above.
func gapUnder(above render.Rect, w widget.Widget) int {
	return boundsOf(w).Y - (above.Y + above.H)
}

// arrangeRow lays r out alone, w pixels wide.
func arrangeRow(r *settingRow, w int) {
	h := r.Measure(widget.Column, w).Nat
	r.Arrange(render.Rect{W: w, H: h})
}

// wideControlGap is how far a wide control stands under its row's
// description.
func wideControlGap(t *testing.T, k *kit) int {
	t.Helper()
	ctl := gapBox(widget.Column)
	ctl.Append(k.label("wide"), false)
	r := k.keyRow(belowLineKey)
	r.placeControl(ctl, widget.ItemControlWide)
	arrangeRow(r, sweepW)
	return gapUnder(rowDescription(r).Bounds(), ctl)
}

// A custom web engine's name, address and Test stood 4px under the
// row's description, as text does, where a wide control stands 8px
// under its own. They are controls, set off from the text as a wide
// control is.
func TestACustomWebEnginesFieldsStandUnderItsTextAsAWideControlDoes(t *testing.T) {
	win := laidOutPage(t, "launcher:\n  search:\n    web-engine: Mine\n    web-url: \"https://mine/?q={query}\"\n", "launcher-modes", sweepW)
	e := treetest.First[*webEngineEditor](t, win.page)
	if !shown(e.custom) {
		t.Fatal("a custom engine's fields are not shown")
	}
	var row *fieldRow
	for _, r := range treetest.All[*fieldRow](win.page) {
		if r.path == webEnginePath {
			row = r
		}
	}
	if row == nil {
		t.Fatal("the page shows no web engine row")
	}
	if got, want := gapUnder(rowDescription(row).Bounds(), e.custom), wideControlGap(t, win.k); got != want {
		t.Errorf("the custom engine's fields stand %dpx under the description, a wide control %dpx", got, want)
	}
}

// The lock's fingerprint row put Enrol 4px under what holds the switch
// back, as text, where a wide control stands 8px under its row's text.
// Enrol is a control, set off as one; what holds the switch back is
// text and stays at the text's gap under the description.
func TestAFingerprintRowsEnrolStandsUnderItsTextAsAWideControlDoes(t *testing.T) {
	was := fingersEnrolled
	fingersEnrolled = func(*kit) (int, error) { return 0, nil }
	t.Cleanup(func() { fingersEnrolled = was })
	win := laidOutPage(t, "", "lock", sweepW)
	var row *fieldRow
	for _, r := range win.page.rows {
		if _, ok := r.ctl.(*fingerprintSwitch); ok && shown(r) {
			row = r
			break
		}
	}
	if row == nil {
		t.Fatal("the lock page shows no fingerprint row")
	}
	c := row.ctl.(*fingerprintSwitch)
	if !shown(c.status) || !shown(c.under) {
		t.Fatalf("with no finger enrolled the status is shown %v, Enrol %v", shown(c.status), shown(c.under))
	}
	wide := wideControlGap(t, win.k)
	if got := gapUnder(c.status.Bounds(), c.under); got != wide {
		t.Errorf("Enrol stands %dpx under the status, a wide control %dpx under its text", got, wide)
	}
	if got := gapUnder(rowDescription(row).Bounds(), c.status); got >= wide {
		t.Errorf("the status stands %dpx under the description, as far as a wide control (%dpx), not as text", got, wide)
	}
}

// A display's Hot Corners, an off-or-fields switch in a row, put its
// fields 4px under the row's description, as text, where a wide
// control stands 8px under its own. The fields are controls, set off
// as one, the choices staying on the title line.
func TestAnOffOrFieldsSwitchsFieldsStandUnderItsTextAsAWideControlDoes(t *testing.T) {
	k := testKit(t, "")
	var stored any
	fields := []cardField{{label: belowLineKey, item: func(k *kit, field func(key string) slot) control {
		return newToggle(k, field("on"))
	}}}
	sw := newWMSwitch(k, memSlot(&stored), fields)
	r := k.keyRow(belowLineKey).withControl(sw)
	sw.choose(switchOn)
	arrangeRow(r, sweepW)
	if !shown(sw.body) {
		t.Fatal("On shows no fields")
	}
	desc := rowDescription(r).Bounds()
	if choice := sw.choice.Bounds(); choice.Y >= desc.Y {
		t.Errorf("the choices at %v stand under the title, the description at %v", choice, desc)
	}
	if got, want := gapUnder(desc, sw.body), wideControlGap(t, k); got != want {
		t.Errorf("the fields stand %dpx under the description, a wide control %dpx", got, want)
	}
}
