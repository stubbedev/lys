package region

import (
	"image"
	"math/rand/v2"
	"testing"
)

const grid = 16

type oracle [grid][grid]bool

func (o *oracle) set(r image.Rectangle, v bool) {
	r = r.Canon().Intersect(image.Rect(0, 0, grid, grid))
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			o[y][x] = v
		}
	}
}

func randRect(rng *rand.Rand) image.Rectangle {
	return image.Rect(rng.IntN(grid), rng.IntN(grid), rng.IntN(grid+1), rng.IntN(grid+1))
}

func check(t *testing.T, g Region, o *oracle, step int) {
	t.Helper()
	count := 0
	for y := range grid {
		for x := range grid {
			if g.Contains(image.Pt(x, y)) != o[y][x] {
				t.Fatalf("step %d: pixel (%d, %d) is %v in the region, %v in the oracle", step, x, y, !o[y][x], o[y][x])
			}
			if o[y][x] {
				count++
			}
		}
	}
	if g.Area() != count {
		t.Fatalf("step %d: area %d, oracle has %d pixels: rectangles overlap", step, g.Area(), count)
	}
	for i, a := range g.rects {
		if a.Empty() {
			t.Fatalf("step %d: empty rectangle stored", step)
		}
		for _, b := range g.rects[i+1:] {
			if a.Overlaps(b) {
				t.Fatalf("step %d: %v overlaps %v", step, a, b)
			}
		}
	}
}

func TestAddAndSubtractMatchAPixelGrid(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for trial := range 200 {
		var g Region
		var o oracle
		for step := range 12 {
			r := randRect(rng)
			if rng.IntN(3) == 0 {
				g = g.Subtract(r)
				o.set(r, false)
			} else {
				g = g.Add(r)
				o.set(r, true)
			}
			check(t, g, &o, trial*100+step)
		}
		clip := randRect(rng)
		var clipped oracle
		for y := range grid {
			for x := range grid {
				clipped[y][x] = o[y][x] && image.Pt(x, y).In(clip.Canon())
			}
		}
		check(t, g.Intersect(clip), &clipped, -trial)
	}
}

func TestUnionMapAndBounds(t *testing.T) {
	a := Rect(image.Rect(0, 0, 4, 4))
	b := Rect(image.Rect(2, 2, 6, 6))
	u := a.Union(b)
	if u.Area() != 16+16-4 {
		t.Fatalf("union area %d", u.Area())
	}
	if u.Bounds() != image.Rect(0, 0, 6, 6) {
		t.Fatalf("bounds %v", u.Bounds())
	}
	doubled := u.Map(func(r image.Rectangle) image.Rectangle { return image.Rectangle{Min: r.Min.Mul(2), Max: r.Max.Mul(2)} })
	if doubled.Area() != 4*u.Area() {
		t.Fatalf("mapped area %d, want %d", doubled.Area(), 4*u.Area())
	}
	if !(Region{}).Empty() || !Rect(image.Rect(3, 3, 3, 9)).Empty() {
		t.Fatal("empty regions are not empty")
	}
}

func TestOperationsDoNotMutateTheirReceiver(t *testing.T) {
	a := Rect(image.Rect(0, 0, 4, 4))
	_ = a.Add(image.Rect(10, 10, 12, 12))
	_ = a.Subtract(image.Rect(0, 0, 2, 2))
	if a.Area() != 16 || len(a.Rects()) != 1 {
		t.Fatalf("receiver changed: %v", a.Rects())
	}
}

func TestRegionsAreEqualWhenTheyHoldTheSamePixels(t *testing.T) {
	whole := Rect(image.Rect(0, 0, 8, 4))
	halves := Rect(image.Rect(4, 0, 8, 4)).Add(image.Rect(0, 0, 4, 4))
	if len(halves.rects) != 2 {
		t.Fatalf("the halves are stored as %v, want two rectangles", halves.rects)
	}
	if !whole.Equal(halves) || !halves.Equal(whole) {
		t.Fatalf("%v and %v hold the same pixels but are not equal", whole.rects, halves.rects)
	}
	if !(Region{}).Equal(Rect(image.Rect(2, 2, 2, 9))) {
		t.Fatal("two empty regions are not equal")
	}
	for _, other := range []Region{
		{},
		halves.Subtract(image.Rect(7, 3, 8, 4)),
		Rect(image.Rect(1, 0, 9, 4)),
		halves.Add(image.Rect(8, 0, 9, 1)),
	} {
		if whole.Equal(other) || other.Equal(whole) {
			t.Fatalf("%v and %v hold different pixels but are equal", whole.rects, other.rects)
		}
	}
	rng := rand.New(rand.NewPCG(3, 4))
	for trial := range 500 {
		var a, b Region
		var oa, ob oracle
		for range 3 {
			r := randRect(rng)
			a, b = a.Add(r), b.Add(r)
			oa.set(r, true)
			ob.set(r, true)
		}
		r := randRect(rng)
		b = b.Subtract(r)
		ob.set(r, false)
		if got, want := a.Equal(b), oa == ob; got != want {
			t.Fatalf("trial %d: %v equal to %v is %v, want %v", trial, a.rects, b.rects, got, want)
		}
	}
}
