package widget

import (
	"slices"
	"testing"
)

// TestASegmentedChoiceSetsItsLabelsOnce pins the double set #577 left in
// the widget layer: a segmented choice's dropdown applies its labels once
// per build. Settings' choicePick fills the dropdown before its segments
// exist and again once they do (settings/internal/settings/choicecontrol.go),
// and the second fill applies the rows the dropdown already holds, so it
// rebuilds nothing and the labels are set once.
func TestASegmentedChoiceSetsItsLabelsOnce(t *testing.T) {
	face := goldenFace(t)
	labels := []string{"Off", "On demand", "Always"}
	const selected = 2

	drop := NewDropdown(TextFace{Font: face, Px: 14}, nil, -1)
	fill := func(labels []string) {
		drop.SetItems(labels, -1)
		drop.SetSelected(selected)
	}
	fill(labels)

	// The segments, built over the same labels, keep the dropdown hidden.
	segments := NewToggleGroup()
	for _, l := range labels {
		segments.Append(NewLabel(TextFace{Font: face, Px: 14}, l, 0))
	}
	drop.SetVisible(false)
	fill(labels)

	if got := drop.labelSets; got != 1 {
		t.Errorf("the choice set its labels %d times in one build, want 1", got)
	}
	if got := drop.Selected(); got != selected {
		t.Errorf("the choice shows label %d, want %d", got, selected)
	}
	if got := drop.Items(); !slices.Equal(got, labels) {
		t.Errorf("the choice holds %v, want %v", got, labels)
	}

	// Other labels are a new model: they replace the rows, while the
	// same rows do not.
	fill([]string{"Off", "Always"})
	if got := drop.labelSets; got != 2 {
		t.Errorf("new labels left the label set count at %d, want 2", got)
	}
	if got := drop.Items(); !slices.Equal(got, []string{"Off", "Always"}) {
		t.Errorf("the choice holds %v after new labels", got)
	}
}

// TestRepeatedRowsKeepTheSelectedRow pins the behaviour the count
// protects: re-applying the rows a dropdown holds moves the selection to
// the one asked for and leaves the rows themselves alone.
func TestRepeatedRowsKeepTheSelectedRow(t *testing.T) {
	face := goldenFace(t)
	d := NewDropdown(TextFace{Font: face, Px: 14}, []string{"a", "b", "c"}, 1)

	d.SetItems([]string{"a", "b", "c"}, 2)
	if got := d.Selected(); got != 2 {
		t.Errorf("selected = %d, want 2", got)
	}
	if got := d.Selection(); got != "c" {
		t.Errorf("face shows %q, want c", got)
	}
	if got := d.labelSets; got != 0 {
		t.Errorf("the dropdown rebuilt rows it held: label sets = %d", got)
	}
}
