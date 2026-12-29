package widget

import (
	"image"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// blockPictureEms is how many times the text's size a picture is high
// at most.
const blockPictureEms = 16

// blockPicture is a picture of a document on show: its pixels scaled
// into the width of the text, keeping their aspect, at most most high,
// at the start of the line; its name while no pixels are at hand.
type blockPicture struct {
	composite
	e     *BlockEditor
	pic   richtext.Picture
	img   image.Image
	name  *Label
	most  int
	shown *Image
}

func newBlockPicture(e *BlockEditor) *blockPicture {
	w := &blockPicture{e: e, name: NewLabel(e.face, "", e.color), most: e.ems(blockPictureEms)}
	w.name.SetEllipsize(EllipsizeMiddle)
	w.initComposite(w, w.name)
	return w
}

// show shows p, whose pixels the editor's loader is asked for where it was
// handed none.
func (w *blockPicture) show(p richtext.Picture) {
	if w.pic == p {
		return
	}
	w.pic = p
	w.name.SetText(p.Name())
	img := w.e.images[p.URL()]
	w.setImage(img)
	if img == nil && w.e.OnPictureShown != nil {
		w.e.OnPictureShown(p)
	}
}

// setImage shows img, its name for nil.
func (w *blockPicture) setImage(img image.Image) {
	w.img = img
	if img == nil {
		w.shown = nil
		w.setRoot(w.name)
		return
	}
	w.shown = NewImage(img)
	w.shown.SetScale(ImageFit)
	w.shown.AddClass(blockPictureClass)
	w.shown.SetAccessibleName(w.pic.Name())
	w.setRoot(w.shown)
}

// fit is the size the pixels show at in width: their own at most,
// shrunk to the width and then to the most height, aspect kept.
func (w *blockPicture) fit(width int) Size {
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
func (w *blockPicture) Measure(axis Axis, forSize int) Sizes {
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
func (w *blockPicture) Arrange(r render.Rect) {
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
func (w *blockPicture) drawn() render.Rect {
	if w.shown == nil {
		return w.name.Bounds()
	}
	return w.shown.Bounds()
}
