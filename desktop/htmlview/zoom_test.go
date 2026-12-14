package htmlview

import (
	"testing"

	"github.com/stubbedev/lys/ui/widget"
)

const wideDoc = `<body style="margin:0"><div style="width:400px;height:40px;background:#f00"></div><a href="https://example.com/far" style="display:block;margin-left:300px;width:100px;height:40px;background:#00f"></a>`

func TestContentWiderThanTheViewIsZoomedOutToFitItNotClipped(t *testing.T) {
	d := prepare(t, wideDoc, nil, Viewport{Width: 200, DPR: 2})
	if got := d.Height(); got != 40 {
		t.Errorf("80 px of content 400 px wide shown 200 px wide is %v tall, want 40", got)
	}
	if got := pixel(t, d, 395, 10); got != red {
		t.Errorf("the red box's right end, at the view's right edge, reads %v", got)
	}
	if got := pixel(t, d, 395, 60); got != blue {
		t.Errorf("the link's right end reads %v, want blue", got)
	}
	if got := pixel(t, d, 10, 60); got != webPaper.rgba() {
		t.Errorf("left of the link reads %v, want the paper", got)
	}
}

func TestAPointInAZoomedDocumentFindsWhatIsDrawnThere(t *testing.T) {
	h := &host{}
	v := newView(t, h, 1)
	shown(t, v, wideDoc, 200)
	v.PressAt(widget.Point{X: 190, Y: 30})
	v.PressEnd()
	v.ClickAt(widget.Point{X: 190, Y: 30})
	v.PressAt(widget.Point{X: 100, Y: 30})
	v.PressEnd()
	v.ClickAt(widget.Point{X: 100, Y: 30})
	if len(h.links) != 1 || h.links[0] != "https://example.com/far" {
		t.Errorf("clicks on the drawn link and beside it opened %q, want the link once", h.links)
	}
}

func TestContentThatFitsOrIsClippedByItsOwnBoxIsNotZoomed(t *testing.T) {
	for name, html := range map[string]string{
		"fits":    `<body style="margin:0"><div style="width:150px;height:40px;background:#f00"></div>`,
		"clipped": `<body style="margin:0"><div style="width:150px;height:40px;overflow:hidden;background:#f00"><div style="width:900px;height:10px"></div></div>`,
		"scrolls": `<body style="margin:0"><div style="width:150px;height:40px;overflow-x:auto;background:#f00"><div style="width:900px;height:10px"></div></div>`,
	} {
		t.Run(name, func(t *testing.T) {
			d := prepare(t, html, nil, Viewport{Width: 200, DPR: 1})
			if got := d.Height(); got != 40 {
				t.Errorf("the document is %v tall, want 40", got)
			}
			if got := pixel(t, d, 149, 10); got != red {
				t.Errorf("the box's last column reads %v, want red", got)
			}
			if got := pixel(t, d, 151, 10); got == red {
				t.Error("the box reaches past its 150 px")
			}
		})
	}
}

func TestAZoomedDocumentFitsAgainWhenTheViewWidens(t *testing.T) {
	d := prepare(t, wideDoc, nil, Viewport{Width: 200, DPR: 1})
	if err := d.Fit(Viewport{Width: 500, DPR: 1}); err != nil {
		t.Fatal(err)
	}
	if got := d.Height(); got != 80 {
		t.Errorf("widened past its content the document is %v tall, want 80", got)
	}
	if got := pixel(t, d, 450, 10); got == red {
		t.Error("widened past its content the red box still fills the view")
	}
}
