package widget

import (
	"image"
	"path/filepath"
	"strconv"
	"time"

	"github.com/stubbedev/lys/lib/icons"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/style"
)

// iconKind says where an icon's pixels come from.
type iconKind uint8

const (
	iconStatic iconKind = iota // rasterized up front by the caller
	iconTheme                  // looked up in the icon theme by name
	iconFile                   // loaded from a file path
	iconSVG                    // rasterized from embedded SVG bytes
)

// Icon paints an icon at its natural size. The pixels come from one of
// four sources:
//
//   - NewIcon: a raster the caller already made (render.LoadSVG and
//     friends); the widget draws it as is.
//   - NewThemeIcon: an icon theme name, resolved through the shared
//     icons.Cache at the canvas device scale and re-resolved when the
//     theme or the accent moves.
//   - NewFileIcon: an image file (png, svg, svgz).
//   - NewSVGIcon: embedded SVG bytes, for apps that ship their own
//     glyphs.
//
// A dynamic icon never reads or decodes on the UI loop: a paint draws
// what is decoded and otherwise asks for the decode off the loop, keeping
// the raster it has (nothing at first) until the result invalidates it.
// Without a running Application the decode runs inline at the paint.
//
// Symbolic sources - -symbolic theme files and SVGs painting with
// currentColor - recolor to the theme Accent so glyphs follow the
// palette; SetTint pins a different color. The recoloring is a mask
// pass (render.Icon.Tint): alpha is kept, ink takes the tint, so
// gradients collapse to their alpha ramp - the symbolic contract.
type Icon struct {
	node
	ic *render.Icon

	kind iconKind
	name string // theme icon name
	// fallbacks resolves name through its dash-shortened forms
	// (NewThemeIconFallback).
	fallbacks bool
	path      string // file path
	svg       []byte // embedded SVG bytes
	size      int    // logical box for the non-static kinds

	// tint pins the recolor color; zero follows the theme Accent.
	tint Color

	// resolution state: the tint and 120-based device scale the
	// current raster was made for, and the icons.Cache generation it
	// was resolved at (theme kind only). err holds the last resolution
	// failure; it sticks until a generation bump so a missing icon
	// costs one lookup, not one per frame.
	resolvedTint Color
	resolvedFrac uint32
	resolvedSize int
	resolvedGen  uint64
	err          error

	base        *render.Icon
	retint      iconRetint
	stateName   string
	play        iconPlay
	decoded     iconDecoded
	prepared    iconBox
	preparedGen uint64
}

type iconBox struct {
	name   string
	size   int
	frac   uint32
	weight render.StrokeWeight
}

type iconDecoded struct {
	box    iconBox
	raster icons.Raster
}

type iconSelfKey struct {
	icon *Icon
	box  iconBox
}

type iconThemeKey struct {
	box       iconBox
	fallbacks bool
}

type iconRetint struct {
	img     *image.RGBA
	id      render.ImageID
	version uint64
	drawn   image.Image
	active  bool
}

func (r *iconRetint) fill(base *render.Icon, tint Color) {
	render.TintInto(r.target(base.Image().Rect), base.Image(), tint)
	r.commit()
}

func (r *iconRetint) target(rect image.Rectangle) *image.RGBA {
	if r.img == nil || r.img.Rect != rect {
		r.img = image.NewRGBA(rect)
		r.id = render.NewImageID()
	}
	return r.img
}

func (r *iconRetint) commit() {
	r.version++
	r.drawn = render.VersionedImage{RGBA: r.img, ID: r.id, Version: r.version}
	r.active = true
}

type iconPlay struct {
	icon   *render.StatefulIcon
	player *render.IconPlayer
	epoch  time.Time
	at     time.Duration
	gen    uint64
	moving bool
	cancel anim.Cancel
}

// elapsed is the playback's time on clock, counted from the first
// reading on a clock after the icon resolved; with no clock, the icon in
// no window, it holds where it was.
func (p *iconPlay) elapsed(clock *anim.Clock) time.Duration {
	if clock == nil {
		return p.at
	}
	now := clock.Now()
	if p.epoch.IsZero() {
		p.epoch = now
	}
	p.at = now.Sub(p.epoch)
	return p.at
}

func (p *iconPlay) stop() {
	if p.cancel != nil {
		p.cancel()
	}
	*p = iconPlay{}
}

func (r *iconRetint) draw(cv *render.Canvas, base *render.Icon, frac uint32, x, y int) {
	sc := cv.DeviceScale()
	if int(frac)*sc.Denom == sc.Num*render.FractionalDenom {
		cv.DrawImageDevice(r.drawn, floorDiv(x*sc.Num, sc.Denom), floorDiv(y*sc.Num, sc.Denom))
		return
	}
	w, h := base.LogicalSize()
	cv.DrawImageRect(r.drawn, render.Rect{X: x, Y: y, W: w, H: h})
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// NewIcon returns an icon widget around a rasterized icon.
func NewIcon(ic *render.Icon) *Icon {
	return &Icon{ic: ic}
}

// NewThemeIcon returns an icon widget that resolves name from the icon
// theme at size logical pixels, rasterized at the canvas device scale.
// Symbolic icons recolor to the theme Accent. Resolution failures paint
// nothing and surface through Err.
func NewThemeIcon(name string, size int) *Icon {
	return &Icon{kind: iconTheme, name: name, size: size}
}

// NewThemeIconFallback is NewThemeIcon with GTK's default fallbacks
// for app icons (GThemedIcon): a missing name resolves to its
// dash-shortened forms in turn, preferences-system-network to
// preferences-system, then preferences. A desktop entry's Icon= names
// a specific icon a theme may lack; the fallback re-resolves when the
// theme changes.
func NewThemeIconFallback(name string, size int) *Icon {
	i := NewThemeIcon(name, size)
	i.fallbacks = true
	return i
}

// ThemeIconExists reports whether name resolves in the current icon
// theme chain (hicolor included) or the unthemed fallback
// directories, at any size - GTK's IconTheme.has_icon. Apps use it to
// pick between candidate names (a distro logo, then a generic one)
// before building a NewThemeIcon, since a missing theme icon paints
// nothing.
func ThemeIconExists(name string) bool {
	if name == "" {
		return false
	}
	// The spec's nearest pass accepts any size, so one lookup at the
	// common 16px request at 1x (frac 120) answers for every size.
	_, err := icons.Lookup(name, 16, render.FractionalDenom)
	return err == nil
}

// IconSearchPaths returns the base directories theme icons resolve
// from: what SetIconSearchPaths set, else the XDG default (GTK's
// IconTheme.search_path).
func IconSearchPaths() []string {
	return icons.Default().SearchPaths()
}

// SetIconSearchPaths replaces the base directories theme icons resolve
// from, in priority order (GTK's IconTheme.set_search_path); nil
// restores the XDG default. Live themed icons re-resolve on the next
// repaint, which the application requests.
func SetIconSearchPaths(paths []string) {
	icons.Default().SetSearchPaths(paths)
}

// SetIconNamespace declares icon names starting with one of prefixes
// and a dash to be the application's own, kept in dir (relative) below
// the icon search paths, such as "hicolor/scalable/actions". The first
// themed icon an application draws otherwise lists every directory of
// the theme chain; these names need only dir, so an application drawing
// nothing else never lists the chain. A theme cannot override them. A
// name dir does not hold resolves as usual, so ThemeIconExists stays
// exact.
func SetIconNamespace(dir string, prefixes []string) {
	icons.Default().SetNamespace(dir, prefixes)
}

// RefreshIcons forgets every resolved theme icon, a found file and a
// miss alike, so icons installed or removed under the search paths
// since are picked up; live themed icons re-resolve on the repaint the
// application requests. Safe from any goroutine.
func RefreshIcons() {
	icons.Default().InvalidateTheme()
}

// NewFileIcon returns an icon widget that loads an image file (png,
// svg, svgz) and draws it at size logical pixels.
func NewFileIcon(path string, size int) *Icon {
	return &Icon{kind: iconFile, path: path, size: size}
}

// NewSVGIcon returns an icon widget that rasterizes embedded SVG bytes
// at size logical pixels.
func NewSVGIcon(svg []byte, size int) *Icon {
	return &Icon{kind: iconSVG, svg: svg, size: size}
}

// SetTint pins the symbolic recolor color; the zero color (the default)
// follows the theme Accent. On a static icon the raster is already
// final, so the tint is applied once, immediately, and cannot be
// undone.
func (i *Icon) SetTint(tint Color) {
	if tint == i.tint {
		return
	}
	i.tint = tint
	if i.kind == iconStatic {
		if i.ic != nil && tint != 0 {
			i.ic = i.ic.Tint(tint)
		}
		return
	}
	i.expire()
}

// Tint returns the pinned recolor color; the zero color (the default)
// follows the theme Accent.
func (i *Icon) Tint() Color { return i.tint }

// Name returns the theme icon's name; empty for the other kinds.
func (i *Icon) Name() string { return i.name }

// SetThemeName swaps a theme-resolved icon's name - the state-icon
// pattern (battery, volume, network): one widget, the glyph follows
// the state. A non-theme icon ignores the call; the next paint
// rasterizes the new glyph, a stateful one in its own initial state
// whatever state the old icon was moved to.
func (i *Icon) SetThemeName(name string) {
	if i.kind != iconTheme || i.name == name {
		return
	}
	i.name = name
	i.stateName = ""
	i.err = nil
	i.play.stop()
	i.expire()
}

// SetIconState moves an icon loaded from a stateful GTK symbolic icon to the
// state name picks (a state name, or a number from 0 to 63): paths
// leaving it play their out transitions, then paths entering it play
// their in transitions and start their animations, while the icon is on
// screen and reduced motion is off. An icon without states draws as it
// is; an unknown state surfaces through Err.
func (i *Icon) SetIconState(name string) {
	if i.stateName == name {
		return
	}
	i.stateName = name
	if i.play.icon == nil {
		return
	}
	i.enterState()
	i.Invalidate()
}

// IconStates are the states the icon declares once it is decoded from a
// stateful GTK symbolic icon, in order; nil for any other icon and
// before the decode.
func (i *Icon) IconStates() []string {
	if i.play.icon == nil {
		return nil
	}
	return i.play.icon.States()
}

// InitialIconState is the decoded icon's initial state in the form
// SetIconState takes: its name, or its number when the file names none;
// empty for a plain icon or before the icon decodes.
func (i *Icon) InitialIconState() string {
	if i.play.icon == nil {
		return ""
	}
	n := i.play.icon.Initial()
	if names := i.play.icon.States(); n < len(names) {
		return names[n]
	}
	return strconv.Itoa(n)
}

func (i *Icon) enterState() {
	if state, ok := i.namedState(); ok {
		i.play.player.SetState(i.play.icon, state, i.play.elapsed(i.AnimationClock()))
	}
}

func (i *Icon) restInState() {
	if state, ok := i.namedState(); ok {
		i.play.player.Rest(state, i.play.elapsed(i.AnimationClock()))
	}
}

func (i *Icon) namedState() (int, bool) {
	if i.stateName == "" {
		return 0, false
	}
	state, err := i.play.icon.StateNamed(i.stateName)
	if err != nil {
		i.err = err
		return 0, false
	}
	return state, true
}

// Err returns the resolution failure of a dynamic icon: an unknown
// theme name, a missing file, or undecodable data. Nil until a decode a
// paint asked for has failed.
func (i *Icon) Err() error { return i.err }

// effSize is the icon box: the stylesheet's -gtk-icon-size when set
// (it inherits, GTK's rule), else the constructor size.
func (i *Icon) effSize() int {
	return picki(i.style(i), style.PropIconSize, i.size)
}

// natural is the icon's content size.
func (i *Icon) natural() Size {
	if i.kind == iconStatic && i.ic != nil {
		w, h := i.ic.LogicalSize()
		return Size{W: w, H: h}
	}
	s := i.effSize()
	return Size{W: s, H: s}
}

// Measure returns the icon's pixel size inside the CSS box, clamped to
// con.
func (i *Icon) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := i.measureHit(axis, forSize); ok {
		return sz
	}
	v := i.style(i)
	return i.measureStore(axis, forSize, measureBox(v, boxOf(v, render.Insets{}), axis, forSize, func(axis Axis, forSize int) Sizes {
		return FixedSizes(i.natural().Along(axis))
	}))
}

// Arrange records the border box inside r, the margin box.
func (i *Icon) Arrange(r render.Rect) {
	border, _ := boxRects(boxOf(i.style(i), render.Insets{}), r)
	i.node.Arrange(border)
	i.prepareHere()
}

// prepareHere asks for the icon's decode at the scale its tree presents
// at, once that is known.
func (i *Icon) prepareHere() {
	if root := styleRootOf(&i.node); root.deviceScale() != 0 {
		i.prepare(root.deviceScale())
	}
}

// Paint draws the icon centered in the content box, as GtkImage
// centers its paintable (the CSS box layers first, when the stylesheet
// gives the icon any). Dynamic icons
// resolve first, re-rasterizing when the canvas device scale, the tint,
// the stylesheet's size, or the icon theme cache moved on since the
// last frame, with what is already decoded.
func (i *Icon) Paint(cv *render.Canvas) {
	v := i.style(i)
	b := boxOf(v, render.Insets{})
	radii := radiusOr(v, 0)
	fx := pushEffects(cv, v, i.bounds, radii)
	cv = fx.cv
	defer fx.pop()
	if bg := pickc(0, v, style.PropBackgroundColor, 0); bg != 0 || hasBoxLayers(v) {
		paintBoxBehind(cv, v, i.bounds, radii, b.border, bg)
	}
	defer paintOutline(cv, v, i.bounds, radii)
	if i.kind != iconStatic {
		i.resolveFor(cv)
		if i.ic == nil && !i.retint.active {
			return
		}
	}
	content := b.padding.Shrink(b.border.Shrink(i.bounds))
	nat := i.natural()
	x, y := content.X+(content.W-nat.W)/2, content.Y+(content.H-nat.H)/2
	if i.play.icon != nil {
		i.paintState(cv, x, y, v)
		return
	}
	if xformed(v) {
		if i.retint.active {
			i.ic, i.retint.active = i.base.Tint(i.resolvedTint), false
		}
		i.ic.DrawXformed(cv, x, y, v.IconXform.M)
		return
	}
	if i.retint.active {
		i.retint.draw(cv, i.base, i.resolvedFrac, x, y)
		return
	}
	i.ic.Draw(cv, x, y)
}

func xformed(v *style.Values) bool {
	return v.Has(style.PropIconTransform) && v.IconXform.M != render.Identity
}

func (i *Icon) paintState(cv *render.Canvas, x, y int, v *style.Values) {
	i.play.player.SetSettled(!anim.MotionOf(i).Travels())
	dst := i.retint.target(i.base.Image().Rect)
	i.play.moving = i.play.player.Draw(i.play.icon, dst, i.play.elapsed(i.AnimationClock()), i.resolvedTint)
	i.retint.commit()
	if i.play.moving && i.play.cancel == nil {
		i.play.cancel = anim.Drive(nodeOf(i), func(time.Time) bool {
			if !i.play.moving || !onScreen(i) {
				i.play.cancel = nil
				return false
			}
			i.Invalidate()
			return true
		})
	}
	if xformed(v) {
		frame, err := render.IconFromImage(dst, dst.Rect.Dx(), dst.Rect.Dy())
		if err != nil {
			panic(err)
		}
		frame.AtScale(render.FractionalScale(int(i.resolvedFrac))).DrawXformed(cv, x, y, v.IconXform.M)
		return
	}
	i.retint.draw(cv, i.base, i.resolvedFrac, x, y)
}

// HitTest returns the icon when p is inside its bounds.
func (i *Icon) HitTest(p Point) Widget {
	return i.HitLeaf(i, p)
}

// takeDamage drains the icon's pending repaint. An icon first expires
// its raster when the icons.Cache generation moved on (a SetTheme,
// SetStrokeWeight or InvalidateTheme call - there is no live theme-change
// signal by design; see icons.Cache), so the repaint this pass owes
// draws the new theme. Without the check the damage collector would
// see a clean widget and skip the switch. An icon that never resolved holds
// nothing to expire: its first paint reads the current theme.
func (i *Icon) takeDamage() (bounds render.Rect, extra []render.Rect, dirty bool) {
	if i.resolvedFrac != 0 && i.resolvedGen != icons.Default().Generation() {
		i.expire()
	}
	return i.node.takeDamage()
}

// expire marks the resolved raster out of date, so the next paint
// re-resolves, and schedules a repaint, asking for the decode ahead of
// it where the icon is laid out. The raster stays on show until its
// replacement is decoded.
func (i *Icon) expire() {
	i.err = nil
	i.resolvedTint = 0
	i.resolvedFrac = 0
	i.resolvedGen = 0
	if !i.bounds.Empty() {
		i.prepareHere()
	}
	i.Invalidate()
}

// resolveFor re-resolves the source when the last raster no longer
// matches this canvas.
func (i *Icon) resolveFor(cv *render.Canvas) {
	frac := fracOf(cv.DeviceScale())
	tint := i.tint
	if tint == 0 {
		// The stylesheet's color recolors symbolic glyphs, GTK's rule;
		// without one they follow the theme accent.
		if v := i.style(i); v.Has(style.PropColor) {
			tint = v.Color
		} else {
			tint = Current().Accent
		}
	}
	if !i.stale(frac, tint) {
		return
	}
	i.resolve(frac, tint)
}

// stale reports whether the resolved raster predates the canvas's
// device scale, the effective tint, or the icon theme cache generation.
func (i *Icon) stale(frac uint32, tint Color) bool {
	if i.resolvedGen != icons.Default().Generation() {
		return true
	}
	if i.err != nil {
		return false
	}
	if i.ic == nil && !i.retint.active {
		return true
	}
	return i.resolvedFrac != frac || i.resolvedTint != tint || i.resolvedSize != i.effSize()
}

// resolve brings the raster up to date with what is decoded for this
// canvas, asking for the decode when nothing is.
func (i *Icon) resolve(frac uint32, tint Color) {
	cache := icons.Default()
	gen := cache.Generation()
	box := iconBox{name: i.name, size: i.effSize(), frac: frac, weight: cache.StrokeWeight()}
	src, ok := i.peek(box)
	if !ok {
		i.request(box)
		if src, ok = i.peek(box); !ok {
			i.showNearest(box, tint)
			return
		}
	}
	i.resolvedFrac, i.resolvedTint, i.resolvedSize, i.resolvedGen = frac, tint, box.size, gen
	if src.Err != nil {
		i.err, i.ic, i.base, i.retint.active = src.Err, nil, nil, false
		return
	}
	i.err = nil
	i.apply(src, tint)
}

func (i *Icon) showNearest(box iconBox, tint Color) {
	if i.kind != iconTheme || i.ic != nil || i.retint.active {
		return
	}
	name, ok := i.themeName(box.name)
	if !ok {
		return
	}
	if src, ok := icons.Default().PeekNearest(name, box.size, box.frac); ok {
		i.apply(src, tint)
	}
}

func (i *Icon) themeName(name string) (string, bool) {
	if !i.fallbacks {
		return name, true
	}
	return icons.Default().PeekFallback(name)
}

// apply derives the raster on show from src: the natural one, a shared
// recolor the first time a themed raster is tinted, and the widget's own
// reused one for every other recolor.
func (i *Icon) apply(src icons.Raster, tint Color) {
	if st := src.Icon.Stateful(); st != nil {
		i.applyStateful(src.Icon, st)
		return
	}
	i.play.stop()
	switch mask := i.tint != 0 || src.Symbolic; {
	case !mask:
		i.ic, i.retint.active = src.Icon, false
	case i.kind == iconTheme && i.base != src.Icon:
		i.ic, i.retint.active = icons.Default().Tint(src, tint), false
	default:
		i.ic = nil
		i.retint.fill(src.Icon, tint)
	}
	i.base = src.Icon
}

func (i *Icon) applyStateful(base *render.Icon, st *render.StatefulIcon) {
	i.ic, i.retint.active, i.base = nil, false, base
	fresh := i.play.player == nil || i.play.gen != i.resolvedGen
	if fresh {
		i.play.stop()
		i.play.gen = i.resolvedGen
		i.play.player = render.NewIconPlayer(st, 0)
	}
	i.play.icon = st
	i.retint.target(base.Image().Rect)
	i.retint.commit()
	if fresh {
		i.restInState()
	}
}

// peek returns the source decoded for box if it is, reading nothing.
func (i *Icon) peek(box iconBox) (icons.Raster, bool) {
	if i.kind != iconTheme {
		return i.decoded.raster, i.decoded.box == box
	}
	name, ok := i.themeName(box.name)
	if !ok {
		return icons.Raster{}, false
	}
	return icons.Default().Peek(name, box.size, box.frac)
}

func (i *Icon) request(box iconBox) {
	settle := owe(&i.node)
	l := currentLoop()
	answered := func() {
		settle()
		if l != nil {
			i.Invalidate()
		}
	}
	if i.kind == iconTheme {
		fallbacks := i.fallbacks
		loadAsset(iconThemeKey{box, fallbacks}, l, func() { preloadThemeBox(box, fallbacks) }, answered)
		return
	}
	kind, path, svg, fx := i.kind, i.path, i.svg, effectsOf(l)
	var raster icons.Raster
	loaded := false
	loadAsset(iconSelfKey{i, box}, l, func() {
		raster, loaded = fx.decodeIconSource(kind, path, svg, box), true
	}, func() {
		if loaded {
			i.decoded = iconDecoded{box: box, raster: raster}
		}
		answered()
	})
}

func preloadThemeBox(box iconBox, fallbacks bool) {
	cache := icons.Default()
	name := box.name
	if fallbacks {
		name = cache.FallbackName(name)
	}
	_ = cache.Preload(name, box.size, box.frac)
}

func (fx assetEffects) decodeIconSource(kind iconKind, path string, svg []byte, box iconBox) icons.Raster {
	data, name := svg, "icon.svg"
	if kind == iconFile {
		var err error
		name = filepath.Base(path)
		if data, err = fx.read(path, icons.FileLimit); err != nil {
			return icons.Raster{Err: err}
		}
	}
	ic, err := fx.decode(data, name, box.size, box.frac, box.weight)
	return icons.Raster{Icon: ic, Symbolic: icons.IsSymbolic(name, data), Err: err}
}

// fracOf converts a canvas device scale to the 120-based convention of
// internal/scale: 120 is 1x, 240 is 2x. The app pipeline always feeds
// canvases a denominator of 120, so the conversion is exact there.
func fracOf(scale render.DeviceScale) uint32 {
	if scale.Num <= 0 || scale.Denom <= 0 {
		return 0
	}
	return intconv.Clamp[uint32]((scale.Num*render.FractionalDenom + scale.Denom/2) / scale.Denom)
}

// PreloadThemeIcon decodes the icon NewThemeIconFallback(name, size)
// will paint at scale, so its first paint reads and
// rasterizes nothing. It reads the disk, so it belongs off the UI loop,
// and it is safe from any goroutine. name may also be an absolute path.
// The error is why the icon will paint nothing (missing, not a regular
// file, undecodable), and a later preload of it returns the same.
func PreloadThemeIcon(name string, size int, scale render.DeviceScale) error {
	cache := icons.Default()
	frac := fracOf(scale)
	fallback := cache.FallbackName(name)
	if fallback == name {
		return cache.Preload(name, size, frac)
	}
	painted := cache.Preload(fallback, size, frac)
	_ = cache.Preload(name, size, frac)
	return painted
}

// ThemeIconPreloaded reports whether PreloadThemeIcon's work is done for
// this icon, which a paint also does. It never blocks, so the UI loop may
// ask: while the cache is busy the answer is no.
func ThemeIconPreloaded(name string, size int, scale render.DeviceScale) bool {
	return icons.Default().Cached(name, size, fracOf(scale))
}

func (i *Icon) elementName() (Widget, string) { return i, "image" }
