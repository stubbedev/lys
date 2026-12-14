package contentline

import (
	"errors"
	"slices"
	"testing"
)

func TestUnfoldJoinsContinuedLinesAndDropsEmptyOnes(t *testing.T) {
	got := Unfold("BEGIN:VCARD\r\nFN:Ada\r\n  Lovelace\r\n\r\nNOTE:a\n\tb\nEND:VCARD")
	if want := []string{"BEGIN:VCARD", "FN:Ada Lovelace", "NOTE:ab", "END:VCARD"}; !slices.Equal(got, want) {
		t.Fatalf("%q, want %q", got, want)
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
