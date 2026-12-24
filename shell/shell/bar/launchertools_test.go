package bar

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/colorformat"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xdg"
)

func TestTheLauncherMeasuresColorsAgainstThePalettesBackground(t *testing.T) {
	bg := themeBackground(&barStyle{palette: &styling.Palette{Bg: render.RGB(0x1e, 0x1e, 0x2e)}})
	if bg == nil {
		t.Fatal("a style offers no background")
	}
	if got, ok := bg(); !ok || got != (colorformat.RGB{R: 0x1e, G: 0x1e, B: 0x2e}) {
		t.Errorf("background %+v, %t", got, ok)
	}
	if themeBackground(nil) != nil || themeBackground(&barStyle{}) != nil {
		t.Error("no palette offered a background")
	}
}

func TestTheCalculatorHistoryNeedsAStateDirectory(t *testing.T) {
	if h := newCalculations(func(string) string { return "" }, time.Now); h != nil {
		t.Errorf("no state directory kept %T", h)
	}
	dir := t.TempDir()
	env := func(name string) string {
		if name == xdg.StateHomeEnv {
			return dir
		}
		return ""
	}
	if h := newCalculations(env, time.Now); h == nil {
		t.Error("a state directory kept no history")
	}
}

func TestTheLauncherReadsTheWorldClocksZonesFromItsFormat(t *testing.T) {
	zones := worldClockZones("NYC {{ tz('America/New_York', '%H:%M') }} {{ tz('Local', '%H') }} {{ tz('Asia/Tokyo', '%H') }}", time.Now())
	if len(zones) != 2 || zones[0].String() != "America/New_York" || zones[1].String() != "Asia/Tokyo" {
		t.Errorf("zones %v", zones)
	}
	if zones := worldClockZones("{{ tz('Nope/Zone', '%H') }}", time.Now()); len(zones) != 0 {
		t.Errorf("a format that does not render names %v", zones)
	}
}
