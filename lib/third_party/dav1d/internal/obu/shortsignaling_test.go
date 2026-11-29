package obu

import (
	"math/rand/v2"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

// specFrameRefs is set_frame_refs of the AV1 specification (7.8), written
// out as the specification gives it, to check dav1d's formulation against.
func specFrameRefs(orderHintBits, orderHint int, refHints [8]int, last, gold int) [7]int {
	var idx [7]int
	for i := range idx {
		idx[i] = -1
	}
	idx[0], idx[3] = last, gold
	var used [8]bool
	used[last], used[gold] = true, true
	cur := 1 << (orderHintBits - 1)
	var shifted [8]int
	for i := range 8 {
		shifted[i] = cur + PocDiff(orderHintBits, refHints[i], orderHint)
	}
	pick := func(ok func(h int) bool, better func(h, best int) bool) int {
		ref, best := -1, 0
		for i := range 8 {
			h := shifted[i]
			if !used[i] && ok(h) && (ref < 0 || better(h, best)) {
				ref, best = i, h
			}
		}
		return ref
	}
	backward := func(h int) bool { return h >= cur }
	forward := func(h int) bool { return h < cur }
	latest := func(h, best int) bool { return h >= best }
	earliest := func(h, best int) bool { return h < best }
	if ref := pick(backward, latest); ref >= 0 {
		idx[6], used[ref] = ref, true
	}
	if ref := pick(backward, earliest); ref >= 0 {
		idx[4], used[ref] = ref, true
	}
	if ref := pick(backward, earliest); ref >= 0 {
		idx[5], used[ref] = ref, true
	}
	for _, r := range []int{1, 2, 4, 5, 6} {
		if idx[r] < 0 {
			if ref := pick(forward, latest); ref >= 0 {
				idx[r], used[ref] = ref, true
			}
		}
	}
	ref, best := -1, 0
	for i := range 8 {
		if ref < 0 || shifted[i] < best {
			ref, best = i, shifted[i]
		}
	}
	for i := range idx {
		if idx[i] < 0 {
			idx[i] = ref
		}
	}
	return idx
}

func TestShortSignalingMatchesTheSpecification(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 11))
	for n := range 20000 {
		bits := 2 + r.IntN(7)
		seq := &SequenceHeader{OrderHint: true, OrderHintNBits: bits}
		hdr := &FrameHeader{FrameOffset: r.IntN(1 << bits)}
		var refs [levels.NumRefFrames]*FrameHeader
		var hints [8]int
		for i := range refs {
			hints[i] = r.IntN(1 << bits)
			refs[i] = &FrameHeader{FrameOffset: hints[i]}
		}
		last, gold := r.IntN(8), r.IntN(8)
		var gb GetBits
		gb.Init([]byte{byte(last<<5 | gold<<2)})
		if err := shortSignaling(hdr, seq, &refs, &gb); err != nil {
			t.Fatal(err)
		}
		want := specFrameRefs(bits, hdr.FrameOffset, hints, last, gold)
		for i := range want {
			if int(hdr.Refidx[i]) != want[i] {
				t.Fatalf("case %d (bits %d, hint %d, refs %v, last %d, gold %d): refidx %v, the specification gives %v",
					n, bits, hdr.FrameOffset, hints, last, gold, hdr.Refidx, want)
			}
		}
	}
}

func TestShortSignalingNeedsEveryReference(t *testing.T) {
	seq := &SequenceHeader{OrderHint: true, OrderHintNBits: 7}
	var refs [levels.NumRefFrames]*FrameHeader
	for i := range 7 {
		refs[i] = &FrameHeader{}
	}
	var gb GetBits
	gb.Init([]byte{0})
	if err := shortSignaling(&FrameHeader{}, seq, &refs, &gb); err == nil {
		t.Fatal("short signaling with an empty slot succeeded")
	}
}
