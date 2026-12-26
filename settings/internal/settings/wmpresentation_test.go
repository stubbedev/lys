package settings

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/ui/widget"
)

// presented is the control lys-wm's path takes from wmPresentation over a
// value stored as v.
func presented(t *testing.T, path string, v any, meta config.FieldMeta) control {
	t.Helper()
	var r rowSpec
	opt, ok := wmPresentation[path]
	if !ok {
		t.Fatalf("%s has no presentation of its own", path)
	}
	opt(&r)
	s := memoryPlace(&v, nil)
	return r.editor(testKit(t, ""), s, meta)
}

// Preview opacity read "0.25" beside Overview dimming's "35%", though
// both run from 0 to 1, and Corner push read "80.00" beside whole-pixel
// spins. lys-wm's fractions read in percent and its pixel push in whole
// pixels.
func TestLysWMsFractionsAndPushReadAsTheirUnits(t *testing.T) {
	for _, path := range []string{"drag_preview.opacity", "overview.dim"} {
		c, ok := partAt[*slider](presented(t, path, 0.25, config.FieldMeta{Min: 0, Max: 1}).widget())
		if !ok {
			t.Fatalf("%s is no slider", path)
		}
		if got, want := c.root.ValueLabel().Text(), unitPercent.format(0)(25); got != want {
			t.Errorf("%s at 0.25 reads %q, want %q", path, got, want)
		}
	}
	push := presented(t, "hot_corners.pressure", 80.0, config.FieldMeta{Min: 0, Max: 1e9})
	labels := treetest.Labels(push.widget())
	n := firstPart[*number](t, push.widget())
	if n.root.Text() != "80" || !slices.Contains(labels, unitPixels.addon()) {
		t.Errorf("Corner push at 80.0 reads %q beside %q", n.root.Text(), labels)
	}
}

// Outer gap, Blur size, Mica blur size and Snap distance typed bare
// numbers beside sibling spins reading "px", though each is a length in
// pixels. Every one of their fields carries the pixel unit.
func TestLysWMsPixelLengthsReadInPixels(t *testing.T) {
	for _, path := range []string{"decoration.blur.size", "decoration.blur.mica.size", "drag_preview.snap_distance"} {
		c := presented(t, path, int64(6), config.FieldMeta{Kind: config.FieldInt, Min: 0, Max: 1e9})
		if labels := treetest.Labels(c.widget()); !slices.Contains(labels, unitPixels.addon()) {
			t.Errorf("%s reads %q beside its number, want the pixel unit", path, labels)
		}
	}
	k, w, _, _ := wmKit(t, "")
	gaps := mustPartAt[*sidesEditor](fieldControl(k, w, outerGaps()).widget())
	for _, sb := range append(gaps.spins[:], gaps.all) {
		groups := 0
		for _, g := range treetest.All[*widget.InputGroup](gaps.widget()) {
			if treetest.Contains(g, sb) && slices.Contains(treetest.Labels(g), unitPixels.addon()) {
				groups++
			}
		}
		if groups != 1 {
			t.Errorf("the outer gap's %q field carries the pixel unit %d times, want once", sb.AccessibleName(), groups)
		}
	}
}

// Opacity, Blur grain and Overview dimming said "From 0 to 1" while
// their sliders read in percent. A slider reading in percent says
// nothing of a 0-to-1 range.
func TestAPercentSliderDescribesNoFraction(t *testing.T) {
	checked := 0
	for _, id := range []string{"wm-windows", "wm-effects", "motion"} {
		win := laidOutPage(t, "", id, sweepW)
		for _, r := range win.page.rows {
			c, ok := partAt[*slider](r.ctl.widget())
			if !ok || !strings.HasSuffix(c.root.ValueLabel().Text(), "%") {
				continue
			}
			checked++
			if d := r.root.Description(); strings.Contains(d, "0 to 1") {
				t.Errorf("%s: %s reads %q and describes itself %q", id, r.path, c.root.ValueLabel().Text(), d)
			}
		}
	}
	if checked < 5 {
		t.Fatalf("checked %d percent sliders", checked)
	}
}
