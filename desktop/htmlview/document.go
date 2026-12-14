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

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

// tileRows is how many device pixel rows one cached tile holds. The
// page's viewport is one tile tall, so a tile is one paint of the page
// scrolled to it.
const tileRows = 1024

// encoding is the encoding of every Source's HTML.
const encoding = "utf-8"

// keptTiles is how many tiles a document keeps beyond those in view.
const keptTiles = 1

// Paper is the opaque colour a document is drawn on, under whatever
// backgrounds it paints itself.
type Paper struct{ R, G, B uint8 }

func (p Paper) color() color.NRGBA { return color.NRGBA{R: p.R, G: p.G, B: p.B, A: 0xff} }

// Source is an HTML document in UTF-8 that is safe to lay out, already
// sanitised, with the resources it names by URL (cid: pictures) and the
// paper it is drawn on.
type Source struct {
	HTML      []byte
	Resources map[string][]byte
	Paper     Paper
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

// Document is a laid-out HTML document and the tiles drawn of it so
// far. Prepare makes one on any goroutine; after that it belongs to the
// one goroutine that shows it.
type Document struct {
	page   *onerender.Page
	paper  Paper
	at     Viewport
	height float64
	list   onerender.DisplayList
	tiles  map[int]*image.NRGBA
	top    float64
}

// Prepare parses src and lays it out at the viewport, reading its
// fonts through fonts.
func Prepare(ctx context.Context, src Source, fonts *Fonts, at Viewport) (*Document, error) {
	if !at.valid() {
		return nil, fmt.Errorf("%w: %+v", ErrViewport, at)
	}
	set, err := fonts.set()
	if err != nil {
		return nil, err
	}
	doc, err := onehtml.ParseBytes(src.HTML, onehtml.WithEncoding(encoding))
	if err != nil {
		return nil, fmt.Errorf("htmlview: parsing the document: %w", err)
	}
	page := onerender.NewPage(onerender.Options{
		Width: at.Width, Height: at.tileCSS(), DevicePixelRatio: at.DPR, Fonts: set,
		Resources: resolver(src.Resources),
	})
	if err := page.LoadDocument(doc); err != nil {
		return nil, fmt.Errorf("htmlview: loading the document: %w", err)
	}
	if err := page.LayoutContext(ctx); err != nil {
		return nil, fmt.Errorf("htmlview: laying the document out: %w", err)
	}
	d := &Document{page: page, paper: src.Paper, at: at, tiles: map[int]*image.NRGBA{}}
	if err := d.measure(); err != nil {
		return nil, err
	}
	return d, nil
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

// measure finds how tall the content is: the lowest bottom of any box
// inside the body, and the body's own bottom padding and margin.
func (d *Document) measure() error {
	tree := d.page.Tree()
	type at struct {
		f   *onerender.Fragment
		top float64
	}
	bottom, body := 0.0, onerender.NoNode
	stack := []at{{d.page.Root(), 0}}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		y := n.top + n.f.Y
		switch tag := tree.Tag(n.f.Node); {
		case n.f == d.page.Root(), n.f.Kind == onerender.FragBox && slices.Contains(stretched, tag):
			if tag == "body" {
				body = n.f.Node
			}
		default:
			bottom = max(bottom, y+n.f.H)
		}
		for _, c := range n.f.Children {
			stack = append(stack, at{c, y})
		}
	}
	if body != onerender.NoNode {
		edges, err := d.lengths(body, trailing)
		if err != nil {
			return err
		}
		bottom += edges
	}
	d.height = math.Ceil(bottom)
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

// Height is the document's height in CSS px at its width.
func (d *Document) Height() float64 { return d.height }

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
	d.page.Resize(at.Width, at.tileCSS(), at.DPR)
	d.page.Layout()
	d.drop()
	return d.measure()
}

func (d *Document) drop() { clear(d.tiles) }

// tileSpan is the first and last tile device rows [from, to) of the
// document lie in.
func tileSpan(from, to int) (first, last int) {
	return max(0, from) / tileRows, (max(to, 1) - 1) / tileRows
}

// look scrolls the page to the top of tile k and reports where the page
// actually stands: the last tile of a document asks for a scroll past
// its end, which the page clamps.
func (d *Document) look(k int) (asked, at float64) {
	asked = float64(k*tileRows) / d.at.DPR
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
	img, ok := d.tiles[k]
	if !ok {
		img = image.NewNRGBA(image.Rect(0, 0, d.at.deviceWidth(), tileRows))
		if err := d.draw(k, img, img.Rect); err != nil {
			return nil, err
		}
		d.tiles[k] = img
	}
	return &image.RGBA{Pix: img.Pix, Stride: img.Stride, Rect: img.Rect}, nil
}

// draw paints the region of tile k's image from the page scrolled to it.
func (d *Document) draw(k int, img *image.NRGBA, region image.Rectangle) error {
	asked, at := d.look(k)
	if err := d.page.Paint(&d.list, onerender.PaintOptions{}); err != nil {
		return fmt.Errorf("htmlview: painting tile %d: %w", k, err)
	}
	opts := raster.Options{DevicePixelRatio: d.at.DPR, Background: d.paper.color(), Images: d.page}
	shift := int(math.Round((asked - at) * d.at.DPR))
	if shift == 0 {
		return wrap(k, raster.DrawRegion(img, region, &d.list, opts))
	}
	full := image.NewNRGBA(image.Rect(0, 0, img.Rect.Dx(), tileRows))
	if err := raster.Draw(full, &d.list, opts); err != nil {
		return wrap(k, err)
	}
	fill(img, region, d.paper.color())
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

// keep drops the tiles further than keptTiles from [first, last].
func (d *Document) keep(first, last int) {
	for k := range d.tiles {
		if k < first-keptTiles || k > last+keptTiles {
			delete(d.tiles, k)
		}
	}
}

// atPoint scrolls the page so the document point (x, y), in CSS px, lies in
// its viewport and returns the point there.
func (d *Document) atPoint(x, y float64) (float64, float64) {
	k := int(math.Floor(y * d.at.DPR / tileRows))
	_, at := d.look(max(k, 0))
	return x, y - at
}

// Pointer hands the page a pointer input at the document point (x, y)
// and redraws what the selection it changed covers.
func (d *Document) Pointer(action onerender.PointerAction, x, y float64) error {
	before := d.selectionBand()
	vx, vy := d.atPoint(x, y)
	change := d.page.Pointer(onerender.PointerInput{Action: action, X: vx, Y: vy, ClickCount: 1})
	if change < onerender.ChangeRepaint {
		return nil
	}
	if change >= onerender.ChangeRelayout {
		d.page.Layout()
		d.drop()
		return d.measure()
	}
	return d.redraw(before.Union(d.selectionBand()))
}

// selectionBand is the device rows of the document the selection's
// highlight covers.
func (d *Document) selectionBand() image.Rectangle {
	var band image.Rectangle
	_, at := d.page.ScrollOffset(d.page.Tree().Root())
	for _, r := range d.page.SelectionRects() {
		top := (r.Y + at) * d.at.DPR
		band = band.Union(image.Rect(0, int(math.Floor(top)), d.at.deviceWidth(), int(math.Ceil(top+r.H*d.at.DPR))))
	}
	return band
}

// redraw draws band, device rows of the document, again in the tiles
// drawn so far.
func (d *Document) redraw(band image.Rectangle) error {
	if band.Empty() {
		return nil
	}
	first, last := tileSpan(band.Min.Y, band.Max.Y)
	for k := first; k <= last; k++ {
		img, ok := d.tiles[k]
		if !ok {
			continue
		}
		region := band.Sub(image.Pt(0, k*tileRows)).Intersect(img.Rect)
		if err := d.draw(k, img, region); err != nil {
			return err
		}
	}
	return nil
}

// Cursor is the pointer shape at the document point (x, y): pointer
// over a link, text over selectable text, empty for the arrow.
func (d *Document) Cursor(x, y float64) string {
	c, ok := d.page.CursorAt(d.atPoint(x, y))
	if !ok {
		return ""
	}
	return c.Kind
}

// Link is the address of the link at the document point (x, y).
func (d *Document) Link(x, y float64) (string, bool) {
	hit, ok := d.page.HitTest(d.atPoint(x, y))
	if !ok {
		return "", false
	}
	tree := d.page.Tree()
	for id := hit.Element; id != onerender.NoNode; id = tree.Parent(id) {
		if tree.Tag(id) != "a" {
			continue
		}
		if href, ok := tree.Attr(id, "href"); ok && href != "" {
			return href, true
		}
	}
	return "", false
}

// SelectedText is the text the selection covers.
func (d *Document) SelectedText() (string, bool) {
	text := d.page.SelectedText()
	return text, text != ""
}
