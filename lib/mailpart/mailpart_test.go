package mailpart

import (
	"errors"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/mailheader"
	"github.com/stubbedev/lys/lib/mediatype"
)

type read struct {
	header, body string
	err          error
}

func parts(body, boundary string) []read {
	var out []read
	for p, err := range Split([]byte(body), boundary) {
		out = append(out, read{header: p.Header.Fields.Get("X-A/B") + p.Header.Fields.Get("Content-Type"), body: string(p.Body), err: err})
	}
	return out
}

func TestSplitReadsEveryPartWithItsRFC5322Header(t *testing.T) {
	body := "preamble\r\n--b\r\nX-A/B: y\r\n\r\none\r\n--b \t\r\nContent-Type: text/html\r\n\r\n<p>two</p>\n--bx not a delimiter\n--b--\r\nepilogue\r\n--b\r\n\r\nnot a part"
	got := parts(body, "b")
	want := []read{{header: "y", body: "one"}, {header: mediatype.HTML, body: "<p>two</p>\n--bx not a delimiter"}}
	if len(got) != len(want) {
		t.Fatalf("parts %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("part %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestSplitYieldsACutPartWithErrCut(t *testing.T) {
	got := parts("--b\r\n\r\nfirst\r\n--b\r\n\r\nsecond, cut", "b")
	if len(got) != 2 || got[0].body != "first" || got[0].err != nil || got[1].body != "second, cut" || !errors.Is(got[1].err, ErrCut) {
		t.Errorf("parts %+v, want first and the cut second", got)
	}
}

func TestSplitYieldsNothingWithoutADelimiter(t *testing.T) {
	for _, body := range []string{"", "no delimiter", "--bx\r\n\r\nx", "--b--\r\n"} {
		if got := parts(body, "b"); len(got) != 0 {
			t.Errorf("parts of %q = %+v, want none", body, got)
		}
	}
}

func TestSplitRefusesAPartHeaderPastMax(t *testing.T) {
	body := "--b\r\n\r\nfirst\r\n--b\r\nX: " + strings.Repeat("a", mailheader.Max) + "\r\n\r\nx\r\n--b--"
	got := parts(body, "b")
	if len(got) != 2 || got[0].body != "first" || !errors.Is(got[1].err, mailheader.ErrTooLarge) {
		t.Errorf("parts %+v, want first and then ErrTooLarge", got)
	}
}

func TestSplitStopsWhenTheCallerDoes(t *testing.T) {
	n := 0
	for range Split([]byte("--b\r\n\r\n1\r\n--b\r\n\r\n2\r\n--b--"), "b") {
		n++
		break
	}
	if n != 1 {
		t.Errorf("%d parts after a break, want 1", n)
	}
}
