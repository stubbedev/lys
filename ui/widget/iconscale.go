package widget

import (
	"github.com/stubbedev/lys/lib/icons"
	"github.com/stubbedev/lys/lib/render"
)

// SetDeviceScale records that root's tree presents at scale, and has every dynamic Icon it shows decode for
// that scale off the loop ahead of its paint; an Icon under a hidden
// container, and one arranged into the tree later, does the same when it
// is first arranged, so a control the window never shows reads nothing.
// The application calls it as a window learns its scale, before the
// first frame, and on every change, while the rasters on show stay until
// their replacements are decoded.
func SetDeviceScale(root Widget, scale render.DeviceScale) {
	n := nodeOf(root)
	frac := fracOf(scale)
	if n == nil || n.deviceScale() == frac {
		return
	}
	n.setDeviceScale(frac)
	if frac == 0 {
		return
	}
	prepareShown(root, frac)
}

// prepareShown prepares the icons of w's tree for frac, leaving out every
// subtree that is hidden.
func prepareShown(w Widget, frac uint32) {
	if !ownVisible(w) {
		return
	}
	if p, ok := w.(scalePreparer); ok {
		p.prepare(frac)
	}
	for _, k := range styleKids(w) {
		prepareShown(k, frac)
	}
}

// DeviceScaleOf returns the device scale w's tree presents at, as
// SetDeviceScale set it on its style root; 0/120 while unknown.
func DeviceScaleOf(w Widget) render.DeviceScale {
	n := nodeOf(w)
	if n == nil {
		return render.DeviceScale{Denom: iconScaleDenom}
	}
	return render.DeviceScale{Num: int(styleRootOf(n).deviceScale()), Denom: iconScaleDenom}
}

type scalePreparer interface{ prepare(frac uint32) }

var _ scalePreparer = (*Icon)(nil)

func (i *Icon) prepare(frac uint32) {
	if i.kind == iconStatic {
		return
	}
	size := i.size
	if i.parent != nil {
		size = i.effSize()
	}
	box := iconBox{name: i.name, size: size, frac: frac}
	var gen uint64
	if i.kind == iconTheme {
		gen = icons.Default().Generation()
	}
	if i.prepared == box && i.preparedGen == gen {
		return
	}
	i.prepared, i.preparedGen = box, gen
	if _, ok := i.peek(box); ok {
		return
	}
	i.request(box)
}
