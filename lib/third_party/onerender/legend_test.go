package onerender

import (
	"math"
	"testing"
)

func TestALegendTakesItsRoomFromAHeightThatIsSaid(t *testing.T) {
	const head = `<style>fieldset{margin:0;padding:5px 10px;border:2px solid;font:16px/20px sans-serif;width:200px}legend{height:20px;padding:0}.b{box-sizing:border-box}</style>`
	for name, c := range map[string]struct {
		attributes, content   string
		without, with, inside float64
	}{
		"height":           {`style="height:100px"`, `<div style="height:100%"></div>`, 114, 114, 82},
		"the border's box": {`class=b style="height:100px"`, `<div style="height:100%"></div>`, 100, 100, 68},
		"least height":     {`style="min-height:100px"`, `<div style="height:7px"></div>`, 114, 114, 7},
		"most height":      {`style="max-height:50px"`, `<div style="height:200px"></div>`, 64, 64, 200},
		"less than it":     {`style="height:10px"`, `<div style="height:7px"></div>`, 24, 32, 7},
		"none said":        {``, `<div style="height:30px"></div>`, 44, 62, 30},
	} {
		height := func(html, tag string) float64 {
			p := shareTestPage(t, head+`<fieldset `+c.attributes+`>`+html+c.content+`</fieldset>`)
			p.Layout()
			for id := NodeID(0); int(id) < p.tree.Len(); id++ {
				if p.tree.Tag(id) == tag {
					r, _ := p.BoundingClientRect(id)
					return r.H
				}
			}
			t.Fatalf("%s: no %s", name, tag)
			return 0
		}
		const legend = `<legend>x</legend>`
		if without, with, inside := height("", "fieldset"), height(legend, "fieldset"), height(legend, "div"); math.Abs(without-c.without)+math.Abs(with-c.with)+math.Abs(inside-c.inside) > 1e-9 {
			t.Errorf("%s: the fieldset is %v px tall, with a legend %v and what is in it %v, want %v, %v and %v", name, without, with, inside, c.without, c.with, c.inside)
		}
	}
}
