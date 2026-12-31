package widget

import (
	"fmt"
	"image"
	"image/draw"
	"iter"
	"math"
	"sync/atomic"

	memory "github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/gomath"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/ui/internal/imgcache"
)

const (
	imageViewTile      = 256
	imageViewPad       = 2
	imageViewMaxZoom   = 32.0
	imageViewZoomStep  = 1.25
	imageViewMinBudget = 4
)

// DefaultImageViewBudget is the most bytes an ImageView keeps of a
// downsampled copy of its source unless SetBudget says otherwise.
const DefaultImageViewBudget = imgcache.DefaultByteLimit

var imageViewPixels memory.Shared

// ImageView shows one picture to look at closely, as an image viewer
// and Quick Look do: fitted into its box to start, zoomed by the wheel,
// Ctrl+wheel, a pinch or the + - 0 1 keys about the pointer, the
// pinch's centre or the box's centre, panned by a drag, a finger scroll
// or the arrow keys once it outgrows the box, turned and mirrored, and
// shown in the orientation its file records. An animated GIF or APNG
// plays at any zoom.
//
// The view never copies its source whole. It paints tiles of the part
// on show, each a raster of a mip level at the level's own size, drawn
// through the zoom and pan sampled bilinearly: from the source itself
// once a source pixel covers more than half a device pixel, and
// otherwise from one copy of the source downsampled by a power of two,
// the finest the budget (SetBudget) holds, which it builds again finer
// as the zoom goes in. A zoom within a level and a pan draw the rasters
// it already holds, and a GPU renderer the textures it keeps of them. A source of any size, its pixels off the Go heap
// as a decoder within its own budget left them, shows within the
// view's.
type ImageView struct {
	node
	src    image.Image
	stored exif.Orientation
	turned exif.Orientation
	budget int
	gen    uint64
	// work runs the view's off-loop work.
	work func(func())

	fit    bool
	zoom   float64
	cx, cy float64

	key      string
	tileKeys []string
	level    *imageViewLevel
	// outgoing is the copy shown while a crossing makes the copy that
	// replaces it, kept until the new one has drawn whole.
	outgoing *imageViewLevel
	// shown is the level the view last drew whole, -1 before its first
	// paint and shownStandIn while it draws a stand-in; job, the goroutine
	// making a new level and its tiles, nil when none does.
	shown int
	job   *imageViewJob
	// size is the stored picture's size, whatever src is; standIn, a
	// downscaled copy src stood for until Refine, kept while the
	// picture's own tiles come, its tiles keyed standInKey.
	size       image.Point
	standIn    image.Image
	standInKey string

	play    imagePlayback
	pointer Point
	grab    imageViewGrab
	pinch   imageViewPinch
}

// imageViewLevel is a copy of the source downsampled by 1<<shrink, its
// pixels off the Go heap, freed when the last of its holders, the view
// and the goroutines reading it, releases it.
type imageViewLevel struct {
	shrink int
	img    *image.RGBA
	mem    memory.Slice[byte]
	refs   atomic.Int32
}

// newImageViewLevel returns an unfilled level shrink of a source of
// bounds b, held once by its caller.
func newImageViewLevel(shrink int, b image.Rectangle) (*imageViewLevel, error) {
	w, h := levelSize(b, shrink)
	mem, err := memory.MakeSlice[byte](&imageViewPixels, 4*w*h)
	if err != nil {
		return nil, fmt.Errorf("widget: ImageView: a %dx%d level: %w", w, h, err)
	}
	l := &imageViewLevel{shrink: shrink, img: &image.RGBA{Pix: mem.Elems(), Stride: 4 * w, Rect: image.Rect(0, 0, w, h)}, mem: mem}
	l.refs.Store(1)
	return l, nil
}

// hold holds l once more, for a holder that already holds it to hand on.
func (l *imageViewLevel) hold() *imageViewLevel {
	l.refs.Add(1)
	return l
}

// release lets go of one hold on l, freeing its pixels with the last.
func (l *imageViewLevel) release() {
	n := l.refs.Add(-1)
	switch {
	case n > 0:
		return
	case n < 0:
		panic(fmt.Sprintf("widget: ImageView: a level shrunk %d released once more than held", l.shrink))
	}
	if err := memory.FreeSlice(&imageViewPixels, l.mem); err != nil {
		panic(fmt.Sprintf("widget: ImageView: freeing a %d byte level: %v", l.mem.Len(), err))
	}
	if err := imageViewPixels.Trim(); err != nil {
		imageWarn(fmt.Errorf("widget: ImageView: returning a freed level's pages: %w", err))
	}
}

// imageViewJob is a goroutine making level shrink, or only its tiles,
// off the loop; stop tells it the view let go of them, so it makes no
// more.
type imageViewJob struct {
	shrink int
	stop   atomic.Bool
}

type imageViewState struct {
	fit    bool
	zoom   float64
	cx, cy float64
}

type imageViewGrab struct {
	on   bool
	from Point
	at   imageViewState
}

type imageViewPinch struct {
	on     bool
	zoom   float64
	sx, sy float64
	before imageViewState
}

// NewImageView returns a view of img, stored in orientation o (what
// exif.Read says of its file, exif.TopLeft for a picture without one),
// fitted into its box. The view reads img until SetImage replaces it or
// the view leaves the screen for good, and the goroutines making its
// tiles until they end, which render.Retire waits for: free memory img
// holds off the Go heap through render.Retire. Treat it as read-only. A
// nil img shows nothing.
func NewImageView(img image.Image, o exif.Orientation) *ImageView {
	v := &ImageView{budget: DefaultImageViewBudget, work: goWork}
	v.play.bind(v)
	v.showWhole(img, o)
	return v
}

func (v *ImageView) elementName() (Widget, string) { return v, "imageview" }

// SetImage shows img, stored in orientation o, fitted and unturned, in
// place of the current picture, as NewImageView does.
func (v *ImageView) SetImage(img image.Image, o exif.Orientation) {
	if v.standIn == nil && o == v.stored && sameImage(img, v.src) {
		return
	}
	v.showWhole(img, o)
}

func (v *ImageView) showWhole(img image.Image, o exif.Orientation) {
	var size image.Point
	if img != nil {
		size = img.Bounds().Size()
	}
	v.show(img, nil, size, o)
}

// SetStandIn shows standIn, a downscaled copy of a picture of size,
// stored in orientation o, as SetImage would show the picture, until
// Refine hands it the picture itself: a viewer shows what a quick
// decode gives while the full one runs. The view reads standIn until
// Refine's picture has drawn whole in its place.
func (v *ImageView) SetStandIn(standIn image.Image, size image.Point, o exif.Orientation) {
	if standIn == nil || size.X <= 0 || size.Y <= 0 {
		panic(fmt.Sprintf("widget: ImageView.SetStandIn: a stand-in for a %v picture", size))
	}
	if v.standIn != nil && sameImage(standIn, v.standIn) && size == v.size && o == v.stored {
		return
	}
	v.show(standIn, standIn, size, o)
}

// Refine replaces the stand-in SetStandIn showed with img, the picture
// itself, keeping the view's zoom, centre and turns: the picture's own
// tiles replace the stand-in's as they come, with no jump.
func (v *ImageView) Refine(img image.Image) {
	if v.standIn == nil || v.src != v.standIn {
		panic("widget: ImageView.Refine: no stand-in shows")
	}
	if img == nil || img.Bounds().Size() != v.size {
		panic(fmt.Sprintf("widget: ImageView.Refine: a picture of %v for a stand-in of a %v one", img.Bounds().Size(), v.size))
	}
	v.src = img
	v.shown = shownStandIn
	v.Invalidate()
}

// shownStandIn is shown while the view draws its stand-in.
const shownStandIn = -2

// show shows img standing for a picture of size, standIn when it is a
// stand-in, as SetImage and SetStandIn do.
func (v *ImageView) show(img, standIn image.Image, size image.Point, o exif.Orientation) {
	if img != nil && !o.Valid() {
		panic(fmt.Sprintf("widget: ImageView.SetImage: orientation %d is not one of 1-8", o))
	}
	v.dropRasters()
	v.src, v.stored, v.turned = img, o, exif.TopLeft
	v.standIn, v.size = standIn, size
	v.gen++
	v.shown = -1
	v.key = memKey()
	v.fit, v.zoom, v.cx, v.cy = true, 0, 0, 0
	v.grab, v.pinch = imageViewGrab{}, imageViewPinch{}
	v.play.restart(v)
	v.InvalidateLayout()
}

// SetBudget sets the most bytes the view keeps of a downsampled copy of
// its source, at least the 4 bytes of one pixel. A smaller budget shows
// a zoomed-out picture from a coarser copy; nothing the view keeps ever
// exceeds it.
func (v *ImageView) SetBudget(bytes int) {
	if bytes < imageViewMinBudget {
		panic(fmt.Sprintf("widget: ImageView.SetBudget: %d bytes cannot hold one pixel", bytes))
	}
	if bytes == v.budget {
		return
	}
	v.budget = bytes
	if v.level != nil && len(v.level.img.Pix) > bytes {
		v.freeLevel()
	}
	if v.outgoing != nil && len(v.outgoing.img.Pix) > bytes {
		v.freeOutgoing()
	}
	v.Invalidate()
}

// Budget returns the most bytes the view keeps of a downsampled copy of
// its source.
func (v *ImageView) Budget() int { return v.budget }

// Orientation returns the orientation the picture shows in: its file's,
// then the view's turns and mirrors.
func (v *ImageView) Orientation() exif.Orientation { return v.stored.Then(v.turned) }

// RotateClockwise turns the picture a quarter clockwise.
func (v *ImageView) RotateClockwise() { v.turn(exif.RightTop) }

// RotateCounterClockwise turns the picture a quarter counter-clockwise.
func (v *ImageView) RotateCounterClockwise() { v.turn(exif.LeftBottom) }

// FlipHorizontal mirrors the picture left to right.
func (v *ImageView) FlipHorizontal() { v.turn(exif.TopRight) }

// FlipVertical mirrors the picture top to bottom.
func (v *ImageView) FlipVertical() { v.turn(exif.BottomLeft) }

func (v *ImageView) turn(t exif.Orientation) {
	if v.src == nil {
		return
	}
	w, h := v.shownSize()
	cx, cy := t.Shown(v.cx, v.cy, w, h)
	v.dropTiles()
	v.turned = v.turned.Then(t)
	if !v.fit {
		v.setView(imageViewState{zoom: v.zoom, cx: cx, cy: cy})
	}
	v.InvalidateLayout()
}

// Fitted reports whether the picture is fitted into the box, as it
// starts: it then follows the box as it resizes.
func (v *ImageView) Fitted() bool { return v.fit }

// Zoom returns the device pixels one picture pixel covers: 1 at actual
// size.
func (v *ImageView) Zoom() float64 { return v.current().zoom / v.oneToOne() }

// SetZoom zooms to zoom device pixels per picture pixel about the
// box's centre, within the fitted zoom and 32.
func (v *ImageView) SetZoom(zoom float64) { v.ZoomAt(zoom, v.boxCentre()) }

// ZoomAt zooms to zoom device pixels per picture pixel keeping the
// picture point under p, in root coordinates, where it is.
func (v *ImageView) ZoomAt(zoom float64, p Point) {
	sx, sy := v.sourceAt(p)
	v.anchor(zoom*v.oneToOne(), sx, sy, p)
}

// ZoomToFit fits the picture into the box, never above actual size.
func (v *ImageView) ZoomToFit() { v.setView(imageViewState{fit: true}) }

// ZoomActualSize shows the picture at actual size, one picture pixel
// per device pixel, about the box's centre.
func (v *ImageView) ZoomActualSize() { v.SetZoom(1) }

// PictureAt returns the point of the picture, in its pixels as shown,
// under p in root coordinates.
func (v *ImageView) PictureAt(p Point) (x, y float64) { return v.sourceAt(p) }

// ViewAt returns where, in root coordinates, the point x, y of the
// picture, in its pixels as shown, lies: PictureAt's inverse.
func (v *ImageView) ViewAt(x, y float64) (float64, float64) {
	s := v.current()
	c := v.boxCentre()
	return float64(c.X) + float64((x-s.cx)*s.zoom), float64(c.Y) + float64((y-s.cy)*s.zoom)
}

// Frame reports the frame an animated picture shows (0 for a still).
func (v *ImageView) Frame() int { return v.play.frame }

func (v *ImageView) shownSize() (float64, float64) {
	if v.src == nil {
		return 0, 0
	}
	w, h := v.Orientation().Size(v.size.X, v.size.Y)
	return float64(w), float64(h)
}

func (v *ImageView) oneToOne() float64 {
	scale := DeviceScaleOf(v)
	if scale.Num == 0 {
		return 1
	}
	return float64(scale.Denom) / float64(scale.Num)
}

func (v *ImageView) fitZoom() float64 {
	w, h := v.shownSize()
	if w == 0 || h == 0 || v.bounds.Empty() {
		return v.oneToOne()
	}
	return min(float64(v.bounds.W)/w, float64(v.bounds.H)/h, v.oneToOne())
}

func (v *ImageView) maxZoom() float64 { return max(v.fitZoom(), imageViewMaxZoom*v.oneToOne()) }

func (v *ImageView) current() imageViewState {
	if v.fit {
		w, h := v.shownSize()
		return imageViewState{fit: true, zoom: v.fitZoom(), cx: float64(w / 2), cy: float64(h / 2)}
	}
	return imageViewState{zoom: v.zoom, cx: v.cx, cy: v.cy}
}

func (v *ImageView) boxCentre() Point {
	return Point{X: v.bounds.X + v.bounds.W/2, Y: v.bounds.Y + v.bounds.H/2}
}

func (v *ImageView) sourceAt(p Point) (float64, float64) {
	s := v.current()
	c := v.boxCentre()
	return s.cx + float64(p.X-c.X)/s.zoom, s.cy + float64(p.Y-c.Y)/s.zoom
}

func (v *ImageView) anchor(zoom, sx, sy float64, p Point) {
	zoom = min(max(zoom, v.fitZoom()), v.maxZoom())
	c := v.boxCentre()
	v.setView(imageViewState{zoom: zoom, cx: sx - float64(p.X-c.X)/zoom, cy: sy - float64(p.Y-c.Y)/zoom})
}

func (v *ImageView) setView(s imageViewState) {
	if v.src == nil {
		return
	}
	if !s.fit && s.zoom <= v.fitZoom() {
		s.fit = true
	}
	if s.fit {
		s = imageViewState{fit: true}
	} else {
		w, h := v.shownSize()
		s.cx = clampCentre(s.cx, w, float64(v.bounds.W)/s.zoom)
		s.cy = clampCentre(s.cy, h, float64(v.bounds.H)/s.zoom)
	}
	if s == (imageViewState{fit: v.fit, zoom: v.zoom, cx: v.cx, cy: v.cy}) {
		return
	}
	v.fit, v.zoom, v.cx, v.cy = s.fit, s.zoom, s.cx, s.cy
	v.Invalidate()
}

func clampCentre(c, extent, view float64) float64 {
	half := float64(view / 2)
	if extent <= view {
		return float64(extent / 2)
	}
	return min(max(c, half), extent-half)
}

func (v *ImageView) pannable() bool {
	if v.fit {
		return false
	}
	w, h := v.shownSize()
	return w*v.zoom > float64(v.bounds.W) || h*v.zoom > float64(v.bounds.H)
}

func (v *ImageView) panBy(dx, dy float64) {
	if !v.pannable() {
		return
	}
	v.setView(imageViewState{zoom: v.zoom, cx: v.cx + dx/v.zoom, cy: v.cy + dy/v.zoom})
}

func (v *ImageView) zoomBy(steps int, p Point) {
	if v.src == nil || steps == 0 {
		return
	}
	sx, sy := v.sourceAt(p)
	v.anchor(float64(v.current().zoom*gomath.Pow(imageViewZoomStep, float64(steps))), sx, sy, p)
}

// Measure requests the picture's shown size, scaling down to the room
// across as a picture does.
func (v *ImageView) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := v.measureHit(axis, forSize); ok {
		return sz
	}
	w, h := v.shownSize()
	return v.measureStore(axis, forSize, pictureRequest(Size{W: int(w), H: int(h)}, axis, forSize))
}

// Arrange records the box, keeps a zoomed picture's view inside it, and
// starts or stops an animation with visibility.
func (v *ImageView) Arrange(r render.Rect) {
	v.node.Arrange(r)
	if !v.fit {
		v.setView(imageViewState{zoom: v.zoom, cx: v.cx, cy: v.cy})
	}
	v.syncPlayback()
}

func (v *ImageView) syncPlayback() { v.play.sync(v) }

func (v *ImageView) animation() *render.Animation { return animationOf(v.src) }

func (v *ImageView) resumeSeen() { v.syncPlayback() }

// HitTest makes the whole box the target.
func (v *ImageView) HitTest(p Point) Widget { return v.HitLeaf(v, p) }

// Role is RoleImage: the picture it shows, described by its zoom.
func (v *ImageView) Role() Role { return RoleImage }

func (v *ImageView) a11yDescription() string {
	if v.src == nil {
		return ""
	}
	pct := int(math.Round(v.Zoom() * 100))
	if v.fit {
		return fmt.Sprintf(Tr("Fitted at %d%%"), pct)
	}
	return fmt.Sprintf(Tr("Zoomed to %d%%"), pct)
}

func (v *ImageView) focusable() bool { return v.src != nil }

// KeyAction implements KeyActionHandler: the arrows pan a picture
// larger than the box.
func (v *ImageView) KeyAction(a KeyAction, _ Mods) {
	switch a {
	case KeyLeft:
		v.panBy(-float64(wheelStep(v.bounds.W)), 0)
	case KeyRight:
		v.panBy(float64(wheelStep(v.bounds.W)), 0)
	case KeyUp:
		v.panBy(0, -float64(wheelStep(v.bounds.H)))
	case KeyDown:
		v.panBy(0, float64(wheelStep(v.bounds.H)))
	}
}

// InsertRune implements RuneHandler: + and = zoom in and - out about
// the box's centre, 0 fits and 1 shows actual size.
func (v *ImageView) InsertRune(r rune) {
	switch r {
	case '+', '=':
		v.zoomBy(1, v.boxCentre())
	case '-':
		v.zoomBy(-1, v.boxCentre())
	case '0':
		v.ZoomToFit()
	case '1':
		v.ZoomActualSize()
	}
}

// HoverMove implements HoverMover: the wheel zooms about the pointer.
func (v *ImageView) HoverMove(p Point) { v.pointer = p }

// ScrollBy implements ScrollHandler: a wheel step down zooms out and
// up zooms in about the pointer; a sideways step pans.
func (v *ImageView) ScrollBy(dx, dy int) {
	v.zoomBy(-dy, v.pointer)
	v.panBy(float64(dx*wheelStep(v.bounds.W)), 0)
}

// ScrollPixels implements PixelScroller: a finger scroll pans.
func (v *ImageView) ScrollPixels(dx, dy float64) { v.panBy(dx, dy) }

func (v *ImageView) listensScroll() bool { return true }

func (v *ImageView) claimScroll(e ScrollEvent) bool {
	if v.node.claimScroll(e) {
		return true
	}
	if e.Mods&ModCtrl == 0 || e.DY == 0 {
		return false
	}
	v.zoomBy(-e.DY, e.At)
	return true
}

// Gesture implements GestureHandler: a pinch zooms about its centre,
// and the picture follows the centre as it moves.
func (v *ImageView) Gesture(g Gesture) bool {
	if g.Kind != GesturePinch || v.src == nil {
		return false
	}
	switch g.Phase {
	case GestureBegin:
		sx, sy := v.sourceAt(g.At)
		v.pinch = imageViewPinch{on: true, zoom: v.current().zoom, sx: sx, sy: sy, before: imageViewState{fit: v.fit, zoom: v.zoom, cx: v.cx, cy: v.cy}}
	case GestureUpdate:
		if v.pinch.on {
			v.anchor(float64(v.pinch.zoom*g.Scale), v.pinch.sx, v.pinch.sy, g.At)
		}
	case GestureEnd:
		v.pinch = imageViewPinch{}
	case GestureCancel:
		if v.pinch.on {
			v.setView(v.pinch.before)
		}
		v.pinch = imageViewPinch{}
	}
	return true
}

// SetPressed implements PressSetter: a release ends a drag.
func (v *ImageView) SetPressed(on bool) {
	if !on {
		v.grab = imageViewGrab{}
	}
}

// PressAt implements PressAter: a press grabs the picture where it
// lands.
func (v *ImageView) PressAt(p Point) {
	v.grab = imageViewGrab{on: true, from: p, at: v.current()}
}

// DragMove implements DragMover: the grabbed picture follows the
// pointer.
func (v *ImageView) DragMove(p Point) {
	if !v.grab.on || !v.pannable() {
		return
	}
	at := v.grab.at
	v.setView(imageViewState{zoom: at.zoom, cx: at.cx - float64(p.X-v.grab.from.X)/at.zoom, cy: at.cy - float64(p.Y-v.grab.from.Y)/at.zoom})
}

// CursorName implements CursorNamer: an open hand over a picture that
// pans, a closed one while dragging it.
func (v *ImageView) CursorName() string {
	switch {
	case !v.pannable():
		return ""
	case v.grab.on:
		return xcursor.ShapeGrabbing
	}
	return xcursor.ShapeGrab
}

func (v *ImageView) detach() {
	v.dropRasters()
	v.play.stop()
}

func (v *ImageView) dropRasters() {
	if v.key != "" {
		imgcache.Default().InvalidateSource(v.key)
	}
	v.dropTiles()
	v.freeLevel()
	v.freeOutgoing()
	v.dropStandIn()
}

// dropStandIn lets go of the stand-in and its tiles: the picture drew
// whole without them, or another replaces it.
func (v *ImageView) dropStandIn() {
	v.standIn = nil
	if v.standInKey != "" {
		imgcache.Default().InvalidateSource(v.standInKey)
		v.standInKey = ""
	}
}

// standInKeyed is the key of the stand-in's tiles.
func (v *ImageView) standInKeyed() string {
	if v.standInKey == "" {
		v.standInKey = memKey()
	}
	return v.standInKey
}

// levelKey is the key of level shrink's tiles, the stand-in's for
// shownStandIn.
func (v *ImageView) levelKey(shrink int) string {
	if shrink == shownStandIn {
		return v.standInKeyed()
	}
	return v.tileKey(shrink)
}

// stopJob tells the job, if any, that the view lets go of what it makes.
func (v *ImageView) stopJob() {
	if v.job != nil {
		v.job.stop.Store(true)
		v.job = nil
	}
}

func (v *ImageView) dropTiles() {
	v.stopJob()
	for _, k := range v.tileKeys {
		imgcache.Default().InvalidateSource(k)
	}
	v.tileKeys = v.tileKeys[:0]
}

func (v *ImageView) freeLevel() {
	if v.level == nil {
		return
	}
	level := v.level
	v.level = nil
	level.release()
}

func (v *ImageView) freeOutgoing() {
	if v.outgoing == nil {
		return
	}
	level := v.outgoing
	v.outgoing = nil
	level.release()
}

// adopt makes level the copy the view holds, keeping the copy shown as
// outgoing until a frame draws level whole.
func (v *ImageView) adopt(level *imageViewLevel) {
	if v.outgoing == nil && v.level != nil && v.level.shrink == v.shown {
		v.outgoing, v.level = v.level, nil
	}
	v.freeLevel()
	v.level = level
}

// showLevel records that level shrink drew whole: the stand-in and an
// outgoing copy it replaces go, and an outgoing copy it is becomes the
// one held.
func (v *ImageView) showLevel(shrink int) {
	v.shown = shrink
	v.dropStandIn()
	if v.outgoing == nil {
		return
	}
	if v.outgoing.shrink != shrink {
		v.freeOutgoing()
		return
	}
	v.freeLevel()
	v.level, v.outgoing = v.outgoing, nil
}

// heldLevel is the copy downsampled by 1<<shrink the view holds, nil
// when it holds none.
func (v *ImageView) heldLevel(shrink int) *imageViewLevel {
	for _, l := range [...]*imageViewLevel{v.level, v.outgoing} {
		if l != nil && l.shrink == shrink {
			return l
		}
	}
	return nil
}

// levelSource is what level shrink is made from: the coarsest copy the
// view holds finer than it, held once more for the maker to release,
// or the source itself, nil.
func (v *ImageView) levelSource(shrink int) (image.Image, *imageViewLevel) {
	var from *imageViewLevel
	for _, l := range [...]*imageViewLevel{v.level, v.outgoing} {
		if l != nil && l.shrink < shrink && (from == nil || l.shrink > from.shrink) {
			from = l
		}
	}
	if from == nil {
		return v.src, nil
	}
	return from.img, from.hold()
}

// fillLevel resamples from, the source or a finer copy of it, into
// level.
func fillLevel(level *imageViewLevel, from image.Image) error {
	if err := render.ResampleTo(level.img, from, from.Bounds()); err != nil {
		return fmt.Errorf("widget: ImageView: resampling a %v level: %w", level.img.Rect.Size(), err)
	}
	return nil
}

func (v *ImageView) tileKey(shrink int) string {
	for len(v.tileKeys) <= shrink {
		v.tileKeys = append(v.tileKeys, memKey())
	}
	return v.tileKeys[shrink]
}

func levelSize(b image.Rectangle, shrink int) (int, int) {
	d := 1 << shrink
	return (b.Dx() + d - 1) / d, (b.Dy() + d - 1) / d
}

func wantedShrink(zd float64) int {
	if zd >= 1 {
		return 0
	}
	return max(0, int(math.Floor(gomath.Log2(1/zd)+0.5)))
}

func (v *ImageView) shrinkFor(zd float64) int {
	k := wantedShrink(zd)
	if k == 0 || animationOf(v.src) != nil {
		return 0
	}
	b := image.Rectangle{Max: v.size}
	for {
		w, h := levelSize(b, k)
		if 4*w*h <= v.budget || w == 1 && h == 1 {
			return k
		}
		k++
	}
}

// levelFor is level shrink of a still picture, made in place when the
// view does not hold it: a paint without a loop to make it off.
func (v *ImageView) levelFor(shrink int) (image.Image, error) {
	if base, ok := v.readyLevel(shrink); ok {
		return base, nil
	}
	level, err := newImageViewLevel(shrink, v.src.Bounds())
	if err != nil {
		return nil, err
	}
	from, held := v.levelSource(shrink)
	err = fillLevel(level, from)
	if held != nil {
		held.release()
	}
	if err != nil {
		level.release()
		return nil, err
	}
	v.adopt(level)
	return level.img, nil
}

// viewAxis places one axis of a level's tiles on the device: n level
// pixels across, scale device pixels to a level pixel and the level's
// first pixel at origin, in tiles of imageViewTile pixels.
type viewAxis struct {
	n      int
	scale  float64
	origin int
}

// edge is the device pixel level pixel x starts at, rounded: two tiles
// meeting at x share it, so their pixels partition the picture's.
func (a viewAxis) edge(x int) int { return a.origin + int(math.Round(float64(x)*a.scale)) }

// at is the device position of level pixel x, unrounded.
func (a viewAxis) at(x int) float64 { return float64(a.origin) + float64(float64(x)*a.scale) }

func (a viewAxis) tiles() int { return (a.n + imageViewTile - 1) / imageViewTile }

func (a viewAxis) tile(i int) (lo, hi int) { return i * imageViewTile, min((i+1)*imageViewTile, a.n) }

func (a viewAxis) visible(lo, hi int) (first, last int) {
	if hi <= lo || a.n == 0 {
		return 0, -1
	}
	px := int(math.Floor(float64(lo-a.origin) / a.scale))
	first = min(max(px/imageViewTile-1, 0), a.tiles()-1)
	for first < a.tiles()-1 {
		if _, h := a.tile(first); a.edge(h) > lo {
			break
		}
		first++
	}
	last = first
	for last+1 < a.tiles() {
		if l, _ := a.tile(last + 1); a.edge(l) >= hi {
			break
		}
		last++
	}
	return first, last
}

// Paint draws the tiles of the picture on show inside the damage.
func (v *ImageView) Paint(cv *render.Canvas) {
	if v.src == nil {
		return
	}
	box := cv.MapBox(v.bounds)
	prev := cv.PushClipDevice(box)
	defer cv.PopClip(prev)
	clip := prev.Intersect(box)
	if clip.Empty() {
		return
	}
	sc := cv.DeviceScale()
	scale := float64(sc.Num) / float64(sc.Denom)
	s := v.current()
	zd := s.zoom * scale
	shrink := v.shrinkFor(zd)
	if v.job != nil && v.job.shrink != shrink {
		v.stopJob()
	}
	place := v.placement(s, box, zd)
	if v.src == v.standIn {
		key := v.standInKeyed()
		ax, ay := place.axes(v.standIn)
		for t := range ax.covering(ay, clip) {
			v.paintTile(cv, v.standIn, key, ax, ay, t)
		}
		return
	}
	if a := animationOf(v.src); a != nil {
		v.paintAnimation(cv, clip, place, a)
		return
	}
	if l := currentLoop(); l != nil {
		if _, ready := v.readyLevel(shrink); !ready || v.shown != shrink {
			v.paintCrossing(cv, clip, place, shrink, l)
			return
		}
	}
	base, err := v.levelFor(shrink)
	if err != nil {
		imageWarn(err)
		return
	}
	v.showLevel(shrink)
	key := v.tileKey(shrink)
	ax, ay := place.axes(base)
	for t := range ax.covering(ay, clip) {
		v.paintTile(cv, base, key, ax, ay, t)
	}
}

// paintAnimation draws the tiles of the frame a shows, always at the
// picture's own size, compositing the frame only for a tile the view
// does not hold.
func (v *ImageView) paintAnimation(cv *render.Canvas, clip render.Rect, place placement, a *render.Animation) {
	v.showLevel(0)
	key := v.tileKey(0)
	ax, ay := place.axes(a)
	composited := func() (image.Image, error) { return v.play.picture(a) }
	for t := range ax.covering(ay, clip) {
		v.paintTileOf(cv, composited, t.rasterKey(key, v.play.frame), ax, ay, t)
	}
	v.play.readAhead(a, func(frame int) bool {
		for t := range ax.covering(ay, clip) {
			if _, held := imgcache.Default().Peek(t.rasterKey(key, frame)); !held {
				return true
			}
		}
		return false
	})
}

// placement is where the view's picture lies on the device: its
// orientation and shown size, the box's centre and the view's centre
// and zoom, in device pixels.
type placement struct {
	o      exif.Orientation
	w, h   float64
	cx, cy float64
	at     imageViewState
	zd     float64
}

func (v *ImageView) placement(s imageViewState, box render.Rect, zd float64) placement {
	w, h := v.shownSize()
	return placement{
		o: v.Orientation(), w: w, h: h, at: s, zd: zd,
		cx: float64(2*box.X+box.W) / 2,
		cy: float64(2*box.Y+box.H) / 2,
	}
}

// axes place base, a level of the picture, on the device.
func (p placement) axes(base image.Image) (viewAxis, viewAxis) {
	bb := base.Bounds()
	lw, lh := p.o.Size(bb.Dx(), bb.Dy())
	return viewAxis{n: lw, scale: float64(p.w*p.zd) / float64(lw), origin: int(math.Round(p.cx - float64(p.at.cx*p.zd)))},
		viewAxis{n: lh, scale: float64(p.h*p.zd) / float64(lh), origin: int(math.Round(p.cy - float64(p.at.cy*p.zd)))}
}

// readyLevel is the image of level shrink when the view holds it now:
// the picture itself for 0.
func (v *ImageView) readyLevel(shrink int) (image.Image, bool) {
	if shrink == shownStandIn {
		return v.standIn, v.standIn != nil
	}
	if shrink == 0 {
		return v.src, true
	}
	if l := v.heldLevel(shrink); l != nil {
		return l.img, true
	}
	return nil, false
}

// imageViewChunk is how many tiles a preparing goroutine makes before
// the loop draws what it has, so a level's uploads spread over frames.
const imageViewChunk = 16

// paintCrossing draws a frame whose level shrink the view has not drawn
// whole: the new level's tiles it holds, and under each it does not
// what the view drew before (under), while a goroutine makes the rest
// off the loop, and the level first when the view does not hold it,
// each chunk landing in a frame of its own.
func (v *ImageView) paintCrossing(cv *render.Canvas, clip render.Rect, place placement, shrink int, l *eventLoop) {
	under := v.under(cv, place)
	base, ready := v.readyLevel(shrink)
	key := v.tileKey(shrink)
	lacks := !ready
	if ready {
		ax, ay := place.axes(base)
		for t := range ax.covering(ay, clip) {
			if imgcache.Default().HasRaster(t.rasterKey(key, 0)) {
				v.paintTile(cv, base, key, ax, ay, t)
				continue
			}
			lacks = true
			under(t.covers)
		}
	} else {
		under(clip)
	}
	if !lacks {
		v.showLevel(shrink)
		return
	}
	if v.job == nil {
		v.prepare(l, shrink, base, key, place, clip)
	}
}

// under draws, within a device rect, what stands in for a level not
// drawn yet: the tiles of the level shown when the view holds it, and
// otherwise the picture itself sampled through the map, as the GPU
// samples the texture it keeps of it.
func (v *ImageView) under(cv *render.Canvas, place placement) func(render.Rect) {
	if old, ok := v.readyLevel(v.shown); ok {
		oax, oay := place.axes(old)
		okey := v.levelKey(v.shown)
		return func(r render.Rect) {
			prev := cv.PushClipDevice(r)
			for u := range oax.covering(oay, r) {
				v.paintTile(cv, old, okey, oax, oay, u)
			}
			cv.PopClip(prev)
		}
	}
	b := v.src.Bounds()
	m := render.Translate(place.cx-float64(place.at.cx*place.zd), place.cy-float64(place.at.cy*place.zd)).
		Mul(render.Scale(place.zd, place.zd)).
		Mul(orientMap(place.o, float64(b.Dx()), float64(b.Dy()))).
		Mul(render.Translate(-float64(b.Min.X), -float64(b.Min.Y)))
	return func(r render.Rect) {
		prev := cv.PushClipDevice(r)
		cv.DrawImageMapped(v.src, render.Rect{X: b.Min.X, Y: b.Min.Y, W: b.Dx(), H: b.Dy()}, m)
		cv.PopClip(prev)
	}
}

// orientMap maps a stored w x h raster onto the picture o shows, as
// o.Shown places each point.
func orientMap(o exif.Orientation, w, h float64) render.Affine {
	e, f := o.Shown(0, 0, w, h)
	a, b := o.Shown(1, 0, w, h)
	c, d := o.Shown(0, 1, w, h)
	return render.Affine{A: a - e, B: b - f, C: c - e, D: d - f, E: e, F: f}
}

// prepare makes off the loop the tiles of level shrink, base, that the
// clip shows, and the level first when base is nil, from the nearest
// finer copy the view holds or the source, telling the loop to draw
// again after each chunk. The goroutine holds what it reads, the levels
// and, through render.Hold, the source, until it ends, and stops making
// tiles once the view lets go of them (stopJob); the loop then drops
// those it made, and a level it made that the view no longer wants.
func (v *ImageView) prepare(l *eventLoop, shrink int, base image.Image, key string, place placement, clip render.Rect) {
	gen := v.gen
	var level, held *imageViewLevel
	var from image.Image
	fresh := base == nil
	if fresh {
		lvl, err := newImageViewLevel(shrink, v.src.Bounds())
		if err != nil {
			imageWarn(err)
			return
		}
		level = lvl
		from, held = v.levelSource(shrink)
	} else if lvl := v.heldLevel(shrink); lvl != nil {
		level = lvl.hold()
	}
	job := &imageViewJob{shrink: shrink}
	v.job = job
	settle := owe(&v.node)
	unhold := render.Hold()
	redraw := func() {
		if gen == v.gen {
			v.Invalidate()
		}
	}
	finish := func(err error) {
		l.invoke(func() {
			settle()
			if v.job == job {
				v.job = nil
			} else {
				imgcache.Default().InvalidateSource(key)
			}
			if err != nil {
				imageWarn(err)
			}
			redraw()
		})
	}
	v.work(func() {
		defer unhold()
		if level != nil {
			defer level.release()
		}
		if fresh {
			err := fillLevel(level, from)
			if held != nil {
				held.release()
			}
			if err != nil {
				finish(err)
				return
			}
			adopted := level.hold()
			l.invoke(func() {
				if v.job != job {
					adopted.release()
					return
				}
				v.adopt(adopted)
			})
			base = level.img
		}
		ax, ay := place.axes(base)
		n := 0
		for t := range ax.covering(ay, clip) {
			if job.stop.Load() {
				break
			}
			if _, err := tileRaster(heldPixels(base), place.o, t.rasterKey(key, 0), ax, ay, t); err != nil {
				finish(err)
				return
			}
			if n++; n%imageViewChunk == 0 {
				l.invoke(redraw)
			}
		}
		finish(nil)
	})
}

func goWork(work func()) { go work() }

// viewTile is one tile of a level on the device: its level pixels and
// imageViewPad past them, and the device pixels it covers.
type viewTile struct {
	padded image.Rectangle
	covers render.Rect
}

// rasterKey is the cache key of the tile's raster in the level keyed
// key, of frame index.
func (t viewTile) rasterKey(key string, index int) imgcache.RasterKey {
	return imgcache.RasterKey{Source: key, Frame: index, Src: t.padded, W: t.padded.Dx(), H: t.padded.Dy()}
}

// covering are the level's tiles that cover device pixels within clip.
func (a viewAxis) covering(ay viewAxis, clip render.Rect) iter.Seq[viewTile] {
	return func(yield func(viewTile) bool) {
		x0, x1 := a.visible(clip.X, clip.X+clip.W)
		y0, y1 := ay.visible(clip.Y, clip.Y+clip.H)
		for j := y0; j <= y1; j++ {
			ty0, ty1 := ay.tile(j)
			for i := x0; i <= x1; i++ {
				tx0, tx1 := a.tile(i)
				covers := render.Rect{X: a.edge(tx0), Y: ay.edge(ty0), W: a.edge(tx1) - a.edge(tx0), H: ay.edge(ty1) - ay.edge(ty0)}
				if covers.Empty() {
					continue
				}
				if !yield(viewTile{padded: image.Rect(tx0, ty0, tx1, ty1).Inset(-imageViewPad), covers: covers}) {
					return
				}
			}
		}
	}
}

// tilePixels is the level a tile is made from, asked for on a miss.
type tilePixels func() (image.Image, error)

func heldPixels(base image.Image) tilePixels { return func() (image.Image, error) { return base, nil } }

// tileRaster is the tile's raster, made from the level pixels gives,
// shown in orientation o, on a miss.
func tileRaster(pixels tilePixels, o exif.Orientation, key imgcache.RasterKey, ax, ay viewAxis, t viewTile) (render.StillImage, error) {
	return imgcache.Default().Raster(key, func(dst *image.RGBA) error {
		base, err := pixels()
		if err != nil {
			return err
		}
		return fillTile(dst, base, o, t.padded, image.Rect(0, 0, ax.n, ay.n))
	})
}

// paintTile draws the tile within the device pixels it covers: its
// raster, the tile at the level's own size and imageViewPad pixels past
// it, sampled through the map onto the device. The raster does not
// depend on the zoom, so a zoom or a pan draws the rasters it already
// holds (and a GPU renderer the textures it keeps of them) through a new
// map.
func (v *ImageView) paintTile(cv *render.Canvas, base image.Image, key string, ax, ay viewAxis, t viewTile) {
	v.paintTileOf(cv, heldPixels(base), t.rasterKey(key, 0), ax, ay, t)
}

// paintTileOf is paintTile of a level asked for on a miss, its raster
// keyed key.
func (v *ImageView) paintTileOf(cv *render.Canvas, pixels tilePixels, key imgcache.RasterKey, ax, ay viewAxis, t viewTile) {
	raster, err := tileRaster(pixels, v.Orientation(), key, ax, ay, t)
	if err != nil {
		imageWarn(err)
		return
	}
	m := render.Translate(ax.at(t.padded.Min.X), ay.at(t.padded.Min.Y)).Mul(render.Scale(ax.scale, ay.scale))
	prev := cv.PushClipDevice(t.covers)
	cv.DrawImageMapped(raster, render.Rect{W: t.padded.Dx(), H: t.padded.Dy()}, m)
	cv.PopClip(prev)
}

// fillTile fills dst with the padded rect of base shown in orientation
// o, at its own size, where shown is the level's rect as shown: the
// pixels past the picture's edge repeat the edge, so sampling a tile's
// border reads the picture, never a transparent fringe.
func fillTile(dst *image.RGBA, base image.Image, o exif.Orientation, padded, shown image.Rectangle) error {
	inner := padded.Intersect(shown)
	sub, ok := dst.SubImage(inner.Sub(padded.Min)).(*image.RGBA)
	if !ok || inner.Empty() {
		return fmt.Errorf("widget: ImageView: a tile %v off its %v level", padded, shown)
	}
	bb := base.Bounds()
	stored := o.StoredRect(inner, bb.Dx(), bb.Dy()).Add(bb.Min)
	if o == exif.TopLeft {
		draw.Draw(sub, sub.Rect, base, stored.Min, draw.Src)
	} else {
		turned := image.NewRGBA(image.Rect(0, 0, stored.Dx(), stored.Dy()))
		draw.Draw(turned, turned.Rect, base, stored.Min, draw.Src)
		if err := o.Draw(sub, turned); err != nil {
			return err
		}
	}
	repeatEdges(dst, inner.Sub(padded.Min))
	return nil
}

// repeatEdges fills dst's pixels outside inner with inner's nearest.
func repeatEdges(dst *image.RGBA, inner image.Rectangle) {
	r := dst.Rect
	for y := inner.Min.Y; y < inner.Max.Y; y++ {
		row := dst.Pix[dst.PixOffset(r.Min.X, y) : dst.PixOffset(r.Min.X, y)+4*r.Dx()]
		first, last := 4*(inner.Min.X-r.Min.X), 4*(inner.Max.X-1-r.Min.X)
		for x := 0; x < first; x += 4 {
			copy(row[x:x+4], row[first:first+4])
		}
		for x := last + 4; x < len(row); x += 4 {
			copy(row[x:x+4], row[last:last+4])
		}
	}
	width := 4 * r.Dx()
	top, bottom := dst.PixOffset(r.Min.X, inner.Min.Y), dst.PixOffset(r.Min.X, inner.Max.Y-1)
	for y := r.Min.Y; y < inner.Min.Y; y++ {
		at := dst.PixOffset(r.Min.X, y)
		copy(dst.Pix[at:at+width], dst.Pix[top:top+width])
	}
	for y := inner.Max.Y; y < r.Max.Y; y++ {
		at := dst.PixOffset(r.Min.X, y)
		copy(dst.Pix[at:at+width], dst.Pix[bottom:bottom+width])
	}
}
