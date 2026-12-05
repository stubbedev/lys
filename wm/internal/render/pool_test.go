package render

import (
	"image"
	"slices"
	"testing"
)

func TestATargetPoolHandsBackOnlyItsSize(t *testing.T) {
	var p TargetPool[int]
	var released []int
	release := func(v int) { released = append(released, v) }
	p.Put(image.Pt(4, 4), 4, 1, release)
	p.Put(image.Pt(8, 4), 4, 2, release)
	p.Put(image.Pt(4, 4), 4, 3, release)
	if v, ok := p.Take(image.Pt(4, 4)); !ok || v != 3 {
		t.Fatalf("took %d, %v, want the last freed of the size, 3", v, ok)
	}
	if v, ok := p.Take(image.Pt(4, 8)); ok {
		t.Fatalf("took %d for a size never freed", v)
	}
	p.Drain(release)
	if !slices.Equal(released, []int{1, 2}) {
		t.Fatalf("drained %v, want 1 and 2", released)
	}
	if _, ok := p.Take(image.Pt(4, 4)); ok {
		t.Fatal("a drained pool handed out a target")
	}
}

func TestATargetPoolFreesItsOldestPastItsBudget(t *testing.T) {
	var p TargetPool[int]
	var released []int
	release := func(v int) { released = append(released, v) }
	side := 2048
	big := image.Pt(side, side)
	per := side * side * 4
	n := targetPoolBudget / per
	for i := range n {
		p.Put(big, 4, i, release)
	}
	if len(released) != 0 {
		t.Fatalf("a pool within its budget freed %v", released)
	}
	p.Put(big, 4, n, release)
	if !slices.Equal(released, []int{0}) {
		t.Fatalf("a pool past its budget freed %v, want the oldest, 0", released)
	}
	p.Put(image.Pt(side*8, side*8), 4, -1, release)
	if released[len(released)-1] != -1 || p.bytes != 0 || len(p.free) != 0 {
		t.Fatalf("a target past the whole budget left %d bytes in %d targets, freed %v", p.bytes, len(p.free), released)
	}
}
