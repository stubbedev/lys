package diff

import (
	"strings"
	"testing"
)

func TestMerge(t *testing.T) {
	for _, tc := range []struct{ name, base, a, b, want string }{
		{"nobody", "a\nb\n", "a\nb\n", "a\nb\n", "a\nb\n"},
		{"one side", "a\nb\n", "a\nB\n", "a\nb\n", "a\nB\n"},
		{"apart", "a\nb\nc\n", "A\nb\nc\n", "a\nb\nC\n", "A\nb\nC\n"},
		{"lines next to each other", "a\nb\n", "A\nb\n", "a\nB\n", "A\nB\n"},
		{"the same", "a\nb\nc\n", "a\nB\nc\n", "a\nB\nc\n", "a\nB\nc\n"},
		{"the same and more", "a\nb\nc\n", "a\nB\nc\n", "a\nB\nc\nd\n", "a\nB\nc\nd\n"},
		{"added and removed", "a\nb\nc\nd\n", "a\nx\nb\nc\nd\n", "a\nb\nc\n", "a\nx\nb\nc\n"},
		{"carriage returns", "a\r\nb\r\nc\r\n", "A\r\nb\r\nc\r\n", "a\r\nb\r\nC", "A\r\nb\r\nC"},
		{"bytes of no text", "\xff\nb\nc", "\xff\nb\n\xfe", "\xfd\nb\nc", "\xfd\nb\n\xfe"},
		{"emptied by both", "a\n", "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, sides := range [][2]string{{tc.a, tc.b}, {tc.b, tc.a}} {
				if got, ok := Merge(tc.base, sides[0], sides[1]); !ok || got != tc.want {
					t.Errorf("Merge(%q, %q, %q) = %q, %v, want %q", tc.base, sides[0], sides[1], got, ok, tc.want)
				}
			}
		})
	}
}

func TestMergeRefuses(t *testing.T) {
	for _, tc := range []struct{ name, base, a, b string }{
		{"one line", "a\nb\n", "a\nx\n", "a\ny\n"},
		{"one place", "a\nb\n", "a\nx\nb\n", "a\ny\nb\n"},
		{"changed and removed", "a\nb\nc\n", "a\nB\nc\n", "a\nc\n"},
		{"put beside a change", "a\nb\nc\n", "a\nB\nc\n", "a\nb\nx\nc\n"},
		{"out of nothing", "", "x\n", "y\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, sides := range [][2]string{{tc.a, tc.b}, {tc.b, tc.a}} {
				if got, ok := Merge(tc.base, sides[0], sides[1]); ok {
					t.Errorf("Merge(%q, %q, %q) = %q, want none", tc.base, sides[0], sides[1], got)
				}
			}
		})
	}
}

func FuzzMerge(f *testing.F) {
	f.Add("a\nb\nc\n", "A\nb\nc\n", "a\nb\nC")
	f.Fuzz(func(t *testing.T, base, a, b string) {
		if len(base)+len(a)+len(b) > 4<<10 {
			t.Skip()
		}
		if got, ok := Merge(base, a, base); !ok || got != a {
			t.Errorf("merging nothing into %q gives %q, %v", a, got, ok)
		}
		if got, ok := Merge(base, a, a); !ok || got != a {
			t.Errorf("merging %q with itself gives %q, %v", a, got, ok)
		}
		one, first := Merge(base, a, b)
		two, second := Merge(base, b, a)
		if one != two || first != second {
			t.Errorf("Merge depends on the order: %q, %v and %q, %v", one, first, two, second)
		}
		for line := range strings.Lines(one) {
			if !strings.Contains(a, line) && !strings.Contains(b, line) {
				t.Errorf("%q is of neither", line)
			}
		}
	})
}
