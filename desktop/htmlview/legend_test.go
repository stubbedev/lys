package htmlview

import (
	"image/color"
	"testing"
)

const legendPage = `<style>body{margin:0;background:white}` +
	`fieldset{margin:0;padding:0;border:4px solid red;background:lime;width:200px}` +
	`legend{padding:0;margin:0 0 0 40px}legend div{width:50px;height:20px}` +
	`#in{height:30px}</style>`

func TestALegendInterruptsTheBorderThatRunsThroughItsMiddle(t *testing.T) {
	white, lime := color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}, color.RGBA{G: 0xff, A: 0xff}
	for name, c := range map[string]struct {
		html string
		want map[[2]int]color.RGBA
	}{
		"a legend taller than the border": {
			`<fieldset><legend><div></div></legend><div id=in></div></fieldset>`,
			map[[2]int]color.RGBA{
				{20, 4}: white, {20, 9}: red, {20, 14}: lime, {60, 4}: white, {60, 9}: lime, {43, 9}: red, {95, 9}: red,
				{1, 9}: red, {1, 5}: white, {1, 30}: red, {20, 52}: red,
			},
		},
		"a legend lower than the border": {
			`<fieldset style="border-width:40px"><legend><div></div></legend><div id=in></div></fieldset>`,
			map[[2]int]color.RGBA{{20, 1}: red, {100, 1}: lime, {100, 38}: lime, {79, 20}: red, {131, 20}: red},
		},
		"a legend that floats": {
			`<fieldset><legend style="float:left"><div></div></legend><div id=in></div></fieldset>`,
			map[[2]int]color.RGBA{{20, 1}: red, {60, 1}: red},
		},
		"no legend": {
			`<fieldset><div id=in></div></fieldset>`,
			map[[2]int]color.RGBA{{20, 1}: red, {60, 1}: red, {60, 6}: lime},
		},
	} {
		d := prepare(t, legendPage+c.html, nil, oneToOne)
		for at, want := range c.want {
			if got := pixel(t, d, at[0], at[1]); got != want {
				t.Errorf("%s: %v is %v, want %v", name, at, got, want)
			}
		}
	}
}

func TestALegendShowsWhereItsFieldsetClipsItsContent(t *testing.T) {
	for _, overflow := range []string{"visible", "hidden", "auto"} {
		d := prepare(t, legendPage+`<fieldset style="overflow:`+overflow+`"><legend><div style="background:blue"></div></legend><div id=in></div></fieldset>`, nil, oneToOne)
		for _, y := range []int{2, 18} {
			if got := pixel(t, d, 60, y); got != blue {
				t.Errorf("overflow:%s: the legend is %v in row %d, want blue", overflow, got, y)
			}
		}
	}
}
