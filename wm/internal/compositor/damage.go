package compositor

import (
	"image"
	"math"
	"slices"
	"unique"

	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/colorspace"
	"github.com/stubbedev/lys/wm/internal/output"
	"github.com/stubbedev/lys/wm/internal/region"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/surface"
)

const (
	maxBufferAge   = 4
	maxDamageRects = 32
	fadeSteps      = 0xff
)

type drawOp struct {
	fill      bool
	color     render.Color
	tex       render.Texture
	src       render.Source
	dst       image.Rectangle
	transform render.Transform
	alpha     float32
	surface   *surface.Surface
	size      image.Point
	opaque    bool
	mask      render.Mask
	gradient  render.Gradient
	goo       render.Goo
	version   uint64
	touched   uint64
	space     *colorspace.Description
	glass     unique.Handle[render.Glass]
	pending   int32
	whole     image.Rectangle
	overlay   bool
	depicts   *surface.Surface
	cutTex    render.Texture
	cut       render.AlphaCut
}

const (
	clipMinPixels   = 256 * 256
	clipMaxPieces   = 8
	clipPiecePixels = 32768
)

func (op drawOp) clippable() bool {
	if op.dst.Dx()*op.dst.Dy() < clipMinPixels || !op.goo.A.Rect.Empty() {
		return false
	}
	if op.glass != (unique.Handle[render.Glass]{}) && op.glass.Value().Refracts() {
		return false
	}
	return op.fill || op.transform == render.Normal
}

func (op drawOp) piece(p image.Rectangle) drawOp {
	if op.whole.Empty() {
		op.whole = op.dst
	}
	op.dst = p
	return op
}

func (op *drawOp) pieceSrc() render.Source {
	if op.whole.Empty() {
		return op.src
	}
	toBuffer := op.transform.Invert()
	part, full := toBuffer.Rect(op.dst.Sub(op.whole.Min), op.whole.Size()), toBuffer.Size(op.whole.Size())
	r := op.src.Rect
	x, w := subSpan(r.X, r.W, part.Min.X, part.Dx(), full.X)
	y, h := subSpan(r.Y, r.H, part.Min.Y, part.Dy(), full.Y)
	return render.Source{Rect: render.FRect{X: x, Y: y, W: w, H: h}, Content: op.src.Content}
}

func subSpan(from, extent float64, at, n, whole int) (start, length float64) {
	k := extent / float64(whole)
	start = from + float64(float64(at)*k)
	end := from + extent
	if at+n < whole {
		end = from + float64(float64(at+n)*k)
	}
	length = end - start
	for start+length > end {
		length = math.Nextafter(length, 0)
	}
	return start, length
}

func (op drawOp) mapped() image.Rectangle {
	if op.whole.Empty() {
		return op.dst
	}
	return op.whole
}

func worthClipping(pieces []image.Rectangle, whole image.Rectangle) bool {
	if len(pieces) == 0 || len(pieces) > clipMaxPieces {
		return false
	}
	left := 0
	for _, p := range pieces {
		left += p.Dx() * p.Dy()
	}
	saved := whole.Dx()*whole.Dy() - left
	return 4*saved >= whole.Dx()*whole.Dy() && saved >= clipPiecePixels*len(pieces)
}

func (op drawOp) covers() bool {
	return op.opaque && op.mask == (render.Mask{})
}

func (op *drawOp) hides() bool {
	return op.opaque || op.surface != nil && op.alpha == 1 && op.size.X > 0 && op.size.Y > 0 && !op.surface.Opaque().Empty()
}

func (op drawOp) solid(add func(image.Rectangle)) {
	if !op.hides() {
		return
	}
	if op.opaque {
		op.addUnmasked(op.dst, add)
		return
	}
	g := op.surface.Opaque()
	whole := op.mapped()
	w, h := whole.Dx(), whole.Dy()
	for i := range g.Len() {
		r := g.At(i)
		op.addUnmasked(image.Rect(
			whole.Min.X+(r.Min.X*w+op.size.X-1)/op.size.X, whole.Min.Y+(r.Min.Y*h+op.size.Y-1)/op.size.Y,
			whole.Min.X+r.Max.X*w/op.size.X, whole.Min.Y+r.Max.Y*h/op.size.Y,
		).Intersect(op.dst), add)
	}
}

func (op drawOp) addUnmasked(r image.Rectangle, add func(image.Rectangle)) {
	if op.mask == (render.Mask{}) {
		add(r)
		return
	}
	if !op.mask.Cut.Rect.Empty() || op.mask.Keep.Rect.Empty() {
		return
	}
	k := op.mask.Keep
	radius := int(math.Ceil(float64(k.Radius)))
	add(image.Rect(k.Rect.Min.X+radius, k.Rect.Min.Y, k.Rect.Max.X-radius, k.Rect.Max.Y).Intersect(r))
	add(image.Rect(k.Rect.Min.X, k.Rect.Min.Y+radius, k.Rect.Max.X, k.Rect.Max.Y-radius).Intersect(r))
}

func mapGradient(g render.Gradient, at func([2]float32) [2]float32) render.Gradient {
	if g.Stops != nil {
		g.From, g.To = at(g.From), at(g.To)
	}
	return g
}

func shiftCut(c render.AlphaCut, d image.Point) render.AlphaCut {
	c.Dst = c.Dst.Sub(d)
	return c
}

func shiftMask(m render.Mask, d image.Point) render.Mask {
	if !m.Keep.Rect.Empty() {
		m.Keep.Rect = m.Keep.Rect.Sub(d)
	}
	if !m.Cut.Rect.Empty() {
		m.Cut.Rect = m.Cut.Rect.Sub(d)
	}
	if !m.Merge.Empty() {
		m.Merge = m.Merge.Sub(d)
	}
	return m
}

type opGroup struct {
	hash     uint64
	from, to int
}

const groupMix = 0x9e3779b97f4a7c15

func mixHash(h, v uint64) uint64 {
	h = (h ^ v) * groupMix
	return h ^ h>>29
}

func packPoint(p image.Point) uint64 {
	return uint64(uint32(int32(p.X)))<<32 | uint64(uint32(int32(p.Y))) //nolint:gosec // a hash input, wrapping is harmless
}

func (op *drawOp) contentHash() uint64 {
	w := op.mapped()
	h := mixHash(packPoint(w.Min), packPoint(w.Max))
	h = mixHash(h, uint64(op.color.R())|uint64(op.color.G())<<8|uint64(op.color.B())<<16|uint64(op.color.A())<<24|uint64(math.Float32bits(op.alpha))<<32)
	return mixHash(h, op.version)
}

func sameContent(a, b *drawOp) bool {
	if *a == *b {
		return true
	}
	x, y := *a, *b
	x.whole, y.whole = a.mapped(), b.mapped()
	x.dst, y.dst = image.Rectangle{}, image.Rectangle{}
	x.touched, y.touched = 0, 0
	return x == y
}

func sameGroup(prev, cur []drawOp, a, b opGroup) bool {
	return a.hash == b.hash && sameContent(&prev[a.from], &cur[b.from])
}

func appendGroups(groups []opGroup, ops []drawOp) []opGroup {
	for i := 0; i < len(ops); {
		g := opGroup{hash: ops[i].contentHash(), from: i, to: i + 1}
		if !ops[i].whole.Empty() {
			for g.to < len(ops) && ops[g.to].whole == ops[i].whole && piecesContinue(ops[g.from:g.to], &ops[g.to]) {
				g.to++
			}
		}
		groups = append(groups, g)
		i = g.to
	}
	return groups
}

func piecesContinue(group []drawOp, next *drawOp) bool {
	for i := range group {
		if group[i].dst.Overlaps(next.dst) {
			return false
		}
	}
	return sameContent(&group[0], next)
}

type frame struct {
	ops        []drawOp
	debugOps   int
	cursorFrom int
	background int
	sharedBlur bool
	blurs      []pendingBlur
	below      []drawOp
	rims       []rim
	clipBack   []drawOp
	clipOut    []drawOp
	clipPieces []image.Rectangle
	occluders  region.Occluders
	groups     []opGroup
}

func (f *frame) FillRect(r image.Rectangle, c render.Color) {
	f.ops = append(f.ops, drawOp{fill: true, color: c, dst: r, opaque: c.A() == 0xff})
}

func (f *frame) DrawTexture(t render.Texture, src render.Source, dst image.Rectangle, transform render.Transform, alpha float32) {
	f.ops = append(f.ops, drawOp{tex: t, src: src, dst: dst, transform: transform, alpha: alpha})
}

func (f *frame) drawMasked(t render.Texture, src render.FRect, dst image.Rectangle, m render.Mask) {
	f.ops = append(f.ops, drawOp{tex: t, src: src.Source(), dst: dst, transform: render.Normal, alpha: 1, mask: m})
}

func (f *frame) fillMasked(r image.Rectangle, c render.Color, m render.Mask) {
	f.ops = append(f.ops, drawOp{fill: true, color: c, dst: r, opaque: c.A() == 0xff, mask: m})
}

func (f *frame) fillGradient(r image.Rectangle, g render.Gradient, m render.Mask) {
	f.ops = append(f.ops, drawOp{fill: true, gradient: g, dst: r, mask: m})
}

func (f *frame) fillGoo(r image.Rectangle, c render.Color, g render.Goo) {
	f.ops = append(f.ops, drawOp{fill: true, color: c, dst: r, goo: g})
}

func (f *frame) fillSurface(s *surface.Surface, dst image.Rectangle, c render.Color, m render.Mask) {
	f.ops = append(f.ops, drawOp{fill: true, color: c, dst: dst, surface: s, size: s.Size(), opaque: c.A() == 0xff, mask: m})
}

func (f *frame) drawSurface(s *surface.Surface, space *colorspace.Description, t render.Texture, src render.FRect, dst image.Rectangle, transform render.Transform, alpha float32, opaque bool, m render.Mask) {
	f.ops = append(f.ops, drawOp{tex: t, src: src.Source(), dst: dst, transform: transform, alpha: alpha, surface: s, size: s.Size(), opaque: opaque && alpha == 1, mask: m, space: space})
}

func mapRect(r, src, dst image.Rectangle) image.Rectangle {
	if r.Empty() {
		return r
	}
	axis := func(v, s0, sn, d0, dn int) int {
		return d0 + int(math.Round(float64(v-s0)*float64(dn)/float64(sn)))
	}
	at := func(p image.Point) image.Point {
		return image.Pt(axis(p.X, src.Min.X, src.Dx(), dst.Min.X, dst.Dx()), axis(p.Y, src.Min.Y, src.Dy(), dst.Min.Y, dst.Dy()))
	}
	return image.Rectangle{Min: at(r.Min), Max: at(r.Max)}
}

func (f *frame) stretch(from int, src, dst image.Rectangle) {
	if src.Empty() {
		return
	}
	for i := range f.ops[from:] {
		op := &f.ops[from+i]
		op.dst, op.whole = mapRect(op.dst, src, dst), mapRect(op.whole, src, dst)
	}
}

func (f *frame) remap(from int, src, dst image.Rectangle) {
	if src.Empty() {
		return
	}
	rect := func(r image.Rectangle) image.Rectangle { return mapRect(r, src, dst) }
	sx, sy := float32(dst.Dx())/float32(src.Dx()), float32(dst.Dy())/float32(src.Dy())
	point := func(v [2]float32) [2]float32 {
		return [2]float32{float32(dst.Min.X) + float32((v[0]-float32(src.Min.X))*sx), float32(dst.Min.Y) + float32((v[1]-float32(src.Min.Y))*sy)}
	}
	for i := range f.ops[from:] {
		op := &f.ops[from+i]
		op.dst, op.whole, op.mask.Keep.Rect, op.mask.Cut.Rect, op.mask.Merge = rect(op.dst), rect(op.whole), rect(op.mask.Keep.Rect), rect(op.mask.Cut.Rect), rect(op.mask.Merge)
		op.gradient = mapGradient(op.gradient, point)
		if op.cutTex != nil {
			op.cut.Dst = rect(op.cut.Dst)
		}
	}
}

func (f *frame) cut(from int, tex render.Texture, c render.AlphaCut) {
	for i := range f.ops[from:] {
		op := &f.ops[from+i]
		op.cutTex, op.cut, op.opaque = tex, c, false
	}
}

func (f *frame) roundBare(from int, r image.Rectangle, radius float32) {
	if radius <= 0 {
		return
	}
	for i := range f.ops[from:] {
		if op := &f.ops[from+i]; op.mask == (render.Mask{}) {
			op.mask.Keep = render.RoundRect{Rect: r, Radius: radius}
		}
	}
}

func fadeStep(a float64) float32 {
	return float32(math.Round(min(max(a, 0), 1)*fadeSteps) / fadeSteps)
}

func (f *frame) fade(from int, a float32) {
	a = fadeStep(float64(a))
	if a == 1 {
		return
	}
	for i := range f.ops[from:] {
		op := &f.ops[from+i]
		op.opaque = false
		switch {
		case op.gradient.Stops != nil:
			op.gradient.Alpha *= a
		case op.fill:
			op.color = scaleColor(op.color, a)
		default:
			op.alpha *= a
		}
	}
}

func (f *frame) cull(covered *region.Set) {
	covered.Reset()
	scene := f.ops[:f.cursorFrom]
	kept := len(scene)
	for _, op := range slices.Backward(scene) {
		if covered.Covers(op.dst) {
			continue
		}
		op.solid(covered.Add)
		kept--
		scene[kept] = op
	}
	n := copy(f.ops, scene[kept:])
	n += copy(f.ops[n:], f.ops[f.cursorFrom:])
	f.ops, f.cursorFrom = f.ops[:n], f.cursorFrom-kept
}

func (f *frame) clip() {
	f.occluders.Reset()
	scene, tail := f.ops[:f.cursorFrom], f.ops[f.cursorFrom:]
	back := f.clipBack[:0]
	for i := len(scene) - 1; i >= 0; i-- {
		op := &scene[i]
		if f.occluders.Hides(op.dst) {
			continue
		}
		split := false
		if op.clippable() {
			f.clipPieces = f.occluders.Visible(op.dst, f.clipPieces[:0])
			if len(f.clipPieces) == 0 {
				continue
			}
			if worthClipping(f.clipPieces, op.dst) {
				split = true
				for _, p := range f.clipPieces {
					back = append(back, op.piece(p))
				}
			}
		}
		if !split {
			back = append(back, *op)
		}
		op.solid(f.occluders.Add)
	}
	f.clipBack = back
	out := f.clipOut[:0]
	for _, op := range slices.Backward(back) {
		out = append(out, op)
	}
	f.cursorFrom = len(out)
	out = append(out, tail...)
	f.clipOut, f.ops = f.ops[:0], out
}

func (f *frame) replay(p render.Pass, to colorOut) {
	f.replayFrom(p, image.Point{}, to)
}

func (f *frame) replayFrom(p render.Pass, origin image.Point, to colorOut) {
	r := replayer{pass: p, origin: origin, to: to}
	r.replay(f.ops)
}

func (f *frame) replayWatched(p render.Pass, to colorOut, w *holeWatch) {
	r := replayer{pass: p, to: to, watch: w}
	r.replay(f.ops)
}

func (f *frame) replayOnPrimary(p render.Pass, to colorOut, w *holeWatch) {
	r := replayer{pass: p, to: to, watch: w}
	for i := range f.ops {
		if !f.ops[i].overlay {
			r.op(&f.ops[i])
		}
	}
	r.end()
}

type replayer struct {
	pass      render.Pass
	origin    image.Point
	to        colorOut
	watch     *holeWatch
	transform *render.ColorTransform
	last      *colorspace.Description
	settled   bool
	cutTex    render.Texture
	cut       render.AlphaCut
}

func (r *replayer) replay(ops []drawOp) {
	for i := range ops {
		r.op(&ops[i])
	}
	r.end()
}

func (r *replayer) op(op *drawOp) {
	if r.to.to != nil || r.to.working != nil || op.space != r.last {
		if src := r.to.source(op); !r.settled || src != r.last {
			r.settled, r.last = true, src
			if t := r.to.plan(src); t != r.transform {
				r.pass.SetColor(t)
				r.transform = t
			}
		}
	}
	if c := shiftCut(op.cut, r.origin); op.cutTex != r.cutTex || op.cutTex != nil && c != r.cut {
		if op.cutTex == nil {
			r.pass.ClearCut()
		} else {
			r.pass.SetCut(op.cutTex, c)
		}
		r.cutTex, r.cut = op.cutTex, c
	}
	if op.hides() {
		r.watch.covering(func() { replayOp(r.pass, op, r.origin) })
		return
	}
	replayOp(r.pass, op, r.origin)
}

func (r *replayer) end() {
	if r.transform != nil {
		r.pass.SetColor(nil)
	}
	if r.cutTex != nil {
		r.pass.ClearCut()
	}
}

func replayOp(p render.Pass, op *drawOp, origin image.Point) {
	m := shiftMask(op.mask, origin)
	switch {
	case !op.goo.A.Rect.Empty():
		g := op.goo
		g.A.Rect, g.B.Rect = g.A.Rect.Sub(origin), g.B.Rect.Sub(origin)
		p.FillGoo(op.dst.Sub(origin), op.color, g)
	case op.gradient.Stops != nil:
		p.FillGradient(op.dst.Sub(origin), mapGradient(op.gradient, func(v [2]float32) [2]float32 {
			return [2]float32{v[0] - float32(origin.X), v[1] - float32(origin.Y)}
		}), m)
	case op.fill && op.color == 0:
	case op.fill:
		p.FillRect(op.dst.Sub(origin), op.color, m)
	case op.glass != (unique.Handle[render.Glass]{}):
		p.DrawGlass(op.tex, op.pieceSrc(), op.dst.Sub(origin), op.alpha, m, op.glass.Value())
	default:
		p.DrawTexture(op.tex, op.pieceSrc(), op.dst.Sub(origin), op.transform, op.alpha, m)
	}
}

func (f *frame) bounds() image.Rectangle {
	var r image.Rectangle
	for _, op := range f.ops {
		r = r.Union(op.dst)
	}
	return r
}

type scene struct {
	prev, cur     frame
	covered       region.Set
	shown         []*surface.Surface
	content       map[*surface.Surface]*region.Set
	damage        region.Set
	occluded      region.Occluders
	visible       []image.Rectangle
	prevRects     []image.Rectangle
	curRects      []image.Rectangle
	repaint       region.Set
	history       [maxBufferAge]region.Set
	head          int
	drawn         bool
	stale         bool
	targetStale   bool
	animated      bool
	last          backend.Presentation
	flips         uint64
	blurs         blurCaches
	shader        *screenShader
	image         render.TextureTarget
	working       render.TextureTarget
	zoom          *outputZoom
	whole         [1]image.Rectangle
	culled        map[*surface.Surface]bool
	zeroCopy      [1 + backend.MaxOverlayPlanes]*surface.Surface
	blurClean     bool
	changed       []*surface.Surface
	blurDamage    region.Set
	blurScratch   region.Set
	cursorOnly    bool
	contentCap    int
	debug         debugDamage
	composed      render.TextureTarget
	real          backend.Frame
	blit          render.Region
	carry         carryPlan
	carrySource   bool
	composedHolds bool
}

func newScene() *scene {
	return &scene{
		content:     map[*surface.Surface]*region.Set{},
		culled:      map[*surface.Surface]bool{},
		damage:      region.Capped(maxDamageRects),
		repaint:     region.Capped(maxDamageRects),
		blurDamage:  region.Capped(maxDamageRects),
		blurScratch: region.Capped(maxDamageRects),
		carry:       newCarryPlan(),
	}
}

func (sc *scene) damaged(s *surface.Surface, d []image.Rectangle) {
	set, ok := sc.content[s]
	if !ok {
		set = &region.Set{}
		sc.content[s] = set
	}
	for _, r := range d {
		set.Add(r)
	}
}

func (sc *scene) addSurfaceDamage(op drawOp, d *region.Set) {
	if op.size.X <= 0 || op.size.Y <= 0 {
		return
	}
	for _, r := range d.Rects() {
		shown := op.deviceDamage(r)
		if shown.Empty() {
			continue
		}
		sc.visible = sc.occluded.Visible(shown, sc.visible[:0])
		for _, v := range sc.visible {
			sc.damage.Add(v)
		}
	}
}

func (sc *scene) contentChanged(ops []drawOp, area image.Rectangle) bool {
	changed := false
	sc.contentDamage(ops, area, func(image.Rectangle) bool {
		changed = true
		return false
	})
	return changed
}

func (sc *scene) contentDamage(ops []drawOp, area image.Rectangle, add func(image.Rectangle) bool) {
	for i := range ops {
		op := &ops[i]
		if op.surface == nil || op.size.X <= 0 || op.size.Y <= 0 {
			continue
		}
		content, ok := sc.content[op.surface]
		if !ok {
			continue
		}
		for _, r := range content.Rects() {
			if d := op.deviceDamage(r).Intersect(area); !d.Empty() && !add(d) {
				return
			}
		}
	}
}

func (op *drawOp) deviceDamage(r image.Rectangle) image.Rectangle {
	whole := op.mapped()
	w, h := whole.Dx(), whole.Dy()
	return image.Rect(
		whole.Min.X+r.Min.X*w/op.size.X, whole.Min.Y+r.Min.Y*h/op.size.Y,
		whole.Min.X+(r.Max.X*w+op.size.X-1)/op.size.X, whole.Min.Y+(r.Max.Y*h+op.size.Y-1)/op.size.Y,
	).Intersect(op.dst)
}

func (sc *scene) diff(bounds image.Rectangle, carries bool) *region.Set {
	sc.damage.Reset()
	sc.carry.reset()
	sc.cursorOnly = sc.drawn && sc.onlyCursorChanged()
	sc.blurClean = sc.blurDamage.Empty()
	if sc.drawn {
		start, prevEnd, curEnd := sc.diffOps()
		sc.addContentDamage()
		sc.damage.AddSet(&sc.blurDamage)
		if carries && start < max(prevEnd, curEnd) && sc.carry.plan(sc.prev.sceneOps(), sc.cur.sceneOps(), start, prevEnd, curEnd, bounds) {
			sc.contentDamage(sc.cur.ops, bounds, sc.carry.unsafeAdd)
			for _, r := range sc.blurDamage.Rects() {
				sc.carry.unsafeAdd(r)
			}
			sc.carry.settle()
		}
	} else {
		sc.damage.Add(bounds)
	}
	sc.blurDamage.Reset()
	sc.changed = sc.changed[:0]
	for s, content := range sc.content {
		if !content.Empty() {
			sc.changed = append(sc.changed, s)
		}
		content.Reset()
	}
	sc.damage.Clip(bounds)
	return &sc.damage
}

func (sc *scene) onlyCursorChanged() bool {
	prev, cur := &sc.prev, &sc.cur
	return !slices.Equal(prev.sceneOps()[prev.cursorFrom:], cur.sceneOps()[cur.cursorFrom:]) &&
		slices.Equal(prev.ops[:prev.cursorFrom], cur.ops[:cur.cursorFrom]) &&
		!sc.contentPending() && sc.blurDamage.Empty()
}

func (sc *scene) diffOps() (start, prevEnd, curEnd int) {
	prev, cur := sc.prev.sceneOps(), sc.cur.sceneOps()
	shared := min(len(prev), len(cur))
	for start < shared && prev[start] == cur[start] {
		start++
	}
	prevEnd, curEnd = len(prev), len(cur)
	for prevEnd > start && curEnd > start && prev[prevEnd-1] == cur[curEnd-1] {
		prevEnd--
		curEnd--
	}
	if start == prevEnd && start == curEnd {
		return start, prevEnd, curEnd
	}
	prev, cur = prev[start:prevEnd], cur[start:curEnd]
	sc.prev.groups = appendGroups(sc.prev.groups[:0], prev)
	sc.cur.groups = appendGroups(sc.cur.groups[:0], cur)
	pg, cg := sc.prev.groups, sc.cur.groups
	i, j := 0, 0
	for i < len(pg) && j < len(cg) {
		if sameGroup(prev, cur, pg[i], cg[j]) {
			sc.addCoverageChange(prev, cur, pg[i], cg[j])
			i++
			j++
			continue
		}
		skipPrev, skipCur := resync(prev, cur, pg[i:], cg[j:])
		sc.addGroups(prev, pg[i:i+skipPrev])
		sc.addGroups(cur, cg[j:j+skipCur])
		i += skipPrev
		j += skipCur
	}
	sc.addGroups(prev, pg[i:])
	sc.addGroups(cur, cg[j:])
	return start, prevEnd, curEnd
}

const (
	resyncWindow = 32
	resyncStep   = resyncWindow / 2
)

func resync(prev, cur []drawOp, pg, cg []opGroup) (skipPrev, skipCur int) {
	return resyncBy(len(pg), len(cg), func(a, b int) bool { return sameGroup(prev, cur, pg[a], cg[b]) })
}

func resyncBy(np, nc int, same func(a, b int) bool) (skipPrev, skipCur int) {
	for d := 1; d <= resyncWindow; d++ {
		for a := max(0, d-nc+1); a <= d && a < np; a++ {
			if same(a, d-a) {
				return a, d - a
			}
		}
	}
	return min(resyncStep, np), min(resyncStep, nc)
}

func (sc *scene) addGroups(ops []drawOp, groups []opGroup) {
	for _, g := range groups {
		for i := g.from; i < g.to; i++ {
			sc.damage.Add(ops[i].dst)
		}
	}
}

func (sc *scene) addCoverageChange(prev, cur []drawOp, pg, cg opGroup) {
	if pg.to-pg.from == cg.to-cg.from && sameCoverage(prev[pg.from:pg.to], cur[cg.from:cg.to]) {
		return
	}
	sc.prevRects = appendDsts(sc.prevRects[:0], prev[pg.from:pg.to])
	sc.curRects = appendDsts(sc.curRects[:0], cur[cg.from:cg.to])
	for _, r := range sc.prevRects {
		sc.damage.AddExcept(r, sc.curRects)
	}
	for _, r := range sc.curRects {
		sc.damage.AddExcept(r, sc.prevRects)
	}
}

func sameCoverage(a, b []drawOp) bool {
	for i := range a {
		if a[i].dst != b[i].dst {
			return false
		}
	}
	return true
}

func appendDsts(rects []image.Rectangle, ops []drawOp) []image.Rectangle {
	for i := range ops {
		rects = append(rects, ops[i].dst)
	}
	return rects
}

func (sc *scene) contentPending() bool {
	for _, content := range sc.content {
		if !content.Empty() {
			return true
		}
	}
	return false
}

func (sc *scene) addContentDamage() {
	if !sc.contentPending() {
		return
	}
	sc.occluded.Reset()
	for _, op := range slices.Backward(sc.cur.ops) {
		if op.surface != nil {
			if content, ok := sc.content[op.surface]; ok {
				sc.addSurfaceDamage(op, content)
			}
		}
		op.solid(sc.occluded.Add)
	}
}

func (sc *scene) repaintFor(f backend.Frame, bounds image.Rectangle) *region.Set {
	sc.repaint.Reset()
	if f.Age <= 0 || f.Age > maxBufferAge {
		sc.repaint.Add(bounds)
		return &sc.repaint
	}
	sc.repaint.CopyFrom(&sc.damage)
	for i := range f.Age - 1 {
		sc.repaint.AddSet(&sc.history[(sc.head+i)%maxBufferAge])
	}
	return &sc.repaint
}

func (sc *scene) presented() {
	sc.head = (sc.head + maxBufferAge - 1) % maxBufferAge
	sc.history[sc.head].CopyFrom(&sc.damage)
	sc.presentedWithoutPrimary()
}

func (sc *scene) presentedWithoutPrimary() {
	sc.prev, sc.cur = sc.cur, sc.prev
	sc.drawn, sc.stale, sc.carrySource = true, false, false
}

func (f *frame) overlaid() bool {
	for i := range f.ops {
		if f.ops[i].overlay {
			return true
		}
	}
	return false
}

func (sc *scene) replayable() bool {
	return sc.drawn && !sc.stale
}

func (sc *scene) draws(t render.Texture) bool {
	return slices.ContainsFunc(sc.prev.ops, func(op drawOp) bool { return op.tex == t })
}

func (f *frame) drawsCursor() bool {
	return f.cursorFrom < len(f.ops)
}

func (sc *scene) begin() *frame {
	sc.cur.reset()
	return &sc.cur
}

func (f *frame) reset() {
	f.ops, f.cursorFrom, f.background, f.sharedBlur, f.debugOps = f.ops[:0], 0, -1, false, 0
	f.blurs, f.below, f.rims = f.blurs[:0], f.below[:0], f.rims[:0]
}

func (sc *scene) invalidate() {
	sc.drawn = false
}

func (sc *scene) forget(s *surface.Surface) {
	delete(sc.content, s)
	delete(sc.culled, s)
}

func (c *Compositor) FrameCost(o *output.Output) (draws, pixels int) {
	for _, op := range c.sceneOf(o).prev.ops {
		draws++
		pixels += op.dst.Dx() * op.dst.Dy()
	}
	return draws, pixels
}

func (f *frame) keepVisible(s *surface.Surface, visible region.Region) {
	if visible.Empty() {
		return
	}
	last := len(f.ops) - 1
	op := f.ops[last]
	f.ops = f.ops[:last]
	if op.size.X <= 0 || op.size.Y <= 0 {
		return
	}
	edge := func(from, extent, surfaceExtent int, v float64) int {
		return from + int(math.Round(v*float64(extent)/float64(surfaceExtent)))
	}
	for i := range visible.Len() {
		r := s.SurfaceRect(visible.At(i))
		p := image.Rect(
			edge(op.dst.Min.X, op.dst.Dx(), op.size.X, r.X), edge(op.dst.Min.Y, op.dst.Dy(), op.size.Y, r.Y),
			edge(op.dst.Min.X, op.dst.Dx(), op.size.X, r.X+r.W), edge(op.dst.Min.Y, op.dst.Dy(), op.size.Y, r.Y+r.H),
		).Intersect(op.dst)
		if !p.Empty() {
			f.ops = append(f.ops, op.piece(p))
		}
	}
}

func (op drawOp) shows() *surface.Surface {
	if op.surface != nil {
		return op.surface
	}
	return op.depicts
}
