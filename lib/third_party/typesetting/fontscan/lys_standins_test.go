package fontscan

import (
	"slices"
	"testing"
)

func TestStandInsAreOfTheSameMetricsAndNotOnlyTheSameClass(t *testing.T) {
	for _, tc := range []struct {
		family    string
		some      []string
		generic   string
		noStandIn bool
	}{
		{family: "Helvetica", some: []string{"nimbussans", "arial", "liberationsans", "arimo"}, generic: SansSerif},
		{family: "Arial", some: []string{"liberationsans", "arimo", "helvetica"}, generic: SansSerif},
		{family: "Calibri", some: []string{"carlito"}, generic: SansSerif},
		{family: "Cambria", some: []string{"caladea"}, generic: Serif},
		{family: "Times New Roman", some: []string{"liberationserif", "tinos"}, generic: Serif},
		{family: "Courier New", some: []string{"liberationmono", "cousine"}, generic: Monospace},
		{family: "Palatino", some: []string{"p052"}, generic: Serif},
		{family: Cursive, some: []string{"z003", "comicsansms"}},
		{family: Fantasy, some: []string{"impact"}},
		{family: "Verdana", generic: SansSerif, noStandIn: true},
		{family: "Consolas", generic: Monospace, noStandIn: true},
		{family: "Comic Sans MS", noStandIn: true},
		{family: "No Such Family", noStandIn: true},
	} {
		got, generic := StandIns(tc.family)
		if generic != tc.generic {
			t.Errorf("%s is filed under %q, want %q", tc.family, generic, tc.generic)
		}
		for _, want := range tc.some {
			if !slices.Contains(got, want) {
				t.Errorf("%s has the stand-ins %q, without %s", tc.family, got, want)
			}
		}
		if tc.noStandIn && len(got) > 0 {
			t.Errorf("%s has the stand-ins %q, want none", tc.family, got)
		}
		if slices.ContainsFunc(got, isGenericKeyword) || slices.Contains(got, "dejavusans") {
			t.Errorf("%s has a stand-in that is only of its class: %q", tc.family, got)
		}
	}
}
