package widgets

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

func TestAnEmptyPageSaysWhatIsSoOnce(t *testing.T) {
	face, steps := widget.TextFace{Font: treetest.Font(t), Px: 14}, 0
	p := NewEmptyPage(face, func(next string) widget.Widget {
		steps++
		return widget.NewLabel(face, next, 0)
	})
	none := Emptiness[string]{Icon: symbolic.Search, Title: "None", Detail: "Nothing is here"}
	begin := none
	begin.Next = "Begin"
	win := treetest.NewFrames(treetest.DrawRaster)
	win.Start(t, p, 300, 300, render.FractionalDenom, 0)
	win.Frame(t)
	for _, tt := range []struct {
		name  string
		says  Emptiness[string]
		want  []string
		steps int
		costs bool
	}{
		{name: "nothing at first", says: Emptiness[string]{}},
		{name: "what is so", says: none, want: []string{"None", "Nothing is here"}, costs: true},
		{name: "the same again", says: none, want: []string{"None", "Nothing is here"}},
		{name: "a step to take", says: begin, want: []string{"None", "Nothing is here", "Begin"}, steps: 1, costs: true},
		{name: "the same step", says: begin, want: []string{"None", "Nothing is here", "Begin"}, steps: 1},
		{name: "nothing again", says: Emptiness[string]{}, steps: 1, costs: true},
	} {
		p.Say(tt.says)
		if costs := win.Frame(t).Painted > 0; costs != tt.costs {
			t.Errorf("%s: it costs something %t, want %t", tt.name, costs, tt.costs)
		}
		if got := treetest.Labels(p); !slices.Equal(got, tt.want) || steps != tt.steps {
			t.Errorf("%s: it says %q with %d steps made, want %q with %d", tt.name, got, steps, tt.want, tt.steps)
		}
	}
}
