package compositor

import (
	"image"
	"slices"
	"unique"

	gtext "github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/region"
	"github.com/stubbedev/lys/wm/internal/render"
)

const (
	carrySearchOps   = 64
	carrySearchSpan  = 8
	maxCarryRects    = 16
	maxUnsafeRects   = 256
	maxCarryPieces   = 1024
	minCarryRectArea = 32 * 32
	noPair           = -1
)

type carryPlan struct {
	offset  image.Point
	rects   []image.Rectangle
	pieces  []image.Rectangle
	next    []image.Rectangle
	visible []image.Rectangle
	area    image.Rectangle
	unsafe  []image.Rectangle
	spilled bool
	occ     region.Occluders
	prevOf  []int
	curOf   []int
	carried []image.Rectangle
	paint   region.Set
	carries [1]render.Carry
}

func newCarryPlan() carryPlan {
	return carryPlan{paint: region.Capped(maxDamageRects)}
}

func shiftRect(r image.Rectangle, d image.Point) image.Rectangle {
	if r.Empty() {
		return r
	}
	return r.Add(d)
}

func shiftedEqual(p, q *drawOp, d image.Point) bool {
	if p.dst.Add(d) != q.dst || p.glass != (unique.Handle[render.Glass]{}) {
		return false
	}
	x := *p
	x.dst, x.whole, x.touched = q.dst, shiftRect(p.whole, d), q.touched
	x.mask = shiftMask(p.mask, image.Point{}.Sub(d))
	x.gradient = mapGradient(p.gradient, func(v [2]float32) [2]float32 { return [2]float32{v[0] + float32(d.X), v[1] + float32(d.Y)} })
	if x.cutTex != nil {
		x.cut = shiftCut(p.cut, image.Point{}.Sub(d))
	}
	return x == *q
}

func pairs(p, q *drawOp, d image.Point) bool {
	return *p == *q || shiftedEqual(p, q, d)
}

func (op *drawOp) plainFill() bool {
	return op.fill && op.gradient.Stops == nil && op.goo.A.Rect.Empty() && op.mask == (render.Mask{}) && op.cutTex == nil
}

func moveOf(prev, cur []drawOp) (image.Point, bool) {
	var best image.Point
	bestArea := 0
	for j := range min(len(cur), carrySearchOps) {
		q := &cur[j]
		for i := max(0, j-carrySearchSpan); i < min(len(prev), j+carrySearchSpan+1); i++ {
			p := &prev[i]
			d := q.dst.Min.Sub(p.dst.Min)
			if d == (image.Point{}) || !shiftedEqual(p, q, d) {
				continue
			}
			if a := q.dst.Dx() * q.dst.Dy(); a > bestArea {
				best, bestArea = d, a
			}
		}
	}
	return best, bestArea > 0
}

func (cp *carryPlan) unsafeAdd(r image.Rectangle) bool {
	if r = r.Intersect(cp.area); r.Empty() {
		return true
	}
	if len(cp.unsafe) == maxUnsafeRects {
		cp.spilled = true
		return false
	}
	cp.unsafe = append(cp.unsafe, r)
	return true
}

func (cp *carryPlan) reset() {
	cp.rects = cp.rects[:0]
}

type opDiff struct {
	prev, cur              []drawOp
	start, prevEnd, curEnd int
}

func (o opDiff) changed() bool {
	return o.start < max(o.prevEnd, o.curEnd)
}

func (cp *carryPlan) pair(o opDiff, d image.Point) {
	prev, cur, start, prevEnd, curEnd := o.prev, o.cur, o.start, o.prevEnd, o.curEnd
	cp.prevOf = slices.Grow(cp.prevOf[:0], len(prev))[:len(prev)]
	cp.curOf = slices.Grow(cp.curOf[:0], len(cur))[:len(cur)]
	for i := range cp.prevOf {
		cp.prevOf[i] = noPair
	}
	for j := range cp.curOf {
		cp.curOf[j] = noPair
	}
	link := func(i, j int) { cp.prevOf[i], cp.curOf[j] = j, i }
	for i := range start {
		link(i, i)
	}
	for k := range len(prev) - prevEnd {
		link(prevEnd+k, curEnd+k)
	}
	i, j := start, start
	for i < prevEnd && j < curEnd {
		if pairs(&prev[i], &cur[j], d) {
			link(i, j)
			i++
			j++
			continue
		}
		a, b := resyncPair(prev[i:prevEnd], cur[j:curEnd], d)
		i += a
		j += b
	}
}

func resyncPair(prev, cur []drawOp, d image.Point) (skipPrev, skipCur int) {
	return resyncBy(len(prev), len(cur), func(a, b int) bool { return pairs(&prev[a], &cur[b], d) })
}

func (cp *carryPlan) addUnsafe(ops []drawOp, partner []int, others []drawOp, shift, toward image.Point) {
	cp.occ.Reset()
	for i := len(ops) - 1; i >= 0; i-- {
		op := &ops[i]
		switch o := partner[i]; {
		case o != noPair && *op != others[o]:
		case o != noPair && op.plainFill():
			cp.addVisible(op.dst, shift, op.dst.Add(toward).Add(shift))
		default:
			cp.addVisible(op.dst, shift, image.Rectangle{})
		}
		if op.opaque {
			op.addUnmasked(op.dst, cp.occ.Add)
		}
	}
}

func (cp *carryPlan) addVisible(r image.Rectangle, shift image.Point, except image.Rectangle) {
	cp.visible = cp.occ.Visible(r, cp.visible[:0])
	for _, v := range cp.visible {
		cp.next = gtext.AppendSubtracted(cp.next[:0], v.Add(shift), except)
		for _, n := range cp.next {
			cp.unsafeAdd(n)
		}
	}
}

func (cp *carryPlan) plan(o opDiff, bounds image.Rectangle) bool {
	cp.reset()
	d, ok := moveOf(o.prev[o.start:o.prevEnd], o.cur[o.start:o.curEnd])
	if !ok {
		return false
	}
	cp.offset, cp.area = image.Point{}.Sub(d), bounds.Intersect(bounds.Add(d))
	cp.unsafe, cp.spilled = cp.unsafe[:0], false
	cp.pair(o, d)
	cp.addUnsafe(o.cur, cp.curOf, o.prev, image.Point{}, d)
	cp.addUnsafe(o.prev, cp.prevOf, o.cur, d, cp.offset)
	return true
}

func (cp *carryPlan) settle() {
	if cp.spilled {
		return
	}
	cp.pieces = append(cp.pieces[:0], cp.area)
	for _, u := range cp.unsafe {
		cp.next = cp.next[:0]
		for _, p := range cp.pieces {
			cp.next = gtext.AppendSubtracted(cp.next, p, u)
		}
		cp.pieces, cp.next = cp.next, cp.pieces
		if len(cp.pieces) > maxCarryPieces {
			return
		}
	}
	cp.pieces = slices.DeleteFunc(cp.pieces, tooSmallToCarry)
	slices.SortFunc(cp.pieces, largerFirst)
	cp.rects = append(cp.rects, cp.pieces[:min(len(cp.pieces), maxCarryRects)]...)
}

func tooSmallToCarry(r image.Rectangle) bool {
	return r.Dx()*r.Dy() < minCarryRectArea
}

func largerFirst(a, b image.Rectangle) int {
	return b.Dx()*b.Dy() - a.Dx()*a.Dy()
}

func (cp *carryPlan) into(f backend.Frame, changed *region.Set) (render.Region, []render.Carry) {
	if len(cp.rects) == 0 || f.Previous == nil || f.Previous.Size() != f.Target.Size() {
		return changed.Rects(), nil
	}
	cp.carried = cp.carried[:0]
	for _, c := range cp.rects {
		for _, r := range changed.Rects() {
			if x := c.Intersect(r); !x.Empty() {
				cp.carried = append(cp.carried, x)
			}
		}
	}
	if len(cp.carried) == 0 {
		return changed.Rects(), nil
	}
	cp.paint.Reset()
	for _, r := range changed.Rects() {
		cp.paint.AddExcept(r, cp.carried)
	}
	cp.carries[0] = render.Carry{From: f.Previous, Rects: cp.carried, Offset: cp.offset}
	return cp.paint.Rects(), cp.carries[:]
}

func (cp *carryPlan) drop() {
	cp.carries[0] = render.Carry{}
}

func carriedArea(carry []render.Carry) int {
	n := 0
	for _, c := range carry {
		n += render.Region(c.Rects).Area()
	}
	return n
}
