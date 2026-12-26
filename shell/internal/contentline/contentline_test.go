package contentline

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestUnfoldJoinsContinuedLinesAndDropsEmptyOnes(t *testing.T) {
	got := Unfold("BEGIN:VCARD\r\nFN:Ada\r\n  Lovelace\r\n\r\nNOTE:a\n\tb\nEND:VCARD")
	if want := []string{"BEGIN:VCARD", "FN:Ada Lovelace", "NOTE:ab", "END:VCARD"}; !slices.Equal(got, want) {
		t.Fatalf("%q, want %q", got, want)
	}
}

func TestUnfoldKeepsAFoldWithNothingBeforeIt(t *testing.T) {
	if got, want := Unfold(" A:1\n\n\n 2"), []string{" A:12"}; !slices.Equal(got, want) {
		t.Fatalf("%q, want %q", got, want)
	}
}

func TestUnfoldCopiesALongLineAFixedNumberOfTimes(t *testing.T) {
	const copies = 16
	for _, folds := range []int{500, 2000} {
		data := "PHOTO:" + strings.Repeat(strings.Repeat("A", 74)+"\r\n ", folds)
		if got := testbuild.Allocated(func() { Unfold(data) }).Bytes; got > uint64(copies*len(data)) {
			t.Errorf("%d folds: %d bytes allocated to unfold %d", folds, got, len(data))
		}
	}
}

func TestParseReadsNameParametersAndValue(t *testing.T) {
	p, err := Parse(`tel;type="voice,work";PREF=1:+45 1234`)
	if err != nil || p.Name != "TEL" || p.Param("TYPE") != "voice,work" || p.Param("PREF") != "1" || p.Value != "+45 1234" {
		t.Fatalf("%+v %v", p, err)
	}
	if p, err := Parse("TEL;WORK;VOICE:+45"); err != nil || p.Param("TYPE") != "VOICE" || p.Value != "+45" {
		t.Fatalf("vCard 2.1 bare parameters: %+v %v", p, err)
	}
	for _, bad := range []string{":x", "NOVALUE", "X;=y:z", `X;Y="z:w`, "X;Y=z", "X;Y"} {
		if _, err := Parse(bad); !errors.Is(err, ErrMalformed) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestTextUndoesTheEscapes(t *testing.T) {
	if got := Text(`a\, b\; c\nd\\e`); got != "a, b; c\nd\\e" {
		t.Fatalf("%q", got)
	}
}
