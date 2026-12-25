package onerender

import (
	"context"
	"errors"
	"image"
	"math"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// Options configure a [Page].
type Options struct {
	// Width and Height are the viewport in CSS px (default 1280 by 720).
	Width, Height float64
	// DevicePixelRatio is device pixels per CSS px (default 1). Border widths
	// snap down to whole device pixels (minimum one) and boxes snap to device
	// pixels when painted.
	DevicePixelRatio float64
	// Fonts supplies the faces text is shaped with. Nothing is read from the
	// system. Nil means [NewRegisteredFonts]: every font package the program
	// imports (the default fonts, an opt-in script, CJK or emoji package). If
	// none is imported the set is empty, text takes no room, and the page
	// notes one [DiagMissingGlyph] diagnostic that says so. To lay out with no
	// fonts on purpose, pass &Fonts{}. A library should pass an explicit set
	// built with [NewFonts] so the host program's imports do not change its
	// output.
	Fonts *Fonts
	// Resources returns the bytes a url names (images, style sheets). The
	// library never fetches; a nil Resources resolves only data: URLs.
	// @font-face fonts load synchronously through it too; font-display is
	// recorded but never delays or swaps text, so a font that loads always
	// applies, optional included.
	Resources Resolver
	// Documents returns the source text of an HTML document by absolute
	// address, for an iframe, object or embed that names one (see
	// [DocumentResolver]). Nil means only srcdoc and data: documents show.
	Documents DocumentResolver
	// Print evaluates media queries for print instead of screen.
	Print bool
	// DarkScheme, ReducedMotion select the matching media preferences.
	DarkScheme, ReducedMotion bool
	// HostCanvas says that the host paints what the document lies on: a
	// dark root without a background then paints no canvas of its own.
	HostCanvas bool
	// HostControls says that a user style sheet of the host colours the
	// controls of forms: they are drawn in the background and border it gives
	// them, not in a native face.
	HostControls bool
	// NoMotion is for a host that never moves the page's clock: a changed
	// style shows at once, whatever transition it names, and no animation
	// runs.
	NoMotion bool
	// Whole says that the host shows the page whole, as a mail reader does a
	// message, and not through a viewport that moves over it: the viewport
	// neither scrolls nor bounds hit testing, a box whose position is fixed or
	// sticky stays where the flow puts it, and a fixed background moves with
	// its box. The viewport's size is what lengths and media queries read.
	Whole bool
	// NoUserAgentStyles lays the document out without the user-agent style
	// sheet.
	NoUserAgentStyles bool
	// Limits bound the work done on hostile input.
	Limits Limits
	// keepFormLook keeps the default look of form controls when the user-agent
	// style sheet is off: a builder's tree spells out everything else.
	keepFormLook bool
	// BaseURL is the address of the document, against which relative
	// references to images, style sheets and fonts resolve before the
	// resolver is asked (a base element with an href changes it). Empty
	// means references go to the resolver as written.
	BaseURL string
	// Images are decoded images by address. They answer for their address
	// before Resources is asked, so they replace what it would give, and their
	// size is the image's natural size.
	Images map[string]image.Image
	// ImageSource, when set, is asked for every image address the document
	// names (resolved against BaseURL) after Images and before Resources and
	// data: URLs. It answers with the natural size and either an opaque handle
	// (a GPU host that keeps its own textures) or the pixels. See [ImageInfo].
	ImageSource func(address string) (ImageInfo, bool)
	// Pictures, when set, decodes every picture the document names that
	// ImageSource does not answer for: the page itself decodes none, and
	// reads no file that would have it decode one, neither an SVG image nor
	// an @font-face font. An image that shapes a float (shape-outside),
	// whose pixels the layout itself needs, is one that does not load. See
	// [PictureSource].
	Pictures PictureSource
	// WordClaim is the most px a word that may break anywhere
	// (overflow-wrap: anywhere, word-break: break-word) counts towards the
	// min-content width of what holds it: a table column keeps a shorter
	// word whole and is not as wide as a longer one. At 0, the default, a
	// word counts its widest character (CSS Text 3 section 5.5).
	WordClaim float64
	// Scrollbars chooses whether scrollbars take room in layout (default
	// [ScrollbarsHidden]).
	Scrollbars ScrollbarMode
	// Scripting says the host runs scripts. A canvas is then a replaced
	// element with the bitmap's size (300 by 150 unless its width and height
	// attributes say otherwise). The default, off, renders the canvas's
	// fallback content in its place, as a browser with scripting disabled
	// does (HTML Standard section 15.4.1).
	Scripting bool
}

// Resolver returns the bytes a url names: an image, a style sheet or a web
// font. ok is false when the host has nothing for it; the page then notes a
// [DiagMissingResource] diagnostic, which carries the reason, so no error is
// returned. The library never fetches: a Resolver is the only way resources
// reach it, and it is called with absolute URLs once [Options.BaseURL] is set.
type Resolver func(url string) ([]byte, bool)

// Rect is a rectangle in CSS px.
type Rect struct{ X, Y, W, H float64 }

// Page is a document being laid out: a styled-node tree, the box tree built
// from it, and the fragment tree of the last layout. Edit the tree (or load
// a new document version), call [Page.Layout], and query geometry.
//
// A Page is not safe for concurrent use. The zero Page is not usable: make
// one with [NewPage] (or take a [Builder]'s). A nil *Page panics like any nil
// pointer receiver.
//
// Every geometry and hit query ([Page.Rects], [Page.BoundingClientRect],
// [Page.ElementFromPoint], [Page.Root] and the like) lays the page out first
// when it is dirty, as the CSSOM View queries do; [Page.Layout] stays for a
// host that wants the cost at a moment of its choosing.
type Page struct {
	owned                bool                     // a Builder drives the page: see ErrOwned
	ppool                *paintPool               // working memory of Paint, kept between paints
	facts                paintFacts               // what paints found of the whole document
	walked               int                      // the fragments and nodes the last paint went over; tests bound it
	paras                []*para                  // paragraphs laid out, kept for their storage
	lastGen, lastTextGen uint64                   // the tree's counters when generated content was last resolved
	runInSeen            bool                     // some element has display: run-in
	runInHostOf          map[NodeID]NodeID        // run-in box to the block it was merged into
	genScanBudget        int                      // nodes the reversed-counter start scans may still visit in this generated-content pass
	genBarrier           int                      // counters below this index are outside the style containment subtree being generated
	lctx                 *layoutCtx               // the layout context of the last pass, kept for its storage
	mcGen                uint64                   // counts the passes that lay columns out under hints (see mcHint)
	shapeRows            map[string]*shapeImgRows // alpha spans of shape-outside images, by url and threshold
	fpool                fragPool                 // fragments of the layouts, reused once nothing reaches them
	hit                  hitPool                  // working memory of hit testing
	opts                 Options
	cstyles              *counterStyleSet // the document's @counter-style rules; nil defines none
	tree                 *Tree
	rootBox              *Box
	// vlog is the root's fragment in its logical frame when its writing mode
	// is vertical (see paged_vertical.go).
	vlog *vlogRoot
	// islandVP says a box of the other axis took its room from the viewport,
	// so a resize has to lay such boxes out again.
	islandVP bool
	// islandStack is the working stack of markIslandsBelow, kept so an edit
	// that changes an ancestor's size limit allocates nothing.
	islandStack []*Box
	boxOf       []*Box
	rebuilds    []*Box
	limits      Limits
	fonts       *fontSet
	// fontScopes numbers the shadow roots whose style sheets define faces.
	fontScopes map[onehtml.Node]int
	ts         *textState
	root       *Fragment
	bag        diagBag
	// fetched holds the resolver's answers for the loaded document; see fetch.
	// frames are the nested documents of the frame elements, docAnswers the
	// host's answers for their addresses; freg and fdepth place a nested
	// page below its top-level page.
	frames     map[NodeID]*frameDoc
	docAnswers map[string]frameLoad
	freg       *frameReg
	fdepth     int
	// host places a nested page in its embedder; baseZoom is the effective
	// zoom of the embedding element, which the nested document inherits.
	host     *frameHost
	baseZoom float64
	// childChange is the largest change that input routed into a nested
	// document made since the last markFrame.
	childChange Change
	// fscan caches hasFrameElements.
	fscanOK, fscanHas bool
	fscanLayouts      int
	frameSizes        map[NodeID]frameSize
	fetched           map[string]fetchResult
	fetchedBytes      int
	// work counts the box layouts and intrinsic measurements of the last
	// Layout call that were not served from a cache; tests bound it.
	work int

	doc *onehtml.Document
	// vpUse is what the document's styles read of the viewport; vpStale says
	// the cascade was made for another size, cascadeW by cascadeH.
	vpUse              viewportUse
	vpStale            bool
	cascadeW, cascadeH float64
	// invDep says some declaration may be invalid at computed-value time.
	invDep bool
	// pseudoRules says an author rule styles a pseudo-element.
	pseudoRules bool
	restyled    []restyle
	repaints    uint64
	view        selView
	selected    int // how many fragments of text the selection was looked for in; tests bound it
	ink         map[inkKey]*glyphInk
	// userFrom is where the options the caller gave start in styleOpts.
	userFrom int
	// flipped lists the scroll containers whose scrollbars changed in the
	// layout pass under way.
	flipped   []*Box
	dropRules []droppedRule // rules with a clip rectangle the cascade drops
	dropDep   bool          // some declaration is one the cascade drops and the typed style re-reads
	// anchorDep says the document uses anchor positioning.
	anchorDep bool
	exch      bool        // the document writes lengths in ex or ch somewhere
	quirks    bool        // the document is in quirks mode
	lineQuirk bool        // quirks or limited-quirks mode: no strut for lines without text
	paged     *pagedState // set while the document is paginated
	// unitVP, set while paginating, is the size viewport units resolve against.
	unitVP *[2]float64
	// mediaVP, set by a pagination and kept until the viewport is set again, is
	// the size media features see.
	mediaVP *[2]float64
	// freshEngine says the next viewport restyle must build the cascade's
	// engine again (see applyViewport).
	freshEngine bool
	styles      *onehtml.Styles
	selectable  *selectableList
	forms       *formsState
	evt         *eventTable
	domNode     []NodeID // onehtml node index -> NodeID
	nodeDOM     []int32  // NodeID -> onehtml node index
	// csOf is the computed style last applied to each element, by onehtml
	// node index; styleOpts are the options the cascade was built with.
	csOf []*onehtml.ComputedStyle
	// clsOf is the style class of each element (style_share.go), by node
	// index; classes maps a class key to its template.
	clsOf    []uint32
	classes  map[string]styleClass
	classSeq uint32
	// finOf is the final style id of each DOM element, finals maps a final
	// key to the style elements share, keyBuf is scratch for both keys.
	finOf     []uint32
	finals    map[string]finalStyle
	finSeq    uint32
	keyBuf    []byte
	styleOpts []onehtml.StyleOption

	nodeFrags [][]fragRect
	indexed   bool // nodeFrags describes the current fragment tree
	laidOut   bool
	// cqSeen is set once the page has a query container (container-type size
	// or inline-size); cqSnap holds the container sizes the cascade was last
	// given, so a cascade run again under the same layout keeps them.
	cqSeen           bool
	inLayout         bool
	cqSnap           onehtml.ContainerSizer
	scrollGroups     []NodeID // live ::scroll-marker-group nodes, see scrollmarker.go
	genBtnLast       NodeID   // last scroll button whose element's counters are still in scope
	genBtnBase       int      // counters in scope before that element
	buttonOwners     []NodeID // elements with ::scroll-button() boxes, see scrollbutton.go
	scrollX, scrollY float64  // the viewport offsets, also in scrolls
	scrolls          [][2]float64
	scrollGen        uint64
	clickFrom        *ptrEvent             // the pointer click being delivered, for a click a label forwards
	scrollQueue      []NodeID              // scrollers whose offsets changed since the last frame
	scrollSeen       map[NodeID][2]float64 // the offsets each scroller had at its last scroll event
	vpBars           barSet
	imgs             imageTable
	store            map[string][]byte
	hostImgs         map[string]*hostImageInfo
	sel              *docSelection // the selection of document text, nil for none
	baseDoc          *onehtml.Document
	baseSet          bool
	baseURL          string
	anim             *animEngine // transitions and animations; nil until the page has any
	layouts          int         // how many times Layout did work
	docW             float64
	docH             float64
}

type fragRect struct {
	f *Fragment
	r Rect // the layout border box in document coordinates
	// b is r after the transforms of the fragment and its ancestors.
	b    Rect
	text bool
}

// NewPage returns an empty page. It never fails: a viewport side or device
// pixel ratio that is zero, negative or NaN takes its default (1280 by 720 at
// 1), and one outside the documented range ([MaxViewport],
// [MinDevicePixelRatio], [MaxDevicePixelRatio]) is lowered or raised to the
// nearest value in range. [CheckViewport] tells a host whether a value would
// be changed.
func NewPage(opts Options) *Page {
	opts.Width = clampViewport(opts.Width, 1280)
	opts.Height = clampViewport(opts.Height, 720)
	opts.DevicePixelRatio = clampDPR(opts.DevicePixelRatio)
	opts.Limits.fill()
	defaulted := opts.Fonts == nil
	if defaulted {
		opts.Fonts = NewRegisteredFonts()
	}
	p := &Page{opts: opts, limits: opts.Limits, ts: newTextState()}
	p.tree = newTree(p.limits, p.note)
	if defaulted && opts.Fonts.Len() == 0 {
		// Text with no font takes no room; say why once, where a host will look.
		p.bag.once(DiagMissingGlyph, "no fonts are registered: import recursiveai.org/go/onerender/defaultfonts, or pass Options.Fonts")
	}
	p.storeImages()
	p.collectFontFaces()
	return p
}

// Tree returns the styled-node tree: build or edit it directly with Go calls,
// then call [Page.Layout]. It is one of three ways to fill a page (a parsed
// document, this tree, a [Builder]); use one per page. Edits to the tree of a
// page loaded from a document are overwritten by the next [Page.Update], and
// a [Builder]'s page does not support them.
func (p *Page) Tree() *Tree { return p.tree }

// Viewport returns the viewport size.
func (p *Page) Viewport() (w, h float64) { return p.opts.Width, p.opts.Height }

// ErrNoRoot is returned by operations that need a loaded document.
var ErrNoRoot = errors.New("onerender: the page has no root element")

func (p *Page) styleContext() onehtml.StyleContext {
	ctx := onehtml.StyleContext{
		Print: p.opts.Print, ViewportWidth: p.cascadeW, ViewportHeight: p.cascadeH,
		DarkScheme: p.opts.DarkScheme, ReducedMotion: p.opts.ReducedMotion, DevicePixelRatio: p.opts.DevicePixelRatio,
	}
	if p.unitVP != nil {
		// Viewport units and media queries keep the first page's size while a
		// document of pages of different sizes is laid out page by page
		// (observed in browsers).
		ctx.ViewportWidth, ctx.ViewportHeight = p.unitVP[0], p.unitVP[1]
	}
	if p.mediaVP != nil {
		ctx.MediaWidth, ctx.MediaHeight = p.mediaVP[0], p.mediaVP[1]
	}
	if ctx.Print && ctx.DevicePixelRatio < printResolution {
		// Print media is evaluated at the printer's resolution, not the
		// screen's (observed in browsers: 300 dpi).
		ctx.DevicePixelRatio = printResolution
	}
	p.styleInteraction(&ctx)
	if p.cqSnap != nil {
		ctx.Containers = p.cqSnap
	}
	return ctx
}

// DOMNode returns the document node a styled node was made from (the zero
// Node for nodes built by hand).
func (p *Page) DOMNode(id NodeID) onehtml.Node {
	if p.doc == nil || int(id) >= len(p.nodeDOM) || p.nodeDOM[id] < 0 {
		return onehtml.Node{}
	}
	return p.doc.NodeAt(int(p.nodeDOM[id]))
}

// NodeOf returns the styled node of a document node, or NoNode.
func (p *Page) NodeOf(n onehtml.Node) NodeID {
	if !n.Valid() || n.Index() >= len(p.domNode) {
		return NoNode
	}
	return p.domNode[n.Index()]
}

// Layout brings boxes and fragments up to date with the styled tree. It is
// a no-op when nothing changed since the last call. Only boxes whose
// styled nodes or constraints changed are laid out again.
func (p *Page) Layout() { _ = p.layout(context.Background()) }

// LayoutContext is [Page.Layout] that stops when ctx is done. It polls the
// context as boxes and lines are laid out, so it returns within a bounded
// amount of work after cancellation, with ctx.Err() (matching
// [context.Canceled] or [context.DeadlineExceeded]). The page then has no
// usable layout: the boxes are discarded and the next Layout or LayoutContext
// call starts again. A nil ctx never cancels.
func (p *Page) LayoutContext(ctx context.Context) error { return p.layout(ctx) }

func (p *Page) layout(ctx context.Context) error {
	if p.inLayout {
		return nil
	}
	p.inLayout = true
	defer func() { p.inLayout = false }()
	for pass := 0; ; pass++ {
		if err := p.layoutPass(ctx); err != nil {
			return err
		}
		if pass >= maxContainerPasses || !p.settleContainers() {
			return nil
		}
	}
}

// layoutPass lays the page out once under the container sizes the cascade
// currently holds.
func (p *Page) layoutPass(ctx context.Context) error {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	p.animSync()
	if p.laidOut && !p.tree.dirty && p.rootBox != nil && !p.rootBox.dirty && !p.rootBox.sub {
		return nil
	}
	p.layouts++
	p.ts.nextPass()
	p.fpool.passStart = p.fpool.made
	// An edit that only changed the text of text nodes cannot change what
	// controls or generated content are made of, unless a control reads its
	// option or textarea text, or a paged document counts pages and targets.
	textOnly := p.laidOut && p.paged == nil && p.tree.gen != p.lastGen &&
		p.tree.gen-p.lastGen == p.tree.textGen-p.lastTextGen && (p.forms == nil || len(p.forms.ctls) == 0)
	if !textOnly {
		p.syncScrollMarkers()
		p.refreshControls()
		p.refreshControls()
		p.resolveGenerated()
	}
	p.lastGen, p.lastTextGen = p.tree.gen, p.tree.textGen
	p.ensureBoxes()
	if p.rootBox == nil {
		p.root = nil
		return nil
	}
	vst := p.rootBox.Style
	ox, oy := p.propagateOverflow()
	forced, auto := forcedBars(ox, oy)
	bars := barSet{v: forced.v || auto.v && p.vpBars.v, h: forced.h || auto.h && p.vpBars.h}
	var f *Fragment
	for rep := 0; ; rep++ {
		p.flipped = p.flipped[:0]
		for iter := 0; ; iter++ {
			// The viewport's scrollbars narrow the initial containing block, and
			// what the layout then needs decides which bars show.
			room := barRoomFor(vst, oy, bars, p.opts.Scrollbars)
			c := p.lctx
			if c == nil {
				c = &layoutCtx{}
				p.lctx = c
			}
			*c = layoutCtx{p: p, fonts: p.fonts, vw: p.opts.Width - room.l - room.r, vh: p.opts.Height - room.bottom, vl: room.l, ts: p.ts, lim: p.limits, ctx: ctx, pend: c.pend[:0], pendFix: c.pendFix[:0], fq: c.fq[:0], fqAlt: c.fqAlt[:0]}
			if p.paged != nil {
				c.hintGen = p.paged.hintGen
			}
			rb := p.fpool.getBFC()
			in := flowIn{bfc: rb, cbX: 0, cbW: c.vw, cbH: c.vh, cbHDef: true, y: 0, dir: vst.Direction}
			var out blockOut
			if rm := vst.WritingMode; rm.Vertical() {
				out = c.layoutVerticalRoot(rm)
			} else {
				p.vlog = nil
				out = c.layoutRoot(p.rootBox, in)
			}
			p.fpool.putBFC(rb)
			if c.err != nil {
				// The pass was cut short, so its boxes and caches describe a
				// layout that never finished: drop them and start over next time.
				p.rootBox, p.boxOf, p.rebuilds = nil, nil, nil
				p.root, p.laidOut = nil, false
				p.tree.dirty = true
				return c.err
			}
			p.work = c.work
			f = out.frag
			f.X, f.Y = out.x, out.topY
			f.parent = nil
			f.scr = p.viewportScroll(f, room, bars, ox, oy)
			want := barSet{v: forced.v || auto.v && f.scr.needV, h: forced.h || auto.h && f.scr.needH}
			if want == bars || iter >= 3 {
				break
			}
			bars = want
		}
		// A scroll container whose bars changed has other intrinsic sizes, which
		// its ancestors used. Laying out again with the new bars makes the
		// result the same whether the page was laid out before or not.
		if len(p.flipped) == 0 || rep >= 3 {
			break
		}
		for _, fb := range p.flipped {
			if fb.Parent != nil {
				fb.Parent.markDirty()
			}
		}
	}
	p.vpBars = bars
	p.root = f
	p.laidOut = true
	p.indexed = false
	p.sweepFrags()
	p.clampScrolls()
	p.applyAutofocus()
	return nil
}

// stopsBodyPropagation reports whether a style has a containment that keeps
// the body's overflow and background from reaching the viewport and canvas
// (CSS Containment 2, the contain property).
func stopsBodyPropagation(st *Style) bool {
	return st.Contain&(ContainSize|ContainLayout|ContainPaint|ContainStyle) != 0
}

// propagateOverflow decides whose overflow the viewport uses: the root
// element's when it is not visible on both axes, else the body's (CSS
// Overflow 3 section 3.3). The element whose value moves to the viewport
// behaves as overflow: visible itself. clip counts as hidden.
func (p *Page) propagateOverflow() (ox, oy Overflow) {
	root := p.rootBox
	var body *Box
	for _, ch := range root.Children {
		if ch.Node != NoNode && ch.Kind == BoxBlock && p.tree.Tag(ch.Node) == "body" {
			body = ch
			break
		}
	}
	rs := root.Style
	// An element with paint containment keeps its own overflow instead of
	// handing it to the viewport (CSS Overflow 3 section 3.3, CSS
	// Containment 2 section 3.3).
	rootOv := rs.OverflowX != OverflowVisible || rs.OverflowY != OverflowVisible
	// Any containment on the root or the body stops the body's values from
	// reaching the viewport (CSS Containment 2 section 2).
	rootProp := rootOv && rs.Contain&ContainPaint == 0
	bodyProp := !rootOv && body != nil && !stopsBodyPropagation(rs) && !stopsBodyPropagation(body.Style) && (body.Style.OverflowX != OverflowVisible || body.Style.OverflowY != OverflowVisible)
	if root.ovProp != rootProp {
		root.ovProp = rootProp
		root.markDirty()
	}
	if body != nil && body.ovProp != bodyProp {
		body.ovProp = bodyProp
		body.markDirty()
	}
	src := rs
	if bodyProp {
		src = body.Style
	}
	ox, oy = src.OverflowX, src.OverflowY
	if ox == OverflowClip {
		ox = OverflowHidden
	}
	if oy == OverflowClip {
		oy = OverflowHidden
	}
	if ox == OverflowVisible {
		ox = OverflowAuto
	}
	if oy == OverflowVisible {
		oy = OverflowAuto
	}
	return
}

// viewportScroll measures the viewport: the scrollport is the page without
// scrollbars, the extent is the root's scrollable overflow in document
// coordinates (fixed boxes aside).
func (p *Page) viewportScroll(f *Fragment, room barRoom, bars barSet, ox, oy Overflow) *scrollData {
	sd := f.scr
	if sd == nil {
		sd = p.fpool.newScroll()
	}
	*sd = scrollData{bars: bars, room: room, canX: ox != OverflowVisible, canY: oy != OverflowVisible, userX: userScrolls(ox), userY: userScrolls(oy)}
	sd.cx, sd.cy = room.l, 0
	sd.cw = math.Max(0, p.opts.Width-room.l-room.r)
	sd.ch = math.Max(0, p.opts.Height-room.bottom)
	ovf := fragOverflow(f)
	right, left := f.X+ovf.X+ovf.W, f.X+ovf.X
	bottom := f.Y + ovf.Y + ovf.H
	if f.Box != nil && scrollsLeftward(f.Box.Style) {
		sd.sw = math.Max(sd.cw, sd.cx+sd.cw-left)
		sd.loX = -math.Max(0, sd.sw-sd.cw)
	} else {
		sd.sw = math.Max(sd.cw, right-sd.cx)
		sd.hiX = math.Max(0, sd.sw-sd.cw)
	}
	sd.sh = math.Max(sd.ch, bottom-sd.cy)
	sd.hiY = math.Max(0, sd.sh-sd.ch)
	sd.needV = sd.sh > sd.ch+scrollEps
	sd.needH = sd.sw > sd.cw+scrollEps
	return sd
}

// ReleaseLayout frees what the page keeps of its last layout so that a host
// that only reads its results holds less memory: the fragments, the cached
// layouts of the boxes, the table models and the working memory of layout.
// Paged documents the page made stay valid and can still be painted. The page
// itself is left dirty: the next layout, query or paint starts from scratch
// and gives the same result a full layout would, at the cost of laying
// everything out again. Release after the last use of the layout; it is not
// meant for a page that is edited and laid out again and again.
//
// A [Fragment] obtained before the call stays readable but no longer
// describes the page.
func (p *Page) ReleaseLayout() {
	if p.rootBox != nil {
		stack := []*Box{p.rootBox}
		for len(stack) > 0 {
			b := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			b.cache, b.cache2, b.tmemo, b.tmodel = nil, nil, nil, nil
			stack = append(stack, b.Children...)
			if b.marker != nil {
				stack = append(stack, b.marker)
			}
		}
	}
	for _, b := range p.boxOf {
		if b != nil {
			b.cache, b.cache2, b.tmemo, b.tmodel = nil, nil, nil, nil
		}
	}
	p.fpool = fragPool{off: p.fpool.off, poison: p.fpool.poison}
	if p.root != nil {
		// A paint of a paged document still reads the root's box and node.
		stub := &Fragment{Kind: p.root.Kind, Node: p.root.Node, Box: p.root.Box, W: p.root.W, H: p.root.H}
		p.root = stub
	}
	p.nodeFrags, p.indexed = nil, false
	p.lctx, p.paras = nil, nil
	p.laidOut = false
	p.tree.dirty = true
	if p.rootBox != nil {
		p.rootBox.markDirty()
	}
}

// TrimWorkspace is ReleaseWorkspace for a page of much text, and leaves one of
// little what its next layout is made with.
func (p *Page) TrimWorkspace() {
	if p.ts.memoGlyphs > maxShapeMemoGlyphs {
		p.ReleaseWorkspace()
	}
}

// ReleaseWorkspace frees what the page keeps besides its last layout: the
// working memory of that layout and the text it shaped, for a host that does
// not expect to lay the page out whole again soon.
func (p *Page) ReleaseWorkspace() {
	shaped := p.ts.shaped
	p.ts = newTextState()
	p.ts.shaped = shaped
	p.lctx, p.paras = nil, nil
	p.fpool.pieces, p.fpool.plists = nil, nil
}

// Root returns the fragment of the root element, laying the page out first
// when it is dirty. The fragment is valid until the next layout.
func (p *Page) Root() *Fragment {
	p.Layout()
	return p.root
}

func (p *Page) indexFragments() {
	n := len(p.tree.nodes)
	if cap(p.nodeFrags) >= n {
		p.nodeFrags = p.nodeFrags[:n]
		for i := range p.nodeFrags {
			p.nodeFrags[i] = p.nodeFrags[i][:0]
		}
	} else {
		p.nodeFrags = make([][]fragRect, n)
	}
	if p.root == nil {
		return
	}
	type fr struct {
		f      *Fragment
		ox, oy float64
		mat    affine
		cx, cw float64 // the parent's content box left and width
		cdx    float64 // how far right of the first column the fragment's column lies
	}
	stack := []fr{{p.root, 0, 0, identityAffine, 0, 0, 0}}
	maxX, maxY := 0.0, 0.0
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		f := cur.f
		x, y := cur.ox+f.X, cur.oy+f.Y
		mat := cur.mat
		if f.Box != nil && f.Kind == FragBox && f != p.root && f.Box.Style.Transform != "" {
			mat = mat.mul(boxTransform(f, x, y))
		}
		if f.Node != NoNode && int(f.Node) < n {
			r := Rect{x, y, f.W, f.H}
			if f.Box != nil && f.Box.Kind == BoxBreak {
				// A line break in a later column is reported at the place it
				// would have in the first column (observed in browsers).
				r.X -= cur.cdx
			}
			p.nodeFrags[f.Node] = append(p.nodeFrags[f.Node], fragRect{f: f, r: r, b: mat.bounds(r), text: f.Kind == FragText})
		}
		if f.Box != nil && len(f.Box.around) > 0 && f.Kind == FragBox {
			// An inline box that contains a block reports the anonymous
			// block around it as one of its rectangles.
			r := Rect{cur.cx, y, cur.cw, f.H}
			for _, a := range f.Box.around {
				if int(a) < n {
					p.nodeFrags[a] = append(p.nodeFrags[a], fragRect{f: f, r: r, b: mat.bounds(r)})
				}
			}
		}
		if f.Kind == FragBox || f.Kind == FragInline {
			maxX = math.Max(maxX, x+f.W)
			maxY = math.Max(maxY, y+f.H)
		}
		for i := len(f.Children) - 1; i >= 0; i-- {
			ch := f.Children[i]
			cdx := cur.cdx
			if ch.Kind == FragColumn {
				cdx += ch.X - f.Children[0].X
			}
			stack = append(stack, fr{ch, x, y, mat, x + f.padL, f.contW, cdx})
		}
	}
	p.docW, p.docH = maxX, maxY
}

// Rects returns the border box of every fragment of an element in document
// coordinates, in tree order (CSSOM View getClientRects). The page is laid
// out first when it is dirty, as for every geometry query. An element
// without a box has none. A box under a transform is reported as the
// bounding box of its transformed corners, as browsers do.
func (p *Page) Rects(id NodeID) []Rect {
	p.Layout()
	if p.tree.Kind(id) != NodeElement || int(id) >= len(p.fragIndex()) {
		return nil
	}
	frs := p.fragIndex()[id]
	if culledInline(frs) {
		if p.tree.Tag(id) == "wbr" {
			return nil
		}
		if out := p.itemRects(nil, frs); len(out) > 0 {
			return out
		}
	}
	return p.pieceRects(id)
}

// pieceRects returns the border box of each fragment of an element, a line
// piece at a time for an inline box.
func (p *Page) pieceRects(id NodeID) []Rect {
	var out []Rect
	for _, fr := range p.fragIndex()[id] {
		if fr.text {
			continue
		}
		out = append(out, p.shifted(fr))
	}
	return out
}

// shifted returns the rectangle of a fragment at the current scroll offsets:
// scrolled and sticky boxes sit where they are shown.
func (p *Page) shifted(fr fragRect) Rect {
	dx, dy := p.fragShift(fr.f)
	r := fr.b
	r.X += dx
	r.Y += dy
	return r
}

// BoundingClientRect returns the union of an element's fragment rectangles
// (CSSOM View getBoundingClientRect) and whether the element has a box.
func (p *Page) BoundingClientRect(id NodeID) (Rect, bool) {
	// The bounding box comes from the line pieces, not from the item
	// rectangles of an inline box without a box fragment: a text item of a
	// nested element in a larger font does not grow it (observed in browsers).
	p.Layout()
	if p.tree.Kind(id) != NodeElement || int(id) >= len(p.fragIndex()) {
		return Rect{}, false
	}
	rs := p.pieceRects(id)
	if len(rs) == 0 {
		return Rect{}, false
	}
	x0, y0, x1, y1 := rs[0].X, rs[0].Y, rs[0].X+rs[0].W, rs[0].Y+rs[0].H
	for _, r := range rs[1:] {
		x0, y0 = math.Min(x0, r.X), math.Min(y0, r.Y)
		x1, y1 = math.Max(x1, r.X+r.W), math.Max(y1, r.Y+r.H)
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}, true
}

// TextRects returns the rectangles of the text fragments of a text node, one
// per line piece (Range.getClientRects over the node).
func (p *Page) TextRects(id NodeID) []Rect {
	p.Layout()
	if p.tree.Kind(id) != NodeText || int(id) >= len(p.fragIndex()) {
		return nil
	}
	var out []Rect
	var q *painter
	for _, fr := range p.fragIndex()[id] {
		r := p.shifted(fr)
		out = append(out, r)
		if fr.f.Kind != FragText || fr.f.Box == nil || fr.f.Box.Style.Paint.TextOverflow == "" && fr.f.parent == nil {
			continue
		}
		// A line that text-overflow shortens reports the kept part of the text
		// as a rectangle of its own after the whole text (observed in
		// browsers).
		if q == nil {
			q = &painter{p: p}
		}
		if cut, ok := q.ellipsisCut(fr.f); ok && !cut.hide {
			room, kept := cut.room, 0.0
		runs:
			for _, run := range fr.f.Runs {
				for _, a := range run.Advances {
					if kept+a > room+1e-6 {
						break runs
					}
					kept += a
				}
			}
			if kept < r.W {
				out = append(out, Rect{r.X, r.Y, kept, r.H})
			}
		}
	}
	return out
}

func (p *Page) parentStyle(id NodeID) *Style {
	if id == NoNode || !p.tree.valid(id) {
		return nil
	}
	return p.tree.nodes[id].style
}

// docUsesExCh scans the style attributes and style elements for lengths in ex
// or ch, so the lookup of declared text, which is not free, runs only for
// documents that need the font to resolve them.
func docUsesExCh(doc *onehtml.Document) bool {
	root := doc.DocumentElement()
	if !root.Valid() {
		return false
	}
	for n := range scanNodes(root) {
		if n.Kind() != onehtml.ElementNode {
			continue
		}
		if a, ok := n.Attribute("style"); ok && needsDeclaredText(a.Value()) {
			return true
		}
		if n.Is("style") {
			for c := range n.Children() {
				if c.Kind() == onehtml.TextNode && needsDeclaredText(c.Data()) {
					return true
				}
			}
		}
	}
	return false
}

// fragIndex returns the fragments of every node, building the index from the
// fragment tree on first use after a layout. Layout itself does not build it:
// a host that only edits and lays out pays nothing for queries it never makes.
func (p *Page) fragIndex() [][]fragRect {
	if !p.indexed {
		p.indexFragments()
		p.indexed = true
	}
	return p.nodeFrags
}

// syncPseudos brings the generated pseudo-elements of an element in line
// with the cascade: ::before and ::after exist while their content makes a
// box, ::marker while the element is a list item (the generated-content
// pass makes the marker of items the cascade gives none).
func (p *Page) syncPseudos(id NodeID, n onehtml.Node) {
	t := p.tree
	elemStyle := t.nodes[id].style
	// The markers of ::before and ::after come last: they belong to the
	// generated boxes those two make (CSS Pseudo-Elements 4 section 4.1).
	for _, k := range [...]struct {
		which Pseudo
		name  string
		in    Pseudo
	}{{PseudoMarker, "marker", PseudoNone}, {PseudoBefore, "before", PseudoNone}, {PseudoAfter, "after", PseudoNone},
		{PseudoMarker, "before::marker", PseudoBefore}, {PseudoMarker, "after::marker", PseudoAfter}} {
		id, ost := id, elemStyle
		if k.in != PseudoNone {
			if id = t.PseudoNode(id, k.in); id == NoNode {
				continue
			}
			ost = t.nodes[id].style
		}
		var ps *Style
		var pcs *onehtml.ComputedStyle
		if cs := p.styles.PseudoStyle(n, k.name); cs != nil && p.pseudoShows(k.which, cs, ost) {
			pcs = cs
			ps = p.computedFrom(cs)
			// A generated box is in the language of its originating element
			// (HTML: lang applies to the element's content), so its text shapes
			// together with the element's own text.
			if ost != nil {
				ps.Lang = ost.Lang
			}
			fixOriginalDisplay(ps, cs)
			// A generated box can be a grid container or a grid item; the
			// cascade's text for it has no matched rules to re-read, so only
			// the computed values are used.
			parseGridStyle(ps, cs, nil, onehtml.Node{}, unitCtx{fs: ps.FontSize, rootFs: 16, vw: p.opts.Width, vh: p.opts.Height})
			applyZoom(ps, float64(zoomOf(cs.Get("zoom"))*ost.effZoom()), p.opts.DevicePixelRatio)
			ps.Emph = emphasisOf(cs, ost, ps.WritingMode.Vertical())
			ps.Emph.resolveAuto(ps.Lang)
			if p.anchorDep && k.which != PseudoMarker {
				p.fixAnchorPseudo(ps, cs, n, k.name)
			}
			switch k.which {
			case PseudoMarker:
				spaceDeclared := false
				for _, d := range cs.DeclaredProperties() {
					switch d {
					case "unicode-bidi":
						ps.BidiDeclared = true
					case "white-space", "white-space-collapse", "text-wrap-mode", "text-wrap":
						spaceDeclared = true
					}
				}
				if !spaceDeclared {
					// The marker keeps its spaces and may still wrap where
					// line-break, word-break, overflow-wrap or hyphens allow it
					// (CSS Pseudo-Elements 4 section 4.1: these apply to
					// ::marker).
					ps.Collapse, ps.NoWrap = WhiteSpaceCollapsePreserve, !markerWraps(ps)
				}
				if ost == nil || !ost.isListItem() {
					ps = nil
				}
			default:
				applyContentGradient(ps, p.opts.DevicePixelRatio)
				if ps.Display == DisplayRubyText && ost != nil {
					generatedAnnotationDefaults(ps, cs, ost)
				}
				if c := trimSpace(ps.Content); c == "none" || c == "normal" || c == "" || contentNamesReservedCounter(c) {
					ps = nil
				}
			}
		}
		if ps == nil && k.which == PseudoMarker {
			// Without a cascaded marker style the generated-content pass
			// supplies one; here only the item/non-item change is applied,
			// so a box that stopped being a list item loses its marker
			// even inside a subtree the pass never enters.
			p.syncMarker(id)
			continue
		}
		var old *Style
		pid := t.PseudoNode(id, k.which)
		if pid != NoNode {
			old = t.nodes[pid].style
		}
		t.SetPseudo(id, k.which, ps)
		if ps != nil && k.which != PseudoMarker {
			if pid = t.PseudoNode(id, k.which); pid != NoNode {
				p.animPseudoStyle(pid, k.name, n, pcs, ps, old)
			}
		}
	}
	p.syncScrollMarkerPseudos(id, n, elemStyle)
	p.syncScrollButtons(id, n)
}

func (p *Page) pseudoShows(which Pseudo, cs *onehtml.ComputedStyle, ost *Style) bool {
	if which == PseudoMarker {
		return ost != nil && ost.isListItem()
	}
	return p.anchorDep || generates(cs.Get("content"))
}

// printResolution is the resolution, in device pixels per CSS px, that
// resolution media features report under print media (300 dpi).
const printResolution = 300.0 / 96
