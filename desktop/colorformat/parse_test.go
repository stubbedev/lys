package colorformat

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestParseReadsEachForm(t *testing.T) {
	for _, tc := range []struct {
		text string
		want RGB
		form config.ColorFormat
	}{
		{"#ff8800", RGB{255, 136, 0}, config.ColorFormatHex},
		{"#F80", RGB{255, 136, 0}, config.ColorFormatHex},
		{"rgb(255, 136, 0)", RGB{255, 136, 0}, config.ColorFormatRGB},
		{"RGB(255 136 0)", RGB{255, 136, 0}, config.ColorFormatRGB},
		{"oklch(62.80% 0.2577 29.23)", RGB{255, 0, 0}, config.ColorFormatOKLCH},
		{"oklch(0.628 0.2577 29.23deg)", RGB{255, 0, 0}, config.ColorFormatOKLCH},
	} {
		got, ok := Parse(tc.text)
		if !ok || got.Color != tc.want || got.Form != tc.form || !got.InGamut {
			t.Errorf("Parse(%q) = %+v, %t; want %s as %s", tc.text, got, ok, tc.want.Hex(), tc.form)
		}
	}
}

func TestParseRefusesWhatIsNotAColor(t *testing.T) {
	for _, text := range []string{
		"", "ff8800", "#ff88", "#ff88001", "#gg8800", "rgb(256, 0, 0)", "rgb(1, 2)", "rgb(1, 2, 3, 4)", "rgb 1 2 3",
		"rgb(-1, 0, 0)", "oklch(120% 0.1 30)", "oklch(50% -0.1 30)", "oklch(50% 0.1)", "oklch(a b c)", "hsl(0, 0%, 0%)",
	} {
		if got, ok := Parse(text); ok {
			t.Errorf("Parse(%q) = %+v, want no color", text, got)
		}
	}
}

func TestTextThatIsNoColorAllocatesNothing(t *testing.T) {
	for _, text := range []string{"firefox", "rg", "oklc", "12 + 4"} {
		if n := testbuild.AllocsPerRun(20, func() { Parse(text) }); n != 0 {
			t.Errorf("Parse(%q): %v allocations", text, n)
		}
	}
}
