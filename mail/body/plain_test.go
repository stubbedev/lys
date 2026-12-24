package body

import (
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"github.com/stubbedev/lys/lib/urischeme"
)

func TestPlainTextIsReadAsTheBlocksItIsMadeOf(t *testing.T) {
	prose := func(quotes int, lines ...string) textBlock { return textBlock{quotes: quotes, lines: lines} }
	fixed := func(quotes int, lines ...string) textBlock {
		return textBlock{quotes: quotes, kind: fixedLine, lines: lines}
	}
	signature := func(quotes int, lines ...string) textBlock {
		return textBlock{quotes: quotes, kind: signatureLine, lines: lines}
	}
	for name, c := range map[string]struct {
		text string
		want []textBlock
	}{
		"paragraphs":                  {"one\ntwo\n\n\nthree\n\n", []textBlock{prose(0, "one", "two", "", ""), prose(0, "three")}},
		"quotes":                      {"Yes.\n> one\n>> two\n> > three\n>four\n", []textBlock{prose(0, "Yes."), prose(1, "one"), prose(2, "two", "three"), prose(1, "four")}},
		"a sign that is no quote":     {" >x\na > b\n", []textBlock{prose(0, " >x", "a > b")}},
		"quotes past counting":        {strings.Repeat(">", maxQuotes+2) + " x", []textBlock{prose(maxQuotes, ">> x")}},
		"a signature":                 {"Bye\n\n-- \nAda\n+45 12", []textBlock{prose(0, "Bye", ""), signature(0, "-- ", "Ada", "+45 12")}},
		"a signature without a space": {"Bye\n--\nAda", []textBlock{prose(0, "Bye"), signature(0, "--", "Ada")}},
		"two dashes early on":         {"one\n--\n" + strings.Repeat("x\n", maxSignature), []textBlock{prose(0, append([]string{"one", "--"}, slices.Repeat([]string{"x"}, maxSignature)...)...)}},
		"a quoted signature":          {"> Bye\n> -- \n> Ada\nmine", []textBlock{prose(1, "Bye"), signature(1, "-- ", "Ada"), prose(0, "mine")}},
		"a drawing":                   {"See:\n\n┌──┐\n└──┘\n\nend", []textBlock{prose(0, "See:", ""), fixed(0, "┌──┐", "└──┘", ""), prose(0, "end")}},
		"columns":                     {"Name    Sum\nBo      12", []textBlock{fixed(0, "Name    Sum", "Bo      12")}},
		"bars":                        {"| a | b |\n| c | d |", []textBlock{fixed(0, "| a | b |", "| c | d |")}},
		"two spaces behind a stop":    {"It is so.  We go.\nIt is so.  We go.", []textBlock{prose(0, "It is so.  We go.", "It is so.  We go.")}},
		"an indent":                   {"    one\n    two", []textBlock{prose(0, "    one", "    two")}},
		"a diff": {
			"Fix it.\n\n--- a/x\n+++ b/x\n@@ -1 +1 @@\n-a\n+b\n\n more\n-- \n2.1",
			[]textBlock{prose(0, "Fix it.", ""), fixed(0, "--- a/x", "+++ b/x", "@@ -1 +1 @@", "-a", "+b", ""), fixed(0, " more"), signature(0, "-- ", "2.1")},
		},
		"nothing": {"", []textBlock{prose(0, "")}},
	} {
		got := textBlocks(c.text)
		if !slices.EqualFunc(got, c.want, func(a, b textBlock) bool {
			return a.quotes == b.quotes && a.kind == b.kind && slices.Equal(a.lines, b.lines)
		}) {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}

func TestALongTextIsManyBlocks(t *testing.T) {
	const lines = 1000
	got := textBlocks(strings.Repeat("a line of a log\n", lines))
	n := 0
	for _, b := range got {
		if len(b.lines) > blockLines {
			t.Fatalf("a block of %d lines", len(b.lines))
		}
		n += len(b.lines)
	}
	if n != lines {
		t.Errorf("%d lines, want %d", n, lines)
	}
}

func TestFlowedTextIsJoinedAsItsSenderWroteIt(t *testing.T) {
	for name, c := range map[string]struct {
		text  string
		delSp bool
		want  string
	}{
		"a paragraph":             {"one \r\ntwo \r\nthree\r\nfour\r\n", false, "one two three\nfour\n"},
		"a word cut in two":       {"https://x.example/a \r\nb c\r\n", true, "https://x.example/ab c\n"},
		"stuffed lines":           {" From here\r\n  two\r\n >no quote\r\n", false, "From here\n two\n >no quote\n"},
		"a quote":                 {"> one \r\n> two\r\n>> deeper \r\n> back\r\n", false, "> one two\n>> deeper \n> back\n"},
		"a quote begins":          {"one \r\n> two\r\n", false, "one \n> two\n"},
		"a signature":             {"Bye \r\n-- \r\nAda\r\n", false, "Bye \n-- \nAda\n"},
		"an empty quoted line":    {"> one\r\n>\r\n> two\r\n", false, "> one\n>\n> two\n"},
		"cut in the middle of it": {"one \r\ntwo ", false, "one two "},
		"nothing":                 {"", false, ""},
	} {
		if got := unflowed(c.text, c.delSp); got != strings.ReplaceAll(c.want, "\n", "\r\n") {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestAddressesInTextAreLinks(t *testing.T) {
	for text, want := range map[string][]string{
		"see https://x.example/a?b=1&c, and":       {"https://x.example/a?b=1&c", "https://x.example/a?b=1&c"},
		"(https://x.example/a_(b)).":               {"https://x.example/a_(b)", "https://x.example/a_(b)"},
		"<https://x.example/>...":                  {"https://x.example/", "https://x.example/"},
		"wait https://x.example/...":               {"https://x.example/", "https://x.example/"},
		"WWW.x.example/a!":                         {"WWW.x.example/a", "https://WWW.x.example/a"},
		"ask Ada.L+x@mail.x.example.":              {"Ada.L+x@mail.x.example", "mailto:Ada.L+x@mail.x.example"},
		"mailto:a@x.example?subject=x":             {"mailto:a@x.example?subject=x", "mailto:a@x.example?subject=x"},
		"http:// nothing, www. and a@b":            nil,
		"ftp://x.example javascript:alert(1) x.io": nil,
	} {
		var got []string
		var shown strings.Builder
		for _, n := range linkedText(text) {
			if n.Type == html.ElementNode {
				got = append(got, n.FirstChild.Data, n.Attr[0].Val)
				n = n.FirstChild
			}
			shown.WriteString(n.Data)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q links %q, want %q", text, got, want)
		}
		if shown.String() != text {
			t.Errorf("%q shows as %q", text, shown.String())
		}
	}
}

func TestHostileTextCostsWorkInProportion(t *testing.T) {
	for name, text := range map[string]string{
		"bars":     strings.Repeat("|", MaxText/2) + "\n" + strings.Repeat("|", MaxText/2),
		"brackets": urischeme.HTTP + strings.Repeat(")", MaxText),
		"quotes":   strings.Repeat(">", MaxText),
		"at signs": strings.Repeat("a@", MaxText/2),
	} {
		if page, err := TextPage([]byte(text)); err != nil || len(page) < len(text) {
			t.Errorf("%s: a page of %d bytes, %v", name, len(page), err)
		}
	}
}
