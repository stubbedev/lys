package richtext

import (
	"strings"
	"testing"
)

// marks writes d with what came in {+ +} and what went in [- -], a line for each
// block after its kind.
func marks(d Doc) string {
	var out strings.Builder
	for _, b := range d.all() {
		for _, s := range b.Spans {
			switch s.Style.Change {
			case Added:
				out.WriteString("{+" + s.Text + "+}")
			case Removed:
				out.WriteString("[-" + s.Text + "-]")
			default:
				out.WriteString(s.Text)
			}
		}
		out.WriteByte('\n')
	}
	return out.String()
}

func TestCompare(t *testing.T) {
	for name, tt := range map[string]struct{ was, now, want string }{
		"nothing":               {"# A\n\ntext\n", "# A\n\ntext\n", "A\ntext\n"},
		"a word":                {"It leaves at nine today.\n", "It leaves at ten today.\n", "It leaves at [-nine-]{+ten+} today.\n"},
		"a block more":          {"One\n", "One\n\nTwo\n", "One\n{+Two+}\n"},
		"a block less":          {"One\n\nTwo\n", "Two\n", "[-One-]\nTwo\n"},
		"another text":          {"One two three\n", "Four five six\n", "[-One two three-]\n{+Four five six+}\n"},
		"another kind":          {"A big plan\n", "# A big plan\n", "[-A big plan-]\n{+A big plan+}\n"},
		"a todo that is done":   {"- [ ] Buy it\n", "- [x] Buy it\n", "[-Buy it-]\n{+Buy it+}\n"},
		"bold where it was not": {"A big plan\n", "A **big** plan\n", "[-A big plan-]\n{+A +}{+big+}{+ plan+}\n"},
		"a cell":                {"| a | b |\n|---|---|\n| one | two |\n", "| a | b |\n|---|---|\n| one | ten |\n", "a\tb\none\t[-two-]{+ten+}\n"},
	} {
		t.Run(name, func(t *testing.T) {
			got := Compare(ReadMarkdown(tt.was), ReadMarkdown(tt.now))
			if marks(got) != tt.want {
				t.Errorf("it shows\n%s\nwant\n%s", marks(got), tt.want)
			}
			at, changed := got.FirstChange()
			if first := strings.IndexAny(tt.want, "[{"); changed != (first >= 0) || changed && got.Offset(at) != first {
				t.Errorf("the first change is at %+v, %v", at, changed)
			}
		})
	}
}

func TestComparedTextHasTheMarksOfTheNewOne(t *testing.T) {
	now := ReadMarkdown("Bring the **red** [tent](https://example.org)\n")
	got := Compare(ReadMarkdown("Bring the **blue** [tent](https://example.org)\n"), now)
	if b := got.Block(0); len(b.Spans) != 5 || b.Spans[1].Style.Marks != Bold || b.Spans[2].Style.Marks != Bold || b.Spans[4].Style.Link.IsZero() {
		t.Errorf("it shows %+v", b.Spans)
	}
}
