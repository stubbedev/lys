package html

import (
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"sync"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/stubbedev/lys/lib/third_party/folio/gfx"
	"github.com/stubbedev/lys/lib/third_party/folio/raster"
)

// pxPerPoint is what a CSS pixel is worth: 96 to the inch against 72.
const pxPerPoint = 72.0 / 96.0

// LayoutOptions is the page a book is laid out onto.
type LayoutOptions struct {
	// Width and Height are the page in CSS pixels, 96 to the inch. Zero is
	// the size the document asks for, and 800 by 1200 for one that asks for
	// none, which is a page of about eight inches by twelve.
	Width, Height float32
	// Margin is what is left blank around the text, in CSS pixels.
	Margin float32
	// Margins, when any is set, are what is left blank on each side,
	// top, right, bottom and left, in place of Margin: a page set up as
	// a word processor sets it up.
	Margins [4]float32
	// FontSize is the size the reader is set to, which every relative length
	// resolves against. Zero is 16.
	FontSize float32
	// UserSheet is a stylesheet over the user agent's and under the book's own.
	UserSheet *Stylesheet
	// Continuous makes each page of a horizontal part as tall as the
	// stretch of its column it holds, with its top and bottom margins,
	// Height bounding the stretch: pages a reader shows back to back read
	// as the one column, with no blank where a page break fell.
	Continuous bool
}

func (o *LayoutOptions) or(def *LayoutOptions) LayoutOptions {
	v := *def
	if o != nil {
		v = *o
		if v.Width <= 0 {
			v.Width = def.Width
		}
		if v.Height <= 0 {
			v.Height = def.Height
		}
		if v.FontSize <= 0 {
			v.FontSize = def.FontSize
		}
	}
	if v.Width <= 0 {
		v.Width = 800
	}
	if v.Height <= 0 {
		v.Height = 1200
	}
	if v.FontSize <= 0 {
		v.FontSize = DefaultFontSize
	}
	if v.Margin < 0 {
		v.Margin = 0
	}
	if v.Margins == ([4]float32{}) && o != nil && o.Width <= 0 && o.Height <= 0 && o.Margin == 0 {
		v.Margins = def.Margins
	}
	return v
}

// box is the column a page holds: where it starts from the page's left
// and top edges, and how wide and tall it is.
func (o LayoutOptions) box() (left, top, w, h float32) {
	if o.Margins != ([4]float32{}) {
		t, r, b, l := o.Margins[0], o.Margins[1], o.Margins[2], o.Margins[3]
		return l, t, o.Width - l - r, o.Height - t - b
	}
	return o.Margin, o.Margin, o.Width - float32(2*o.Margin), o.Height - float32(2*o.Margin)
}

// laidPart is one part of the spine after it has been laid out.
type laidPart struct {
	path string
	// root is the part's box tree, nil for a chapter, which rootOf lays out again.
	root *box
	// item and opt are what the chapter was laid out from.
	item Item
	opt  LayoutOptions
	// tops are where each page of the part starts down the column.
	tops []float32
	// height is how far the column reaches.
	height float32
	// vertical is a part whose lines run down and whose pages run right to left.
	vertical bool
	// anchors are where down the column each element a link can name begins.
	anchors map[string]float32
	// spans are the lines the part was paginated by, kept to paginate it
	// again round the notes at its pages' feet.
	spans []lineSpan
	// zoom is the scale the part is shown at, its column laid out that
	// much narrower and drawn that much larger; 0 is 1.
	zoom float32
}

// scale is the scale the part is shown at.
func (p *laidPart) scale() float32 {
	if p == nil || p.zoom <= 0 {
		return 1
	}
	return p.zoom
}

// The scales a part may be shown at, as a sheet's view sets them.
const (
	minZoom = 0.1
	maxZoom = 4
)

// zoomOf is the scale the part at path is shown at: the one the
// document gives it within minZoom and maxZoom, else 1.
func (d *Document) zoomOf(path string) float32 {
	if z, ok := d.zooms[path]; ok && z >= minZoom && z <= maxZoom {
		return z
	}
	return 1
}

// Page is one page of a laid out book.
type Page struct {
	doc  *Document
	part *laidPart
	num  int
	// top and bottom bound the part of the column the page shows, in CSS pixels.
	// bottom is where the next page starts, not top plus the page height.
	top, bottom float32
	natural     gfx.Natural
	count       pageCount
}

// Layout lays the book out onto pages of a size and returns how many it
// makes. NumPages and Page call it with nil options when a caller has not, so
// it is only needed to choose the page; calling it again with another size
// lays the book out afresh. Pages may be rendered from several goroutines at
// once, but not while another Layout is running.
func (d *Document) Layout(o *LayoutOptions) (int, error) {
	opt := o.or(&d.natural)
	d.pics.Bytes = d.ImageCacheBytes
	if _, _, cw, ch := opt.box(); cw <= 0 || ch <= 0 {
		return 0, fmt.Errorf("%w: page %gx%g leaves no room", ErrInvalid, opt.Width, opt.Height)
	}

	var parts []*laidPart
	var pages []*Page
	var errs []error
	natural := o == nil || o.Width <= 0 && o.Height <= 0 && o.Margin == 0 && o.Margins == ([4]float32{})
	whole := opt
	for _, it := range d.Spine() {
		opt := whole
		if sect, ok := d.sections[it.Path]; ok && natural {
			opt = sect
			if opt.Width <= 0 || opt.Height <= 0 {
				opt.Width, opt.Height = whole.Width, whole.Height
			}
			opt.FontSize, opt.UserSheet = whole.FontSize, whole.UserSheet
		}
		_, _, cw, ch := opt.box()
		if cw <= 0 || ch <= 0 {
			errs = append(errs, fmt.Errorf("%w: page %gx%g of %s leaves no room", ErrInvalid, opt.Width, opt.Height, it.Path))
			continue
		}
		media := Media{Width: cw, Height: ch, FontSize: opt.FontSize}
		if !it.IsChapter() {
			p, err := d.imagePart(it, opt, cw, ch)
			if err != nil {
				errs = append(errs, err)
			}
			if p != nil {
				parts = append(parts, p)
				pages = append(pages, &Page{doc: d, part: p, num: len(pages), bottom: p.height})
			}
			continue
		}
		p, root, perrs := d.layPart(it, opt, media)
		errs = append(errs, perrs...)
		if p == nil {
			continue
		}
		if m := d.running[it.Path]; m != nil && len(m.footnotes) > 0 && !p.vertical {
			p.tops = m.paginate(d, p, opt)
		}
		d.keepPart(p, root)
		parts = append(parts, p)
		for i, top := range p.tops {
			bottom := p.height
			if i+1 < len(p.tops) {
				bottom = p.tops[i+1]
			}
			pages = append(pages, &Page{doc: d, part: p, num: len(pages), top: top, bottom: max(bottom, top+1)})
		}
	}
	countPages(pages, d.running)
	d.layoutMu.Lock()
	d.parts, d.pages, d.laidOut = parts, pages, true
	d.layoutMu.Unlock()
	return len(pages), errors.Join(errs...)
}

// layPart lays one chapter out and returns its pages and its box tree apart, nil for an empty one.
func (d *Document) layPart(it Item, opt LayoutOptions, media Media) (*laidPart, *box, []error) {
	root, err := d.ParsePart(it.Path)
	if err != nil {
		return nil, nil, []error{err}
	}
	return d.layRoot(it, root, opt, media)
}

// layRoot lays out the parsed markup root of the part it names.
func (d *Document) layRoot(it Item, root *Node, opt LayoutOptions, media Media) (*laidPart, *box, []error) {
	_, _, cw, ch := opt.box()
	sheets := d.Stylesheets(it.Path, root)
	if opt.UserSheet != nil {
		sheets = append(sheets[:1:1], append([]*Stylesheet{opt.UserSheet}, sheets[1:]...)...)
	}
	st := Cascade(root, media, sheets...)
	vertical := writingOf(root, st).Vertical()
	colw, pageLen := cw, ch
	if vertical {
		colw, pageLen = ch, cw
	}
	zoom := d.zoomOf(it.Path)
	colw, pageLen = colw/zoom, pageLen/zoom
	l := &layout{doc: d, path: it.Path, fonts: newFontSet(d, sheets), vertical: vertical,
		cbh: pageLen, pw: colw, ph: pageLen}
	l.run(buildBoxes(root, st), colw)
	if len(l.spans) == 0 {
		return nil, nil, l.errs
	}
	return &laidPart{path: it.Path, item: it, opt: opt, tops: paginate(l.spans, pageLen), spans: l.spans,
		height: l.y, vertical: vertical, anchors: anchorsOf(root, l.root), zoom: zoom}, l.root, l.errs
}

// maxLaidParts bounds the chapters kept laid out at once.
const maxLaidParts = 8

// laid is one chapter's box tree, built once however many pages ask for it.
type laid struct {
	once sync.Once
	root *box
}

// keepPart puts a chapter's box tree in the cache, dropping the least recently used.
func (d *Document) keepPart(p *laidPart, root *box) *laid {
	d.partMu.Lock()
	defer d.partMu.Unlock()
	e, ok := d.laid[p]
	if !ok {
		e = &laid{}
		if root != nil {
			e.once.Do(func() { e.root = root })
		}
		if d.laid == nil {
			d.laid = map[*laidPart]*laid{}
		}
		d.laid[p] = e
	}
	if i := slices.Index(d.recent, p); i >= 0 {
		d.recent = slices.Delete(d.recent, i, i+1)
	}
	d.recent = append(d.recent, p)
	for len(d.recent) > maxLaidParts {
		delete(d.laid, d.recent[0])
		d.recent = d.recent[1:]
	}
	return e
}

// rootOf is the box tree of a part, laid out again when the cache no longer has it.
func (d *Document) rootOf(p *laidPart) *box {
	if p.root != nil || p.item.Path == "" {
		return p.root
	}
	e := d.keepPart(p, nil)
	e.once.Do(func() {
		o := p.opt
		_, _, cw, ch := o.box()
		media := Media{Width: cw, Height: ch, FontSize: o.FontSize}
		_, e.root, _ = d.layPart(p.item, o, media)
	})
	return e.root
}

// PageOf is the page a place in the book is on: the part path names and, in
// it, the element fragment names, counting from zero. A fragment the part
// does not have leads to the part's first page, and a part the book does not
// lay out to -1.
func (d *Document) PageOf(path, fragment string) int {
	d.autoLayout()
	d.layoutMu.Lock()
	defer d.layoutMu.Unlock()
	for i, pg := range d.pages {
		if pg.part.path != path {
			continue
		}
		y, ok := pg.part.anchors[fragment]
		if !ok {
			return i
		}
		for j := i; j < len(d.pages) && d.pages[j].part == pg.part; j++ {
			if y < d.pages[j].bottom {
				return j
			}
		}
		return i
	}
	return -1
}

// anchorsOf finds where each element with an id begins, taking an element
// that made no box of its own from the nearest one around it.
func anchorsOf(root *Node, top *box) map[string]float32 {
	at := map[*Node]float32{}
	var boxes func(b *box, y float32)
	boxes = func(b *box, y float32) {
		if b.kind == blockBox || b.kind == imageBox {
			y = b.y
		}
		if b.node != nil {
			if _, ok := at[b.node]; !ok {
				at[b.node] = y
			}
		}
		for _, k := range b.kids {
			boxes(k, y)
		}
	}
	if top != nil {
		boxes(top, 0)
	}
	out := map[string]float32{}
	var nodes func(n *Node, y float32)
	nodes = func(n *Node, y float32) {
		if v, ok := at[n]; ok {
			y = v
		}
		if n.Type == xhtml.ElementNode {
			for _, name := range [...]string{"id", "name"} {
				if id := Attr(n, name); id != "" {
					if _, ok := out[id]; !ok {
						out[id] = y
					}
				}
			}
		}
		for k := n.FirstChild; k != nil; k = k.NextSibling {
			nodes(k, y)
		}
	}
	nodes(root, 0)
	return out
}

// autoLayout lays the book out at the size it asks for, or the default one,
// for a caller that goes straight to a page.
func (d *Document) autoLayout() {
	d.autoMu.Lock()
	defer d.autoMu.Unlock()
	d.layoutMu.Lock()
	done := d.laidOut
	d.layoutMu.Unlock()
	if !done {
		d.Layout(nil)
	}
}

// writingOf is the writing mode a part is laid out in, which is what its root
// element or its body asks for.
func writingOf(root *Node, st Styles) Writing {
	out := WritingHorizontal
	n := 0
	Walk(root, func(k *Node) bool {
		if k.Type != xhtml.ElementNode || n >= 2 {
			return n < 2
		}
		if w := st.Of(k).Writing; w != WritingHorizontal {
			out = w
		}
		if k.DataAtom == atom.Body {
			n = 2
		} else {
			n++
		}
		return true
	})
	return out
}

// imagePart makes a page of a spine item that is a picture rather than a
// document, which is how a comic and a picture book are written, and of one
// that is a drawing, which is how a pre-paginated book puts SVG in its spine.
func (d *Document) imagePart(it Item, opt LayoutOptions, cw, ch float32) (*laidPart, error) {
	if !strings.HasPrefix(it.Type, "image/") {
		return nil, nil
	}
	raw, err := d.Read(it.Path)
	if err != nil {
		return nil, err
	}
	vis, err := d.visualOf(it.Path, raw, cw, ch)
	if err != nil {
		return nil, err
	}
	w, h := vis.w, vis.h
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("%w: %s is empty", ErrInvalid, it.Path)
	}
	// A drawing is scaled up to the page as well as down: it is the page,
	// not a picture placed on one, and it loses nothing by being enlarged.
	s := min(cw/w, ch/h)
	if s < 1 || vis.art != nil {
		w, h = float32(w*s), float32(h*s)
	}
	root := &box{style: &Style{}, w: cw, h: ch}
	root.lines = []lineBox{{
		h: h, baseline: h,
		frags: []frag{{x: float32((cw - w) / 2), w: w, h: h, vis: vis, style: root.style}},
	}}
	return &laidPart{path: it.Path, opt: opt, root: root, tops: []float32{0}, height: h}, nil
}

// NumPages is how many pages the last Layout made. A book that has not been
// laid out is laid out first, at the size it asks for or the default one.
func (d *Document) NumPages() int {
	d.autoLayout()
	d.layoutMu.Lock()
	defer d.layoutMu.Unlock()
	return len(d.pages)
}

// Page returns one page of the book, laying it out when nothing else has.
func (d *Document) Page(i int) (*Page, error) {
	d.autoLayout()
	d.layoutMu.Lock()
	defer d.layoutMu.Unlock()
	if len(d.pages) == 0 {
		return nil, fmt.Errorf("%w: the book has no pages", ErrInvalid)
	}
	if i < 0 || i >= len(d.pages) {
		return nil, fmt.Errorf("%w: page %d of %d", ErrNotFound, i, len(d.pages))
	}
	return d.pages[i], nil
}

// Number is where the page sits in the book, counting from zero.
func (p *Page) Number() int { return p.num }

// Path is the part of the spine the page came out of.
func (p *Page) Path() string { return p.part.path }

// matter is page p's headers, footers and pinned drawings, laid out
// with o and placed, nil for a page of a part with none.
func (p *Page) matter(o LayoutOptions) []placedMatter {
	m := p.doc.running[p.part.path]
	if m == nil {
		return nil
	}
	return m.placed(p, o)
}

// options are the layout options page p was laid out with: its part's,
// which a section's page setup may give it.
func (p *Page) options() LayoutOptions { return p.part.opt }

// Bounds returns the page in points.
func (p *Page) Bounds() raster.Rect {
	o := p.options()
	return raster.Rect{X1: float32(o.Width * pxPerPoint), Y1: float32(p.height(o) * pxPerPoint)}
}

// height is the page's height in CSS pixels laid out with o: the page's
// own, or, continuous, the stretch of column it holds with its margins.
func (p *Page) height(o LayoutOptions) float32 {
	if !o.Continuous || p.part.vertical {
		return o.Height
	}
	_, _, _, ch := o.box()
	return o.Height - ch + float32((p.bottom-p.top)*p.part.scale())
}

// Matrix returns the transform from page space to a device at a resolution.
func (p *Page) Matrix(dpi float64) raster.Matrix {
	s := float32(dpi / 72)
	return raster.Scale(s, s)
}

// DeviceBounds is the page at a resolution, in whole pixels.
func (p *Page) DeviceBounds(dpi float64) raster.Rect {
	r := p.Matrix(dpi).ApplyRect(p.Bounds())
	return raster.Rect{
		X0: float32(math.Floor(float64(r.X0))), Y0: float32(math.Floor(float64(r.Y0))),
		X1: float32(math.Ceil(float64(r.X1))), Y1: float32(math.Ceil(float64(r.Y1))),
	}
}

// Run draws the page through a device, from page space in points to the device.
func (p *Page) Run(dev gfx.Device, ctm raster.Matrix) error {
	o := p.options()
	m := raster.Concat(p.pageMatrix(o), ctm)
	placed := p.matter(o)
	errs := drawMatter(placed, true, dev, ctm)
	r := &painter{dev: dev, ctm: m, top: p.top, bottom: p.bottom, vertical: p.part.vertical}
	r.walk(p.doc.rootOf(p.part))
	errs = append(errs, r.errs...)
	errs = append(errs, drawMatter(placed, false, dev, ctm)...)
	return errors.Join(errs...)
}

// pageMatrix maps the column the part was laid out in onto the page, in
// points, scaled as the part is shown.
func (p *Page) pageMatrix(o LayoutOptions) raster.Matrix {
	left, top, cw, _ := o.box()
	z := p.part.scale()
	s := float32(pxPerPoint * z)
	if p.part != nil && p.part.vertical {
		// The lines run down the page and the pages run right to left: the
		// column turns a quarter and starts at the right edge.
		return raster.Matrix{
			B: s, C: -s,
			E: float32((left + cw + float32(p.top*z)) * pxPerPoint), F: float32(top * pxPerPoint),
		}
	}
	return raster.Matrix{
		A: s, D: s,
		E: float32(left * pxPerPoint), F: float32((top - float32(p.top*z)) * pxPerPoint),
	}
}

// ImageDPI renders the page at a resolution.
func (p *Page) ImageDPI(dpi float64) (*image.RGBA, error) {
	x0, y0, x1, y1 := p.DeviceBounds(dpi).Outer()
	w, h := x1-x0, y1-y0
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("%w: page is %dx%d", ErrInvalid, w, h)
	}
	if lim := p.doc.pixelLimit(); lim >= 0 && int64(w)*int64(h) > int64(lim) {
		return nil, fmt.Errorf("%w: %dx%d is over the pixel limit of %d", ErrUnsupported, w, h, lim)
	}
	px := raster.NewPixmap(raster.ModelRGB, w, h, false)
	px.ClearWhite()
	dev := gfx.NewDrawDevice(px)
	if err := p.Run(dev, p.Matrix(dpi)); err != nil {
		return nil, err
	}
	dev.Close()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		src := px.Samples[y*px.Stride:]
		dst := img.Pix[y*img.Stride:]
		for x := range w {
			dst[x*4], dst[x*4+1], dst[x*4+2], dst[x*4+3] = src[x*3], src[x*3+1], src[x*3+2], 255
		}
	}
	return img, nil
}

// ImageBands renders the page as ImageDPI does, rows at a time, and hands
// each band to fn in order from the top. A band's Rect is its place in the
// image ImageDPI returns, valid only until fn returns, and a dpi of zero or
// less is the resolution and the crop of Image. The pixel limit bounds a
// band, not the page, and rows of zero or less is as many as it allows. An
// error from fn stops the render and is returned.
func (p *Page) ImageBands(dpi float64, rows int, fn func(*image.RGBA) error) error {
	var box raster.Rect
	crop := false
	if dpi <= 0 {
		dpi, box, crop = p.naturalDPI()
	}
	x0, y0, x1, y1 := p.DeviceBounds(dpi).Outer()
	r := image.Rect(x0, y0, x1, y1)
	if r.Empty() {
		return fmt.Errorf("%w: page is %dx%d", ErrInvalid, r.Dx(), r.Dy())
	}
	if crop {
		if c := gfx.CropRect(box, dpi).Add(r.Min).Intersect(r); !c.Empty() {
			r = c
		}
	}
	lim := p.doc.pixelLimit()
	if rows = gfx.BandRows(r.Dx(), r.Dy(), rows, lim); rows == 0 {
		return fmt.Errorf("%w: a row of %d is over the pixel limit of %d", ErrUnsupported, r.Dx(), lim)
	}
	list := gfx.NewListDevice()
	if err := p.Run(list, p.Matrix(dpi)); err != nil {
		return err
	}
	err := list.DrawBands(r, raster.ModelRGB, false, rows, 1, func(px *raster.Pixmap) gfx.Device {
		return gfx.NewDrawDevice(px)
	}, gfx.RGBABands(image.Pt(x0, y0), fn))
	if errors.Is(err, gfx.ErrUnsupported) {
		err = fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	return err
}

func (p *Page) naturalDPI() (float64, raster.Rect, bool) {
	return p.natural.Get(func() (float64, raster.Rect, bool) {
		st, _ := p.StructuredTextOptions(&TextOptions{Images: true})
		return gfx.NaturalDPI(st, p.Bounds(), gfx.BookCropArea, p.doc.pixelLimit())
	})
}

// NaturalDPI is the resolution Image renders the page at.
func (p *Page) NaturalDPI() float64 {
	dpi, _, _ := p.naturalDPI()
	return dpi
}

// Image renders the page at the resolution its own content is in. A page with
// no text whose largest image covers a quarter of it is cropped to that image.
func (p *Page) Image() (*image.RGBA, error) {
	dpi, box, crop := p.naturalDPI()
	img, err := p.ImageDPI(dpi)
	if img == nil || !crop {
		return img, err
	}
	return gfx.CropTo(img, box, dpi), err
}

// Text returns what the page says, a line of the text for each line box.
func (p *Page) Text() (string, error) {
	placed := p.matter(p.options())
	t := &textCollector{}
	for _, pl := range placed {
		if pl.layer.before() {
			t.top, t.bottom = -unbounded, unbounded
			t.walk(pl.root)
		}
	}
	t.top, t.bottom = p.top, p.bottom
	t.walk(p.doc.rootOf(p.part))
	for _, pl := range placed {
		if !pl.layer.before() {
			t.top, t.bottom = -unbounded, unbounded
			t.walk(pl.root)
		}
	}
	return t.b.String(), errors.Join(t.errs...)
}

// textCollector reads the text off the lines of one page.
type textCollector struct {
	b           strings.Builder
	errs        []error
	top, bottom float32
}

// inlineBlock reads an inline block in its line: its words, apart
// from what follows them on the line when more does.
func (t *textCollector) inlineBlock(b *box, more bool) {
	in := &textCollector{top: -unbounded, bottom: unbounded}
	in.walk(b)
	t.errs = append(t.errs, in.errs...)
	words := strings.Fields(in.b.String())
	if len(words) == 0 {
		return
	}
	t.b.WriteString(strings.Join(words, " "))
	if more {
		t.b.WriteByte(' ')
	}
}

func (t *textCollector) walk(b *box) {
	if b == nil || (b.reach > b.y && (b.y >= t.bottom || b.reach <= t.top)) {
		return
	}
	// The cells of a row are read across it rather than one under the other,
	// so the row ends the line and the cells are separated by a tab.
	if b.style != nil && b.style.Display == DisplayTableRow {
		n := t.b.Len()
		for i, k := range b.kids {
			if i > 0 {
				t.b.WriteByte('\t')
			}
			t.row(k)
		}
		if t.b.Len() > n {
			t.b.WriteByte('\n')
		}
		return
	}
	if len(b.lines) > 0 {
		for i := range b.lines {
			ln := &b.lines[i]
			if ln.y >= t.bottom || ln.y+ln.h <= t.top {
				continue
			}
			n := t.b.Len()
			for j := range ln.frags {
				f := &ln.frags[j]
				if f.tab {
					t.b.WriteByte('\t')
				} else {
					t.b.WriteString(f.text)
				}
				if f.sub != nil {
					t.inlineBlock(f.sub, j+1 < len(ln.frags))
				}
				// A drawing carries text of its own, which is all a page
				// whose spine item is one has to say.
				if f.vis != nil && f.vis.art != nil {
					s, err := f.vis.art.Text()
					t.b.WriteString(s)
					if err != nil {
						t.errs = append(t.errs, err)
					}
				}
			}
			if t.b.Len() > n {
				t.b.WriteByte('\n')
			}
		}
		// The rest of the children are the inline boxes the lines were made of,
		// and say nothing the lines do not, bar the floated and placed ones,
		// laid out on their own; an inline block is read in its line.
		for _, k := range b.kids {
			if k.floated() || k.placed() {
				t.walk(k)
			}
		}
		return
	}
	for _, k := range b.kids {
		t.walk(k)
	}
}

// row reads one cell, which is a block whose lines run together.
func (t *textCollector) row(b *box) {
	if b == nil {
		return
	}
	for i := range b.lines {
		ln := &b.lines[i]
		if ln.y >= t.bottom || ln.y+ln.h <= t.top {
			continue
		}
		for j := range ln.frags {
			t.b.WriteString(ln.frags[j].text)
		}
	}
	for _, k := range b.kids {
		if len(b.lines) == 0 || k.ownFlow() {
			t.row(k)
		}
	}
}

// defaultPixelLimit is the pixel area a page may allocate when PixelLimit is zero.
const defaultPixelLimit = 1 << 28

func (d *Document) pixelLimit() int {
	if d.PixelLimit == 0 {
		return defaultPixelLimit
	}
	return d.PixelLimit
}
