package charset

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"testing/iotest"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

func TestLookupKnowsTheLabelsOfMail(t *testing.T) {
	for _, c := range []struct{ label, in, want string }{
		{"utf-8", "bl\xc3\xa5", "blå"},
		{"UTF8", "bl\xc3\xa5", "blå"},
		{"iso-8859-1", "bl\xe5 \x80", "blå €"},
		{"8859_1", "bl\xe5", "blå"},
		{"ISO8859-15", "\xa4", "€"},
		{`"latin-1"`, "bl\xe5", "blå"},
		{"cp1252", "\x93", "“"},
		{"win-1251", "\xc4\xe0", "Да"},
		{"cp850", "Bl\x86b\x91rgr\x9bd", "Blåbærgrød"},
		{"ibm437", "\x82", "é"},
		{"cp865", "\x9b", "ø"},
		{"cp932", "\x93\xfa\x96\x7b", "日本"},
		{"ms936", "\xd6\xd0", "中"},
		{"cp949", "\xc7\xd1", "한"},
		{"windows-950", "\xa4\xa4", "中"},
		{"cp50221", "\x1b$BF|\x1b(B", "日"},
		{"hz-gb-2312", "a~{VPND~}b", "a中文b"},
		{"iso-2022-kr", "\x1b$)Ca\x0eGQ\x0fb\n", "a한b\n"},
		{"iso-2022-kr", "\x1b$)C\x0eGQ\nab", "한\nab"},
		{"utf-7", "Hi +Jjo-! 1+-1", "Hi ☺! 1+1"},
		{"unicode-1-1-utf-7", "A+ImIDkQ.", "A≢Α."},
		{"utf-7", "+2D3eAA-", "😀"},
		{"utf-7", "\xe5+Jj", "\ufffd"},
		{"iso-10646-ucs-2", "\x00a\x26\x3a", "a☺"},
		{"utf-32", "\x00\x01\xf6\x00", "😀"},
		{"utf-32le", "\x00\xf6\x01\x00", "😀"},
	} {
		set, ok := Lookup(c.label)
		if !ok {
			t.Errorf("%s is unknown", c.label)
			continue
		}
		if got, err := set.NewDecoder().String(c.in); err != nil || got != c.want {
			t.Errorf("%q in %s reads as %q, %v, want %q", c.in, c.label, got, err, c.want)
		}
	}
	for _, label := range []string{"", "us-ascii", "ANSI_X3.4-1968", "x-user-defined", "unknown-8bit", "ansi", "x-no-such", "iso-2022-cn", "cp99999", "iso-8859-99"} {
		if set, ok := Lookup(label); ok {
			t.Errorf("%q is %v, want none", label, set)
		}
	}
}

func TestAShiftedCharsetReadsTheSameInPieces(t *testing.T) {
	for label, in := range map[string]string{
		"utf-7":       strings.Repeat("Hi +Jjo- 1+-1 +2D3eAA-", 500),
		"iso-2022-kr": "\x1b$)C" + strings.Repeat("a\x0eGQ\x0fb\n", 1500),
	} {
		set, _ := Lookup(label)
		whole, err := set.NewDecoder().String(in)
		if err != nil {
			t.Fatal(err)
		}
		pieces, err := io.ReadAll(set.NewDecoder().Reader(iotest.OneByteReader(strings.NewReader(in))))
		if err != nil || string(pieces) != whole {
			t.Errorf("%s in pieces reads as %.60q, %v, want %.60q", label, pieces, err, whole)
		}
	}
}

func TestDecodeTakesTheCharsetTheBytesShow(t *testing.T) {
	const western = "Bl\xe5b\xe6rgr\xf8d \x96 \x93quoted\x94 \x805"
	const read = "Blåbærgrød – “quoted” €5"
	cyrillic := func([]byte) Charset { return charmap.Windows1251 }
	for name, c := range map[string]struct {
		label, in string
		guess     Guess
		want      string
	}{
		"no label, western":               {"", western, Western, read},
		"us-ascii, western":               {"us-ascii", western, Western, read},
		"a false utf-8":                   {"utf-8", western, Western, read},
		"two bad letters in a row":        {"utf-8", "\xe5\xe6", Western, "åæ"},
		"no label, UTF-8":                 {"", read, Western, read},
		"UTF-8 called iso-8859-1":         {"iso-8859-1", read, Western, read},
		"UTF-8 the guess would misread":   {"", "Да", cyrillic, "Да"},
		"the guess":                       {"", "\xc4\xe0", cyrillic, "Да"},
		"the guess after a false utf-8":   {"utf-8", "\xc4\xe0", cyrillic, "Да"},
		"the label before the guess":      {"iso-8859-1", "\xc4\xe0", cyrillic, "Äà"},
		"UTF-8 cut inside a character":    {"utf-8", "gr\xc3\xb8d \xc3", Western, "grød \ufffd"},
		"UTF-8 with a stray byte":         {"", "gr\xc3\xb8d bl\xc3\xa5 \xff", Western, "grød blå \ufffd"},
		"a mark over UTF-8":               {"iso-8859-1", "\xef\xbb\xbfa", Western, "a"},
		"a mark over UTF-16":              {"utf-8", "\xff\xfea\x00", Western, "a"},
		"a mark in the charset it is in":  {"utf-16be", "\xfe\xff\x00a", Western, "a"},
		"Shift JIS that is UTF-8 as well": {"shift_jis", "\xc3\xb6", Western, "ﾃｶ"},
		"nothing":                         {"utf-8", "", Western, ""},
	} {
		if got := string(Decode(c.label, []byte(c.in), c.guess)); got != c.want {
			t.Errorf("%s: %q as %q reads as %q, want %q", name, c.in, c.label, got, c.want)
		}
	}
}

func TestNewReaderFailsWhereItsInputDoes(t *testing.T) {
	if _, err := NewReader("utf-8", iotest.ErrReader(io.ErrUnexpectedEOF)); err == nil {
		t.Error("a broken input reads")
	}
}

func FuzzDecode(f *testing.F) {
	for _, label := range []string{"", "utf-7", "iso-2022-kr", "utf-16", "utf-32", "hz", "gbk"} {
		f.Add(label, []byte("a+Jjo-\x0eGQ\x0f~{VP~}\xff\xfe\xe5"))
	}
	f.Fuzz(func(t *testing.T, label string, b []byte) {
		in := bytes.Clone(b)
		if got := Decode(label, b, Western); !utf8.Valid(got) {
			t.Errorf("%q in %q reads as %q, not UTF-8", b, label, got)
		}
		if !bytes.Equal(in, b) {
			t.Error("the text decoded was written to")
		}
	})
}
