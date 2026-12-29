package richtext

import (
	"slices"
	"testing"
)

func TestFind(t *testing.T) {
	const src = "# Hafen\n\nDer **Hafen** und der HAFEN.\n\n- [aaa](https://a.example)\n\n| hafen | x   |\n| ----- | --- |\n| y     | z   |\n"
	d := ReadMarkdown(src)
	at := func(block, from, to int) Range { return Range{Pos{block, from}, Pos{block, to}} }
	for query, want := range map[string][]Range{
		"":           nil,
		"none":       nil,
		"hafen":      {at(0, 0, 5), at(1, 4, 9), at(1, 18, 23), at(3, 0, 5)},
		"aa":         {at(2, 0, 2)},
		"hafen\nDer": nil,
	} {
		if got := d.Find(query); !slices.Equal(got, want) {
			t.Errorf("Find(%q) = %v, want %v", query, got, want)
		}
	}
	for from := range d.Block(1).Find("hafen") {
		if from != 4 {
			t.Errorf("the first match of a block is at %d", from)
		}
		break
	}
	const all = "# Port\n\nDer **Port** und der Port.\n\n- [aaa](https://a.example)\n\n| Port | x   |\n| ---- | --- |\n| y    | z   |\n"
	if got := d.SwapAll(d.Find("hafen"), "Port").Markdown(); got != all {
		t.Errorf("replaced all it reads\n%s\nwant\n%s", got, all)
	}
	if got := d.SwapAll(d.Find("a"), "bb").Block(2).Text(); got != "bbbbbb" {
		t.Errorf("replaced a rune at a time it holds %q", got)
	}
	if got, at := d.Swap(d.Find("aaa")[0], "harbour"); at != (Pos{2, 7}) || !got.Block(2).Equal(ReadMarkdown("- [harbour](https://a.example)").Block(0)) {
		t.Errorf("a link replaced is %+v, and the place after it %v", got.Block(2), at)
	}
	if got := d.SwapAll(nil, "x"); !got.Equal(d) {
		t.Error("replacing nothing changes it")
	}
	if got := d.SwapAll(d.Find("aaa"), "").Block(2).Text(); got != "" {
		t.Errorf("replaced by nothing it holds %q", got)
	}
}
