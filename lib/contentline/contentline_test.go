package contentline

import (
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestUnfoldingJoinsFoldsAndSoftBreaks(t *testing.T) {
	for _, c := range []struct {
		name, data   string
		want, quoted []string
	}{
		{"nothing", "", nil, nil},
		{"empty lines", "\r\nA:1\r\n\r\nB:2\n\n", []string{"A:1", "B:2"}, []string{"", "A:1", "", "B:2", ""}},
		{"folds by a space and a tab", "A:1\r\n 2\n\t 3\nB:4", []string{"A:12 3", "B:4"}, []string{"A:12 3", "B:4"}},
		{"a fold with nothing before it", " A:1\n 2", []string{" A:12"}, []string{" A:12"}},
		{"a fold after an empty line", "A:1\n\n 2", []string{"A:12"}, []string{"A:1", "2"}},
		{"an equals sign that is no soft break", "A:x=\nB:2", []string{"A:x=", "B:2"}, []string{"A:x=", "B:2"}},
		{"base64 padding", "PHOTO;ENCODING=b:QQ=\nB:2", []string{"PHOTO;ENCODING=b:QQ=", "B:2"}, []string{"PHOTO;ENCODING=b:QQ=", "B:2"}},
		{"soft breaks", "N;ENCODING=QUOTED-PRINTABLE:a=\r\n b=\r\nc\r\nB:2", []string{"N;ENCODING=QUOTED-PRINTABLE:a=b=", "c", "B:2"}, []string{"N;ENCODING=QUOTED-PRINTABLE:a bc", "B:2"}},
		{"a line that is but a soft break", "N;encoding=quoted-printable:a=\n=\nb", []string{"N;encoding=quoted-printable:a=", "=", "b"}, []string{"N;encoding=quoted-printable:ab"}},
		{"a soft break before an empty line", "N;quoted-printable:a==\n\nb\nB:2", []string{"N;quoted-printable:a==", "b", "B:2"}, []string{"N;quoted-printable:ab", "B:2"}},
		{"a soft break at the end", "N;QUOTED-PRINTABLE:a=", []string{"N;QUOTED-PRINTABLE:a="}, []string{"N;QUOTED-PRINTABLE:a="}},
		{"an encoding folded in two", "N;QUOTED-PRIN\n TABLE:a=\nb", []string{"N;QUOTED-PRINTABLE:a=", "b"}, []string{"N;QUOTED-PRINTABLE:ab"}},
		{"an encoding named past the head", "N:QUOTED-PRINTABLE=\nB:2", []string{"N:QUOTED-PRINTABLE=", "B:2"}, []string{"N:QUOTED-PRINTABLE=", "B:2"}},
	} {
		if got := Unfold(c.data); !slices.Equal(got, c.want) {
			t.Errorf("%s: Unfold gives %q, want %q", c.name, got, c.want)
		}
		if got := UnfoldQuoted(c.data); !slices.Equal(got, c.quoted) {
			t.Errorf("%s: UnfoldQuoted gives %q, want %q", c.name, got, c.quoted)
		}
	}
}

func TestUnfoldingCopiesALongLineAFixedNumberOfTimes(t *testing.T) {
	const copies = 16
	for _, c := range []struct {
		name, head, sep string
		unfold          func(string) []string
	}{
		{"Unfold, folds", "PHOTO:", "\r\n ", Unfold},
		{"UnfoldQuoted, folds", "PHOTO:", "\r\n ", UnfoldQuoted},
		{"UnfoldQuoted, soft breaks", "N;QUOTED-PRINTABLE:", "=\r\n", UnfoldQuoted},
	} {
		for _, pieces := range []int{500, 2000} {
			data := c.head + strings.Repeat(strings.Repeat("A", 74)+c.sep, pieces)
			var lines []string
			got := testbuild.Allocated(func() { lines = c.unfold(data) }).Bytes
			if len(lines) != 1 || got > uint64(copies*len(data)) {
				t.Errorf("%s: %d pieces of %d bytes are %d lines and took %d bytes", c.name, pieces, len(data), len(lines), got)
			}
		}
	}
}

func TestParseLineReadsNameParametersAndValue(t *testing.T) {
	for _, c := range []struct {
		line string
		want Line
	}{
		{"FN:Ada", Line{Name: "FN", Value: "Ada"}},
		{"FN:", Line{Name: "FN"}},
		{`tel;type="voice,work:1";PREF=1:+45 1234`, Line{"TEL", map[string]string{"TYPE": "voice,work:1", "PREF": "1"}, "+45 1234"}},
		{"TEL;WORK;VOICE:+45", Line{"TEL", map[string]string{"TYPE": "WORK,VOICE"}, "+45"}},
		{"item1.EMAIL;X=:a@x", Line{"EMAIL", map[string]string{"X": ""}, "a@x"}},
		{"URL:https://x/?a=b;c", Line{Name: "URL", Value: "https://x/?a=b;c"}},
	} {
		if got, err := ParseLine(c.line); err != nil || got.Name != c.want.Name || got.Value != c.want.Value || !maps.Equal(got.Params, c.want.Params) {
			t.Errorf("%q: %+v, %v; want %+v", c.line, got, err, c.want)
		}
	}
	for _, bad := range []string{"", ":x", "NOVALUE", "X;=y:z", `X;Y="z:w`, `X;Y="z"w:v`, "X;Y=z", "X;Y"} {
		if got, err := ParseLine(bad); !errors.Is(err, ErrMalformed) || !strings.Contains(err.Error(), strconv.Quote(bad)) {
			t.Errorf("%q: %+v, %v; want ErrMalformed", bad, got, err)
		}
	}
}

func TestParseSkipsWhatIsNoContentLine(t *testing.T) {
	root, err := Parse([]byte("BEGIN:VCARD\n\nno line\nX;=y:z\nFN:Ada\nEND:VCARD\n"))
	if err != nil || len(root.Kids) != 1 || len(root.Kids[0].Lines) != 1 || root.Kids[0].Text("FN") != "Ada" {
		t.Errorf("%+v, %v; want a card with a name alone", root, err)
	}
}

func TestTextUndoesTheEscapes(t *testing.T) {
	for in, want := range map[string]string{`a\, b\; c\nd\Ne\\f`: "a, b; c\nd\ne\\f", `https\://x`: "https://x", `\\n`: `\n`, `end\`: `end\`} {
		if got := Text(in); got != want {
			t.Errorf("%q is %q, want %q", in, got, want)
		}
	}
}
