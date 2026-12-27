package mpeg2

import (
	"math"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/yuv"
)

// splitPackets splits an elementary stream into packets as a demuxer
// makes them: a coded picture, or both fields of one, with the headers
// before it.
func splitPackets(es []byte) [][]byte {
	var packets [][]byte
	units := unitReader{b: es}
	start, slices, field := 0, false, structure(0)
	for units.next() {
		at := len(es) - len(units.b) - len(units.data) - 4
		header := units.code == pictureStart || units.code == groupStart || units.code == sequenceStart
		if header && slices {
			slices = false
			if units.code != pictureStart || field == 0 || field == frameStructure {
				packets = append(packets, es[start:at])
				start, field = at, 0
			}
		}
		switch {
		case units.code >= sliceStartMin && units.code <= sliceStartMax:
			slices = true
		case units.code == extensionStart && len(units.data) > 2 && units.data[0]>>4 == pictureCodingExtension:
			field |= structure(units.data[2] & 3)
		}
	}
	return append(packets, es[start:])
}

const frameTime = 40 * time.Millisecond

// shown is a copy of a decoded picture, its planes without padding.
type shown struct {
	planes [3][]uint8
	pts    time.Duration
}

func show(p *yuv.Picture) shown {
	s := shown{pts: p.PTS}
	cw, ch := chromaSize(p)
	for i, plane := range [3]struct {
		b                     []uint8
		stride, width, height int
	}{{p.Y, p.StrideY, p.Width, p.Height}, {p.Cb, p.StrideC, cw, ch}, {p.Cr, p.StrideC, cw, ch}} {
		for y := range plane.height {
			s.planes[i] = append(s.planes[i], plane.b[y*plane.stride:][:plane.width]...)
		}
	}
	return s
}

func chromaSize(p *yuv.Picture) (width, height int) {
	return (p.Width + 1<<p.ChromaX - 1) >> p.ChromaX, (p.Height + 1<<p.ChromaY - 1) >> p.ChromaY
}

// decodeAll decodes every packet, the i-th at i frame times, and flushes.
func decodeAll(t testing.TB, d *Decoder, packets [][]byte) []shown {
	t.Helper()
	var all []shown
	for i, p := range packets {
		pictures, err := d.Decode(p, time.Duration(i)*frameTime)
		if err != nil {
			t.Fatalf("packet %d: %v", i, err)
		}
		for _, p := range pictures {
			all = append(all, show(p))
		}
	}
	for _, p := range d.Flush() {
		all = append(all, show(p))
	}
	return all
}

// psnr is the lowest of a picture's planes' against the reference's
// planes, which follow each other in want.
func psnr(got shown, want []byte) float64 {
	lowest := math.Inf(1)
	for _, plane := range got.planes {
		noise := 0.0
		for i, v := range plane {
			d := float64(v) - float64(want[i])
			noise += float64(d * d)
		}
		want = want[len(plane):]
		if noise > 0 {
			lowest = min(lowest, 10*math.Log10(255*255*float64(len(plane))/noise))
		}
	}
	return lowest
}

func (s shown) size() int { return len(s.planes[0]) + len(s.planes[1]) + len(s.planes[2]) }
