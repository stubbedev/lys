// Package widget is lys-ui's retained-mode widget layer: a tree of widgets
// measured against constraints, arranged into pixel rects, and painted onto
// a render.Canvas. Input handling arrives in M4; HitTest is already here so
// event dispatch can hook into the same geometry.
//
// # API conventions
//
// Constructors are positional, in one fixed order: the font first,
// then the pixel size (sizePx, logical, when the widget paints text at
// a configurable size), then the widget's content and initial state,
// then colors. A nil face panics in the constructor with a message
// naming the argument (see requireFace) — it never fails later, deep
// in shaping.
//
// Event hooks are exported function fields set after construction
// (Button.OnClick, Entry.OnChanged, Dropdown.OnSelect, ...), one per
// event, fired synchronously from whatever produced it. The Router
// methods and the handler interfaces they dispatch to (Clicker,
// KeyActionHandler, HoverSetter, ...) are input plumbing, not app
// hooks, and are not part of this convention.
//
// State comes in getter/setter pairs with no Get prefix: Text and
// SetText, On and SetOn, Alignment and SetAlignment. Every Set* whose
// state is app-meaningful has a matching getter; the router-facing
// Set* methods (SetHovered, SetPressed, SetDragOver) are interface
// plumbing, not state API. Bounds returns the last arranged rect, and
// the zero rect before the first Arrange — a defined value, never a
// panic.
//
// Every coordinate, size, and pixel parameter is logical pixels; the
// device scale is applied exactly once, at the buffer boundary in the
// app and render packages.
package widget

import (
	"reflect"
	"slices"
	"sync/atomic"

	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/style"
)

// Size is a width and height in pixels.
type Size struct {
	W, H int
}

// Along is s's extent along a: its width along a Row, its height down
// a Column.
func (s Size) Along(a Axis) int {
	if a == Row {
		return s.W
	}
	return s.H
}

// Point is a position in pixels.
type Point struct {
	X, Y int
}

// Widget is one node in the retained widget tree. Measure reports what
// a widget asks for, Arrange gives it its final rect, Paint draws it. A
// container measures its children where it arranges them, so a root
// needs only Arrange.
type Widget interface {
	// Measure reports the widget's request along axis - its width for
	// Row, its height for Column - given forSize, its extent across
	// that axis, or Unknown: GTK's height-for-width measure. The
	// request never depends on the room a parent will offer; the
	// parent decides at Arrange (docs/ui/architecture.md).
	Measure(axis Axis, forSize int) Sizes
	// Arrange assigns the widget's final pixel rect and recurses into
	// children.
	Arrange(r render.Rect)
	// Paint draws the widget, honoring any clip already set on the
	// canvas.
	Paint(cv *render.Canvas)
	// HitTest returns the deepest widget whose area contains p, or nil
	// when p misses the tree below this widget.
	HitTest(p Point) Widget
	styleNode() *node
}

// node carries the arranged bounds, parent link, and tooltip text
// shared by every implementation. Embed it; call HitLeaf from leaf
// HitTests and ArrangeRoot from implementations that position children
// themselves.
//
// It also carries the two caches the frame loop leans on: the
// invalidation flag the damage collector turns into repaint rects, and
// the memoized Measure result, dropped by InvalidateLayout when a
// mutation changes what a widget wants.
type node struct {
	layout     layoutProps
	bounds     render.Rect
	parent     Widget
	parentNode *node
	// shownWalk is the damage walk the widget (or a child of it) last
	// painted in, zero before any: a first paint inside a parent shown
	// in an earlier walk is an insertion.
	shownWalk uint64
	tooltip   string

	// rare is the state most widgets never need (nodeRare), nil until
	// something first sets one of its fields: the base struct every
	// widget allocates stays small (TestBaseStructBudget).
	rare *nodeRare

	// measures is the measure cache: the requests answered since the
	// cache was last fresh, most recently used first, keyed by axis and
	// forSize. Four slots hold a frame's questions: a
	// width, and heights at the widths a container tries. The style
	// marks join the key: a stale cascade (or one marked by a class or
	// state change) drops every entry, since padding, font-size, and
	// min-* change what the widget wants.
	measures [4]measureEntry
	// measureMisses tallies the measures the cache could not answer;
	// the static-tree pin test reads it.
	measureMisses int
	measureGen    uint64
	arranges      int
	damageIcons   uint64
	restyles      int
	// shiftSeen is the box's lag a child last took in, and shifts counts
	// the moves a box visited the child for (scrollshift.go).
	shiftSeen viewShift
	shifts    int

	// themeSeen stamps the theme generation this widget last joined a
	// frame with; SetTheme bumps themeGen so every widget whose paint
	// reads the theme repaints once. themeRead reports that its last
	// paint read it (Current under PaintChild or PaintRoot).
	themeSeen uint64
	themeRead atomic.Bool
	// measureScale and paintScale stamp the scale generation this
	// widget's measure cache and its last paint were made at: a change
	// of the theme's interface scale moves lengths no style holds, so
	// every measure is stale and every widget repaints once.
	measureScale, paintScale uint64
	// faceMissed reports that a line this widget's measure, arrange or
	// paint shaped missed a fallback face still on its way
	// (fontfallback.go).
	faceMissed atomic.Bool
	// sibAt is the widget's index in its parent's sibs.
	sibAt int32

	// computed style (docs/ui/css.md): the cascade result plus generation
	// stamps. csGen is the cascade's own freshness: style() recomputes
	// until restyle runs under the current generation. styleSeen is the
	// measure cache's: a stale value drops the cached measure (a load
	// relayouts the tree by stamp), and measureStore re-stamps it even
	// for widgets whose measure never reads the cascade. styleDmg gates
	// the damage collector, which drains it — the three together let a
	// stylesheet load relayout and repaint everything without walking
	// the tree.
	cs    *style.Values
	ownCS *style.Values
	// match is the class of nodes the last restyle matched alike with
	// (stylesharing.go), nil when it shared with none, and settled the
	// interned cascade result it shares; cascades counts the restyles
	// that ran the cascade rather than share a style.
	match    *matchClass
	settled  *style.Values
	cascades int
	// varReads is the bloom of the variables the last cascade read or
	// declared, which a variable-only change restyles it for.
	varReads  style.VarBloom
	csGen     uint64
	styleSeen uint64
	styleDmg  uint64
	// accName is the accessible name SetAccessibleName set.
	accName string

	// style identity: the element name (a constructor-set override and
	// the type-derived default, resolved once) and the `#id` and classes
	// `.name` selectors match.
	element  string
	elemName string
	id       string
	classes  *classSet
	// focusWithin counts the focused widgets at or below this one
	// (:focus-within).
	focusWithin int
	// onPointer and onScroll see presses and wheel steps first
	// (SetOnPointer, SetOnScroll).
	onPointer func(e PointerEvent) bool
	onScroll  func(e ScrollEvent) bool
	// inline is the widget-scoped declaration block (SetInlineStyle),
	// kept with its source and priority.
	inline     *style.Block
	inlineSrc  string
	inlinePrio int
	// cursorName is the hover pointer shape (SetCursorName), empty for
	// the widget default.
	cursorName string
	// ink is how far the computed style paints outside the border box
	// (outer shadows, the outline): damage grows by it.
	ink render.Insets
	// tr is the transition state (transition.go), nil until the node's
	// first transition.
	tr *nodeTransition
	// anims is the CSS animation state (animations.go), nil while the
	// node runs no animation.
	anims *nodeAnim
	// top is the animation owner of the tree this node roots, nil for
	// none: a lookup and the end of a host meet it from either side of
	// the loop, so it is atomic.
	top      atomic.Pointer[treeTop]
	inkBox   render.Rect
	solidBox render.Rect
	slot     render.Rect
	tree     *treeState
	// self is the widget embedding this node, recorded by the first
	// arranging container or, for a root no container holds, its first
	// style, so a state flip can walk its own subtree.
	self Widget
	// sibs is this node's filtered child list as the sibling selectors
	// read it, memoized per damage generation (visibleSiblings); kids
	// are this node's own children as :has()/:empty walk them, adapters
	// and all, memoized the same way (kidsAdaps are their reused
	// targeters).
	sibs      []Widget
	sibsGen   uint64
	kids      []style.Node
	kidsAdaps []*styleTargeter
	kidsGen   uint64

	// pseudo holds the computed ::before/::after/::first-letter styles
	// (stylepart pseudo-elements style through the parts themselves),
	// stamped with the cascade generation; nil while no rule addresses
	// any of them, which is nearly every widget, as each set is 13 KB.
	pseudo    *[len(pseudoNames)]style.Values
	pseudoGen uint64

	// The flags: one byte each, together so the base struct pays no
	// alignment padding between them.
	//
	// invalid marks the bounds as needing a repaint; subInvalid mirrors
	// that somewhere below this widget in the tree is dirty, so
	// containers that do not expose children still join the damage
	// union. measureFresh answers whether the measure cache may be
	// read, measureDirty forces a recompute after InvalidateLayout, and
	// subStyle is set while a descendant's cascade is stale
	// (markStyleDirty): the cached measure re-runs down to it.
	// measureDoubt is set while a change below may have changed what the
	// widget measures, measureLost once an answer the parent may hold
	// left the cache, baselineRead once a parent read its baseline, and
	// subArrange while a widget below arranges again in its place
	// (relayout.go).
	invalid      bool
	subInvalid   bool
	measureFresh bool
	measureDirty bool
	measureDoubt bool
	measureLost  bool
	baselineRead bool
	subArrange   bool
	subStyle     bool
	// gone, styleOwed, arrangeStale, damageStale, subDamaged and
	// damageVolatile are the frame's bookkeeping, set on the widgets a
	// blanking, a style or layout change and the damage walk touch.
	gone           bool
	styleOwed      bool
	matchStale     bool
	arrangeStale   bool
	damageStale    bool
	subDamaged     bool
	damageVolatile bool
	// styledBelow is set once any descendant has computed a style, so a
	// restyle walk skips subtrees nothing in has styled yet.
	styledBelow bool
	// lazyKid is where a lazy column's child stands (lazy.go), lags is
	// set on a box whose children lag behind its moves (scrollshift.go),
	// and relayout is set while the widget's own layout may have changed
	// since it last laid its parts out whole (its measure or cascade
	// went stale, Rearrange), as against arrangeStale, which a scroll below or a
	// child linked or taken also sets.
	lazyKid  lazyState
	lags     bool
	relayout bool
	// rootTracked is set once PaintRoot painted the widget, so its theme
	// reads are known; styleDirty is the cascade's fine-grained half:
	// set by class, id, state, and inherited-value changes, it forces
	// the next read to recompute and diff-invalidates the smallest
	// correct region. styleRoot ends the style chain at this node
	// (SetStyleRoot): :root, inheritance and scoped-sheet lookup stop
	// here.
	rootTracked bool
	styleDirty  bool
	styleRoot   bool
	// focused is the router's focus bit for :focus matching; hover and
	// press stay in each widget's own fields, which the router already
	// drives. focusVisible marks a focus that arrived by keyboard
	// traversal (:focus-visible); hoverChain is set on the hovered
	// widget and every ancestor (:hover, GTK's rule).
	focused      bool
	focusVisible bool
	hoverChain   bool
	// flags are the application-driven states (SetState).
	flags StateFlags
	// slotSet reports the widget's slot is where it stands, culled that
	// a scroll move left it out of the cull, and inkClosed that its ink
	// settled.
	slotSet   bool
	culled    bool
	inkClosed bool
	// disabled is the widget's own half of the enable state: false (the
	// zero value) means enabled, so plain widgets accept input without
	// opting in. The other half is inherited: widget.IsEnabled walks the
	// ancestors, so a disabled container disables its subtree by query
	// — see SetEnabled.
	disabled bool

	// hidden is the widget's own half of the visibility state: false
	// (the zero value) means visible. Containers skip hidden children
	// in Measure, Arrange, Paint, and HitTest, so the space reflows to
	// the siblings; widget.IsVisible folds the ancestors in.
	hidden bool
}

// nodeRare is the node state most widgets never set: attached
// stylesheets, data attributes, style anchors, animation launches waiting
// for a host, within-callbacks, sticky placement, the extra damage rects a
// shift owes and a style root's viewport. It sits behind node.rare so the
// base struct every widget allocates carries none of it
// (TestBaseStructBudget).
type nodeRare struct {
	// sheets are the stylesheets attached to this subtree.
	sheets []*Stylesheet
	// attrs are the app-set data attributes [name] selectors test.
	attrs []style.Attr
	// anchored lists the trees anchored here (SetStyleAnchor), which
	// inherit from this node like its children.
	anchored []Widget
	// sharedTag is the shared-element tag (SetSharedElement).
	sharedTag string
	// typed counts the node's sibs by element (typedSiblings).
	typed *typedSiblings
	// tooltipMarkup holds the markup when the tooltip was set as markup;
	// tooltip then holds its plain text.
	tooltipMarkup string
	// debugName labels the widget for the inspector's dump and overlay;
	// plain data the toolkit itself never reads.
	debugName string
	// awaiting are the animations launched while no host held them
	// (animowner.go).
	awaiting []*anim.Launch
	// onHoverWithin hears hoverChain flip (SetOnHoverWithin).
	onHoverWithin func(on bool)
	// onFocus hears the widget gain or lose keyboard focus
	// (SetOnFocusChanged).
	onFocus func(focused bool)
	// onClickWithin hears clicks on non-clicking descendants
	// (SetOnClickWithin).
	onClickWithin func()
	// stickyFlow is a sticky widget's flow rect, before the sticky
	// constraint moved it; sticky reports whether it was arranged so.
	stickyFlow render.Rect
	sticky     bool
	// extras are additional rects (in root coordinates) a widget owes a
	// repaint for.
	extras []render.Rect
	// viewport is the @media viewport a style root's window reported
	// (SetMediaViewportFor); zero falls back to the global one.
	viewport struct{ w, h int }
	// layoutMotion is the programmatic layout motion (SetLayoutMotion)
	// and motion the running one.
	layoutMotion LayoutMotion
	motion       *layoutMotionState
	// layoutPlacer places the widget through its layout motion
	// (SetLayoutPlacer).
	layoutPlacer LayoutPlacer
	// departingFrom is the box the widget is painting its way out of
	// after a removal (departure.go), nil otherwise.
	departingFrom *Box
	// shared the morph running into this widget.
	shared *sharedTransition
	// surfaceHost opens the popups of the tree under this node
	// (SetSurfaceHost): set on a surface's root.
	surfaceHost SurfaceHost
	// styleAnchor continues a parentless tree's style chain at another
	// widget (SetStyleAnchor).
	styleAnchor Widget
	// expansion is what SetAccessibleExpansion set, live the node's
	// politeness as a live region, zero for none, and noFocusOnClick
	// keeps a press on the widget from moving the focus
	// (SetFocusOnClick).
	expansion      Expansion
	live           Politeness
	noFocusOnClick bool
	// inkClips and inkNodeless are the paint ink walk's, set only on a
	// clip and on a container whose children carry no node; escapes
	// marks a clipping view whose content hangs paint past its clip.
	inkClips    bool
	inkNodeless bool
	escapes     bool
	// backdrop is the backdrop filter cache of a widget that paints one.
	backdrop *backdropCache
	// deviceScale is the scale a style root's window reported
	// (SetIconScale) and owedAssets the assets it still waits for.
	deviceScale uint32
	owedAssets  int
}

// rareState returns the node's rarely used state, allocating it on first
// use.
func (n *node) rareState() *nodeRare {
	if n.rare == nil {
		n.rare = new(nodeRare)
	}
	return n.rare
}

// setRare sets the rare field at to v, leaving the rare state
// unallocated while v is the zero value its absence reads as.
func setRare[T comparable](n *node, v T, at func(*nodeRare) *T) {
	var zero T
	if n.rare == nil && v == zero {
		return
	}
	*at(n.rareState()) = v
}

// sheetsOf returns the stylesheets attached to the node itself, nil when
// none are.
func (n *node) sheetsOf() []*Stylesheet {
	if n.rare == nil {
		return nil
	}
	return n.rare.sheets
}

// attrsOf returns the node's data attributes, nil when it carries none.
func (n *node) attrsOf() []style.Attr {
	if n.rare == nil {
		return nil
	}
	return n.rare.attrs
}

// anchoredOf returns the trees anchored at the node, nil when none are.
func (n *node) anchoredOf() []Widget {
	if n.rare == nil {
		return nil
	}
	return n.rare.anchored
}

// sharedTagOf returns the shared-element tag the widget carries, empty
// when none.
func (n *node) sharedTagOf() string {
	if n.rare == nil {
		return ""
	}
	return n.rare.sharedTag
}

// layoutMotion answers the node's programmatic layout motion, motion
// the one running, nil for none.
func (n *node) layoutMotionValue() LayoutMotion {
	if n.rare == nil {
		return LayoutMotionNone
	}
	return n.rare.layoutMotion
}

func (n *node) setLayoutMotionValue(m LayoutMotion) { n.rareState().layoutMotion = m }

func (n *node) motion() *layoutMotionState {
	if n.rare == nil {
		return nil
	}
	return n.rare.motion
}

func (n *node) layoutPlacer() LayoutPlacer {
	if n.rare == nil {
		return nil
	}
	return n.rare.layoutPlacer
}

func (n *node) setMotion(s *layoutMotionState) { n.rareState().motion = s }

// departingFrom answers the box the widget paints its way out of.
func (n *node) departingFrom() *Box {
	if n.rare == nil {
		return nil
	}
	return n.rare.departingFrom
}

func (n *node) setDepartingFrom(b *Box) { n.rareState().departingFrom = b }

func (n *node) sharedTransition() *sharedTransition {
	if n.rare == nil {
		return nil
	}
	return n.rare.shared
}

func (n *node) setSharedTransition(t *sharedTransition) { n.rareState().shared = t }

func (n *node) surfaceHost() SurfaceHost {
	if n.rare == nil {
		return nil
	}
	return n.rare.surfaceHost
}

func (n *node) setSurfaceHost(h SurfaceHost) { n.rareState().surfaceHost = h }

func (n *node) styleAnchor() Widget {
	if n.rare == nil {
		return nil
	}
	return n.rare.styleAnchor
}

func (n *node) setStyleAnchor(a Widget) { n.rareState().styleAnchor = a }

func (n *node) expansion() Expansion {
	if n.rare == nil {
		return 0
	}
	return n.rare.expansion
}

func (n *node) setExpansion(x Expansion) {
	setRare(n, x, func(r *nodeRare) *Expansion { return &r.expansion })
}

func (n *node) livePoliteness() Politeness {
	if n.rare == nil {
		return 0
	}
	return n.rare.live
}

func (n *node) setLivePoliteness(p Politeness) {
	setRare(n, p, func(r *nodeRare) *Politeness { return &r.live })
}

func (n *node) noFocusOnClick() bool { return n.rare != nil && n.rare.noFocusOnClick }

func (n *node) setNoFocusOnClick(on bool) {
	setRare(n, on, func(r *nodeRare) *bool { return &r.noFocusOnClick })
}

func (n *node) inkClips() bool { return n.rare != nil && n.rare.inkClips }

func (n *node) setInkClips(on bool) { setRare(n, on, func(r *nodeRare) *bool { return &r.inkClips }) }

func (n *node) inkNodeless() bool { return n.rare != nil && n.rare.inkNodeless }

func (n *node) setInkNodeless(on bool) {
	setRare(n, on, func(r *nodeRare) *bool { return &r.inkNodeless })
}

func (n *node) escapes() bool { return n.rare != nil && n.rare.escapes }

func (n *node) setEscapes(on bool) { setRare(n, on, func(r *nodeRare) *bool { return &r.escapes }) }

func (n *node) ensureBackdrop() *backdropCache {
	r := n.rareState()
	if r.backdrop == nil {
		r.backdrop = new(backdropCache)
	}
	return r.backdrop
}

func (n *node) deviceScale() uint32 {
	if n.rare == nil {
		return 0
	}
	return n.rare.deviceScale
}

func (n *node) setDeviceScale(s uint32) { n.rareState().deviceScale = s }

func (n *node) owedAssets() int {
	if n.rare == nil {
		return 0
	}
	return n.rare.owedAssets
}

func (n *node) setOwedAssets(n2 int) { n.rareState().owedAssets = n2 }

// SetOnHoverWithin registers fn to hear the pointer enter or leave the
// widget or any descendant (the :hover chain; GTK's motion controller
// on a container): a row that reveals its actions on hover whichever
// child the pointer is over. nil unregisters.
func (n *node) SetOnHoverWithin(fn func(on bool)) {
	if fn == nil && n.rare == nil {
		return
	}
	n.rareState().onHoverWithin = fn
}

// HoverWithin reports whether the pointer is over the widget or a
// descendant.
func (n *node) HoverWithin() bool { return n.hoverChain }

// SetOnFocusChanged registers fn to hear the widget gain or lose
// keyboard focus, however focus moved (a click elsewhere, Tab, a
// programmatic SetFocus, the window losing the focused widget): an
// entry that commits its text when the user leaves it. nil
// unregisters.
func (n *node) SetOnFocusChanged(fn func(focused bool)) {
	if fn == nil && n.rare == nil {
		return
	}
	n.rareState().onFocus = fn
}

// SetOnClickWithin registers fn to hear a click (press and release on
// the same widget) anywhere in the widget that nothing nearer takes:
// GTK's GestureClick on a container. A button, entry or other
// clicking widget inside keeps its own clicks, so a card can open on
// a click and still hold a working close button. The nearest
// registered ancestor of the clicked widget hears it; nil
// unregisters.
func (n *node) SetOnClickWithin(fn func()) {
	if fn == nil && n.rare == nil {
		return
	}
	n.rareState().onClickWithin = fn
}

// clickWithin is the hook SetOnClickWithin registered.
func (n *node) clickWithin() func() {
	if n.rare == nil {
		return nil
	}
	return n.rare.onClickWithin
}

// SetTooltip sets hover text shown after a dwell; empty clears it.
func (n *node) SetTooltip(s string) {
	checkLoop("SetTooltip")
	if n.tooltip != s {
		MarkA11yChanged()
	}
	n.tooltip = s
	if n.rare != nil {
		n.rare.tooltipMarkup = ""
	}
}

// SetTooltipMarkup sets a tooltip in RichLabel markup (bold, italic,
// links' look): the card renders it rich, while TooltipText - the
// accessible name - is its plain text. Markup ParseMarkup rejects
// shows literally.
func (n *node) SetTooltipMarkup(markup string) {
	checkLoop("SetTooltipMarkup")
	if was, ok := n.TooltipMarkup(); ok && was == markup {
		return
	}
	runs, ok := ParseMarkup(markup)
	if !ok {
		n.SetTooltip(markup)
		return
	}
	n.tooltip, _ = spansText(runs)
	n.rareState().tooltipMarkup = markup
	MarkA11yChanged()
}

// TooltipText returns the hover text, empty when none is set.
func (n *node) TooltipText() string { return n.tooltip }

// TooltipMarkup returns the tooltip's markup and whether it was set as
// markup (TooltipMarkupper).
func (n *node) TooltipMarkup() (string, bool) {
	if n.rare == nil || n.rare.tooltipMarkup == "" {
		return "", false
	}
	return n.rare.tooltipMarkup, true
}

// SetCursorName requests the pointer shape while hovered, an xcursor
// name ("pointer", "text" — what set_cursor_from_name takes); empty
// falls back to the widget default. A widget's own CursorName
// implementation outranks it.
func (n *node) SetCursorName(s string) {
	checkLoop("SetCursorName")
	n.cursorName = s
}

// CursorNameOf returns the hover pointer shape SetCursorName put on w,
// empty when none — the fallback HoverCursor reads after the widget's
// own CursorName.
func CursorNameOf(w Widget) string {
	if n := nodeOf(w); n != nil {
		return n.cursorName
	}
	return ""
}

// SetEnabled turns the widget's own interactivity on or off; every
// node-embedding widget inherits it. The zero state is enabled.
//
// Propagation model (pinned): a container's flag does NOT rewrite its
// children's. Disable a Box and the whole subtree reads as disabled
// through widget.IsEnabled, the per-query ancestor walk — the same
// shape as IsInteractive. Per-query beats a recursive flag because it
// keeps every widget's own decision intact: re-enabling the container
// never resurrects a child the app disabled on purpose, and a child
// disabled after its container keeps its state when the container
// comes back. Each widget's own flag only ever changes through its own
// SetEnabled.
//
// The flip invalidates self and — for containers that expose Children,
// which override this with invalidateTree — every descendant, so the
// muted paint lands on the next frame without a relayout: enabled
// state changes what Paint draws, never what Measure wants. The style
// marks go stale with the flags: :disabled rules may match now.
func (n *node) SetEnabled(enabled bool) {
	n.turnEnabled(enabled)
}

// turnEnabled is SetEnabled, reporting whether the flag flipped.
func (n *node) turnEnabled(enabled bool) bool {
	checkLoop("SetEnabled")
	if n.disabled == !enabled {
		return false
	}
	n.disabled = !enabled
	n.markStyleDirty()
	n.Invalidate()
	return true
}

// Enabled reports the widget's own flag, NOT the effective state: a
// widget inside a disabled container still reads true here. Input
// paths and Paint must consult widget.IsEnabled, which folds the
// ancestors in.
func (n *node) Enabled() bool { return !n.disabled }

// SetVisible hides or shows the widget in its container's layout. An
// invisible widget measures and arranges to zero, paints nothing, and
// drops out of hit testing - the container's other children reclaim
// the space. State changes what the container does with the widget,
// so the parent relayouts.
func (n *node) SetVisible(visible bool) {
	checkLoop("SetVisible")
	if !n.show(visible) || n.parent == nil || !cascadeOf().sens.readsSiblings() {
		return
	}
	at := -1
	eachChild(n.parent, func(i int, k Widget) {
		if nodeOf(k) == n {
			at = i
		}
	})
	if at < 0 {
		restyleChildren(n.parent)
		return
	}
	restyleShown(n.parent, childAt(at))
}

// SetChildrenVisible is SetVisible of every child of parent, the one at
// index i among its Children shown when visible(i): a filter's rows, whose
// siblings restyle once for them all.
func SetChildrenVisible(parent Widget, visible func(i int) bool) {
	checkLoop("SetChildrenVisible")
	first, last := -1, -1
	eachChild(parent, func(i int, k Widget) {
		if n := nodeOf(k); n == nil || !n.show(visible(i)) {
			return
		}
		if first < 0 {
			first = i
		}
		last = i
	})
	if first >= 0 {
		restyleShown(parent, childrenBetween(first, last))
	}
}

// eachChild visits the Children of w with their indexes.
func eachChild(w Widget, visit func(i int, k Widget)) {
	withKidStack(func(s *kidStack) {
		i := 0
		s.each(func(kids []Widget) []Widget { return appendKids(w, kids) }, func(k Widget) {
			visit(i, k)
			i++
		})
	})
}

// show flips the hidden flag, and what it holds with it, reporting whether
// it did: the siblings are the caller's to restyle.
func (n *node) show(visible bool) bool {
	if n.hidden == !visible {
		return false
	}
	n.hidden = !visible
	if visible && (!n.inkClosed || n.inkBox.Empty()) {
		n.inkClosed = false
		n.bubbleInk()
	}
	n.placeChanged()
	if visible && n.styleOwed {
		n.styleOwed = false
		restyleSubtree(n.self)
	}
	return true
}

// Visible reports the widget's own visibility flag, not the effective
// state: a widget inside an invisible container still reads true.
// Layout, Paint, and HitTest paths consult widget.IsVisible, which
// folds the ancestors in.
func (n *node) Visible() bool { return !n.hidden }

// IsVisible folds the visibility of every ancestor: false when the
// widget or any container above it is hidden, by SetVisible or by a
// computed display: none — either way the widget is not laid out,
// painted, or hit. CSS visibility: hidden keeps the widget laid out
// and is not folded here (shown).
func IsVisible(w Widget) bool {
	for node := w; node != nil; node = parentOf(node) {
		if !ownVisible(node) {
			return false
		}
	}
	return true
}

// ownVisible is IsVisible's per-widget half: w's own SetVisible flag
// and computed display, its ancestors aside. A container testing its
// children reads it alone — its own visibility is settled by its being
// laid out, painted, or hit at all.
func ownVisible(w Widget) bool {
	if turnedInvisible(w) {
		return false
	}
	n := nodeOf(w)
	if n == nil {
		return true
	}
	// An unparented widget's cascade cannot resolve yet; its last one
	// stands until a container parents it, whose relayout then reads
	// the fresh value.
	v := n.lastStyle()
	if n.parent != nil || n.styleRoot {
		v = n.style(w)
	}
	return displays(v)
}

// turnedInvisible reports whether SetVisible hid w.
func turnedInvisible(w Widget) bool {
	s, ok := w.(interface{ Visible() bool })
	return ok && !s.Visible()
}

// displays reports whether a widget styled v has a box: anything but
// display: none.
func displays(v *style.Values) bool {
	return !v.Has(style.PropDisplay) || v.Layout.Display != style.DisplayNone
}

// shown reports whether w's computed visibility shows it: hidden and
// collapse keep the widget's space but paint nothing and take no hits.
func shown(w Widget) bool {
	n := nodeOf(w)
	return n == nil || n.style(w).Layout.Visibility == style.VisibilityVisible
}

// same reports a and b equal, and never so where their values cannot be
// compared.
func same(a, b any) bool {
	return a == nil && b == nil || reflect.TypeOf(a) == reflect.TypeOf(b) && reflect.ValueOf(a).Comparable() && a == b
}

// invalidateTree marks self and every descendant for repaint.
// Containers call it after a state flip (enable/disable) that the
// query walks project onto the whole subtree at once. Each node's
// computed style goes stale with it — the effective disabled state
// changed subtree-wide, so :disabled rules may match now.
func invalidateTree(self Widget) {
	walkTree(self, func(w Widget, _ int) {
		if v, ok := w.(interface{ Invalidate() }); ok {
			v.Invalidate()
		}
		if n := nodeOf(w); n != nil {
			n.markStyleDirty()
		}
	})
	markDamage()
}

// Invalidate schedules a repaint of the widget's arranged bounds. Call
// it after any state change that alters what Paint draws. Layout is
// untouched: a change of the wanted size needs InvalidateLayout, one of
// where Arrange puts the children Rearrange.
func (n *node) Invalidate() { n.invalidate(damageState) }

// repaint is Invalidate for a change of pixels alone, an animation's
// frame: what an assistive technology reads stays as it was.
func (n *node) repaint() { n.invalidate(damagePixels) }

func (n *node) invalidate(k damageKind) {
	n.invalid = true
	n.owePaint(k)
}

// Rearrange owes w's tree a frame that arranges w again in the place it
// has, for state its Arrange reads and its Measure does not: a split's
// position, a page slid to. It repaints nothing by itself, what the
// arrangement moves or resizes owing its own pixels, and neither
// measures anything again nor arranges anything above w; a change of
// what w asks for needs InvalidateLayout, and one of what it paints
// Invalidate, which alone arranges nothing.
func Rearrange(w Widget) {
	if n := nodeOf(w); n != nil {
		n.rearrange()
	}
}

func (n *node) rearrange() {
	n.relayout = true
	n.markBranchStale()
	n.owePaint(damageState)
}

// owePaint owes the widget's branch a damage walk and a frame without
// marking its bounds: the widget names what it owes when the walk
// takes its damage.
func (n *node) owePaint(k damageKind) {
	checkLoop("Invalidate")
	n.markBranchDamaged()
	if n.unseen() {
		return
	}
	k.mark()
	n.markSub(k)
}

// unseen reports a widget nothing on screen derives from yet: never
// styled and in no tree. Changing it owes no frame and stales no other
// style; its first style and paint read it as it is then.
func (n *node) unseen() bool { return n.parent == nil && n.csGen == 0 }

// InvalidateRect schedules a repaint of r, an arbitrary rect in root
// coordinates - for widgets that owe pixels outside their arranged
// bounds, such as a scrollbar strip beside a viewport. Unlike
// Invalidate it does not mark the arranged bounds themselves.
func (n *node) InvalidateRect(r render.Rect) { n.invalidateRect(r, damageState) }

// repaintRect is InvalidateRect for a change of pixels alone, an
// animation's frame.
func (n *node) repaintRect(r render.Rect) { n.invalidateRect(r, damagePixels) }

func (n *node) invalidateRect(r render.Rect, k damageKind) {
	checkLoop("InvalidateRect")
	if r.Empty() || n.rare != nil && slices.Contains(n.rare.extras, r) {
		return
	}
	st := n.rareState()
	st.extras = append(st.extras, r)
	n.markBranchDamaged()
	k.mark()
	n.markSub(k)
}

// markBranchDamaged owes the widget and everything above it the damage
// walk, their arrangement standing.
func (n *node) markBranchDamaged() {
	n.damageStale = true
	for p := n.parent; p != nil; p = parentOf(p) {
		if a := nodeOf(p); a != nil {
			a.damageStale, a.subDamaged = true, true
		}
	}
}

// markBranchStale is markBranchDamaged with the widget's arrangement
// stale too: the next frame arranges it again in its place.
func (n *node) markBranchStale() {
	n.arrangeStale, n.damageStale = true, true
	for p := n.parent; p != nil; p = parentOf(p) {
		if a := nodeOf(p); a != nil {
			a.subArrange, a.damageStale, a.subDamaged = true, true, true
		}
	}
}

// markSub flags ancestors that some descendant needs a repaint, so
// the damage collector notices through widgets that hide their
// children from it (a composite, a Button): the
// collector descends only through Children, so every ancestor without
// it is flagged, all the way to the root. A Children container above
// a hiding one does not stop the walk, and neither does an ancestor
// already flagged: the collector drains only the outermost hiding
// ancestor it reaches, so inner flags can be stale. Parent links come
// from the last Arrange.
func (n *node) markSub(k damageKind) {
	for p := n.parent; p != nil; p = parentOf(p) {
		if _, ok := p.(childser); ok {
			continue
		}
		if s, ok := p.(interface{ markSubInvalid(damageKind) }); ok {
			s.markSubInvalid(k)
		}
	}
}

// markSubInvalid records a descendant invalidation.
func (n *node) markSubInvalid(k damageKind) {
	n.subInvalid = true
	k.mark()
}

// InvalidateLayout marks a change of what the widget measures or of how
// it lays out what is inside it: the next frame measures it again, and
// the containers above it as far as an answer it gave them changed
// (relayout.go), and arranges it. It schedules a repaint of the bounds
// (a size change usually alters the painting too).
func (n *node) InvalidateLayout() {
	n.dropLayout()
	n.Invalidate()
}

// dropLayout is InvalidateLayout without the repaint. Every container up
// to the root is told or left in doubt, even past one in doubt already:
// a custom widget that measures without the cache (a Base embedder)
// never settles, and stopping there left what is above it stale.
func (n *node) dropLayout() {
	shapeGen.Add(1)
	p := n.parent
	if !n.markMeasures() || isLazy(n.self) {
		p = n.tellAbove()
	}
	for ; p != nil; p = parentOf(p) {
		if pn := nodeOf(p); pn != nil {
			pn.measureDoubt = true
		}
	}
}

// measureEntry is one slot of the measure cache.
type measureEntry struct {
	axis    Axis
	forSize int
	out     Sizes
	ok      bool
}

// dropMeasureCache empties the measure cache, the parent holding answers
// the widget no longer does until it asks again.
func (n *node) dropMeasureCache() {
	n.measureFresh, n.measureLost = false, true
	n.measures = [4]measureEntry{}
}

// measureHit returns the cached request along axis at forSize when it
// is still valid. Widget Measures open with it to skip recomputation on
// the static-tree fast path. A stale or marked cascade misses too: a
// stylesheet load relayouts the tree by stamp, with no walk.
func (n *node) measureHit(axis Axis, forSize int) (Sizes, bool) {
	if n.styleSeen != styleGen.Load() {
		n.scratch().settleStyles()
	}
	if t := n.scratch(); t.varsSeen != varGen.Load() {
		t.settleVars()
	}
	n.settleMeasures()
	if n.measuresStale() {
		n.measureMiss(axis, forSize)
		// Every entry predates the invalidation: none may come back
		// once the recompute below stamps the cache fresh. What made
		// them stale made the parent's so too, a cache dropped alone
		// aside.
		lost := n.measureLost && !n.measureFresh
		n.dropMeasureCache()
		n.measureLost = lost
		return Sizes{}, false
	}
	if n.subStyle {
		n.measureMiss(axis, forSize)
		return Sizes{}, false
	}
	for i, e := range n.measures {
		if e.ok && e.axis == axis && e.forSize == forSize {
			copy(n.measures[1:i+1], n.measures[:i])
			n.measures[0] = e
			return e.out, true
		}
	}
	n.measureMiss(axis, forSize)
	return Sizes{}, false
}

// measuresStale reports a measure cache none of whose entries may
// answer: dropped, or stamped before the cascade moved.
func (n *node) measuresStale() bool {
	return !n.measureFresh || n.measureDirty || n.styleDirty || n.styleSeen != styleGen.Load() || n.measureScale != scaleGen.Load()
}

// measuredAlongBoth reports a fresh measure cache holding an entry
// along each axis.
func (n *node) measuredAlongBoth() bool {
	if n.measuresStale() || n.subStyle {
		return false
	}
	row, col := false, false
	for _, e := range n.measures {
		row = row || e.ok && e.axis == Row
		col = col || e.ok && e.axis == Column
	}
	return row && col
}

// measureMiss counts a measure the cache could not answer, and names it
// in a lysdebug build.
func (n *node) measureMiss(axis Axis, forSize int) {
	n.measureGen = styleGen.Load()
	n.measureMisses++
	if debug.Enabled {
		noteMeasureMiss(n, axis, forSize)
	}
}

// measureMissCount reports how many measures this widget computed past
// its cache; the static-tree pin test reads it.
func (n *node) measureMissCount() int { return n.measureMisses }

func (n *node) arrangeCount() int { return n.arranges }

// MeasureCount is how many measures in root's tree its caches could not
// answer: the layout work a frame gate counts, read before and after
// the frame.
func MeasureCount(root Widget) int {
	return sumNodes(root, func(n *node) int { return n.measureMisses })
}

// CountWidgets is how many widgets root's tree holds: the widgets a frame
// built, read before and after it.
func CountWidgets(root Widget) int { return sumNodes(root, func(*node) int { return 1 }) }

// Hosted reports whether a host shows root's tree, and so whether the
// frames after a layout of it run.
func Hosted(root Widget) bool {
	n := nodeOf(root)
	return n != nil && n.hosted()
}

// RestyleCount is how many times root's widgets computed their style,
// shared or cascaded: the styling work a frame gate counts, read before
// and after the frame.
func RestyleCount(root Widget) int { return sumNodes(root, func(n *node) int { return n.restyles }) }

// RestyledAgainCount is how many of root's restyles went to a widget
// already styled: a widget styled before its container linked it, under
// no ancestors, computes again once linked, as one a change reached
// does. A frame gate reads it beside RestyleCount.
func RestyledAgainCount(root Widget) int {
	return sumNodes(root, func(n *node) int { return max(0, n.restyles-1) })
}

// ArrangeCount is how many times root's widgets were arranged: the
// layout work a frame gate counts, read before and after the frame.
func ArrangeCount(root Widget) int { return sumNodes(root, func(n *node) int { return n.arranges }) }

// sumNodes adds up count over the nodes of root's tree.
func sumNodes(root Widget, count func(*node) int) int {
	sum := 0
	walkTree(root, func(w Widget, _ int) {
		if n := nodeOf(w); n != nil {
			sum += count(n)
		}
	})
	return sum
}

func (n *node) restyleCount() int { return n.restyles }

// measureStore records s as the cache entry for axis at forSize and
// returns it, closing the measureHit pair. The cache is stamped with the
// style generation it measured under.
//
// What changed below while the widget measured (a container settling its
// children as it measures them) leaves none of its other answers
// standing, and its parent told.
func (n *node) measureStore(axis Axis, forSize int, s Sizes) Sizes {
	if n.measureFresh && n.measureDirty {
		n.forgetMeasures()
		n.tellAbove()
	}
	if !n.measureFresh {
		n.measures = [4]measureEntry{}
	}
	n.measureLost = n.measureLost || n.measures[len(n.measures)-1].ok
	copy(n.measures[1:], n.measures[:len(n.measures)-1])
	n.measures[0] = measureEntry{axis: axis, forSize: forSize, out: s, ok: true}
	n.measureFresh = true
	n.measureDirty = false
	n.subStyle = false
	n.styleSeen = n.measureGen
	n.measureScale = scaleGen.Load()
	return s
}

// takeDamage drains one widget's pending repaint: it reports the
// arranged bounds when the bounds themselves are owed (flag set, a
// descendant hidden from the collector is dirty, or the theme changed)
// plus any extra rects, and clears the flags. Extras alone - scrollbar
// strips beside a viewport, say - do not drag the whole bounds in. The
// damage collector calls it walking down the tree.
func (n *node) takeDamage() (bounds render.Rect, extra []render.Rect, dirty bool) {
	style, theme, scale := styleGen.Load(), themeGen.Load(), scaleGen.Load()
	boundsDirty := n.invalid || n.subInvalid || n.themeSeen != theme && n.paintsTheme() || n.styleDmg != style || n.paintScale != scale
	n.styleDmg, n.paintScale = style, scale
	n.invalid = false
	n.subInvalid = false
	n.themeSeen = theme
	if n.rare != nil {
		extra, n.rare.extras = n.rare.extras, n.rare.extras[:0]
	}
	if !boundsDirty && len(extra) == 0 {
		return render.Rect{}, nil, false
	}
	if !boundsDirty {
		return render.Rect{}, extra, true
	}
	return n.ink.Grow(n.bounds), extra, true
}

// Arrange records the widget's rect. A rect that moved or resized from
// the previous frame also invalidates the old pixels, so partial
// damage does not leave the widget's old paint behind. It settles what
// the arrange answers, so a container records its rect before it places
// what is in it.
func (n *node) Arrange(r render.Rect) {
	n.arranges++
	n.gone, n.arrangeStale, n.subArrange = false, false, false
	t := n.scratch()
	if n.culled {
		n.culled = false
		t.culled--
	}
	if r != n.bounds {
		shapeGen.Add(1)
		if !t.reading {
			MarkA11yChanged()
		}
	}
	if !t.shift.shifted && !n.bounds.Empty() && r != n.bounds {
		switch bands, ok := n.resizeBands(r); {
		case ok:
			for _, band := range bands {
				if !band.Empty() {
					n.InvalidateRect(band)
				}
			}
		default:
			if t.unculling == 0 {
				n.InvalidateRect(n.ink.Grow(n.bounds))
			}
			n.Invalidate()
		}
	}
	// A resized query container's descendants recompute their
	// @container conditions and container units against the new
	// bounds; any other widget's resize leaves every style as it was.
	if (r.W != n.bounds.W || r.H != n.bounds.H) && cascadeOf().sens.containers && !n.unseen() && n.queryContainer() {
		restyleSubtree(n.self)
	}
	n.place(r)
	n.settleInk()
}

func (n *node) place(r render.Rect) {
	n.bounds = r
	if n.anims != nil {
		n.resumeAnimations()
	}
}

// queryContainer reports whether the node's computed container-type
// makes it a query container; before its container records it, the
// last computed style answers.
func (n *node) queryContainer() bool {
	v := n.lastStyle()
	if n.self != nil {
		v = n.style(n.self)
	}
	return v.ContainerType != style.ContainerNormal
}

// Bounds returns the last arranged rect. Before the first Arrange —
// and that includes a widget built but never put in a tree — it is the
// zero rect, a defined value, never a panic and never stale geometry.
func (n *node) Bounds() render.Rect {
	if t := n.knownTree(); t != nil && t.culled > 0 {
		n.settleCulled()
	}
	return n.bounds
}

// Parent returns the container that arranged this widget, or nil for the
// tree root.
func (n *node) Parent() Widget {
	return n.parent
}

// setParent records the arranging container; containers call it on their
// children during Arrange. The first link drops the style stamps: the
// cascade walks the ancestor chain, which only exists once a container
// has arranged this widget, so the next read recomputes — and repaints,
// since an inherited value may now resolve differently.
func (n *node) setParent(p, self Widget) {
	if self != nil {
		n.self = self
	}
	if b := n.departingFrom(); b != nil && p != Widget(b) {
		b.endDepartureOf(n)
	}
	if n.parent != p {
		n.leaveTree()
		n.markLinkStale()
		defer n.markLinkStale()
		defer n.bubbleInk()
	}
	if n.parent == nil && p != nil {
		n.csGen = 0
		n.styleSeen = 0
		n.styleDmg = 0
		n.parent, n.parentNode = p, nodeOf(p)
		styled := n.cs != nil || n.styledBelow
		if styled {
			markStyledAbove(n)
		}
		// Measured or styled before it had ancestors, the widget resolved
		// no scoped stylesheet and inherited nothing: its cached size,
		// and every container cache above it, may be wrong now; and a
		// child new to a container laid out without it changes that
		// layout. Neither holds for a child neither measured, arranged
		// nor styled that is hidden, laid out as nothing, or linked by a
		// container in its own first layout, nor for a plain style part,
		// which its owner styles with itself and lays out as its own, nor
		// for a child its container sizes from what it already holds.
		_, part := n.self.(*stylePart)
		if alone, ok := p.(alonesLayout); ok && alone.laysOutAlone(n.self) {
			part = true
		}
		if pn := n.parentNode; !part && (n.cs != nil || !n.unlaid() || !n.hidden && (pn == nil || !pn.unlaid())) {
			n.placeChanged()
		}
		// So may every descendant styled meanwhile: its chain stopped
		// here (a Paned arranges its panes before it is parented).
		if styled && n.self != nil {
			restyleSubtree(n.self)
		}
		hasRelink(p)
		return
	}
	n.parent, n.parentNode = p, nodeOf(p)
}

// markLinkStale is markBranchStale for a widget linked to its parent or
// about to leave it: the parent places its children again.
func (n *node) markLinkStale() {
	n.markBranchStale()
	if n.parentNode != nil {
		n.parentNode.arrangeStale = true
	}
}

// alonesLayout is a container that lays some children out from sizes
// it already holds, so linking one changes no layout of its own or
// above it: the child is laid out when the container arranges it.
type alonesLayout interface{ laysOutAlone(kid Widget) bool }

// unlaid reports a widget no layout has read yet: it holds no measured
// size and was never arranged.
func (n *node) unlaid() bool { return !n.measureFresh && n.arranges == 0 }

// markStyledAbove records on n's ancestors that a widget below them has
// a style.
func markStyledAbove(n *node) {
	for p := parentNodeOf(n); p != nil && !p.styledBelow; p = parentNodeOf(p) {
		p.styledBelow = true
	}
}

// hasRelink marks what a :has() match may have read wrong before a
// child of p was linked: p and its ancestors (their relative
// selectors walk down through the new link) and p's other children
// (their sibling forms walk across it). Without :has() selectors
// loaded it is free.
func hasRelink(p Widget) {
	if !cascadeOf().sens.has {
		return
	}
	for a := nodeOf(p); a != nil; a = parentNodeOf(a) {
		a.markStyleDirty()
	}
	for _, k := range appendStyleKids(p, nil) {
		if kn := nodeOf(k); kn != nil {
			kn.markStyleDirty()
		}
	}
	markDamage()
}

// LayoutPending reports whether w's cached measure is stale - a
// descendant was parented, restyled or resized since - so a host that
// just arranged it must measure and arrange again before painting. A
// wrapper with no cache of its own, nodeless or defined outside the kit
// on a Base whose cache flags its Measure never settles (the inspector
// overlay), leaves it to what it holds.
func LayoutPending(w Widget) bool {
	n := nodeOf(w)
	if _, outside := w.(uncachedMeasure); outside || n == nil {
		c, ok := w.(childser)
		return ok && slices.ContainsFunc(c.Children(), LayoutPending)
	}
	return n.measureDoubt || n.measureDirty || n.styleDirty || n.styleSeen != styleGen.Load() || n.scratch().varsSeen != varGen.Load()
}

// parentOf returns w's parent, or nil.
func parentOf(w Widget) Widget {
	if p, ok := w.(interface{ Parent() Widget }); ok {
		return p.Parent()
	}
	return nil
}

// outerOf is the widget the tree holds for w: a type embedding a
// container (a drop zone around a FlowBox, a panel around a Box)
// records itself as that node's self when it is parented, so the
// children's parent links name the outer type, whose interfaces the
// ancestor walks (drop targets, click hooks, scroll handlers) see.
func outerOf(w Widget) Widget {
	if n := nodeOf(w); n != nil && n.self != nil {
		return n.self
	}
	return w
}

// setParents records parent as the arranging container of every child.
func setParents(parent Widget, kids ...Widget) {
	parent = outerOf(parent)
	for _, k := range kids {
		if k == nil {
			continue
		}
		if s, ok := k.(interface{ setParent(p, self Widget) }); ok {
			waiting := waitingTopMoving(k, parent)
			s.setParent(parent, k)
			refileWaiting(waiting)
		} else if pn := nodeOf(parent); pn != nil {
			pn.setInkNodeless(true)
			pn.inkClosed = false
			pn.bubbleInk()
		}
	}
}

// clearParents drops the recorded parent of every ws — the bookkeeping
// a removal owes: a detached widget must stop claiming its old
// ancestor, or the IsEnabled/markSub walks (and a re-Append elsewhere)
// would read a tree it no longer belongs to.
func clearParents(ws ...Widget) {
	for _, w := range ws {
		if w == nil {
			continue
		}
		if s, ok := w.(interface{ setParent(p, self Widget) }); ok {
			waiting := waitingTopMoving(w, nil)
			s.setParent(nil, nil)
			refileWaiting(waiting)
		}
	}
}

// removedHook is the callback the tree-mutation API (Box.Remove
// family, Stack.Remove, Scroll.SetChild, Grid.Remove, Notebook.CloseTab)
// fires with each detached widget. The Application installs one that
// drops the widget from every window router's hover, press, focus, and
// drop-target state, so input never reaches a ghost — and through
// router.Hovered() neither does a tooltip dwell (app's tooltipCtl).
var removedHook perLoop[func(Widget)]

// SetRemovedHook installs the hook fired when a widget is detached from
// its container on the calling goroutine; nil disables the calling
// goroutine's. Like SetInvoker it serves the loop it is installed on, so
// applications sharing a process each hear their own trees' removals.
// It runs while the widget is still linked to its container, so a
// router can find the focus traversal neighbor of a removed focus. The
// returned function removes this hook and leaves a later install in
// place.
func SetRemovedHook(fn func(Widget)) (remove func()) {
	return installHook(&removedHook, fn, fn == nil)
}

// notifyRemoved detaches every non-nil ws's tree (Detach) and fires
// the removal hook for it.
func notifyRemoved(ws ...Widget) {
	fn := removedHook.current()
	for _, w := range ws {
		if w == nil {
			continue
		}
		Detach(w)
		if fn != nil {
			(*fn)(w)
		}
	}
}

// HitLeaf is the leaf hit test every widget without children routes
// through: the widget itself inside its bounds, unless it is hidden or
// the pointer passes through it (pointer-events: none on it or an
// ancestor).
func (n *node) HitLeaf(self Widget, p Point) Widget {
	if n.bounds.Contains(p.X, p.Y) && ownVisible(self) && !pointerEventsNone(self) && shown(self) && !clippedOut(self, p) {
		return self
	}
	return nil
}

// HitChild hit-tests a container's child at p, PaintChild's
// counterpart: nil for a child hidden by SetVisible or display: none,
// whoever its container is, else the child's own HitTest. Containers
// defined outside the kit call it for their children too.
func HitChild(w Widget, p Point) Widget {
	if w == nil || !ownVisible(w) {
		return nil
	}
	if n := nodeOf(w); n != nil && (n.settleLag() || n.culled) {
		n.settleCulled()
	}
	return w.HitTest(p)
}

// PaintChild paints a container's child and then, when the frame armed
// it for that child, the keyboard focus ring (render.Canvas.MarkFocus),
// so later siblings cover the ring. Containers defined outside the kit
// call it for their children too; one that does not still gets the ring,
// drawn over the whole frame at its end. A child hidden by SetVisible
// or display: none paints nothing, whoever its container is, and nor
// does one its computed visibility hides, except that a Box still
// paints its children, which may show themselves (visibility: visible
// inside a hidden box).
func PaintChild(cv *render.Canvas, w Widget) {
	if !ownVisible(w) {
		return
	}
	if !shown(w) {
		if _, ok := w.(contentsHost); !ok {
			return
		}
	}
	n := nodeOf(w)
	if n != nil && inkOutsideClip(cv, n) {
		n.shownWalk = damageWalks.Load()
		return
	}
	if n != nil && (n.settleLag() || n.culled) {
		n.settleCulled()
	}
	if n != nil && n.layout.maximum != (Size{}) {
		prev := cv.PushClip(n.bounds)
		defer cv.PopClip(prev)
	}
	if n == nil {
		w.Paint(cv)
		cv.Painted(w)
		return
	}
	prev, shaper := n.readTheme(), n.shapeAs()
	switch {
	case n.sharedTagOf() != "":
		n.paintShared(cv, w)
	case n.moving(w):
		n.paintMoving(cv, w)
	case effectsUnseen(cv, n.style(w), n.bounds):
	default:
		n.notePaint()
		w.Paint(cv)
	}
	themeReader.Store(prev)
	n.shapedAs(shaper)
	cv.Painted(w)
}

// PaintRoot paints w, the root of a window or surface, as PaintChild
// paints a child: what its paint reads of the theme is tracked, so a
// theme change repaints it only when it read the theme.
func PaintRoot(cv *render.Canvas, w Widget) {
	if n := nodeOf(w); n != nil {
		n.rootTracked = true
	}
	paintOwn(cv, w)
}

// paintOwn paints w as PaintRoot does, charging what its paint reads of
// the theme and shapes to w, without marking it a root: a part a
// container records into a layer of its own.
func paintOwn(cv *render.Canvas, w Widget) {
	n := nodeOf(w)
	if n == nil {
		w.Paint(cv)
		return
	}
	prev, shaper := n.readTheme(), n.shapeAs()
	n.notePaint()
	w.Paint(cv)
	themeReader.Store(prev)
	n.shapedAs(shaper)
}

// themeReader is the node whose own paint is running, which a Current
// call marks as reading the theme.
var themeReader atomic.Pointer[node]

// readTheme starts n's paint: its theme reads so far are forgotten and
// the ones to come are its own. It returns the reader to restore.
func (n *node) readTheme() *node {
	n.themeRead.Store(false)
	return themeReader.Swap(n)
}

// paintsTheme reports whether n's paint read the theme: a theme change
// owes it a repaint. A root painted other than through PaintRoot is
// assumed to.
func (n *node) paintsTheme() bool {
	return n.themeRead.Load() || n.parent == nil && !n.rootTracked
}

// measureChild measures a container's child, parented first: the
// child's cascade reaches the stylesheets above before its first
// measure, so a measure ahead of the first arrange is already styled.
func measureChild(parent, child Widget, axis Axis, forSize int) Sizes {
	setParents(parent, child)
	return measureWithMargin(child, axis, forSize)
}

func walkWidgets(w Widget, visit func(Widget) (descend bool)) {
	if !visit(w) {
		return
	}
	var kids []Widget
	switch p := w.(type) {
	case interface{ Children() []Widget }:
		kids = p.Children()
	default:
		kids = styleKids(p)
	}
	for _, c := range kids {
		walkWidgets(c, visit)
	}
}
