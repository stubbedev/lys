package diff

import (
	"strings"
	"testing"
)

func TestReadUnifiedRefusesWhatIsNoPatch(t *testing.T) {
	for _, tc := range []struct{ name, patch, want string }{
		{"no header", "hello\n", "heads no hunk"},
		{"no ranges", "@@ -1\n", "names no lines"},
		{"no number", "@@ -a +1 @@\n", `lines "a"`},
		{"line zero", "@@ -0 +1 @@\n", "the first line is 1"},
		{"cut short", "@@ -1,2 +1,2 @@\n a\n", "ends 1 and 1 lines early"},
		{"a huge hunk", "@@ -1,2147483647 +1 @@\n", "lines early"},
		{"another mark", "@@ -1 +1 @@\n*a\n", "is no line of it"},
		{"too many", "@@ -1 +1 @@\n-a\n-b\n", "a line too many"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ReadUnified(tc.patch)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("ReadUnified gives %v, %v", got, err)
			}
		})
	}
}

func FuzzUnifiedIsReadBack(f *testing.F) {
	f.Add("a\nb\nc\nd\ne\nf\ng\n", "a\nB\nc\nd\ne\nf\ng")
	f.Add("", "one\n")
	f.Add("one", "")
	f.Add("-a\n@@ -1 +1 @@\n", "+a\n\\ No newline at end of file\n")
	f.Fuzz(func(t *testing.T, before, after string) {
		if len(before)+len(after) > 4<<10 {
			t.Skip()
		}
		d := Lines(before, after)
		pieces, err := ReadUnified(d.Unified(1))
		if err != nil {
			t.Fatal(err)
		}
		hunks := d.Hunks(1)
		if len(pieces) != len(hunks) {
			t.Fatalf("%d hunks are read as %d", len(hunks), len(pieces))
		}
		for i, h := range hunks {
			want := Piece{
				Old: strings.Join(d.Old[h.Old.From:h.Old.To], ""), New: strings.Join(d.New[h.New.From:h.New.To], ""),
				OldAbove: h.Old.From, NewAbove: h.New.From,
			}
			if pieces[i] != want {
				t.Errorf("hunk %d is read as %+v, want %+v", i, pieces[i], want)
			}
		}
		if _, err := ReadUnified(before); err == nil && before != "" && !strings.HasPrefix(before, "@@ -") {
			t.Errorf("%q is read as a patch", before)
		}
	})
}

func TestAroundKeepsTheContextOfTheChanges(t *testing.T) {
	for name, tc := range map[string]struct{ in, want Piece }{
		"a change in the middle": {Piece{"a\nb\nc\nd\ne\n", "a\nb\nx\nd\ne\n", 4, 6}, Piece{"b\nc\nd\n", "b\nx\nd\n", 5, 7}},
		"little context":         {Piece{"a\nb\n", "a\nx\n", 1, 1}, Piece{"a\nb\n", "a\nx\n", 1, 1}},
		"lines that came":        {Piece{"a\nb\nc\n", "a\nb\nx\nc\n", 0, 0}, Piece{"b\nc\n", "b\nx\nc\n", 1, 1}},
		"the same line twice":    {Piece{"a\na\na\n", "a\na\na\na\n", 0, 0}, Piece{"a\n", "a\na\n", 2, 2}},
		"nothing changed":        {Piece{"a\nb\nc\n", "a\nb\nc\n", 3, 3}, Piece{"a\nb\nc\n", "a\nb\nc\n", 3, 3}},
	} {
		if got := tc.in.Around(1); got != tc.want {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
}
