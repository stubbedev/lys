package widget

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/diff"
)

func labelsUnder(w Widget) []string {
	var out []string
	var walk func(Widget)
	walk = func(w Widget) {
		if l, ok := w.(*Label); ok {
			out = append(out, l.Text())
		}
		if p, ok := w.(interface{ Children() []Widget }); ok {
			for _, k := range p.Children() {
				walk(k)
			}
		}
	}
	walk(w)
	return out
}

func TestAPatchTellsWhatItLeavesOut(t *testing.T) {
	lines := func(change ...int) string {
		var b strings.Builder
		for i := range 60 {
			if slices.Contains(change, i) {
				b.WriteString("changed ")
			}
			b.WriteString("line\n")
		}
		return b.String()
	}
	pieces := func(context int, change ...int) []diff.Piece {
		out, err := diff.ReadUnified(diff.Lines(lines(), lines(change...)).Unified(context))
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	for name, tc := range map[string]struct {
		edits [][]diff.Piece
		want  []string
		views int
	}{
		"one change":                     {[][]diff.Piece{pieces(20, 30)}, []string{"a.go", "+1", "−1"}, 1},
		"two whose lines between it has": {[][]diff.Piece{pieces(20, 10, 40)}, []string{"a.go", "+2", "−2", "23 unchanged lines"}, 1},
		"two whose lines it has not":     {[][]diff.Piece{pieces(3, 10, 40)}, []string{"a.go", "+2", "−2", "23 unchanged lines"}, 2},
		"two edits":                      {[][]diff.Piece{pieces(3, 40), pieces(3, 10)}, []string{"a.go", "+2", "−2"}, 2},
	} {
		p := NewPatch(TextFace{Font: goldenFace(t), Px: 14}, NewPatchText(nil, tc.edits...), PatchConfig{Name: "a.go"})
		if got := labelsUnder(p); !slices.Equal(got, tc.want) || len(p.views) != tc.views {
			t.Errorf("%s: it says %q in %d pieces, want %q in %d", name, got, len(p.views), tc.want, tc.views)
		}
	}
}
