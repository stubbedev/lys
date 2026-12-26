package settings

import (
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// A card form's field labels were dim bold captions, smaller and fainter
// than the rows' titles around them. A form label reads as the title of
// the row it is in: the same size, weight and color.
func TestAFormLabelReadsAsItsRowsTitle(t *testing.T) {
	weighted(t)
	k := testKit(t, "")
	const text = "Same words"
	grid := k.formGrid()
	row := k.row(text, "").withControl(grid.row(grid.label(text), k.entry(), true))
	themed(k, widget.NewItemGroup(row))
	var same []*widget.Label
	for _, l := range treetest.All[*widget.Label](row) {
		if l.Text() == text {
			same = append(same, l)
		}
	}
	if len(same) != 2 {
		t.Fatalf("%d labels read %q, want the title and the form label", len(same), text)
	}
	title, form := same[0], same[1]
	if fw, tw := form.Measure(widget.Row, -1).Nat, title.Measure(widget.Row, -1).Nat; fw != tw {
		t.Errorf("the form label is %dpx wide, the row's title of the same words %dpx", fw, tw)
	}
	if fc, tc := widget.CascadeColor(form), widget.CascadeColor(title); fc != tc {
		t.Errorf("the form label reads in %#08x, the title in %#08x", uint32(fc), uint32(tc))
	}
}

// Screenshot's File Name Format labelled Name, Date, Time and Counter in
// dim captions, set past the form's label. They read as the title of
// the row they are in, as every form label does.
func TestTheFilenameFormsLabelsReadAsItsRowsTitle(t *testing.T) {
	weighted(t)
	win := laidOutPage(t, "", "screenshot", windowWidth)
	for _, r := range win.page.rows {
		e, ok := partAt[*filenameEditor](r.ctl.widget())
		if !ok {
			continue
		}
		var title *widget.Label
		for _, l := range treetest.All[*widget.Label](r.widget()) {
			if l.Text() == r.root.Title() {
				title = l
			}
		}
		var labels []*widget.Label
		for _, l := range treetest.All[*widget.Label](e.simple) {
			for _, key := range []string{"settings-filename-prefix", "settings-filename-date", "settings-filename-time", "settings-filename-counter"} {
				if l.Text() == locale.T().Get(key) {
					labels = append(labels, l)
				}
			}
		}
		if len(labels) != 4 {
			t.Fatalf("the simple form shows %d of its four part labels", len(labels))
		}
		for _, l := range labels {
			if lh, th := l.Bounds().H, title.Bounds().H; lh != th {
				t.Errorf("%q is %dpx tall, the row's title %dpx", l.Text(), lh, th)
			}
			if lc, tc := widget.CascadeColor(l), widget.CascadeColor(title); lc != tc {
				t.Errorf("%q reads in %#08x, the row's title in %#08x", l.Text(), uint32(lc), uint32(tc))
			}
		}
		return
	}
	t.Fatal("the screenshot page shows no filename form")
}
