package htmlview

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/onehtml"
	"github.com/stubbedev/lys/lib/third_party/onerender"
	"github.com/stubbedev/lys/lib/third_party/onerender/raster"
	"github.com/stubbedev/lys/lib/xcursor"
)

// tileRows is how many device pixel rows one cached tile holds at most.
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
// desktop's look it takes where it says nothing of its own. ToCome are the
// URLs of the pictures it names that Supply gives it later. Folds has the quote
// it ends with (htmlmark.Quote) closed, for a host that opens it with Activate.
type Source struct {
	HTML      []byte
	Resources map[string][]byte
	ToCome    []string
	Look      Look
	Folds     bool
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

// viewHeight is the height, in CSS px, of the viewport a document is laid out
// in, whatever the display's scale: 100vh and a height of 100%. A message is as
// tall as its content and is read in no window of its own, so it is little.
const viewHeight = 100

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
// its pictures fitted to it (fitPhotos), and is laid out wider and drawn
// smaller where that does not do, as a mail reader shows a newsletter, down
// to the viewport's least zoom, past which it is wider than the viewport: at
// is the viewport it is shown at, laid the one it is laid out at, width and
// height how far its content reaches there, and every point and size outside
// is in at's CSS px.
//
// It is laid out for another viewport off that goroutine too (Fit): until
// Land puts that layout in place it shows as it is.
type Document struct {
	*layout
	list     onerender.DisplayList
	mem      *memory.Shared
	tiles    map[place]*tile
	spare    []*tile
	sel      selecting
	pictures *pictures
	news     *news
	reflowing
	scrolling
}

// Prepare parses src and lays it out at the viewport, reading its
// fonts through host's and drawing its tiles in host's memory, which the
// document holds until Drop.
func Prepare(ctx context.Context, src Source, host Host, at Viewport) (*Document, error) {
	if !at.valid() {
		return nil, fmt.Errorf("%w: %+v", ErrViewport, at)
	}
	doc, err := onehtml.ParseBytes(src.HTML, onehtml.WithEncoding(encoding))
	if err != nil {
		return nil, fmt.Errorf("htmlview: parsing the document: %w", err)
	}
	if src.Folds {
		if doc, err = folded(doc); err != nil {
			return nil, err
		}
	}
	pictures := newPictures(host.Memory, src.Resources, src.ToCome)
	source := laidSource{
		doc: doc, look: src.Look, fonts: host.Fonts.set, pictures: pictures,
		options: onerender.Options{Resources: pictures.resource, Pictures: pictures.open, WordClaim: wordClaim, HostCanvas: true, HostControls: true, NoMotion: true, Whole: true},
	}
	d := &Document{layout: &layout{source: source}, mem: host.Memory, tiles: map[place]*tile{}, pictures: pictures, news: pictures.bench.news}
	if err := d.fit(ctx, at); err != nil {
		return nil, err
	}
	d.reflowing = d.asIs()
	d.page.TrimWorkspace()
	return d, nil
}

// relayOut lays the page out again where an input restyled it.
func (d *Document) relayOut() error { return errors.Join(d.restyled(), d.restart()) }

// restart lets go of what was drawn of the document and found in it where it
// was laid out before.
func (d *Document) restart() error {
	var errs []error
	for k, t := range d.tiles {
		errs = append(errs, d.letGo(t))
		delete(d.tiles, k)
	}
	d.sel.texts = nil
	return errors.Join(errs...)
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

// ground is the colour beside and below what the document draws in its tiles:
// its own background, or the paper.
func (d *Document) ground() render.Color {
	c := d.colours.paper
	if canvas, plain := d.page.PlainCanvas(); plain {
		c = over(canvas, c)
	}
	return render.RGB(c.R, c.G, c.B)
}

// Viewport is what the document is laid out at.
func (d *Document) Viewport() Viewport { return d.at }

// deviceHeight is the document's height in device pixels.
func (d *Document) deviceHeight() int { return int(math.Ceil(d.height * d.laid.DPR)) }

// drawnHeight is how many device rows of the document its tiles hold: as far
// down as it draws anything but the ground, and without end where its
// background is more than that or what it draws is not known to end.
func (d *Document) drawnHeight() int {
	reach := math.Inf(1)
	if _, plain := d.page.PlainCanvas(); plain {
		reach = math.Ceil(max(d.height, d.page.InkBottom()) * d.laid.DPR)
	}
	if reach > math.MaxInt32 {
		return math.MaxInt32
	}
	return int(reach)
}

// tileHeight is how many device rows the tiles of a row hold, the last as many
// as are left.
func (d *Document) tileHeight(row int) int { return min(tileRows, d.drawnHeight()-row*tileRows) }

// inTiles is what tiles hold of part of the document, in device pixels.
func (d *Document) inTiles(part image.Rectangle) image.Rectangle {
	return part.Intersect(image.Rect(0, 0, d.DeviceWidth(), d.drawnHeight()))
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
	return place{col: min(max(at.X, 0), d.DeviceWidth()-1) / d.laid.deviceWidth(), row: max(at.Y, 0) / tileRows}
}

// span is the first and last tile part of the document lies in.
func (d *Document) span(part image.Rectangle) (first, last place) {
	return d.placeOf(part.Min), d.placeOf(part.Max.Sub(image.Pt(1, 1)))
}

// DeviceWidth is the document's width in device pixels.
func (d *Document) DeviceWidth() int { return int(math.Ceil(d.width * d.laid.DPR)) }

// Tile is tile k of the document's first column drawn: device rows
// [k*tileRows, (k+1)*tileRows) of the document, as far as it draws any, as wide
// as its viewport, on its paper, as premultiplied pixels (they are opaque, so
// straight and premultiplied agree).
func (d *Document) Tile(k int) (*image.RGBA, error) {
	t, err := d.tile(place{row: k})
	if err != nil {
		return nil, err
	}
	return t.shown.RGBA, nil
}

func (d *Document) tile(p place) (*tile, error) {
	if d.ahead != nil && d.ahead.at == p {
		<-d.ahead.done
		if err := d.halt(); err != nil {
			return nil, err
		}
	}
	rows := d.tileHeight(p.row)
	if t, ok := d.tiles[p]; ok {
		if t.pix.Rect.Dy() == rows {
			return t, nil
		}
		delete(d.tiles, p)
		if err := d.letGo(t); err != nil {
			return nil, err
		}
	}
	t, err := d.fresh(rows)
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
// moves as it is drawn again, and the device pixel its corner lies at, lets go
// of the tiles far from that part, and has the next in the direction it moves
// drawn off this goroutine. What no tile covers of part it has filled first
// with the one colour that lies there. A tile that does not draw is left out,
// its error joined to those returned.
func (d *Document) Draw(part image.Rectangle, fill func(r image.Rectangle, c render.Color), draw func(tile image.Image, at image.Point)) error {
	tiled := d.inTiles(part)
	for _, bare := range []image.Rectangle{
		image.Rect(part.Min.X, max(part.Min.Y, d.drawnHeight()), part.Max.X, part.Max.Y),
		image.Rect(max(part.Min.X, d.DeviceWidth()), tiled.Min.Y, part.Max.X, tiled.Max.Y),
	} {
		if !bare.Empty() {
			fill(bare, d.ground())
		}
	}
	if tiled.Empty() {
		return nil
	}
	first, last := d.span(tiled)
	var errs []error
	if d.ahead != nil && d.ahead.over() {
		errs = append(errs, d.halt())
	}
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
	return errors.Join(errors.Join(errs...), d.keep(first, last), d.drawAhead(tiled, first, last))
}

// DrawInto draws into img the part of the document it covers, for a caller that
// shows it on no canvas.
func (d *Document) DrawInto(img *image.RGBA) error {
	return d.Draw(img.Rect, func(r image.Rectangle, c render.Color) {
		draw.Draw(img, r, image.NewUniform(color.RGBA{R: c.R(), G: c.G(), B: c.B(), A: c.A()}), image.Point{}, draw.Src)
	}, func(tile image.Image, at image.Point) {
		draw.Draw(img, tile.Bounds().Add(at), tile, tile.Bounds().Min, draw.Src)
	})
}

// paint makes the display list of the tile at p.
func (d *Document) paint(p place) error {
	if err := d.halt(); err != nil {
		return err
	}
	origin, px := d.origin(p), d.laid.DPR
	part := onerender.Rect{X: float64(origin.X) / px, Y: float64(origin.Y) / px, W: float64(d.laid.deviceWidth()) / px, H: float64(d.tileHeight(p.row)) / px}
	if err := d.page.Paint(&d.list, onerender.PaintOptions{Part: part, Selection: d.sel.paint, DevicePixelRatio: px}); err != nil {
		return fmt.Errorf("htmlview: painting tile %+v: %w", p, err)
	}
	return nil
}

// draw paints the region of the tile at p.
func (d *Document) draw(p place, t *tile, region image.Rectangle) error {
	defer t.drawn(region)
	if err := d.paint(p); err != nil {
		return err
	}
	if err := raster.DrawRegion(t.pix, region, &d.list, d.rasterOptions()); err != nil {
		return fmt.Errorf("htmlview: drawing tile %+v: %w", p, err)
	}
	return nil
}

func (d *Document) rasterOptions() raster.Options {
	return raster.Options{DevicePixelRatio: d.laid.DPR, Background: d.colours.paper.nrgba(), Images: d.page}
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

// atPoint is the document point (x, y), in CSS px, in laid CSS px.
func (d *Document) atPoint(x, y float64) (float64, float64) { return x / d.zoom(), y / d.zoom() }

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
