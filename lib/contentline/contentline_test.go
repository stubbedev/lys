package contentline

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestUnfoldedJoinsFoldsAndSoftBreaks(t *testing.T) {
	for _, c := range []struct {
		name, data string
		want       []string
	}{
		{"nothing", "", nil},
		{"plain lines, the empty one kept", "A:1\r\n\r\nB:2\n", []string{"A:1", "", "B:2"}},
		{"folds by a space and a tab", "A:1\r\n 2\n\t 3\nB:4", []string{"A:12 3", "B:4"}},
		{"a fold with nothing before it", " A:1\n 2", []string{" A:12"}},
		{"an equals sign that is no soft break", "A:x=\nB:2", []string{"A:x=", "B:2"}},
		{"soft breaks", "N;ENCODING=QUOTED-PRINTABLE:a=\r\n b=\r\nc\r\nB:2", []string{"N;ENCODING=QUOTED-PRINTABLE:a bc", "B:2"}},
		{"a soft break before an empty line", "N;quoted-printable:a==\n\nb\nB:2", []string{"N;quoted-printable:ab", "B:2"}},
		{"an encoding folded in two", "N;QUOTED-PRIN\n TABLE:a=\nb", []string{"N;QUOTED-PRINTABLE:ab"}},
		{"an encoding named past the head", "N:QUOTED-PRINTABLE=\nB:2", []string{"N:QUOTED-PRINTABLE=", "B:2"}},
	} {
		if got := unfolded([]byte(c.data)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestUnfoldedCopiesALongLineAFixedNumberOfTimes(t *testing.T) {
	const copies = 16
	for _, fold := range []string{"PHOTO:" + "\r\n ", "N;QUOTED-PRINTABLE:=\r\n"} {
		sep := "\r\n "
		if strings.Contains(fold, "=") {
			sep = "=\r\n"
		}
		for _, folds := range []int{500, 2000} {
			data := []byte(fold + strings.Repeat(strings.Repeat("A", 74)+sep, folds))
			if got := testbuild.Allocated(func() { unfolded(data) }).Bytes; got > uint64(copies*len(data)) {
				t.Errorf("%q in %d folds: %d bytes allocated to unfold %d", fold, folds, got, len(data))
			}
		}
	}
}
