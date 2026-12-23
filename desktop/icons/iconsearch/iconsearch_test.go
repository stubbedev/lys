package iconsearch

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
)

func TestSearchRanksTheBestMatchFirst(t *testing.T) {
	icons := New([]string{symbolic.Volume, "tb-power", symbolic.Power, "ld-power-off-symbolic", "si-firefox"})
	got := icons.Search("ldpow")
	if len(got) != 2 || !slices.Contains(got, symbolic.Power) || !slices.Contains(got, "ld-power-off-symbolic") {
		t.Errorf("ldpow found %q, want the two ld-power icons", got)
	}
	if got := icons.Search("power"); len(got) != 3 || got[0] != "tb-power" {
		t.Errorf("power found %q, want the shortest exact match first among the three", got)
	}
	if got := icons.Search("zzq"); len(got) != 0 {
		t.Errorf("zzq found %q", got)
	}
}
