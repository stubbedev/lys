package htmlwidget

import (
	"image"

	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/widget"
)

// play has each picture that moves in part, just painted, show its next frame
// once the one painted has shown for as long as it is to. That frame, painted,
// has the one after it follow: a picture that is painted no more, scrolled away
// or in a window that does not show, comes to rest.
func (v *View) play(part image.Rectangle) {
	if !widget.ThemedMotion(v).Travels() {
		return
	}
	for p, hold := range v.doc.Playing(part) {
		held := v.playing[p]
		if held == nil {
			held = new(anim.Timer)
			held.Bind(v, func() { v.step(p) })
			v.playing[p] = held
		}
		if !held.Pending() {
			held.Restart(hold)
		}
	}
}

func (v *View) step(p htmlview.Playing) {
	boxes, err := v.doc.Step(p)
	if err != nil {
		v.cfg.Log.Printf("htmlwidget: %v", err)
	}
	v.redrawn(boxes)
}

func (v *View) stopPlaying() {
	for _, held := range v.playing {
		held.Stop()
	}
	clear(v.playing)
}
