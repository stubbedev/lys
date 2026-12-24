package htmlview

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"iter"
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
// page's viewport is one tile large, so a tile is one paint of the page
// scrolled to it.
const tileRows = 1024

// encoding is the encoding of every Source's HTML.
const encoding = "utf-8"

// keptTiles is how many rows of tiles a document keeps above and below
// those in view.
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

// Viewport is the width a document is laid out at, in CSS px, the device
// pixels each CSS px covers, and the smallest share of its size a document
// wider than that is drawn at to fit it: past that it stays wider than the
// viewport, for a view that pans sideways. A viewport nothing pans has none.
type Viewport struct {
	Width     float64
	DPR       float64
	LeastZoom float64
}

func (v Viewport) valid() bool {
	return v.Width > 0 && v.DPR > 0 && !math.IsInf(v.Width, 0) && !math.IsInf(v.DPR, 0) && v.LeastZoom >= 0 && v.LeastZoom <= 1
}

// tileCSS is a tile's height in CSS px.
func (v Viewport) tileCSS() float64 { return tileRows / v.DPR }

// deviceWidth is a tile's width, the viewport's, in device pixels.
func (v Viewport) deviceWidth() int { return int(math.Ceil(v.Width * v.DPR)) }

// ErrViewport is a width or device pixel ratio that is not positive
// and finite, or a least zoom that is no share.
var ErrViewport = errors.New("htmlview: the viewport's width and device pixel ratio must be positive and finite, its least zoom from 0 to 1")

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
// A document whose content is wider than the viewport it is shown at has
// its pictures fitted to it (fitted), and is laid out wider and drawn
// smaller where that does not do, as a mail reader shows a newsletter, down
// to the viewport's least zoom, past which it is wider than the viewport: at
// is the viewport it is shown at, laid the one it is laid out at, width and
// height how far its content reaches there, and every point and size outside
// is in at's CSS px.
type Document struct {
	source   laidSource
	page     *onerender.Page
	colours  *coloring
	passing  []styled
	at       Viewport
	laid     Viewport
	width    float64
	height   float64
	list     onerender.DisplayList
	mem      *memory.Shared
	tiles    map[place]*tile
	spare    []*tile
	shift    *image.NRGBA
	scrolled offset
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
	pictures := newPictures(host.Memory)
	source := laidSource{
		doc: doc, sheet: src.Look.style(),
		options: onerender.Options{Fonts: set, Resources: resolver(src.Resources), Pictures: pictures.open, DarkScheme: src.Look.Dark, WordClaim: wordClaim, HostCanvas: true, HostControls: true},
	}
	page, colours, err := source.coloured(src.Look, at)
	if err != nil {
		return nil, err
	}
	d := &Document{source: source, colours: colours, at: at, mem: host.Memory, tiles: map[place]*tile{}, pictures: pictures}
	if err := d.layout(ctx, page); err != nil {
		return nil, err
	}
	return d, nil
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

// layoutAnew lays the document out at its viewport from its source.
func (d *Document) layoutAnew() error {
	page, err := d.source.loaded(d.source.doc, d.at)
	if err != nil {
		return err
	}
	return d.layout(context.Background(), page)
}

// layOut lays doc, the document or a fitted one, out at v on a page of its
// own.
func (d *Document) layOut(ctx context.Context, doc *onehtml.Document, v Viewport) error {
	page, err := d.source.loaded(doc, v)
	if err != nil {
		return err
	}
	return d.show(ctx, page, v)
}

// show lays page, the document's at v, out and has the document show it.
func (d *Document) show(ctx context.Context, page *onerender.Page, v Viewport) error {
	if err := page.LayoutContext(ctx); err != nil {
		return fmt.Errorf("htmlview: laying the document out at %+v: %w", v, err)
	}
	d.page, d.laid, d.scrolled, d.hover, d.passing = page, v, offset{}, onerender.NoNode, nil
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

// loaded is doc on a page of its own, styled and not yet laid out.
func (s laidSource) loaded(doc *onehtml.Document, v Viewport) (*onerender.Page, error) {
	o := s.options
	o.Width, o.Height, o.DevicePixelRatio = v.Width, v.tileCSS(), v.DPR
	page := onerender.NewPage(o)
	if err := page.LoadDocument(doc, onehtml.WithUserStylesheet(s.sheet)); err != nil {
		return nil, fmt.Errorf("htmlview: loading the document at %+v: %w", v, err)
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

// placed is a fragment of the page and where it lies, in laid CSS px.
type placed struct {
	*onerender.Fragment
	x, y float64
}

// content is every fragment inside the body, less what a box that clips its
// overflow hides, and the boxes that hold the content (stretched).
func (d *Document) content() iter.Seq2[placed, bool] {
	return func(yield func(at placed, holds bool) bool) {
		tree := d.page.Tree()
		stack := []placed{{Fragment: d.page.Root()}}
		for len(stack) > 0 {
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			n.x, n.y = n.x+n.X, n.y+n.Y
			holds := n.Fragment == d.page.Root() || n.Kind == onerender.FragBox && slices.Contains(stretched, tree.Tag(n.Node))
			if !yield(n, holds) {
				return
			}
			if !holds && clips(n.Fragment) {
				continue
			}
			for _, c := range n.Children {
				stack = append(stack, placed{c, n.x, n.y})
			}
		}
	}
}

// extent is how far the content reaches, in laid CSS px: the furthest edges
// of any box inside the body; and the body.
type extent struct {
	left, right, bottom float64
	body                onerender.NodeID
}

func (d *Document) reach() extent {
	tree := d.page.Tree()
	e := extent{body: onerender.NoNode}
	for f, holds := range d.content() {
		switch {
		case !holds:
			e.left, e.right, e.bottom = min(e.left, f.x), max(e.right, f.x+f.W), max(e.bottom, f.y+f.H)
		case tree.Tag(f.Node) == "body":
			e.body = f.Node
		}
	}
	return e
}

// clips reports whether f's box hides what overflows it sideways.
func clips(f *onerender.Fragment) bool {
	return f.Box != nil && f.Box.Style != nil && f.Box.Style.OverflowX != onerender.OverflowVisible
}

// measure finds how wide the content is, the viewport's width where it does
// not reach past that, and how tall: the lowest bottom of any box inside the
// body, and the body's own bottom padding and margin.
func (d *Document) measure() error {
	e := d.reach()
	d.width, d.height = d.laid.Width, e.bottom
	if d.laid.overflown(e.right) {
		d.width = e.right
	}
	if e.body == onerender.NoNode {
		return nil
	}
	edges, err := d.lengths(e.body, trailing)
	d.height += edges
	return err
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

// Width is how wide the document is in CSS px: its viewport's width, or more
// where its content reaches past that at the viewport's least zoom.
func (d *Document) Width() float64 {
	if d.width == d.laid.Width {
		return d.at.Width
	}
	return d.width * d.zoom()
}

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
	return d.layoutAnew()
}

// Tiles is how many tiles of the document are held drawn.
func (d *Document) Tiles() int { return len(d.tiles) }

// place is which tile of a document one is: its column and its row.
type place struct{ col, row int }

// origin is where the tile at p starts, in device pixels of the document.
func (d *Document) origin(p place) image.Point {
	return image.Pt(p.col*d.laid.deviceWidth(), p.row*tileRows)
}

// placeOf is the tile the document's device pixel at lies in, the nearest
// for one beside the document or above it.
func (d *Document) placeOf(at image.Point) place {
	return place{col: min(max(at.X, 0), d.deviceWidth()-1) / d.laid.deviceWidth(), row: max(at.Y, 0) / tileRows}
}

// span is the first and last tile part of the document lies in.
func (d *Document) span(part image.Rectangle) (first, last place) {
	return d.placeOf(part.Min), d.placeOf(part.Max.Sub(image.Pt(1, 1)))
}

// deviceWidth is the document's width in device pixels.
func (d *Document) deviceWidth() int { return int(math.Ceil(d.width * d.laid.DPR)) }

// offset is a scroll of the page, in laid CSS px.
type offset struct{ x, y float64 }

// look scrolls the page to the tile at p and reports how far short of it,
// in device pixels, the page stands: the last tile of a document asks for a
// scroll past its end, which the page clamps.
func (d *Document) look(p place) (short image.Point) {
	origin := d.origin(p)
	asked := offset{x: float64(origin.X) / d.laid.DPR, y: float64(origin.Y) / d.laid.DPR}
	if d.scrolled != asked {
		d.page.SetScroll(asked.x, asked.y)
		d.scrolled = asked
	}
	at := d.scroll()
	return image.Pt(int(math.Round((asked.x-at.x)*d.laid.DPR)), int(math.Round((asked.y-at.y)*d.laid.DPR)))
}

// scroll is where the page stands.
func (d *Document) scroll() offset {
	x, y := d.page.ScrollOffset(d.page.Tree().Root())
	return offset{x: x, y: y}
}

// Tile is tile k of the document's first column drawn: device rows
// [k*tileRows, (k+1)*tileRows) of the document, as wide as its viewport, on
// its paper, as premultiplied pixels (they are opaque, so straight and
// premultiplied agree).
func (d *Document) Tile(k int) (*image.RGBA, error) {
	t, err := d.tile(place{row: k})
	if err != nil {
		return nil, err
	}
	return t.shown.RGBA, nil
}

func (d *Document) tile(p place) (*tile, error) {
	if t, ok := d.tiles[p]; ok {
		return t, nil
	}
	t, err := d.fresh()
	if err != nil {
		return nil, err
	}
	if err := d.draw(p, t, t.pix.Rect); err != nil {
		return nil, errors.Join(err, d.letGo(t))
	}
	d.tiles[p] = t
	d.pictures.start()
	return t, nil
}

// Draw draws part of the document, in device pixels, tile by tile through
// draw, which is given each tile, a render.VersionedImage whose version
// moves as it is drawn again, and the device pixel its corner lies at, and
// lets go of the tiles far from that part. A tile that does not draw is left
// out, its error joined to those returned.
func (d *Document) Draw(part image.Rectangle, draw func(tile image.Image, at image.Point)) error {
	first, last := d.span(part)
	var errs []error
	for row := first.row; row <= last.row; row++ {
		for col := first.col; col <= last.col; col++ {
			p := place{col: col, row: row}
			t, err := d.tile(p)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			draw(t.boxed, d.origin(p))
		}
	}
	if err := d.keep(first, last); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// draw paints the region of the tile at p from the page scrolled to it.
func (d *Document) draw(p place, t *tile, region image.Rectangle) error {
	img := t.pix
	defer t.drawn(region)
	short := d.look(p)
	if err := d.page.Paint(&d.list, onerender.PaintOptions{Selection: d.sel.paint}); err != nil {
		return fmt.Errorf("htmlview: painting tile %+v: %w", p, err)
	}
	opts := raster.Options{DevicePixelRatio: d.laid.DPR, Background: d.colours.paper.nrgba(), Images: d.page}
	if short == (image.Point{}) {
		return wrap(p, raster.DrawRegion(img, region, &d.list, opts))
	}
	if d.shift == nil || d.shift.Rect != img.Rect {
		if err := d.newShift(img.Rect); err != nil {
			return wrap(p, err)
		}
	}
	full := d.shift
	if err := raster.DrawRegion(full, full.Rect, &d.list, opts); err != nil {
		return wrap(p, err)
	}
	fill(img, region, d.colours.paper.nrgba())
	held := region.Intersect(full.Rect.Sub(short))
	for y := held.Min.Y; y < held.Max.Y; y++ {
		copy(img.Pix[img.PixOffset(held.Min.X, y):img.PixOffset(held.Max.X, y)], full.Pix[full.PixOffset(held.Min.X+short.X, y+short.Y):])
	}
	return nil
}

func wrap(p place, err error) error {
	if err != nil {
		return fmt.Errorf("htmlview: drawing tile %+v: %w", p, err)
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

// keep lets go of the tiles beside [first, last] and those more than
// keptTiles rows from it.
func (d *Document) keep(first, last place) error {
	var errs []error
	for p, t := range d.tiles {
		if p.row < first.row-keptTiles || p.row > last.row+keptTiles || p.col < first.col || p.col > last.col {
			errs = append(errs, d.letGo(t))
			delete(d.tiles, p)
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
// document's top left, lies in its viewport and returns the point there.
func (d *Document) viewAt(x, y float64) (float64, float64) {
	d.look(d.placeOf(image.Pt(int(x*d.laid.DPR), int(y*d.laid.DPR))))
	at := d.scroll()
	return x - at.x, y - at.y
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
