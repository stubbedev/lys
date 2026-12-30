package styling

import (
	"math"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
)

func TestRoundingRadiusPx(t *testing.T) {
	for _, tc := range []struct {
		level config.RoundingLevel
		scale float64
		want  int
	}{
		{config.RoundingDefault, 1, ToolkitRadiusPx()},
		{config.RoundingDefault, 1.5, int(math.Round(float64(ToolkitRadiusPx()) * 1.5))},
		{config.RoundingNone, 1, 0},
		{config.RoundingSm, 1, 6},  // 0.375rem
		{config.RoundingMd, 1, 10}, // 0.625rem
		{config.RoundingLg, 1, 14}, // 0.875rem
		{config.RoundingFull, 1, 9999},
		{config.RoundingMd, 2, 20},         // scales with the bar
		{config.RoundingFull, 2, 9999},     // full never scales
		{config.RoundingLevel("xl"), 1, 0}, // invalid levels are sharp
	} {
		if got := RoundingRadiusPx(tc.level, tc.scale); got != tc.want {
			t.Errorf("RoundingRadiusPx(%q, %v) = %d, want %d", tc.level, tc.scale, got, tc.want)
		}
	}
}
