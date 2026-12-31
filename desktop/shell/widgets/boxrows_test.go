package widgets

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

func TestTheRowsOfABoxStayWhileTheyAreEqual(t *testing.T) {
	type row struct {
		key  string
		says []string
	}
	made := ""
	box := widget.NewBox(widget.Column, 0, 0)
	rows := NewBoxRows(box, func(r row) string { return r.key }, func(r row) widget.Widget {
		made += r.key
		return widget.NewLabel(widget.TextFace{Font: treetest.Font(t), Px: 14}, r.key+strings.Join(r.says, ""), 0)
	})
	a, b, c := row{key: "a", says: []string{"1"}}, row{key: "b"}, row{key: "c"}
	win := treetest.NewFrames(treetest.DrawRaster)
	win.Start(t, box, 300, 300, render.FractionalDenom, 0)
	win.Frame(t)
	for _, tt := range []struct {
		name  string
		now   []row
		made  string
		costs bool
	}{
		{name: "at first", now: []row{a, b, c}, made: "abc", costs: true},
		{name: "the same", now: []row{{key: "a", says: []string{"1"}}, b, c}},
		{name: "one says more", now: []row{{key: "a", says: []string{"1", "2"}}, b, c}, made: "a", costs: true},
		{name: "one moves, one goes", now: []row{c, b}, costs: true},
		{name: "one comes back", now: []row{c, a, b}, made: "a", costs: true},
		{name: "none", costs: true},
		{name: "none again"},
	} {
		made = ""
		rows.Become(tt.now)
		if costs := win.Frame(t).Painted > 0; made != tt.made || costs != tt.costs {
			t.Errorf("%s: %q are made and it costs something %t, want %q and %t", tt.name, made, costs, tt.made, tt.costs)
		}
		want := make([]string, len(tt.now))
		for i, r := range tt.now {
			want[i] = r.key + strings.Join(r.says, "")
		}
		if got := treetest.Labels(box); !slices.Equal(got, want) {
			t.Errorf("%s: the box has %q, want %q", tt.name, got, want)
		}
	}
}
