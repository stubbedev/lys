package onerender

import (
	"context"
	"encoding/base64"
	"math"
	"net/url"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// Nested documents (HTML Standard sections 4.8.5 to 4.8.7 and 15.4.1): an
// iframe, object or embed whose resource is an HTML document shows that
// document, laid out as a page of its own with the element's content box as
// its viewport.

// DocumentResolver returns the source text of the HTML document at an
// absolute address: the src of an iframe or embed, or the data of an object,
// resolved against [Options.BaseURL] with the fragment removed. ok is false
// when the host has no document there; the element then shows what it would
// without one (an image, or nothing). A resolver must not answer for images
// or SVG documents, which stay images. The library never fetches.
type DocumentResolver func(address string) (html string, ok bool)

const (
	// maxFrameDepth is how deep documents nest: a document that embeds
	// itself stops after this many levels.
	maxFrameDepth = 4
	// maxPageFrames is how many nested documents one top-level page holds,
	// at every depth together.
	maxPageFrames = 64
	// maxFrameSide clamps the viewport of a nested document, in CSS px.
	maxFrameSide = 100000
	// maxDataDocument bounds a document given in a data: address.
	maxDataDocument = 16 << 20
)

// frameReg is shared by a top-level page and every document nested in it.
type frameReg struct {
	pages []*Page // the nested pages by slot
}

// frameDoc is the nested page of one element, kept while its inputs stay.
type frameDoc struct {
	slot       int
	page       *Page
	html, addr string
	w, h       float64
	dark       bool
	noScroll   bool
	zoom       float64
	frag       string // the fragment of the address, scrolled to once
	scrolled   bool
}

// frameLoad is the host's answer for the address of a nested document.
type frameLoad struct {
	html string
	ok   bool
}

func isFrameTag(tag string) bool { return tag == "iframe" || tag == "object" || tag == "embed" }

// frameSource returns the document an iframe, object or embed shows, if the
// host has one. An iframe's srcdoc wins over its src; about: addresses and
// empty ones show nothing; a data: address shows a document only for the
// media types text/html and application/xhtml+xml.
func (p *Page) frameSource(id NodeID) (html, addr string, ok bool) {
	t := p.tree
	tag := t.nodes[id].tag
	if !isFrameTag(tag) || t.Kind(id) != NodeElement || t.nodes[id].pseudo != PseudoNone {
		return "", "", false
	}
	if tag == "iframe" {
		if v, has := t.Attr(id, "srcdoc"); has {
			return v, p.documentBase(), true
		}
	}
	name := "src"
	if tag == "object" {
		name = "data"
	}
	v, _ := t.Attr(id, name)
	v = trimSpace(v)
	if v == "" {
		return "", "", false
	}
	if i := strings.IndexByte(v, '#'); i >= 0 && !hasPrefixFold(v, "data:") {
		v = v[:i]
	}
	if v == "" || hasPrefixFold(v, "about:") {
		return "", "", false
	}
	abs := p.resolveURL(v)
	if hasPrefixFold(abs, "about:") {
		return "", "", false
	}
	if hasPrefixFold(abs, "data:") {
		h, ok := dataDocument(abs)
		return h, abs, ok
	}
	if p.opts.Documents == nil {
		return "", "", false
	}
	if r, seen := p.docAnswers[abs]; seen {
		return r.html, abs, r.ok
	}
	h, ok := p.opts.Documents(abs)
	if p.docAnswers == nil {
		p.docAnswers = map[string]frameLoad{}
	}
	if len(p.docAnswers) < 1<<10 {
		p.docAnswers[abs] = frameLoad{html: h, ok: ok}
	}
	return h, abs, ok
}

// hasFrameDoc reports whether the element shows a nested document.
func (p *Page) hasFrameDoc(id NodeID) bool {
	_, _, ok := p.frameSource(id)
	return ok
}

// dataDocument decodes a data: address that holds an HTML or XHTML document
// (RFC 2397 with the percent-decoding and base64 of the Fetch standard).
func dataDocument(u string) (string, bool) {
	rest := u[5:]
	comma := strings.IndexByte(rest, ',')
	if comma < 0 {
		return "", false
	}
	meta, body := rest[:comma], rest[comma+1:]
	isB64 := false
	if i := strings.LastIndexByte(meta, ';'); i >= 0 && asciiLower(trimSpace(meta[i+1:])) == "base64" {
		isB64 = true
		meta = meta[:i]
	}
	if i := strings.IndexByte(meta, ';'); i >= 0 {
		meta = meta[:i]
	}
	switch asciiLower(trimSpace(meta)) {
	case "text/html", "application/xhtml+xml":
	default:
		return "", false
	}
	if len(body) > maxDataDocument {
		return "", false
	}
	dec, err := url.PathUnescape(body)
	if err != nil {
		dec = body
	}
	if isB64 {
		dec = strings.Map(func(r rune) rune {
			if r == ' ' || r == '\t' || r == '\n' || r == '\f' || r == '\r' {
				return -1
			}
			return r
		}, dec)
		dec = strings.TrimRight(dec, "=")
		b, err := base64.RawStdEncoding.DecodeString(dec)
		if err != nil {
			return "", false
		}
		return string(b), true
	}
	return dec, true
}

// frameFor returns the nested page of a frame element for a content box of
// w by h, making it when the inputs changed since it was made. nil means the
// element shows no document: none was given, a limit stopped it, or the
// document could not be loaded.
func (p *Page) frameFor(id NodeID, html, addr, frag string, w, h float64, dark, noScroll bool, zoom float64) *frameDoc {
	if p.fdepth >= maxFrameDepth {
		p.bag.once(DiagLimitExceeded, "nested documents are cut off at a depth of 4")
		return nil
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if w > maxFrameSide {
		w = maxFrameSide
	}
	if h > maxFrameSide {
		h = maxFrameSide
	}
	if fd := p.frames[id]; fd != nil {
		if fd.addr == addr && fd.frag == frag && fd.html == html && fd.w == w && fd.h == h && fd.dark == dark && fd.noScroll == noScroll && fd.zoom == zoom {
			return fd
		}
	}
	reg := p.freg
	if reg == nil {
		reg = &frameReg{}
		p.freg = reg
	}
	fd := p.frames[id]
	if fd == nil {
		if len(reg.pages) >= maxPageFrames {
			p.bag.once(DiagLimitExceeded, "a page holds at most 64 nested documents")
			return nil
		}
		fd = &frameDoc{slot: len(reg.pages)}
		reg.pages = append(reg.pages, nil)
		if p.frames == nil {
			p.frames = map[NodeID]*frameDoc{}
		}
		p.frames[id] = fd
	}
	fd.page = nil
	reg.pages[fd.slot] = nil
	fd.html, fd.addr, fd.frag, fd.scrolled = html, addr, frag, false
	fd.w, fd.h, fd.dark, fd.noScroll, fd.zoom = w, h, dark, noScroll, zoom
	child := p.newFramePage(reg, html, addr, w, h, dark, noScroll, zoom)
	if child == nil {
		return nil
	}
	child.host = &frameHost{parent: p, el: id}
	fd.page = child
	reg.pages[fd.slot] = child
	return fd
}

// frameHandle splits an image handle of a list that holds nested documents:
// the high half names the nested page (1-based slot), the low half is the
// handle in that page. Handles of the page itself are returned unchanged.
func (p *Page) frameHandle(h ImageHandle) (*Page, ImageHandle) {
	if h <= 0xffff || p.freg == nil {
		return p, h
	}
	slot := int(h>>16) - 1
	if slot < 0 || slot >= len(p.freg.pages) || p.freg.pages[slot] == nil {
		return p, 0
	}
	return p.freg.pages[slot], h & 0xffff
}

// paintFrame paints the nested document of a frame element into the content
// box: a clip to the (rounded) box, a translation to its origin and the
// nested page's own items, whose ids carry a salt per frame. It reports
// whether the element shows a document.
func (q *painter) paintFrame(f *Fragment, op *paintOp) bool {
	p := q.p
	if _, _, ok := p.frameSource(f.Node); !ok {
		return false
	}
	g := q.geomOf(f, op.x, op.y)
	cb := g.cb
	if !(cb.W > 0 && cb.H > 0) {
		return true
	}
	fd := p.frameDocOf(f, q.ctx)
	if fd == nil {
		return true
	}
	child := fd.page
	l := q.l
	l.SetNode(f.Node)
	var pushed int
	if g.rc.IsZero() {
		if l.PushClipRect(q.uid(f.Node, partClip, 396), cb) != nil {
			return true
		}
	} else if l.PushClipRoundedRect(q.uid(f.Node, partClip, 396), cb, g.rc) != nil {
		return true
	}
	pushed++
	if l.PushTransform(q.uid(f.Node, partClip, 397), Matrix{1, 0, 0, 1, cb.X, cb.Y}) == nil {
		pushed++
		start := len(l.items)
		salt := ItemID(uint64(fd.slot+1) * 0x9E3779B97F4A7C15)
		oldBias := l.hbias
		l.hbias = ImageHandle((fd.slot + 1) << 16)
		l.frames = true
		cq := &painter{p: child, l: l, dpr: q.dpr, tags: q.tags, pool: child.ppool, ctx: q.ctx, salt: salt}
		if child.ppool == nil {
			child.ppool = &paintPool{}
			cq.pool = child.ppool
		}
		if child.anim != nil {
			child.anim.beginPaint()
		}
		child.paintBody(cq, false)
		if child.anim != nil {
			child.anim.endPaint()
		}
		l.hbias = oldBias
		// The items stand for the frame element as far as a consumer that
		// maps items to nodes can tell: the nested page's node numbers mean
		// nothing here.
		for i := start; i < len(l.items); i++ {
			l.items[i].Node = f.Node
		}
		if cq.err != nil {
			q.err = cq.err
		}
	}
	l.SetNode(f.Node)
	for ; pushed > 0; pushed-- {
		if pushed == 2 {
			l.PopTransform()
		} else {
			l.PopClip()
		}
	}
	return true
}

// frameDocOf returns the nested document of a frame element's fragment, made
// and laid out when it does not exist yet or its inputs changed. Its
// viewport is the content box rounded to device pixels, which does not depend
// on where the box lies, so painting, hit testing and input find the same
// document and its scroll and focus state survive a scroll of the embedder.
// nil means the element shows no document.
func (p *Page) frameDocOf(f *Fragment, ctx context.Context) *frameDoc {
	if f == nil || f.Box == nil || p.tree == nil {
		return nil
	}
	html, addr, ok := p.frameSource(f.Node)
	if !ok {
		return nil
	}
	dpr := p.opts.DevicePixelRatio
	if dpr <= 0 {
		dpr = 1
	}
	w, h := math.Round(f.contW*dpr)/dpr, math.Round(f.contH*dpr)/dpr
	if !(w > 0 && h > 0) {
		return nil
	}
	noScroll := false
	if p.tree.nodes[f.Node].tag == "iframe" {
		if v, has := p.tree.Attr(f.Node, "scrolling"); has {
			switch asciiLower(trimSpace(v)) {
			case "no", "off", "0":
				noScroll = true
			}
		}
	}
	st := f.Box.Style
	fd := p.frameFor(f.Node, html, addr, p.frameFragment(f.Node), w, h, p.frameDark(st), noScroll, st.effZoom())
	if fd == nil || fd.page == nil {
		return nil
	}
	child := fd.page
	if err := child.LayoutContext(ctx); err != nil {
		return nil
	}
	if child.root == nil || child.root.Box == nil {
		return nil
	}
	if !fd.scrolled {
		// Navigating to an address with a fragment scrolls the element it
		// names into view (HTML Standard section 7.4.2.3.3).
		fd.scrolled = true
		if fd.frag != "" && child.doc != nil {
			if n := child.doc.ElementByID(fd.frag); n.Valid() {
				child.scrollToFragment(child.NodeOf(n))
			}
		}
	}
	return fd
}

// frameDark says whether the nested document prefers the dark scheme: the
// scheme of the embedding element, or of the embedding document's root when
// the element's color-scheme is normal (CSS Color Adjust 1 section 2.2).
func (p *Page) frameDark(st *Style) bool {
	v := st.ColorScheme
	if v == "" || asciiLower(trimSpace(v)) == "normal" {
		if p.root != nil && p.root.Box != nil {
			v = p.root.Box.Style.ColorScheme
		}
	}
	return usedDarkScheme(v, p.opts.DarkScheme)
}

// metaColorScheme gives the root element the color-scheme a <meta
// name=color-scheme> names when no rule sets one (HTML Standard section
// 4.2.5.1: the supported color schemes of the document; CSS Color Adjust 1
// section 2.4).
func metaColorScheme(st *Style, root onehtml.Node) {
	if v := trimSpace(st.ColorScheme); v != "" && asciiLower(v) != "normal" {
		return
	}
	d := root.Document()
	if d == nil {
		return
	}
	m, err := d.SelectFirst(`meta[name="color-scheme" i]`)
	if err != nil || !m.Valid() {
		return
	}
	c, _ := m.Get("content")
	c = strings.ReplaceAll(c, ",", " ")
	if c = trimSpace(c); c != "" {
		st.ColorScheme = c
	}
}

// newFramePage makes the page of a nested document and loads its source.
func (p *Page) newFramePage(reg *frameReg, html, addr string, w, h float64, dark, noScroll bool, zoom float64) *Page {
	doc, err := onehtml.ParseBytes([]byte(html), onehtml.WithEncoding("utf-8"))
	if err != nil {
		return nil
	}
	o := p.opts
	o.Width, o.Height, o.Whole = w, h, false
	o.BaseURL = addr
	o.DarkScheme = dark
	if noScroll {
		o.Scrollbars = ScrollbarsHidden
	}
	child := NewPage(o)
	child.freg, child.fdepth = reg, p.fdepth+1
	if zoom != 1 {
		child.baseZoom = zoom
	}
	if err := child.LoadDocument(doc); err != nil {
		return nil
	}
	return child
}

// frameSizeKey says what a measured responsive frame depends on.
type frameSizeKey struct {
	html, addr string
	w          float64
}

type frameSize struct {
	key frameSizeKey
	h   float64
	ok  bool
}

// responsiveFrameHeight is the height an iframe with frame-sizing:
// content-height takes: the height of its document's content, when that
// document asks for it with <meta name=responsive-embedded-sizing> and, for
// another origin, allows the embedder (CSS Sizing 4 section 4, responsive
// iframes). ok is false for every other frame.
func (p *Page) responsiveFrameHeight(id NodeID) (float64, bool) {
	n := &p.tree.nodes[id]
	if n.style == nil {
		return 0, false
	}
	switch n.style.FrameSizing {
	case "content-height", "content-block-size":
	default:
		return 0, false
	}
	html, addr, ok := p.frameSource(id)
	if !ok || p.fdepth >= maxFrameDepth {
		return 0, false
	}
	// The width the document is laid out at: a fixed width of the frame, else
	// the default 300.
	w := 300.0
	if v, ok := fixedLength(n.style.Width); ok && v > 0 {
		w = v
	}
	key := frameSizeKey{html, addr, w}
	if fs, ok := p.frameSizes[id]; ok && fs.key == key {
		return fs.h, fs.ok
	}
	fs := frameSize{key: key}
	if len(p.frameSizes) < maxPageFrames {
		if child := p.newFramePage(p.freg, html, addr, w, 1, false, true, 1); child != nil && child.responsiveEmbedded(p.opts.BaseURL, addr) {
			if err := child.LayoutContext(context.Background()); err == nil {
				child.fragIndex()
				fs.h, fs.ok = math.Max(child.docH, 0), true
			}
		}
		if p.frameSizes == nil {
			p.frameSizes = map[NodeID]frameSize{}
		}
		p.frameSizes[id] = fs
	}
	return fs.h, fs.ok
}

// responsiveEmbedded reports whether the page's document allows responsive
// sizing by an embedder at the address embedder.
func (p *Page) responsiveEmbedded(embedder, own string) bool {
	if p.doc == nil {
		return false
	}
	// A meta element in the body does not count: only the head can ask.
	m, err := p.doc.SelectFirst(`head > meta[name="responsive-embedded-sizing" i]`)
	if err != nil || !m.Valid() {
		return false
	}
	if sameOrigin(embedder, own) {
		return true
	}
	c, _ := m.Get("content")
	for _, tok := range strings.FieldsFunc(c, func(r rune) bool { return r == ';' || r == ',' || r == ' ' }) {
		if list, ok := strings.CutPrefix(asciiLower(tok), "allow-origins="); ok {
			if list == "*" {
				return true
			}
			if u, err := url.Parse(embedder); err == nil && strings.Contains(list, asciiLower(u.Scheme+"://"+u.Host)) {
				return true
			}
		}
	}
	return false
}

// sameOrigin compares the scheme and host of two addresses.
func sameOrigin(a, b string) bool {
	ua, err1 := url.Parse(a)
	ub, err2 := url.Parse(b)
	if err1 != nil || err2 != nil {
		return false
	}
	return ua.Scheme == ub.Scheme && ua.Host == ub.Host
}

// frameFragment returns the fragment of the address a frame element names,
// percent-decoded; "" when there is none or the address is a srcdoc.
func (p *Page) frameFragment(id NodeID) string {
	t := p.tree
	name := "src"
	switch t.nodes[id].tag {
	case "object":
		name = "data"
	case "iframe":
		if _, has := t.Attr(id, "srcdoc"); has {
			return ""
		}
	}
	v, _ := t.Attr(id, name)
	v = trimSpace(v)
	if hasPrefixFold(v, "data:") {
		return ""
	}
	i := strings.IndexByte(v, '#')
	if i < 0 {
		return ""
	}
	f := v[i+1:]
	if d, err := url.PathUnescape(f); err == nil {
		f = d
	}
	return f
}
