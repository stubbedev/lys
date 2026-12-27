package media

import (
	"container/heap"
	"time"

	"github.com/stubbedev/lys/lib/media/yuv"
)

// reorderedDecoder gives the pictures of a decoder that holds one back for
// reordering, which come in display order, the earliest of the packets'
// times: AVI and ASF time their packets in the order they decode.
type reorderedDecoder struct {
	pictureDecoder
	times timeHeap
}

func (d *reorderedDecoder) Decode(packet []byte, pts time.Duration) ([]*yuv.Picture, error) {
	pictures, err := d.pictureDecoder.Decode(packet, pts)
	if err != nil {
		return nil, err
	}
	heap.Push(&d.times, pts)
	d.time(pictures)
	// The times past the picture held back are of pictures the decoder
	// dropped, whose references a seek skipped.
	for len(d.times) > 1 {
		d.times.next()
	}
	return pictures, nil
}

func (d *reorderedDecoder) time(pictures []*yuv.Picture) {
	for _, p := range pictures {
		p.PTS = d.times.next()
	}
}

func (d *reorderedDecoder) Flush() []*yuv.Picture {
	pictures := d.pictureDecoder.Flush()
	d.time(pictures)
	return pictures
}

func (d *reorderedDecoder) Reset() {
	d.pictureDecoder.Reset()
	d.times = d.times[:0]
}
