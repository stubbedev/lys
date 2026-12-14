package widget

import (
	"image"
	"math"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/widget/richtext"
)

// richPictureEms is how many times the text's size a picture is high
// at most.
const richPictureEms = 16

// richPicture is a picture of a document on show: its pixels scaled
// into the width of the text, keeping their aspect, at most most high,
// at the start of the line; its name while no pixels are at hand.
type richPicture struct {
	composite
	pic   richtext.Picture
	img   image.Image
	name  *Label
	most  int
	shown *Image
}

func newRichPicture(p richtext.Picture, img image.Image, tf TextFace, color render.Color) *richPicture {
	w := &richPicture{pic: p, name: NewLabel(tf, p.Name(), color), most: int(math.Round(tf.Px * richPictureEms))}
	w.name.SetEllipsize(EllipsizeMiddle)
	w.initComposite(w, w.name)
	w.setImage(img)
	return w
}

// setImage shows img, its name for nil.
func (w *richPicture) setImage(img image.Image) {
	w.img = img
	if img == nil {
		w.shown = nil
		w.setRoot(w.name)
		return
	}
	w.shown = NewImage(img)
	w.shown.SetScale(ImageFit)
	w.shown.SetAccessibleName(w.pic.Name())
	w.setRoot(w.shown)
}

// fit is the size the pixels show at in width: their own at most,
// shrunk to the width and then to the most height, aspect kept.
func (w *richPicture) fit(width int) Size {
	b := w.img.Bounds()
	nw, nh := b.Dx(), b.Dy()
	if nw <= 0 || nh <= 0 {
		return Size{}
	}
	fw := nw
	if width != Unknown {
		fw = min(nw, max(width, 0))
	}
	fh := (nh*fw + nw/2) / nw
	if fh > w.most {
		fh, fw = w.most, (nw*w.most+nh/2)/nh
	}
	return Size{W: fw, H: fh}
}

// Measure is the pixels' size scaled into the width offered, needing
// none of it; the name's request while they are not at hand.
func (w *richPicture) Measure(axis Axis, forSize int) Sizes {
	if w.img == nil {
		return w.composite.Measure(axis, forSize)
	}
	if sz, ok := w.measureHit(axis, forSize); ok {
		return sz
	}
	s := Sizes{Nat: w.fit(Unknown).W}
	if axis == Column {
		s = FixedSizes(w.fit(forSize).H)
	}
	return w.measureStore(axis, forSize, s)
}

// Arrange lays the pixels at the start of r at the size they fit it in.
func (w *richPicture) Arrange(r render.Rect) {
	if w.img == nil {
		w.composite.Arrange(r)
		return
	}
	w.node.Arrange(r)
	setParents(w, w.shown)
	sz := w.fit(r.W)
	arrangeChild(w.shown, render.Rect{X: r.X, Y: r.Y, W: sz.W, H: sz.H})
}

// drawn is where the picture shows: its pixels' rect, or its name's.
func (w *richPicture) drawn() render.Rect {
	if w.shown == nil {
		return w.name.Bounds()
	}
	return w.shown.Bounds()
}
