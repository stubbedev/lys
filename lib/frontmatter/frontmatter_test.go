package frontmatter

import (
	"strings"
	"testing"
)

func TestCut(t *testing.T) {
	for _, tc := range []struct {
		name, text, settings, rest string
		ok                         bool
	}{
		{"settings", "---\na: 1\nb:\n  - x\n---\ntext\n", "a: 1\nb:\n  - x\n", "text\n", true},
		{"dots end it", "---\na: 1\n...\ntext", "a: 1\n", "text", true},
		{"carriage returns", "---\r\na: 1\r\n---\r\ntext", "a: 1\r\n", "text", true},
		{"a key alone", "---\na:\n---", "a:\n", "", true},
		{"none", "text\n", "", "text\n", false},
		{"empty", "", "", "", false},
		{"a rule", "---\nsome text\n---\n", "", "---\nsome text\n---\n", false},
		{"a rule and an address", "---\nhttps://a.example\n---\n", "", "---\nhttps://a.example\n---\n", false},
		{"never ended", "---\na: 1\ntext", "", "---\na: 1\ntext", false},
		{"further down", "text\n---\na: 1\n---\n", "", "text\n---\na: 1\n---\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			settings, rest, ok := Cut(tc.text)
			if settings != tc.settings || rest != tc.rest || ok != tc.ok {
				t.Errorf("Cut(%q) = %q, %q, %v", tc.text, settings, rest, ok)
			}
		})
	}
}

func TestSet(t *testing.T) {
	for _, tc := range []struct{ name, text, value, want string }{
		{"the first", "text", "true", "---\npinned: true\n---\ntext"},
		{"in an empty file", "", "true", "---\npinned: true\n---\n"},
		{"the first, with carriage returns", "a\r\nb", "true", "---\r\npinned: true\r\n---\r\na\r\nb"},
		{"before a rule", "---\ntext", "true", "---\npinned: true\n---\n---\ntext"},
		{"another", "---\ntags: [a]\n---\ntext", "true", "---\npinned: true\ntags: [a]\n---\ntext"},
		{"changed", "---\nx: 1\npinned :  false\ny: 2\n---\n", "true", "---\nx: 1\npinned: true\ny: 2\n---\n"},
		{"a list replaced", "---\npinned:\n- a\n\n  - b\n# said\ny: 2\n---\n", "true", "---\npinned: true\n# said\ny: 2\n---\n"},
		{"one of two gone", "---\npinned: true\ny:   2\n---\ntext", "", "---\ny:   2\n---\ntext"},
		{"the last gone", "---\npinned: true\n---\ntext", "", "text"},
		{"none to go", "---\ny: 2\n---\ntext", "", "---\ny: 2\n---\ntext"},
		{"nowhere", "text", "", "text"},
		{"within another", "---\ny:\n  pinned: 1\n---\n", "true", "---\npinned: true\ny:\n  pinned: 1\n---\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Set(tc.text, "pinned", tc.value); got != tc.want {
				t.Errorf("Set(%q, %q) = %q, want %q", tc.text, tc.value, got, tc.want)
			}
		})
	}
}

func TestRead(t *testing.T) {
	var got struct{ Pinned bool }
	if err := Read("---\npinned: true\nother: [1, 2]\n---\n", &got); err != nil || !got.Pinned {
		t.Errorf("read %+v, %v", got, err)
	}
	if err := Read("text", &got); err != nil || !got.Pinned {
		t.Errorf("a text without settings left %+v, %v", got, err)
	}
	if err := Read("---\npinned: [\n---\n", &got); err == nil {
		t.Error("broken YAML was read")
	}
}

func FuzzSet(f *testing.F) {
	for _, seed := range []string{"", "text", "---\na: 1\n---\n", "---\r\na: 1\r\n---\r\nb", "\xff\n---", "---\n---\n"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		if settings, rest, ok := Cut(text); ok && !strings.HasSuffix(text, rest) || ok && !strings.Contains(text, settings) {
			t.Fatalf("Cut(%q) = %q, %q", text, settings, rest)
		}
		if settings, _, _ := Cut(text); strings.Contains(settings, "pinned") {
			t.Skip()
		}
		set := Set(text, "pinned", "true")
		if settings, _, ok := Cut(set); !ok || !strings.HasPrefix(settings, "pinned: true") {
			t.Fatalf("Set(%q) = %q", text, set)
		}
		if back := Set(set, "pinned", ""); back != text {
			t.Fatalf("Set(%q) and back = %q", text, back)
		}
	})
}
