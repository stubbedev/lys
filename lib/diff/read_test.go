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
