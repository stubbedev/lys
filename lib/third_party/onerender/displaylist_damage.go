package onerender

import (
	"math"
)

// MaxDamageRects is how many rectangles a [DamageRegion] keeps before it
// collapses into one.
const MaxDamageRects = 16

// DamageRegion is the changed area in root space (CSS px). It keeps up to 16
// rectangles: a rectangle that overlaps or touches one already there is merged
// with it into their bounding box, and when a 17th disjoint rectangle arrives
// all collapse into one. The zero value is empty and ready to use.
type DamageRegion struct {
	rects [MaxDamageRects]Rect
	n     int
}

func nonEmpty(r Rect) bool { return r.W > 0 && r.H > 0 }

func touches(a, b Rect) bool {
	return a.X <= b.X+b.W && b.X <= a.X+a.W && a.Y <= b.Y+b.H && b.Y <= a.Y+a.H
}

// Add adds a rectangle; an empty one adds nothing.
func (d *DamageRegion) Add(r Rect) {
	if !nonEmpty(r) {
		return
	}
	for again := true; again; {
		again = false
		for i := 0; i < d.n; i++ {
			if touches(d.rects[i], r) {
				r = unionRect(d.rects[i], r)
				d.rects[i] = d.rects[d.n-1]
				d.n--
				again = true
				break
			}
		}
	}
	if d.n == MaxDamageRects {
		for i := 0; i < d.n; i++ {
			r = unionRect(d.rects[i], r)
		}
		d.n = 0
	}
	d.rects[d.n] = r
	d.n++
}

// Rects returns the rectangles, sorted by position so the order does not
// depend on how they were added. The slice is a copy.
func (d *DamageRegion) Rects() []Rect {
	out := make([]Rect, d.n)
	copy(out, d.rects[:d.n])
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && (out[j].Y < out[j-1].Y || out[j].Y == out[j-1].Y && out[j].X < out[j-1].X); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// Len returns the number of rectangles.
func (d *DamageRegion) Len() int { return d.n }

// Empty reports whether nothing is damaged.
func (d *DamageRegion) Empty() bool { return d.n == 0 }

// Clear empties the region.
func (d *DamageRegion) Clear() { d.n = 0 }

// Bounds returns the bounding rectangle of everything damaged.
func (d *DamageRegion) Bounds() Rect {
	var b Rect
	for i := 0; i < d.n; i++ {
		b = unionRect(b, d.rects[i])
	}
	return b
}

// Device returns the bounds rounded outward to whole device pixels at the
// device pixel ratio as x0, y0, x1, y1.
func (d *DamageRegion) Device(dpr float64) (x0, y0, x1, y1 int) {
	b := d.Bounds()
	if !nonEmpty(b) {
		return
	}
	return int(math.Floor(b.X * dpr)), int(math.Floor(b.Y * dpr)), int(math.Ceil((b.X + b.W) * dpr)), int(math.Ceil((b.Y + b.H) * dpr))
}

// ComputeDamage adds to d the area where next differs from prev. Items are
// matched by id; a matched item is unchanged when its kind, content hash,
// context hash and root bounds are equal, otherwise both its old and new root
// bounds are added; an item in one list only adds its root bounds; kept items
// whose relative paint order changed count as changed. The result is
// conservative: every pixel that differs between a rasterization of the two
// lists lies inside it. Tags are not part of the context, so changing one
// causes no damage.
func ComputeDamage(prev, next *DisplayList, d *DamageRegion) {
	maxPrev := int32(-1)
	for i := range next.items {
		n := &next.items[i]
		if n.ID == 0 || n.Kind.IsPop() {
			continue
		}
		pi, ok := prev.ids[n.ID]
		if !ok {
			d.Add(n.Root)
			continue
		}
		p := &prev.items[pi]
		moved := pi < maxPrev
		if pi > maxPrev {
			maxPrev = pi
		}
		if moved || p.Kind != n.Kind || p.Content != n.Content || p.Context != n.Context || p.Root != n.Root {
			d.Add(p.Root)
			d.Add(n.Root)
		}
	}
	for i := range prev.items {
		p := &prev.items[i]
		if p.ID == 0 || p.Kind.IsPop() {
			continue
		}
		if _, ok := next.ids[p.ID]; !ok {
			d.Add(p.Root)
		}
	}
}

// InvalidateImage adds to d the root bounds of every Image item that draws the
// handle (plain images, tiled backgrounds and each piece of a nine-slice
// border image) and returns how many items there were. Use it when the host
// replaces the pixels behind a handle and keeps their size.
func (l *DisplayList) InvalidateImage(h ImageHandle, d *DamageRegion) int {
	n := 0
	for i := range l.items {
		it := &l.items[i]
		if it.Kind == ItemImage && l.images[it.aux].Image == h {
			d.Add(it.Root)
			n++
		}
	}
	return n
}

// patchTarget finds a closed push of the wanted kind.
func (l *DisplayList) patchTarget(id ItemID, kind ItemKind) (int, error) {
	i := l.Find(id)
	if i < 0 {
		return 0, l.errf("%w: no item %#x", ErrListPatchTarget, uint64(id))
	}
	it := &l.items[i]
	if it.Kind != kind {
		return 0, l.errf("%w: item %#x is of another kind", ErrListPatchTarget, uint64(id))
	}
	if it.Match < 0 {
		return 0, l.errf("%w: scope %#x is still open", ErrListPatchTarget, uint64(id))
	}
	return i, nil
}

func (l *DisplayList) addRoots(from, to int, d *DamageRegion) {
	for i := from; i <= to; i++ {
		if r := l.items[i].Root; r.W > 0 {
			d.Add(r)
		}
	}
}

// PatchTransform replaces the matrix of the PushTransform with the id, in place
// and without allocating: the item's payload, the context and root bounds of
// everything inside it. The old and new bounds of every item inside are added
// to d (which may be nil). The patched list equals one built from scratch with
// the new matrix. It fails with [ErrListPatchTarget] if the id is missing, names
// another kind, or the scope is still open.
func (l *DisplayList) PatchTransform(id ItemID, m Matrix, d *DamageRegion) error {
	l.stamp++
	i, err := l.patchTarget(id, ItemPushTransform)
	if err != nil {
		return err
	}
	if !matrixOK(m) {
		return l.errf("%w: matrix", ErrListRange)
	}
	if d == nil {
		d = &DamageRegion{}
	}
	end := int(l.items[i].Match)
	l.addRoots(i, end, d)
	h := newHasher(ItemPushTransform)
	h.mat(m)
	l.items[i].Matrix, l.items[i].Content = m, uint64(h)
	l.rederive(i, end)
	l.addRoots(i, end, d)
	return nil
}

// PatchTransform3D replaces the matrix of a PushTransform3D in place like
// [DisplayList.PatchTransform]. A matrix whose perspective differs from the
// kind the item was created with is refused.
func (l *DisplayList) PatchTransform3D(id ItemID, m Matrix3D, d *DamageRegion) error {
	l.stamp++
	i, err := l.patchTarget(id, ItemPushTransform3D)
	if err != nil {
		return err
	}
	for _, v := range m {
		if !okCoord(v) {
			return l.errf("%w: matrix", ErrListRange)
		}
	}
	if d == nil {
		d = &DamageRegion{}
	}
	end := int(l.items[i].Match)
	l.addRoots(i, end, d)
	l.mats3[l.items[i].aux] = m
	h := newHasher(ItemPushTransform3D)
	for _, v := range m {
		h.f(v)
	}
	l.items[i].Content = uint64(h)
	l.rederive(i, end)
	l.addRoots(i, end, d)
	return nil
}

// PatchOpacity replaces the opacity of the PushGroup with the id in place like
// [DisplayList.PatchTransform]. Opacity is clamped to 0..1.
func (l *DisplayList) PatchOpacity(id ItemID, opacity float64, d *DamageRegion) error {
	l.stamp++
	i, err := l.patchTarget(id, ItemPushGroup)
	if err != nil {
		return err
	}
	if math.IsNaN(opacity) {
		return l.errf("%w: opacity", ErrListRange)
	}
	if d == nil {
		d = &DamageRegion{}
	}
	opacity = math.Min(math.Max(opacity, 0), 1)
	end := int(l.items[i].Match)
	h := newHasher(ItemPushGroup)
	h.f(opacity)
	h.u64(uint64(l.items[i].Blend))
	l.items[i].Opacity, l.items[i].Content = opacity, uint64(h)
	l.rederive(i, end)
	l.addRoots(i, end, d)
	return nil
}

// RetainedList keeps the current list, a back list to paint the next frame
// into, and the damage accumulated since the viewer last cleared it. Refilling
// a list of the same shape, committing and patching allocate nothing once the
// lists have grown to the frame's size.
type RetainedList struct {
	cur, back *DisplayList
	damage    DamageRegion
	first     bool
}

// NewRetainedList returns an empty retained list.
func NewRetainedList() *RetainedList {
	return &RetainedList{cur: NewDisplayList(), back: NewDisplayList(), first: true}
}

// Begin returns the cleared back list for the painter to fill.
func (r *RetainedList) Begin() *DisplayList {
	r.back.Clear()
	return r.back
}

// Commit validates the back list, adds its difference from the current list to
// the damage and makes it current. The first commit damages everything. A list
// that is not valid is refused and nothing changes.
func (r *RetainedList) Commit() error {
	if err := r.back.Validate(); err != nil {
		return err
	}
	if r.first {
		for i := range r.back.items {
			r.damage.Add(r.back.items[i].Root)
		}
		r.first = false
	} else {
		ComputeDamage(r.cur, r.back, &r.damage)
	}
	r.cur, r.back = r.back, r.cur
	return nil
}

// Current returns the list last committed. It belongs to the retained list.
func (r *RetainedList) Current() *DisplayList { return r.cur }

// Damage returns the damage accumulated since [RetainedList.ClearDamage].
func (r *RetainedList) Damage() *DamageRegion { return &r.damage }

// ClearDamage empties the damage; call it after redrawing.
func (r *RetainedList) ClearDamage() { r.damage.Clear() }

// PatchTransform patches the current list and adds to the damage.
func (r *RetainedList) PatchTransform(id ItemID, m Matrix) error {
	return r.cur.PatchTransform(id, m, &r.damage)
}

// PatchOpacity patches the current list and adds to the damage.
func (r *RetainedList) PatchOpacity(id ItemID, opacity float64) error {
	return r.cur.PatchOpacity(id, opacity, &r.damage)
}

// InvalidateImage damages every item that draws the handle.
func (r *RetainedList) InvalidateImage(h ImageHandle) int {
	return r.cur.InvalidateImage(h, &r.damage)
}
