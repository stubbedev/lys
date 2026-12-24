package preview

import (
	"image"
	"math"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// stripThumbPx is how tall a slide's thumbnail in the strip is, in
// logical pixels.
const stripThumbPx = 54

// slideStrip is a presentation's slides as a strip of thumbnails over
// the foot of its pages, as Quick Look shows them: a click on one
// scrolls to its slide, the slide across the middle of the viewport is
// the one marked, and the thumbnails the strip shows are drawn by the
// helper once the pages near the viewport are, one at a time.
type slideStrip struct {
	bar    *widget.Scroll
	row    *widget.Box
	thumbs []*widget.ToggleButton
	images []*widget.Image
	sizes  []dochelper.Size
	drawn  map[int]bool
	failed map[int]bool
}

func newSlideStrip() *slideStrip {
	th := widget.Current()
	s := &slideStrip{row: widget.NewBox(widget.Row, th.Spacing, th.Padding), drawn: map[int]bool{}, failed: map[int]bool{}}
	s.bar = widget.NewScroll(s.row)
	s.bar.AddClass(css.Toolbar, "preview-slides")
	s.bar.SetAccessibleName(shelllocale.T("preview-slides"))
	s.bar.SetVisible(false)
	return s
}

// show makes a thumbnail of each slide of info, a presentation's of
// more than one slide, each scrolling to its slide through goTo;
// anything else shows none.
func (s *slideStrip) show(info dochelper.Info, goTo func(page int)) {
	s.row.Clear()
	s.thumbs, s.images, s.sizes = nil, nil, nil
	clear(s.drawn)
	clear(s.failed)
	if info.Layout == dochelper.Slides && info.Pages() > 1 {
		for i, size := range info.Sizes {
			img := widget.NewImage(nil)
			img.SetPlaceholderColor(paper)
			w := max(1, int(math.Round(float64(stripThumbPx*size.W)/size.H)))
			img.SetSizeRequest(w, stripThumbPx)
			img.SetMaximumSize(w, stripThumbPx)
			thumb := widget.NewToggleButton(img, 2, 0)
			thumb.AddClass(css.Flat, "preview-slide")
			thumb.SetAccessibleName(info.Label(i))
			page := i
			thumb.OnClick = func() { goTo(page) }
			s.row.Append(thumb, false)
			s.thumbs, s.images, s.sizes = append(s.thumbs, thumb), append(s.images, img), append(s.sizes, size)
		}
	}
	s.bar.SetVisible(len(s.thumbs) > 0)
	if len(s.thumbs) > 0 {
		s.bar.SetSizeRequest(-1, s.row.Measure(widget.Column, widget.Unknown).Nat)
	}
	s.mark(0)
}

// mark marks the thumbnail of slide page.
func (s *slideStrip) mark(page int) {
	for i, t := range s.thumbs {
		if t.Active() != (i == page) {
			t.SetActive(i == page)
		}
	}
}

// marked is the slide whose thumbnail is marked, -1 for none.
func (s *slideStrip) marked() int {
	for i, t := range s.thumbs {
		if t.Active() {
			return i
		}
	}
	return -1
}

// next is the first thumbnail the strip shows that is not drawn yet,
// -1 for none.
func (s *slideStrip) next() int {
	if len(s.thumbs) == 0 {
		return -1
	}
	view := s.bar.AxisRange(widget.Row)
	origin := s.row.Bounds().X
	for i, t := range s.thumbs {
		b := t.Bounds()
		x := b.X - origin
		if s.drawn[i] || s.failed[i] || b.W == 0 || x+b.W < view.Offset || x > view.Offset+view.Page {
			continue
		}
		return i
	}
	return -1
}

// tile is slide page whole at its thumbnail's size in device pixels.
func (s *slideStrip) tile(page int, deviceScale float64) dochelper.Tile {
	size := s.sizes[page]
	scale := min(float64(stripThumbPx*deviceScale)/size.H, dochelper.MaxSize/size.W, dochelper.MaxSize/size.H, dochelper.MaxScale)
	return dochelper.Tile{Page: page, Scale: scale, Rect: image.Rectangle{Max: size.At(scale)}}
}

// land shows slide page's thumbnail drawn as img, or marks it failed.
func (s *slideStrip) land(page int, img *image.RGBA) {
	if page >= len(s.images) {
		return
	}
	if img == nil {
		s.failed[page] = true
		return
	}
	s.images[page].SetImage(img)
	s.drawn[page] = true
}
