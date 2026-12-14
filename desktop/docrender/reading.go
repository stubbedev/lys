package docrender

import (
	"errors"
	"fmt"
	"image"
	"math"
	"time"

	"github.com/stubbedev/lys/lib/third_party/folio/doc"
	"github.com/stubbedev/lys/lib/third_party/folio/gfx"
	"github.com/stubbedev/lys/lib/third_party/folio/html"
	"github.com/stubbedev/lys/lib/third_party/folio/pdf"
	"github.com/stubbedev/lys/lib/third_party/folio/raster"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/i18n"
)

// matrixed is what every kind of folio page maps its own space onto a
// device at a resolution with.
type matrixed interface {
	Matrix(dpi float64) raster.Matrix
}

// Info is what the document says of itself: the size of each page in
// points, the labels a PDF gives its pages and the outline.
func (d *Document) Info() (_ dochelper.Info, err error) {
	what := "reading what " + d.path + " holds"
	defer recovered(&err, what)
	n := d.d.NumPages()
	if n < 1 || n > dochelper.MaxPages {
		return dochelper.Info{}, fmt.Errorf("%w: %s: %d pages", dochelper.ErrDamaged, what, n)
	}
	info := dochelper.Info{Sizes: make([]dochelper.Size, n)}
	for i := range n {
		p, err := d.page(i, what)
		if err != nil {
			return dochelper.Info{}, err
		}
		if info.Sizes[i], err = d.pageSize(p, what); err != nil {
			return dochelper.Info{}, err
		}
	}
	if labels := d.format.labels(); len(labels) == n {
		info.Labels = labels
	}
	info.Layout = d.format.layout
	info.Outline = outline(d.d.Outline(), n)
	return info, nil
}

// format is what a document's own format adds to what folio's document
// says of every format: its page labels, how its pages make it up, and
// the device its pages draw on.
type format struct {
	labels func() []string
	layout dochelper.Layout
	device func(*raster.Pixmap) *gfx.DrawDevice
}

// formatOf is the format of d, read from the document folio opened.
func formatOf(d doc.Document) format {
	switch u := d.Underlying().(type) {
	case *pdf.Document:
		return format{
			labels: u.PageLabels, layout: dochelper.Paged,
			device: func(px *raster.Pixmap) *gfx.DrawDevice { return pdf.NewDrawDevice(u, px) },
		}
	case *html.Document:
		return format{labels: noLabels, layout: layoutOf(u.Kind()), device: gfx.NewDrawDevice}
	}
	return format{labels: noLabels, layout: dochelper.Paged, device: gfx.NewDrawDevice}
}

func noLabels() []string { return nil }

// reflowStrip is the most CSS pixels of a reflowed column one page
// holds: at twice the scale, a strip stays within a tile of
// dochelper.MaxSize.
const reflowStrip = 1024

// reflows reports a book of kind laid out to the reader's width rather
// than on pages of its own: a message.
func reflows(kind html.Kind) bool { return kind == html.KindMail }

// reflow lays a document that reflows out as one column column CSS
// pixels wide, its pages back-to-back stretches of it (dochelper.Reflow);
// any other document keeps its pages. What of it cannot be laid out
// (a picture that does not decode) is left out, as when it is laid out
// on its own pages; one that lays out to no page at all fails.
func (d *Document) reflow(column int) error {
	u, ok := d.d.Underlying().(*html.Document)
	if !ok || !reflows(u.Kind()) {
		return nil
	}
	n, err := u.Layout(&html.LayoutOptions{Width: float32(column), Height: reflowStrip, Continuous: true})
	if n == 0 {
		return classify(fmt.Sprintf("laying %s out %d wide", d.path, column), errors.Join(errors.New("no page"), err))
	}
	d.format.layout = dochelper.Reflow
	return nil
}

// layoutOf is how the pages of a book of kind make it up: a
// workbook's are its sheets, a presentation's its slides.
func layoutOf(kind html.Kind) dochelper.Layout {
	switch kind {
	case html.KindXLSX, html.KindXLS, html.KindXLSB, html.KindODS, html.KindNumbers:
		return dochelper.Sheets
	case html.KindPPTX, html.KindPPT, html.KindODP, html.KindKeynote:
		return dochelper.Slides
	}
	return dochelper.Paged
}

// outline is folio's outline as dochelper's, an entry leading to a page
// the document does not have leading nowhere.
func outline(src []doc.Outline, pages int) []dochelper.Outline {
	if len(src) == 0 {
		return nil
	}
	out := make([]dochelper.Outline, len(src))
	for i, o := range src {
		page := o.Page
		if page < -1 || page >= pages {
			page = -1
		}
		out[i] = dochelper.Outline{Title: o.Title, Page: page, URI: o.URI, Children: outline(o.Children, pages)}
	}
	return out
}

// RenderTile draws tile t of its page, which the document's Info
// allows (dochelper.Info.CheckTile). A tile drawn only in part is
// returned with the error saying what was left out.
func (d *Document) RenderTile(t dochelper.Tile) (_ *image.RGBA, err error) {
	what := fmt.Sprintf("rendering %v of page %d of %s at %g", t.Rect, t.Page+1, d.path, t.Scale)
	defer recovered(&err, what)
	p, err := d.page(t.Page, what)
	if err != nil {
		return nil, err
	}
	m, ok := p.(matrixed)
	if !ok {
		return nil, fmt.Errorf("docrender: %s: a %s page has no device matrix", what, d.d.Kind())
	}
	px := raster.NewPixmap(raster.ModelRGB, t.Rect.Dx(), t.Rect.Dy(), false)
	if px == nil {
		return nil, fmt.Errorf("%w: %s: no room for the tile", dochelper.ErrTooLarge, what)
	}
	px.X, px.Y = t.Rect.Min.X, t.Rect.Min.Y
	px.ClearWhite()
	runErr := p.Run(d.format.device(px), m.Matrix(boundsDPI*t.Scale))
	img := gfx.ToRGBA(px)
	if runErr != nil {
		return img, classify(what, runErr)
	}
	return img, nil
}

// pageSpace maps the space a page's text and links are given in onto
// points from its top left corner: a PDF's and a book's are that space
// already, a drawing's is its own.
func (d *Document) pageSpace(p doc.Page) raster.Matrix {
	if m, ok := p.(matrixed); ok && d.d.Kind() == doc.KindSVG {
		return m.Matrix(boundsDPI)
	}
	return raster.Identity
}

// box is r mapped by m as a dochelper.Box, false for one that is not
// finite.
func box(m raster.Matrix, r raster.Rect) (dochelper.Box, bool) {
	r = m.ApplyRect(r)
	b := dochelper.Box{X0: float64(r.X0), Y0: float64(r.Y0), X1: float64(r.X1), Y1: float64(r.Y1)}
	for _, v := range []float64{b.X0, b.Y0, b.X1, b.Y1} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return dochelper.Box{}, false
		}
	}
	return b, b.X0 <= b.X1 && b.Y0 <= b.Y1
}

// Text is what page i says, line by line, with the box every character
// covers; a character placed nowhere a box can say is left out.
func (d *Document) Text(i int) (_ dochelper.Text, err error) {
	what := fmt.Sprintf("reading the text of page %d of %s", i+1, d.path)
	defer recovered(&err, what)
	p, err := d.page(i, what)
	if err != nil {
		return dochelper.Text{}, err
	}
	st, err := p.StructuredText()
	if st == nil {
		return dochelper.Text{}, classify(what, err)
	}
	m := d.pageSpace(p)
	var text dochelper.Text
	for _, b := range st.Blocks {
		for _, l := range b.Lines {
			line := dochelper.Line{Chars: make([]dochelper.Char, 0, len(l.Chars))}
			for _, c := range l.Chars {
				if bx, ok := box(m, c.Quad.Bounds()); ok {
					line.Chars = append(line.Chars, dochelper.Char{Rune: c.Rune, Box: bx})
				}
			}
			if len(line.Chars) > 0 {
				text.Lines = append(text.Lines, line)
			}
		}
	}
	if err != nil {
		return text, classify(what, err)
	}
	return text, nil
}

// Links are where page i leads: to a page of the document, out of it
// to a URI, or to a file it carries; a link leading nowhere, or
// covering no area a box can say, is left out.
func (d *Document) Links(i int) (_ []dochelper.Link, err error) {
	what := fmt.Sprintf("reading the links of page %d of %s", i+1, d.path)
	defer recovered(&err, what)
	p, err := d.page(i, what)
	if err != nil {
		return nil, err
	}
	m := d.pageSpace(p)
	n := d.d.NumPages()
	var links []dochelper.Link
	for _, l := range p.Links() {
		bx, ok := box(m, l.Rect)
		switch {
		case !ok:
		case l.URI != "":
			links = append(links, dochelper.Link{Box: bx, Page: -1, URI: l.URI})
		case l.Attachment != "":
			links = append(links, dochelper.Link{Box: bx, Page: -1, Attachment: l.Attachment})
		case l.Page >= 0 && l.Page < n:
			links = append(links, dochelper.Link{Box: bx, Page: l.Page})
		}
	}
	return links, nil
}

// Attachment is the file the document carries at path, which a link of
// it names.
func (d *Document) Attachment(path string) (_ []byte, err error) {
	what := "reading the attachment " + path + " of " + d.path
	defer recovered(&err, what)
	b, err := d.d.Attachment(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return b, nil
}

// opened is what a Reader serves the pages of: a document, or a font
// file's specimen.
type opened interface {
	Info() (dochelper.Info, error)
	RenderTile(t dochelper.Tile) (*image.RGBA, error)
	Text(page int) (dochelper.Text, error)
	Links(page int) ([]dochelper.Link, error)
	Attachment(path string) ([]byte, error)
	reflow(column int) error
	Close() error
}

var (
	_ opened = (*Document)(nil)
	_ opened = (*specimen)(nil)
)

// Reader reads one document for a serving helper: the dochelper.Handler
// lys-docthumb serves with. A font file it opens as its specimen, every
// other file as a document.
type Reader struct {
	o    html.Options
	w    words
	path string
	d    opened
}

// NewReader is a Reader composing what a document does not hold, and a
// font's specimen, in the first of langs the shell's catalogues have,
// English without one, with its times in zone.
func NewReader(zone *time.Location, langs []i18n.LangID) (*Reader, error) {
	w, err := wordsOf(langs)
	if err != nil {
		return nil, err
	}
	return &Reader{o: html.Options{Zone: zone, Words: w}, w: w}, nil
}

var _ dochelper.Handler = (*Reader)(nil)

// Open opens the document o names, read at the moment now, and is
// what it holds: one that reflows laid out as one column at o's
// column, given one.
func (r *Reader) Open(o dochelper.Opening, now time.Time) (dochelper.Info, error) {
	path := o.Path
	if r.d != nil {
		return dochelper.Info{}, fmt.Errorf("docrender: opening %s with %s open", path, r.path)
	}
	d, err := r.open(o, now)
	if err != nil {
		return dochelper.Info{}, err
	}
	if o.Column > 0 {
		if err := d.reflow(o.Column); err != nil {
			return dochelper.Info{}, errors.Join(err, d.Close())
		}
	}
	info, err := d.Info()
	if err != nil {
		return dochelper.Info{}, errors.Join(err, d.Close())
	}
	r.path, r.d = path, d
	return info, nil
}

// open opens the file at path, read at the moment now: a font file as
// its specimen, any other as a document.
func (r *Reader) open(op dochelper.Opening, now time.Time) (opened, error) {
	if dochelper.FontFile(op.Path) {
		return openSpecimen(op.Path, r.w)
	}
	o := r.o
	o.Now, o.Heading = now, headings[op.Heading]
	return Open(op.Path, o)
}

var headings = map[dochelper.Heading]html.Heading{dochelper.HeadingShown: html.HeadingShown, dochelper.HeadingOmitted: html.HeadingOmitted}

// Render draws tile t.
func (r *Reader) Render(t dochelper.Tile) (*image.RGBA, error) { return r.d.RenderTile(t) }

// Text is what a page says.
func (r *Reader) Text(page int) (dochelper.Text, error) { return r.d.Text(page) }

// Links are where a page leads.
func (r *Reader) Links(page int) ([]dochelper.Link, error) { return r.d.Links(page) }

// Attachment is the file the document carries at path.
func (r *Reader) Attachment(path string) ([]byte, error) { return r.d.Attachment(path) }

// Close closes the document.
func (r *Reader) Close() error {
	if r.d == nil {
		return nil
	}
	d := r.d
	r.path, r.d = "", nil
	return d.Close()
}
