package contacts

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestUnfoldQuotedJoinsOnlyQuotedPrintableSoftBreaks(t *testing.T) {
	for _, c := range []struct {
		name, data string
		want       []string
	}{
		{"soft breaks", "N;encoding=quoted-printable:a=\n=\nb\nT:1", []string{"N;encoding=quoted-printable:ab", "T:1"}},
		{"a soft break at the end", "N;QUOTED-PRINTABLE:a=", []string{"N;QUOTED-PRINTABLE:a="}},
		{"base64 padding", "PHOTO;ENCODING=b:QQ=\nT:1", []string{"PHOTO;ENCODING=b:QQ=", "T:1"}},
	} {
		if got := unfoldQuoted(c.data); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestUnfoldQuotedCopiesALongLineAFixedNumberOfTimes(t *testing.T) {
	const copies = 16
	for _, breaks := range []int{500, 2000} {
		data := "NOTE;QUOTED-PRINTABLE:" + strings.Repeat(strings.Repeat("A", 74)+"=\r\n", breaks)
		if got := testbuild.Allocated(func() { unfoldQuoted(data) }).Bytes; got > uint64(copies*len(data)) {
			t.Errorf("%d soft breaks: %d bytes allocated to unfold %d", breaks, got, len(data))
		}
	}
}
