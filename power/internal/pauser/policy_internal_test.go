package pauser

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/power/internal/supply"
	"github.com/stubbedev/lys/power/pause"
)

func TestThePicksAreHeldOnBatteryUntilResumed(t *testing.T) {
	a, _ := pause.System("a.service")
	picks := []pause.Unit{a}
	for _, tc := range []struct {
		source  supply.Source
		resumed bool
		want    []pause.Unit
	}{
		{supply.OnBattery, false, picks},
		{supply.OnBattery, true, nil},
		{supply.OnAC, false, nil},
		{supply.NoBattery, false, nil},
	} {
		if got := (stored{Picks: picks, Resumed: tc.resumed}).held(tc.source); !slices.Equal(got, tc.want) {
			t.Errorf("held on %v, resumed %v = %v, want %v", tc.source, tc.resumed, got, tc.want)
		}
	}
}
