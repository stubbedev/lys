package htmlview

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/offheap"
	"github.com/stubbedev/lys/lib/third_party/onehtml"
	"github.com/stubbedev/lys/lib/third_party/onerender"
	"github.com/stubbedev/lys/lib/third_party/onerender/raster"
	"github.com/stubbedev/lys/lib/xcursor"
)

// tileRows is how many device pixel rows one cached tile holds. The
// page's viewport is one tile tall, so a tile is one paint of the page
// scrolled to it.
const tileRows = 1024

// encoding is the encoding of every Source's HTML.
const encoding = "utf-8"

// keptTiles is how many tiles a document keeps beyond those in view.
const keptTiles = 1

// spareTiles is how many tiles let go of a document keeps to draw again
// into: as many as it shows and keeps at once.
const spareTiles = 2*keptTiles + 2

// Source is an HTML document in UTF-8 that is safe to lay out, already
// sanitised, with the resources it names by URL (cid: pictures) and the
// desktop's look it takes where it says nothing of its own.
type Source struct {
	HTML      []byte
	Resources map[string][]byte
	Look      Look
}

// Host is what a document's host lends it: the fonts it is set in, and
// the memory its tiles are drawn in and its pictures decoded in, off the
// Go heap until Drop. A host that closes that memory calls Close first.
type Host struct {
	Fonts  *Fonts
	Memory *memory.Shared
}

// Viewport is the width a document is laid out at, in CSS px, and the
// device pixels each CSS px covers.
type Viewport struct {
	Width float64
	DPR   float64
}

func (v Viewport) valid() bool {
	return v.Width > 0 && v.DPR > 0 && !math.IsInf(v.Width, 0) && !math.IsInf(v.DPR, 0)
}

// tileCSS is a tile's height in CSS px.
func (v Viewport) tileCSS() float64 { return tileRows / v.DPR }

// deviceWidth is the document's width in device pixels.
func (v Viewport) deviceWidth() int { return int(math.Ceil(v.Width * v.DPR)) }

// ErrViewport is a width or device pixel ratio that is not positive
// and finite.
var ErrViewport = errors.New("htmlview: the viewport's width and device pixel ratio must be positive and finite")

// zoomed is the viewport a document wider than at is laid out at: as
// wide as its content, its CSS px drawn smaller so it fills at's device
// width.
func (v Viewport) zoomed(content float64) Viewport {
	return Viewport{Width: content, DPR: v.DPR * v.Width / content}
}

// Document is a laid-out HTML document and the tiles drawn of it so
// far. Prepare makes one on any goroutine; after that it belongs to the
// one goroutine that shows it.
//
// Its pictures decode as tiles that show them are drawn, off that goroutine
// and within a budget (perDocument): the box of one is laid out at its final
// size and drawn empty until Land, or Settle, draws the picture in it. One
// that does not decode, or is past the budget, shows as its alternative
// text, as one that does not load does.
//
// A document whose content is wider than the viewport it is shown at is
// laid out as wide as its content and drawn smaller to fit, as a mail
// reader shows a newsletter: at is the viewport it is shown at, laid the
// one it is laid out at, and every point and height outside is in at's
// CSS px.
type Document struct {
	source   laidSource
	page     *onerender.Page
	paper    RGB
	at       Viewport
	laid     Viewport
	height   float64
	list     onerender.DisplayList
	mem      *memory.Shared
	tiles    map[int]*tile
	spare    []*tile
	shift    *image.NRGBA
	top      float64
	shiftMem memory.Slice[byte]
	sel      selecting
	hover    onerender.NodeID
	pictures *pictures
}

// Prepare parses src and lays it out at the viewport, reading its
// fonts through host's and drawing its tiles in host's memory, which the
// document holds until Drop.
func Prepare(ctx context.Context, src Source, host Host, at Viewport) (*Document, error) {
	if !at.valid() {
		return nil, fmt.Errorf("%w: %+v", ErrViewport, at)
	}
	set, err := host.Fonts.set()
	if err != nil {
		return nil, err
	}
	doc, err := onehtml.ParseBytes(src.HTML, onehtml.WithEncoding(encoding))
	if err != nil {
		return nil, fmt.Errorf("htmlview: parsing the document: %w", err)
	}
	look := src.Look.styled(doc)
	pictures := newPictures(host.Memory)
	source := laidSource{
		doc: doc, sheet: look.sheet,
		options: onerender.Options{Fonts: set, Resources: resolver(src.Resources), Pictures: pictures.open, DarkScheme: src.Look.Dark},
	}
	d := &Document{source: source, paper: look.paper, at: at, mem: host.Memory, tiles: map[int]*tile{}, hover: onerender.NoNode, pictures: pictures}
	if err := d.layout(ctx); err != nil {
		return nil, err
	}
	return d, nil
}

// overflowSlack is how far, in CSS px, content may reach past the
// viewport before the document is zoomed out to fit it: rounding, not
// content.
const overflowSlack = 0.5

// layout lays the document out at at, or zoomed out to the width of its
// content when that is wider, and measures it.
func (d *Document) layout(ctx context.Context) error {
	if err := d.layOut(ctx, d.at); err != nil {
		return err
	}
	if right, _, _ := d.walk(); right > d.at.Width+overflowSlack {
		if err := d.layOut(ctx, d.at.zoomed(right)); err != nil {
			return err
		}
	}
	return d.restart()
}

// relayOut lays the page out again where an input restyled it, keeping
// its interaction state, and measures it.
func (d *Document) relayOut() error {
	if err := d.page.LayoutContext(context.Background()); err != nil {
		return fmt.Errorf("htmlview: laying the document out again: %w", err)
	}
	return d.restart()
}

func (d *Document) restart() error {
	var errs []error
	for k, t := range d.tiles {
		errs = append(errs, d.letGo(t))
		delete(d.tiles, k)
	}
	d.sel.texts = nil
	return errors.Join(append(errs, d.measure())...)
}

// layOut lays the document out at v on a page of its own.
func (d *Document) layOut(ctx context.Context, v Viewport) error {
	page, err := d.source.page(ctx, v)
	if err != nil {
		return err
	}
	d.page, d.laid, d.top = page, v, 0
	return nil
}

// laidSource is what a document is laid out from at any viewport: the
// parsed document, its user style sheet and the page options besides
// the viewport.
//
// Each viewport gets a page of its own rather than a resized one:
// onerender's Page.Resize restyles without the user style sheets the
// document was loaded with, so a document resized to a new width or
// device scale lost the theme's ink and the desktop's fonts.
type laidSource struct {
	doc     *onehtml.Document
	sheet   string
	options onerender.Options
}

func (s laidSource) page(ctx context.Context, v Viewport) (*onerender.Page, error) {
	o := s.options
	o.Width, o.Height, o.DevicePixelRatio = v.Width, v.tileCSS(), v.DPR
	page := onerender.NewPage(o)
	if err := page.LoadDocument(s.doc, onehtml.WithUserStylesheet(s.sheet)); err != nil {
		return nil, fmt.Errorf("htmlview: loading the document at %+v: %w", v, err)
	}
	if err := page.LayoutContext(ctx); err != nil {
		return nil, fmt.Errorf("htmlview: laying the document out at %+v: %w", v, err)
	}
	return page, nil
}

func resolver(resources map[string][]byte) onerender.Resolver {
	return func(url string) ([]byte, bool) {
		b, ok := resources[url]
		return b, ok
	}
}

// stretched are the elements quirks mode, and mail's height: 100%,
// stretch to the viewport: their own boxes say nothing of how tall the
// content is.
var stretched = []string{"html", "body"}

// trailing are the edges of the body that close the document below its
// content.
var trailing = []string{"padding-bottom", "margin-bottom"}

// walk finds how far right and down the content reaches, in laid CSS
// px: the furthest edges of any box inside the body, not counting what a
// box that clips its overflow hides; and the body.
func (d *Document) walk() (right, bottom float64, body onerender.NodeID) {
	tree := d.page.Tree()
	type at struct {
		f         *onerender.Fragment
		left, top float64
	}
	body = onerender.NoNode
	stack := []at{{d.page.Root(), 0, 0}}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		x, y := n.left+n.f.X, n.top+n.f.Y
		switch tag := tree.Tag(n.f.Node); {
		case n.f == d.page.Root(), n.f.Kind == onerender.FragBox && slices.Contains(stretched, tag):
			if tag == "body" {
				body = n.f.Node
			}
		default:
			right, bottom = max(right, x+n.f.W), max(bottom, y+n.f.H)
			if clips(n.f) {
				continue
			}
		}
		for _, c := range n.f.Children {
			stack = append(stack, at{c, x, y})
		}
	}
	return right, bottom, body
}

// clips reports whether f's box hides what overflows it sideways.
func clips(f *onerender.Fragment) bool {
	return f.Box != nil && f.Box.Style != nil && f.Box.Style.OverflowX != onerender.OverflowVisible
}

// measure finds how tall the content is: the lowest bottom of any box
// inside the body, and the body's own bottom padding and margin.
func (d *Document) measure() error {
	_, bottom, body := d.walk()
	if body != onerender.NoNode {
		edges, err := d.lengths(body, trailing)
		if err != nil {
			return err
		}
		bottom += edges
	}
	d.height = bottom
	return nil
}

// lengths is the sum of the used px lengths of id's properties.
func (d *Document) lengths(id onerender.NodeID, properties []string) (float64, error) {
	sum := 0.0
	for _, p := range properties {
		v, ok := d.page.ResolvedValue(id, "", p)
		if !ok {
			return 0, fmt.Errorf("htmlview: the body has no %s", p)
		}
		px, err := strconv.ParseFloat(strings.TrimSuffix(v, "px"), 64)
		if err != nil {
			return 0, fmt.Errorf("htmlview: the body's %s %q is no px length: %w", p, v, err)
		}
		sum += px
	}
	return sum, nil
}

// zoom is how many of at's CSS px one laid CSS px covers.
func (d *Document) zoom() float64 { return d.at.Width / d.laid.Width }

// Height is the document's height in CSS px at its width.
func (d *Document) Height() float64 { return math.Ceil(d.height * d.zoom()) }

// Viewport is what the document is laid out at.
func (d *Document) Viewport() Viewport { return d.at }

// Fit lays the document out again at the viewport when it differs from
// the one it is laid out at, dropping every tile.
func (d *Document) Fit(at Viewport) error {
	if !at.valid() {
		return fmt.Errorf("%w: %+v", ErrViewport, at)
	}
	if at == d.at {
		return nil
	}
	d.at = at
	d.pictures.refit()
	return d.layout(context.Background())
}

// Tiles is how many tiles of the document are held drawn.
func (d *Document) Tiles() int { return len(d.tiles) }

// tileSpan is the first and last tile device rows [from, to) of the
// document lie in.
func tileSpan(from, to int) (first, last int) {
	return max(0, from) / tileRows, (max(to, 1) - 1) / tileRows
}

// look scrolls the page to the top of tile k and reports where the page
// actually stands: the last tile of a document asks for a scroll past
// its end, which the page clamps.
func (d *Document) look(k int) (asked, at float64) {
	asked = float64(k*tileRows) / d.laid.DPR
	if d.top != asked {
		d.page.SetScroll(0, asked)
		d.top = asked
	}
	_, at = d.page.ScrollOffset(d.page.Tree().Root())
	return asked, at
}

// Tile is tile k drawn: device rows [k*tileRows, (k+1)*tileRows) of the
// document, on its paper, as premultiplied pixels (they are opaque, so
// straight and premultiplied agree).
func (d *Document) Tile(k int) (*image.RGBA, error) {
	t, err := d.tile(k)
	if err != nil {
		return nil, err
	}
	return t.shown.RGBA, nil
}

func (d *Document) tile(k int) (*tile, error) {
	if t, ok := d.tiles[k]; ok {
		return t, nil
	}
	t, err := d.fresh()
	if err != nil {
		return nil, err
	}
	if err := d.draw(k, t, t.pix.Rect); err != nil {
		return nil, errors.Join(err, d.letGo(t))
	}
	d.tiles[k] = t
	d.pictures.start()
	return t, nil
}

// Draw draws device rows [from, to) of the document tile by tile
// through draw, which is given each tile, a render.VersionedImage whose
// version moves as it is drawn again, and the device row its top lies
// at, and lets go of the tiles far from those rows. A tile that does
// not draw is left out, its error joined to those returned.
func (d *Document) Draw(from, to int, draw func(tile image.Image, top int)) error {
	first, last := tileSpan(from, to)
	var errs []error
	for k := first; k <= last; k++ {
		t, err := d.tile(k)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		draw(t.boxed, k*tileRows)
	}
	if err := d.keep(first, last); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// draw paints the region of tile k from the page scrolled to it.
func (d *Document) draw(k int, t *tile, region image.Rectangle) error {
	img := t.pix
	defer t.drawn(region)
	asked, at := d.look(k)
	if err := d.page.Paint(&d.list, onerender.PaintOptions{Selection: d.sel.paint}); err != nil {
		return fmt.Errorf("htmlview: painting tile %d: %w", k, err)
	}
	opts := raster.Options{DevicePixelRatio: d.laid.DPR, Background: d.paper.nrgba(), Images: d.page}
	shift := int(math.Round((asked - at) * d.laid.DPR))
	if shift == 0 {
		return wrap(k, raster.DrawRegion(img, region, &d.list, opts))
	}
	if d.shift == nil || d.shift.Rect != img.Rect {
		if err := d.newShift(img.Rect); err != nil {
			return wrap(k, err)
		}
	}
	full := d.shift
	if err := raster.DrawRegion(full, full.Rect, &d.list, opts); err != nil {
		return wrap(k, err)
	}
	fill(img, region, d.paper.nrgba())
	for y := region.Min.Y; y < region.Max.Y && y+shift < tileRows; y++ {
		copy(img.Pix[img.PixOffset(region.Min.X, y):img.PixOffset(region.Max.X, y)], full.Pix[full.PixOffset(region.Min.X, y+shift):])
	}
	return nil
}

func wrap(k int, err error) error {
	if err != nil {
		return fmt.Errorf("htmlview: drawing tile %d: %w", k, err)
	}
	return nil
}

func fill(img *image.NRGBA, r image.Rectangle, c color.NRGBA) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := img.Pix[img.PixOffset(r.Min.X, y):img.PixOffset(r.Max.X, y)]
		for i := 0; i < len(row); i += 4 {
			row[i], row[i+1], row[i+2], row[i+3] = c.R, c.G, c.B, c.A
		}
	}
}

func (d *Document) newShift(r image.Rectangle) error {
	if d.shift != nil {
		if err := offheap.Free(d.mem, d.shiftMem); err != nil {
			return err
		}
		d.shift, d.shiftMem = nil, memory.Slice[byte]{}
	}
	shift, mem, err := newRaster(d.mem, r.Dx(), r.Dy())
	if err != nil {
		return err
	}
	d.shift, d.shiftMem = shift, mem
	return nil
}

// keep lets go of the tiles further than keptTiles from [first, last].
func (d *Document) keep(first, last int) error {
	var errs []error
	for k, t := range d.tiles {
		if k < first-keptTiles || k > last+keptTiles {
			errs = append(errs, d.letGo(t))
			delete(d.tiles, k)
		}
	}
	return errors.Join(errs...)
}

// atPoint scrolls the page so the document point (x, y), in CSS px, lies
// in its viewport and returns the point there in laid CSS px.
func (d *Document) atPoint(x, y float64) (float64, float64) {
	return d.viewAt(x/d.zoom(), y/d.zoom())
}

// viewAt scrolls the page so the point (x, y), in laid CSS px from the
// document's top, lies in its viewport and returns the point there.
func (d *Document) viewAt(x, y float64) (float64, float64) {
	k := int(math.Floor(y * d.laid.DPR / tileRows))
	_, at := d.look(max(k, 0))
	return x, y - at
}

// Cursor is the pointer shape at the document point (x, y): xcursor.ShapePointer
// over a link, xcursor.ShapeText over text that asks for no shape of its own,
// empty for the arrow.
func (d *Document) Cursor(x, y float64) string {
	vx, vy := d.atPoint(x, y)
	c, ok := d.page.CursorAt(vx, vy)
	switch {
	case !ok:
		return ""
	case c.Kind == xcursor.ShapePointer:
		return xcursor.ShapePointer
	case c.Kind == xcursor.ShapeDefault:
		if hit, ok := d.page.HitTest(vx, vy); ok && hit.IsText {
			return xcursor.ShapeText
		}
	}
	return ""
}

// Link is the address of the link at the document point (x, y).
func (d *Document) Link(x, y float64) (string, bool) {
	hit, ok := d.page.HitTest(d.atPoint(x, y))
	if !ok {
		return "", false
	}
	return d.linkOf(hit.Element)
}

// linkOf is the address of the link id lies in.
func (d *Document) linkOf(id onerender.NodeID) (string, bool) {
	tree := d.page.Tree()
	for ; id != onerender.NoNode; id = tree.Parent(id) {
		if tree.Tag(id) != "a" {
			continue
		}
		if href, ok := tree.Attr(id, "href"); ok && href != "" {
			return href, true
		}
	}
	return "", false
}
