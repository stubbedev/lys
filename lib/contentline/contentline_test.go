package contentline

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestUnfoldingJoinsFoldsAndSoftBreaks(t *testing.T) {
	for _, c := range []struct {
		name, data string
		want       []string
	}{
		{"nothing", "", nil},
		{"empty lines", "\r\nA:1\r\n\r\nB:2\n\n", []string{"A:1", "B:2"}},
		{"folds by a space and a tab", "A:1\r\n 2\n\t 3\nB:4", []string{"A:12 3", "B:4"}},
		{"a fold with nothing before it", " A:1\n 2", []string{" A:12"}},
		{"a fold after an empty line", "A:1\n\n 2", []string{"A:12"}},
		{"an equals sign that is no soft break", "A:x=\nB:2", []string{"A:x=", "B:2"}},
		{"base64 padding", "PHOTO;ENCODING=b:QQ=\nB:2", []string{"PHOTO;ENCODING=b:QQ=", "B:2"}},
		{"soft breaks", "N;ENCODING=QUOTED-PRINTABLE:a=\r\n b=\r\nc\r\nB:2", []string{"N;ENCODING=QUOTED-PRINTABLE:a bc", "B:2"}},
		{"a line that is but a soft break", "N;encoding=quoted-printable:a=\n=\nb", []string{"N;encoding=quoted-printable:ab"}},
		{"a soft break before an empty line", "N;quoted-printable:a==\n\nb\nB:2", []string{"N;quoted-printable:ab", "B:2"}},
		{"a soft break at the end", "N;QUOTED-PRINTABLE:a=", []string{"N;QUOTED-PRINTABLE:a="}},
		{"an encoding folded in two", "N;QUOTED-PRIN\n TABLE:a=\nb", []string{"N;QUOTED-PRINTABLE:ab"}},
		{"an encoding named past the head", "N:QUOTED-PRINTABLE=\nB:2", []string{"N:QUOTED-PRINTABLE=", "B:2"}},
	} {
		var got []string
		for _, l := range unfold(c.data) {
			got = append(got, l.text)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestUnfoldingCopiesALongLineAFixedNumberOfTimes(t *testing.T) {
	const copies = 16
	for _, c := range []struct{ name, head, sep string }{
		{"folds", "PHOTO:", "\r\n "},
		{"soft breaks", "N;QUOTED-PRINTABLE:", "=\r\n"},
	} {
		for _, pieces := range []int{500, 2000} {
			data := c.head + strings.Repeat(strings.Repeat("A", 74)+c.sep, pieces)
			var lines []unfolded
			got := testbuild.Allocated(func() { lines = unfold(data) }).Bytes
			if len(lines) != 1 || got > uint64(copies*len(data)) {
				t.Errorf("%s: %d pieces of %d bytes are %d lines and took %d bytes", c.name, pieces, len(data), len(lines), got)
			}
		}
	}
}

func TestParseLineReadsGroupNameParametersAndValue(t *testing.T) {
	for _, c := range []struct {
		line string
		want Line
	}{
		{"FN:Ada", Line{Name: "FN", Value: "Ada"}},
		{"FN:", Line{Name: "FN"}},
		{`tel;type="voice,work:1",b;PREF=1:+45 1234`, Line{Name: "TEL", Params: []Param{{"TYPE", []string{"voice,work:1", "b"}}, {"PREF", []string{"1"}}}, Value: "+45 1234"}},
		{"TEL;WORK;VOICE:+45", Line{Name: "TEL", Params: []Param{{"TYPE", []string{"WORK"}}, {"TYPE", []string{"VOICE"}}}, Value: "+45"}},
		{"N;QUOTED-PRINTABLE:=41", Line{Name: "N", Params: []Param{{"ENCODING", []string{"QUOTED-PRINTABLE"}}}, Value: "=41"}},
		{"item1.EMAIL;X=:a@x", Line{Group: "item1", Name: "EMAIL", Params: []Param{{"X", []string{""}}}, Value: "a@x"}},
		{"X;CN=a^nb^'c^^d^e^:v", Line{Name: "X", Params: []Param{{"CN", []string{"a\nb\"c^d^e^"}}}, Value: "v"}},
		{"URL:https://x/?a=b;c", Line{Name: "URL", Value: "https://x/?a=b;c"}},
	} {
		if got, err := ParseLine(c.line); err != nil || !got.Equal(c.want) {
			t.Errorf("%q: %+v, %v; want %+v", c.line, got, err, c.want)
		}
	}
	for _, bad := range []string{"", ":x", "NOVALUE", "X;=y:z", `X;Y="z:w`, `X;Y="z"w:v`, "X;Y=z", "X;Y", "a b:c", "é:x", "item 1.FN:x", "a.:x"} {
		if got, err := ParseLine(bad); !errors.Is(err, ErrMalformed) || !strings.Contains(err.Error(), strconv.Quote(bad)) {
			t.Errorf("%q: %+v, %v; want ErrMalformed", bad, got, err)
		}
	}
}

func TestAParametersValuesAreReadAndReplaced(t *testing.T) {
	l, err := ParseLine("TEL;TYPE=work,voice;X=1;TYPE=pref:+45")
	if err != nil {
		t.Fatal(err)
	}
	if got := l.Param("TYPE"); got != "work,voice,pref" {
		t.Errorf("TYPE is %q", got)
	}
	if got := l.Param("Y"); got != "" {
		t.Errorf("a parameter it has not is %q", got)
	}
	for want, got := range map[string]Line{
		"TEL;TYPE=home;X=1:+45\r\n":                     l.WithParam("TYPE", "home"),
		"TEL;X=1:+45\r\n":                               l.WithParam("TYPE"),
		"TEL;TYPE=work,voice;X=1;TYPE=pref;Y=2:+45\r\n": l.WithParam("Y", "2"),
	} {
		if text := string((&Component{Lines: []Line{got}}).Encode()); text != want {
			t.Errorf("%q, want %q", text, want)
		}
	}
	if l.Param("TYPE") != "work,voice,pref" {
		t.Error("the line it was made from changed")
	}
}

func TestParseTellsWhatIsWrongAndKeepsTheRest(t *testing.T) {
	for _, c := range []struct {
		name, data string
		want       []error
		written    string
	}{
		{"a whole file", "\ufeffBEGIN:VCARD\nFN:Ada\nEND:VCARD\n", nil, "BEGIN:VCARD\r\nFN:Ada\r\nEND:VCARD\r\n"},
		{"lines that are none", "BEGIN:VCARD\n\nno line\nX;=y:z\nFN:Ada\nEND:VCARD\n", []error{ErrMalformed, ErrMalformed}, "BEGIN:VCARD\r\nno line\r\nX;=y:z\r\nFN:Ada\r\nEND:VCARD\r\n"},
		{"cut short", "BEGIN:A\nBEGIN:B\nX:1\n", []error{ErrUnclosed, ErrUnclosed}, "BEGIN:A\r\nBEGIN:B\r\nX:1\r\nEND:B\r\nEND:A\r\n"},
		{"closed by the one around", "BEGIN:A\nBEGIN:B\nEND:A\n", []error{ErrUnclosed}, "BEGIN:A\r\nBEGIN:B\r\nEND:B\r\nEND:A\r\n"},
		{"an END of nothing", "BEGIN:A\nEND:B\nEND:A\n", []error{ErrStray}, "BEGIN:A\r\nEND:A\r\n"},
		{"a line outside", "X:1\n", []error{ErrStray}, "X:1\r\n"},
		{"a component without a name", "BEGIN:\n", []error{ErrMalformed}, "BEGIN:\r\n"},
	} {
		root, faults, err := Parse([]byte(c.data))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !slices.EqualFunc(faults, c.want, func(f Fault, want error) bool { return errors.Is(f.Err, want) }) {
			t.Errorf("%s: faults %v, want %v", c.name, faults, c.want)
		}
		if got := string(root.Encode()); got != c.written {
			t.Errorf("%s: written %q, want %q", c.name, got, c.written)
		}
	}
	if _, _, err := Parse([]byte(strings.Repeat("BEGIN:X\n", MaxDepth+1))); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a file nested past the bound: %v, want ErrTooLarge", err)
	}
}

func TestTextUndoesTheEscapes(t *testing.T) {
	for in, want := range map[string]string{`a\, b\; c\nd\Ne\\f`: "a, b; c\nd\ne\\f", `https\://x`: "https://x", `\\n`: `\n`, `end\`: `end\`} {
		if got := Text(in); got != want {
			t.Errorf("%q is %q, want %q", in, got, want)
		}
	}
}

func TestEscapeAndJoinAreUndoneByTextAndSplit(t *testing.T) {
	parts := []string{"a;b", `c\`, "", "d,e\nf"}
	for _, sep := range []byte{';', ','} {
		if got := Split(Join(parts, sep), sep); !slices.Equal(got, parts) {
			t.Errorf("%q split by %c, want %q", got, sep, parts)
		}
	}
	if got := Escape("a\r\nb\rc"); got != `a\nb\nc` {
		t.Errorf("line breaks are %q", got)
	}
}

func TestALineIsFoldedAt75OctetsBetweenCharacters(t *testing.T) {
	for _, value := range []string{strings.Repeat("a", 300), strings.Repeat("æ", 200), "x" + strings.Repeat("\U0001F600", 90), strings.Repeat("\xff", 200)} {
		c := &Component{Name: "X", Lines: []Line{{Name: "NOTE", Value: value}}}
		text := string(c.Encode())
		for line := range strings.Lines(text) {
			folded, ended := strings.CutSuffix(line, "\r\n")
			if !ended || len(folded) > foldedOctets || utf8.ValidString(value) && !utf8.ValidString(folded) {
				t.Errorf("%q is a line of %d octets", line, len(folded))
			}
		}
		if root, _, err := Parse([]byte(text)); err != nil || !reflect.DeepEqual(root.Kids[0], c) {
			t.Errorf("%q is not read as it was written: %v", value, err)
		}
	}
}

func TestALineBreakInAValueBeginsNoOtherLine(t *testing.T) {
	c := &Component{Name: "X", Lines: []Line{{Name: "URL", Params: []Param{{"P", []string{"a\nEND:X"}}}, Value: "https://x\r\nEND:X"}}}
	root, faults, err := Parse(c.Encode())
	if err != nil || len(faults) != 0 || len(root.Kids) != 1 || len(root.Kids[0].Lines) != 1 {
		t.Errorf("%+v %v %v", root, faults, err)
	}
}

func TestSetReplacesInPlaceAndSharesNothingWithAClone(t *testing.T) {
	line := func(name, value string) Line { return Line{Name: name, Value: value} }
	c := &Component{Name: "X", Lines: []Line{line("A", "1"), line("B", "1"), line("A", "2")}, Kids: []*Component{{Name: "K"}}}
	d := c.Clone()
	d.Set("A", line("A", "3"), line("A", "4"))
	d.Set("C", line("C", "1"))
	d.Set("B")
	d.Kids[0].Set("K", line("K", "1"))
	if got := string(d.Encode()); got != "BEGIN:X\r\nA:3\r\nA:4\r\nC:1\r\nBEGIN:K\r\nK:1\r\nEND:K\r\nEND:X\r\n" {
		t.Errorf("%q", got)
	}
	if got := string(c.Encode()); got != "BEGIN:X\r\nA:1\r\nB:1\r\nA:2\r\nBEGIN:K\r\nEND:K\r\nEND:X\r\n" {
		t.Errorf("what it was cloned from is %q", got)
	}
}

func TestSetTextChangesTheFirstLineAndKeepsItsParameters(t *testing.T) {
	c := &Component{Name: "X", Lines: []Line{{Name: "A", Value: `a\, b`, Params: []Param{{"P", []string{"1"}}}}, {Name: "A", Value: "2"}}}
	d := c.Clone()
	d.SetText("A", "a, b")
	d.SetText("B", "b;")
	if got := string(d.Encode()); got != "BEGIN:X\r\nA;P=1:a\\, b\r\nA:2\r\nB:b\\;\r\nEND:X\r\n" {
		t.Errorf("%q", got)
	}
	d.SetText("A", "c\nd")
	d.SetText("B", "")
	if got := string(d.Encode()); got != "BEGIN:X\r\nA;P=1:c\\nd\r\nA:2\r\nEND:X\r\n" {
		t.Errorf("%q", got)
	}
	d.SetText("A", "")
	if len(d.Lines) != 0 || c.Lines[0].Value != `a\, b` {
		t.Errorf("%+v, of %+v", d, c)
	}
}

func FuzzReadWriteRead(f *testing.F) {
	for _, seed := range []string{
		"BEGIN:VCALENDAR\r\nX-A;P=\"a:b\",c;Q=^n^':v\\, w\r\nBEGIN:VEVENT\r\nitem1.SUMMARY:x\r\n  y\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n",
		"BEGIN:VCARD\nN;QUOTED-PRINTABLE:a==\n\nb=\nEND:VCARD\nstray\nEND:X",
		"NOTE:" + strings.Repeat("é=", 80), "N;QUOTED-PRINTABLE:" + strings.Repeat("=", 200), "A:" + strings.Repeat("\r", 200) + "x",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		root, _, err := Parse(data)
		if err != nil {
			return
		}
		text := root.Encode()
		again, _, err := Parse(text)
		if err != nil || !reflect.DeepEqual(again, root) {
			t.Fatalf("%q is written %q, which reads as another tree: %v", data, text, err)
		}
	})
}

func TestWhatNobodyChangedIsWrittenAsItsFileHadIt(t *testing.T) {
	const file = "begin:A\nx;p=\"1\":folded\n  here \nbegin:B\nY:1\nend:B\nEND:a\n"
	root, _, err := ParseKept([]byte(file))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(root.Encode()); got != file {
		t.Errorf("untouched it is %q, want %q", got, file)
	}
	a := root.Kids[0]
	a.Set("Z", Line{Name: "Z", Value: "new"})
	a.Kids[0].SetValue("Y", "2")
	if got, want := string(root.Encode()), "begin:A\nx;p=\"1\":folded\n  here \nZ:new\nbegin:B\nY:2\nend:B\nEND:a\n"; got != want {
		t.Errorf("changed it is %q, want %q", got, want)
	}
	if root, _, err = Parse([]byte(file)); err != nil || strings.Contains(string(root.Encode()), "begin") {
		t.Errorf("Parse keeps how a file had it: %q, %v", root.Encode(), err)
	}
}

func TestSentEndsEachLineByCRLF(t *testing.T) {
	if got := string(Sent("A:1\nB:2\r\nC:3")); got != "A:1\r\nB:2\r\nC:3" {
		t.Errorf("%q", got)
	}
}
