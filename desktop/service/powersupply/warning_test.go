package powersupply

import (
	"testing"

	"github.com/stubbedev/lys/lib/upower"
)

func TestTheWarningIsTheLevelUPowerPublished(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		level upower.WarningLevel
		want  WarningLevel
	}{
		{"low", upower.WarningLow, WarningLow},
		{"critical", upower.WarningCritical, WarningCritical},
		{"action", upower.WarningAction, WarningAction},
		{"on battery above every threshold", upower.WarningDischarging, WarningNone},
		{"none", upower.WarningNone, WarningNone},
		{"unknown", upower.WarningUnknown, WarningNone},
	} {
		if got := Warning(tc.level); got != tc.want {
			t.Errorf("%s: Warning(%v) = %v, want %v", tc.name, tc.level, got, tc.want)
		}
	}
}

func TestSeveralBatteriesWarnAtTheirEmptiest(t *testing.T) {
	t.Parallel()
	if got := Warning(upower.WarningNone, upower.WarningCritical, upower.WarningLow); got != WarningCritical {
		t.Errorf("a full battery beside a critical one warns %v, want %v", got, WarningCritical)
	}
	if got := Warning(upower.WarningDischarging, upower.WarningNone); got != WarningNone {
		t.Errorf("two batteries above every threshold warn %v, want %v", got, WarningNone)
	}
	if got := Warning(); got != WarningNone {
		t.Errorf("no battery warns %v, want %v", got, WarningNone)
	}
}
