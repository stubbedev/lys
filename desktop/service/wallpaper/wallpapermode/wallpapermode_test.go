package wallpapermode

import (
	"encoding"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func TestEveryModeIsReadByItsWord(t *testing.T) {
	var fit FitMode
	var order CyclingMode
	for _, tc := range []struct {
		mode  encoding.TextUnmarshaler
		words []string
		read  func() string
	}{
		{&fit, fit.Values(), func() string { return string(fit) }},
		{&order, order.Values(), func() string { return string(order) }},
	} {
		for _, word := range tc.words {
			if err := tc.mode.UnmarshalText([]byte(word)); err != nil || tc.read() != word {
				t.Errorf("%q was read as %q, %v", word, tc.read(), err)
			}
		}
	}
}

func TestAWordOfNoModeIsRefusedAndKeepsTheMode(t *testing.T) {
	fit, order := FitCenter, CyclingShuffle
	for _, tc := range []struct {
		mode      encoding.TextUnmarshaler
		word, why string
	}{
		{&fit, "tile", `the fit mode "tile" is not one of fill, fit, center, stretch`},
		{&fit, "Fill", `the fit mode "Fill" is not one of fill, fit, center, stretch`},
		{&fit, "", `the fit mode "" is not one of fill, fit, center, stretch`},
		{&order, "random", `the cycling order "random" is not one of sequential, shuffle`},
	} {
		if err := tc.mode.UnmarshalText([]byte(tc.word)); err == nil || err.Error() != tc.why {
			t.Errorf("%q was refused with %v, want %s", tc.word, err, tc.why)
		}
	}
	if fit != FitCenter || order != CyclingShuffle {
		t.Errorf("a refused word left %s and %s", fit, order)
	}
}
