package media

import (
	"container/heap"
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/yuv"
	"github.com/stubbedev/lys/lib/third_party/mpeg4"
)

// mpeg4Codec decodes MPEG-4 Part 2 and H.263 video.
var mpeg4Codec = pictureCodec{open: newMPEG4Decoder, maxWidth: mpeg4.MaxWidth, maxHeight: mpeg4.MaxHeight, maxPixels: mpeg4.MaxPixels}

// timeHeap is a min-heap of packet presentation times assigned to the
// pictures the decoder returns in display order.
type timeHeap []time.Duration

func (h timeHeap) Len() int           { return len(h) }
func (h timeHeap) Less(i, j int) bool { return h[i] < h[j] }
func (h timeHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *timeHeap) Push(x any) {
	v, ok := x.(time.Duration)
	if !ok {
		panic("timeHeap: not a duration")
	}
	*h = append(*h, v)
}

func (h *timeHeap) Pop() any {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}

// next takes the earliest time, zero when none is left.
func (h *timeHeap) next() time.Duration {
	if len(*h) == 0 {
		return 0
	}
	t, _ := heap.Pop(h).(time.Duration)
	return t
}

// mpeg4Decoder is an MPEG-4 Part 2 or H.263 decoder whose pictures take the
// times of the packets, which the decoder itself does not see.
type mpeg4Decoder struct {
	dec      *mpeg4.Decoder
	config   []byte
	times    timeHeap
	pictures []yuv.Picture
	out      []*yuv.Picture
	// unconfigured is set while the decoder has yet to read config, at the
	// start and after a Reset.
	unconfigured bool
}

func newMPEG4Decoder(track demux.Track) (pictureDecoder, error) {
	d := &mpeg4Decoder{dec: mpeg4.NewDecoder(track.CodecName), config: track.Config, unconfigured: len(track.Config) > 0}
	if err := d.configure(); err != nil {
		return nil, fmt.Errorf("%s: %w", track.Codec, err)
	}
	return d, nil
}

func (d *mpeg4Decoder) configure() error {
	if !d.unconfigured {
		return nil
	}
	if !hasMPEG4StartCode(d.config) {
		return fmt.Errorf("the configuration: %w: no start code", ErrInvalidFrame)
	}
	if _, err := d.dec.Decode(d.config); err != nil {
		return fmt.Errorf("the configuration: %w", err)
	}
	d.unconfigured = false
	return nil
}

func (d *mpeg4Decoder) Decode(packet []byte, pts time.Duration) ([]*yuv.Picture, error) {
	if err := d.configure(); err != nil {
		return nil, err
	}
	if !hasMPEG4StartCode(packet) {
		return nil, errors.New("no start code")
	}
	codedBefore, notCodedBefore, droppedBefore := d.dec.Stats()
	pics, err := d.dec.Decode(packet)
	coded, notCoded, dropped := d.dec.Stats()
	if coded > codedBefore || notCoded > notCodedBefore && d.dec.Packed() {
		heap.Push(&d.times, pts)
	}
	for range dropped - droppedBefore {
		d.times.next()
	}
	if err != nil {
		return nil, err
	}
	return d.timed(pics), nil
}

func (d *mpeg4Decoder) Flush() []*yuv.Picture { return d.timed(d.dec.Flush()) }

func (d *mpeg4Decoder) Reset() {
	d.dec.Reset()
	d.times = d.times[:0]
	d.unconfigured = len(d.config) > 0
}

// timed is pics, each at the earliest time not yet taken.
func (d *mpeg4Decoder) timed(pics []*mpeg4.Picture) []*yuv.Picture {
	d.pictures, d.out = d.pictures[:0], d.out[:0]
	for _, p := range pics {
		d.pictures = append(d.pictures, yuv.Picture{
			Width: p.Width, Height: p.Height, Y: p.Y, Cb: p.Cb, Cr: p.Cr,
			StrideY: p.StrideY, StrideC: p.StrideC, ChromaX: 1, ChromaY: 1, PTS: d.times.next(),
		})
	}
	for i := range d.pictures {
		d.out = append(d.out, &d.pictures[i])
	}
	return d.out
}

// hasMPEG4StartCode reports whether data starts a unit of an MPEG-4
// Part 2 or H.263 elementary stream: an MPEG-4 start code (00 00 01)
// or an H.263 picture start code (00 00 80 with its top six bits), whose
// Sorenson Spark takes one more of them for its version.
func hasMPEG4StartCode(data []byte) bool {
	for i := 0; i+2 < len(data); i++ {
		if data[i] != 0 || data[i+1] != 0 {
			continue
		}
		if data[i+2] == 1 || data[i+2]&0xf8 == 0x80 {
			return true
		}
	}
	return false
}
