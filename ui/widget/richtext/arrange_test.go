package richtext

import "testing"

func TestBlocksMove(t *testing.T) {
	const list = "- a\n  - b\n- c\n\nend\n"
	for _, tc := range []struct {
		name, src string
		r         Blocks
		to        Landing
		want      string
	}{
		{"down past another", "one\n\ntwo\n\nthree\n", Blocks{0, 1}, Landing{Before: 2}, "two\n\none\n\nthree\n"},
		{"to the end", "one\n\ntwo\n", Blocks{0, 1}, Landing{Before: 2}, "two\n\none\n"},
		{"to the start", "one\n\ntwo\n", Blocks{1, 2}, Landing{}, "two\n\none\n"},
		{"several of them", "one\n\ntwo\n\nthree\n", Blocks{1, 3}, Landing{}, "two\n\nthree\n\none\n"},
		{"to where they are", "one\n\ntwo\n", Blocks{0, 1}, Landing{Before: 1}, "one\n\ntwo\n"},
		{"an item with what stands in it", list, Blocks{0, 2}, Landing{Before: 3}, "- c\n- a\n  - b\n\nend\n"},
		{"an item into another", list, Blocks{2, 3}, Landing{Before: 2, Depth: 1}, "- a\n  - b\n  - c\n\nend\n"},
		{"an item out of another", list, Blocks{1, 2}, Landing{Before: 3}, "- a\n- c\n- b\n\nend\n"},
		{"text into an item", list, Blocks{3, 4}, Landing{Before: 2, Depth: 1}, "- a\n  - b\n\n  end\n- c\n"},
		{"into a quote", "> a\n>\n> b\n\nc\n", Blocks{2, 3}, Landing{Before: 1}, "> a\n>\n> c\n>\n> b\n"},
	} {
		d, at := ReadMarkdown(tc.src).Move(tc.r, tc.to)
		if got := d.Markdown(); got != tc.want {
			t.Errorf("%s:\n%s\nwant:\n%s", tc.name, got, tc.want)
		}
		if at.Len() != tc.r.Len() {
			t.Errorf("%s: %d blocks are %d", tc.name, tc.r.Len(), at.Len())
		}
	}
}

func TestBlocksStepPastWhatStandsInAnother(t *testing.T) {
	d := ReadMarkdown("- a\n  - b\n- c\n")
	up, ok := d.Step(Blocks{2, 3}, -1)
	if want := (Landing{}); !ok || up != want {
		t.Errorf("up is %v, %v, want %v", up, ok, want)
	}
	down, ok := d.Step(Blocks{0, 2}, 1)
	if want := (Landing{Before: 3}); !ok || down != want {
		t.Errorf("down is %v, %v, want %v", down, ok, want)
	}
	if _, ok := d.Step(Blocks{0, 2}, -1); ok {
		t.Error("the first goes further up")
	}
	if _, ok := d.Step(Blocks{2, 3}, 1); ok {
		t.Error("the last goes further down")
	}
}

func TestADropTakesTheDepthsOfItsNeighbours(t *testing.T) {
	d := ReadMarkdown("- a\n  - b\n- c\n\nend\n")
	for _, tc := range []struct {
		r           Blocks
		before      int
		least, most int
	}{
		{Blocks{3, 4}, 0, 0, 0},
		{Blocks{2, 3}, 1, 1, 1},
		{Blocks{2, 3}, 2, 0, 2},
		{Blocks{0, 1}, 4, 0, 0},
		{Blocks{1, 2}, 1, 0, 1},
	} {
		if least, most := d.Depths(tc.r, tc.before); least != tc.least || most != tc.most {
			t.Errorf("%v before %d: from %d to %d, want %d to %d", tc.r, tc.before, least, most, tc.least, tc.most)
		}
	}
}

func TestBlocksAreCopiedAndTakenOut(t *testing.T) {
	d := ReadMarkdown("- a\n  - b\n- c\n")
	twice, at := d.Duplicate(Blocks{0, 2})
	if got, want := twice.Markdown(), "- a\n  - b\n- a\n  - b\n- c\n"; got != want || at != (Blocks{2, 4}) {
		t.Errorf("a copy at %v:\n%s\nwant:\n%s", at, got, want)
	}
	if got, want := d.Without(Blocks{0, 1}).Markdown(), "- b\n- c\n"; got != want {
		t.Errorf("without the first:\n%s\nwant:\n%s", got, want)
	}
	if got := d.Without(Blocks{0, 3}); got.Len() != 1 || got.Block(0).Kind != Paragraph || got.Block(0).Len() != 0 {
		t.Errorf("without any it is %q", got.Markdown())
	}
}
