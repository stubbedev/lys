package media

import (
	"bytes"
	"container/heap"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/mpeg2"
	"github.com/stubbedev/lys/lib/media/yuv"
)

var mpeg2Codec = pictureCodec{
	open: func(t demux.Track) (pictureDecoder, error) {
		return &mpeg2Decoder{dec: mpeg2.NewDecoder(), config: t.Config}, nil
	},
	maxWidth:  mpeg2.MaxWidth,
	maxHeight: mpeg2.MaxHeight,
	maxPixels: mpeg2.MaxPixels,
	hdBT709:   true,
}

// mpeg2Decoder decodes the packets of a container that may store the
// sequence header apart from them.
type mpeg2Decoder struct {
	dec    *mpeg2.Decoder
	config []byte
	times  timeHeap
}

var mpeg2SequenceHeader = []byte{0, 0, 1, 0xb3}

func (d *mpeg2Decoder) Decode(packet []byte, pts time.Duration) ([]*yuv.Picture, error) {
	if config := d.config; len(config) > 0 {
		d.config = nil
		if !bytes.HasPrefix(packet, mpeg2SequenceHeader) {
			packet = append(bytes.Clone(config), packet...)
		}
	}
	pictures, err := d.dec.Decode(packet, pts)
	if err != nil {
		return nil, err
	}
	heap.Push(&d.times, pts)
	d.time(pictures)
	for len(d.times) > mpeg2HeldPictures {
		d.times.next()
	}
	return pictures, nil
}

// mpeg2HeldPictures is how many pictures the decoder holds back for
// reordering. The times past them are of pictures it dropped, whose
// references a seek skipped.
const mpeg2HeldPictures = 1

// time gives the pictures, which are in display order, the earliest of the
// packets' times: AVI times its packets in the order they decode.
func (d *mpeg2Decoder) time(pictures []*yuv.Picture) {
	for _, p := range pictures {
		p.PTS = d.times.next()
	}
}

func (d *mpeg2Decoder) Flush() []*yuv.Picture {
	pictures := d.dec.Flush()
	d.time(pictures)
	return pictures
}

func (d *mpeg2Decoder) Reset() {
	d.dec.Reset()
	d.times = d.times[:0]
}
