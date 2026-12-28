package diff

import (
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLines(t *testing.T) {
	for _, tc := range []struct {
		name, before, after string
		want                []Change
	}{
		{"equal", "a\nb\n", "a\nb\n", nil},
		{"both empty", "", "", nil},
		{"from nothing", "", "a\nb\n", []Change{{Span{0, 0}, Span{0, 2}}}},
		{"to nothing", "a\nb\n", "", []Change{{Span{0, 2}, Span{0, 0}}}},
		{"one line changed", "a\nb\nc\n", "a\nx\nc\n", []Change{{Span{1, 2}, Span{1, 2}}}},
		{"the last line break", "a\nb", "a\nb\n", []Change{{Span{1, 2}, Span{1, 2}}}},
		{"line endings", "a\r\nb\r\n", "a\nb\r\n", []Change{{Span{0, 1}, Span{0, 1}}}},
		{"two apart", "a\nb\nc\nd\n", "b\nc\nd\ne\n", []Change{{Span{0, 1}, Span{0, 0}}, {Span{4, 4}, Span{3, 4}}}},
		{
			"a function added between two stands whole",
			"func a() {\n\tx()\n}\n\nfunc c() {\n\tx()\n}\n",
			"func a() {\n\tx()\n}\n\nfunc b() {\n\ty()\n}\n\nfunc c() {\n\tx()\n}\n",
			[]Change{{Span{4, 4}, Span{4, 8}}},
		},
		{"a repeated line comes last", "a\na\n", "a\na\na\n", []Change{{Span{2, 2}, Span{2, 3}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Lines(tc.before, tc.after).Changes; !slices.Equal(got, tc.want) {
				t.Errorf("changes = %v, want %v", got, tc.want)
			}
		})
	}
}

// checkDiff fails unless d's changes are in order, apart, and turn its
// old lines into its new ones.
func checkDiff(t *testing.T, d *Diff) {
	t.Helper()
	var got []string
	at := Change{}
	for i, c := range d.Changes {
		if c.Old.Empty() && c.New.Empty() {
			t.Fatalf("change %d is empty: %v", i, d.Changes)
		}
		kept := c.Old.From - at.Old.To
		if kept < 0 || kept != c.New.From-at.New.To || i > 0 && kept == 0 {
			t.Fatalf("change %d does not follow the one before: %v", i, d.Changes)
		}
		got = append(got, d.Old[at.Old.To:c.Old.From]...)
		got = append(got, d.New[c.New.From:c.New.To]...)
		at = c
	}
	got = append(got, d.Old[at.Old.To:]...)
	if !slices.Equal(got, d.New) {
		t.Fatalf("the changes make %q, want %q", got, d.New)
	}
}

func randomText(r *rand.Rand, lines, distinct int) string {
	var b strings.Builder
	for range lines {
		b.WriteString(strings.Repeat("\t", r.IntN(3)))
		b.WriteByte(byte('a' + r.IntN(distinct)))
		b.WriteByte('\n')
	}
	return b.String()
}

func TestLinesTurnsOldIntoNew(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 3000 {
		checkDiff(t, Lines(randomText(r, r.IntN(30), 1+r.IntN(4)), randomText(r, r.IntN(30), 1+r.IntN(4))))
	}
	for range 4 {
		checkDiff(t, Lines(randomText(r, 3000, 26), randomText(r, 2500, 26)))
	}
}

func TestLinesIsShortest(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for range 500 {
		d := Lines(randomText(r, r.IntN(14), 3), randomText(r, r.IntN(14), 3))
		removed, added := d.Counts()
		if want := editDistance(d.Old, d.New); removed+added != want {
			t.Fatalf("%q to %q takes %d edits, want %d", d.Old, d.New, removed+added, want)
		}
	}
}

func editDistance(a, b []string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range a {
		diagonal := row[0]
		row[0] = i + 1
		for j := range b {
			least := 1 + min(row[j], row[j+1])
			if a[i] == b[j] {
				least = diagonal
			}
			diagonal, row[j+1] = row[j+1], least
		}
	}
	return row[len(b)]
}

func FuzzLines(f *testing.F) {
	f.Add("a\nb\n", "b\nc")
	f.Add("", "\n")
	f.Fuzz(func(t *testing.T, before, after string) {
		d := Lines(before, after)
		checkDiff(t, d)
		if hunks := d.Hunks(2); len(hunks) > 0 {
			for _, h := range hunks {
				d.Enclosing(h)
			}
			whole := after
			for _, h := range slices.Backward(hunks) {
				whole = (&Diff{Old: d.Old, New: splitLines(whole)}).Without(h)
			}
			if whole != before {
				t.Fatalf("every hunk taken back is %q, want %q", whole, before)
			}
		}
		for _, c := range d.Changes {
			checkPairs(t, d, c)
		}
	})
}

func checkPairs(t *testing.T, d *Diff, c Change) {
	t.Helper()
	at := Change{Old: Span{c.Old.From, c.Old.From}, New: Span{c.New.From, c.New.From}}
	for _, p := range d.Pairs(c) {
		if p.Old != Alone {
			if p.Old != at.Old.To {
				t.Fatalf("pairs of %v skip an old line: %v", c, d.Pairs(c))
			}
			at.Old.To++
		}
		if p.New != Alone {
			if p.New != at.New.To {
				t.Fatalf("pairs of %v skip a new line: %v", c, d.Pairs(c))
			}
			at.New.To++
		}
	}
	if at != c {
		t.Fatalf("pairs cover %v of %v", at, c)
	}
}

func TestHunks(t *testing.T) {
	before := "1\n2\n3\n4\n5\n6\n7\n8\n9\n"
	d := Lines(before, "1\nx\n3\n4\n5\n6\n7\ny\n9\n")
	if got := d.Hunks(2); len(got) != 2 || got[0].Old != (Span{0, 4}) || got[1].New != (Span{5, 9}) {
		t.Errorf("hunks with 2 lines of context = %+v", got)
	}
	if got := d.Hunks(3); len(got) != 1 || got[0].Old != (Span{0, 9}) || len(got[0].Changes) != 2 {
		t.Errorf("hunks with 3 lines of context = %+v", got)
	}
	if got := d.Without(d.Hunks(2)[1]); got != "1\nx\n3\n4\n5\n6\n7\n8\n9\n" {
		t.Errorf("without the second hunk = %q", got)
	}
	if got := Lines(before, before).Hunks(3); got != nil {
		t.Errorf("hunks of equal texts = %v", got)
	}
}

func TestPatch(t *testing.T) {
	d := Lines("a\nb\nc", "a\nx\nc\nd\n")
	const want = "--- old\n+++ new\n@@ -1,3 +1,4 @@\n a\n-b\n-c\n\\ No newline at end of file\n+x\n+c\n+d\n"
	if got := d.Patch("old", "new", 3); got != want {
		t.Errorf("patch = %q, want %q", got, want)
	}
	if got, hunks := d.Unified(3), strings.TrimPrefix(want, "--- old\n+++ new\n"); got != hunks {
		t.Errorf("unified = %q, want %q", got, hunks)
	}
	equal := Lines("a", "a")
	if patch, unified := equal.Patch("old", "new", 3), equal.Unified(3); patch != "" || unified != "" {
		t.Errorf("equal texts make the patch %q and the hunks %q", patch, unified)
	}
	if got := Lines("", "a\n").Hunks(3)[0].Header(); got != "@@ -0,0 +1 @@" {
		t.Errorf("header of a new file = %q", got)
	}
}

// TestPatchApplies has patch(1), where it is installed, apply what Patch
// writes.
func TestPatchApplies(t *testing.T) {
	bin, err := exec.LookPath("patch")
	if err != nil {
		t.Skip("patch(1) is not installed")
	}
	r := rand.New(rand.NewPCG(5, 6))
	file := filepath.Join(t.TempDir(), "file")
	for i := range 20 {
		before, after := randomText(r, 40, 5), randomText(r, 40, 5)
		if i%2 == 0 {
			after = strings.TrimSuffix(after, "\n")
		}
		if err := os.WriteFile(file, []byte(before), 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), bin, "--quiet", file)
		cmd.Stdin = strings.NewReader(Lines(before, after).Patch("a", "b", 3))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("patch: %v\n%s", err, out)
		}
		got, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != after {
			t.Fatalf("patched = %q, want %q", got, after)
		}
	}
}

func TestWords(t *testing.T) {
	for _, tc := range []struct {
		name, before, after string
		removed, added      []Span
		ok                  bool
	}{
		{"one word", "return foo(a, b)", "return bar(a, b)", []Span{{7, 10}}, []Span{{7, 10}}, true},
		{"words on end are one span", "keep the old words here now", "keep the brand new here now", []Span{{9, 18}}, []Span{{9, 18}}, true},
		{"runes, not bytes", "æøå = 1 + x", "æøå = 2 + x", []Span{{6, 7}}, []Span{{6, 7}}, true},
		{"only space", "a = b", "a  =  b", []Span{{1, 2}, {3, 4}}, []Span{{1, 3}, {4, 6}}, true},
		{"nothing in common", "alpha beta", "x := 1", nil, nil, false},
		{"both blank", "", "  ", nil, []Span{{0, 2}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			removed, added, ok := Words(tc.before, tc.after)
			if !slices.Equal(removed, tc.removed) || !slices.Equal(added, tc.added) || ok != tc.ok {
				t.Errorf("Words = %v, %v, %v; want %v, %v, %v", removed, added, ok, tc.removed, tc.added, tc.ok)
			}
		})
	}
}

func TestPairs(t *testing.T) {
	d := Lines("x := one(1)\ny := two(2)\n", "log(\"start\")\nx := one(3)\ny := two(4)\n")
	want := []Pair{{Alone, 0}, {0, 1}, {1, 2}}
	if got := d.Pairs(d.Changes[0]); !slices.Equal(got, want) {
		t.Errorf("pairs = %v, want %v", got, want)
	}
	many := Lines(strings.Repeat("a\n", 100), strings.Repeat("b\n", 120))
	if got := many.Pairs(many.Changes[0]); len(got) != 120 || got[99] != (Pair{99, 99}) || got[100] != (Pair{Alone, 100}) {
		t.Errorf("a large change pairs in order: %d pairs", len(got))
	}
}
