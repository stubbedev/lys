// Package dv decodes DV video frames in pure Go, as MOV and AVI files
// carry them: DV25 (IEC 61834 and SMPTE 314M, 4:1:1 at 525 lines,
// 4:2:0 or 4:1:1 at 625) and DVCPRO50 (SMPTE 314M, 4:2:2), into 8-bit
// BT.601 limited-range pictures.
//
// The decoding follows Recommendation ITU-R BT.1618-1 (03/2011), which
// sets out SMPTE 314M's compression, and for 4:2:0 the macroblocks of
// US patents 5,585,930 and 5,680,266. A frame's size is fixed by its
// header, and checked before anything is allocated for it. A video
// segment whose data is flagged as an error, or does not decode, keeps
// the pixels the last frame left there, as the recommendation's
// concealment does, and is counted in Frame.Concealed.
//
//	var d dv.Decoder
//	f, err := d.Decode(packet.Data)
//	picture := f.Picture
package dv

import (
	"errors"
	"fmt"
	"image"
	"runtime"
	"sync"
	"sync/atomic"
)

// ErrInvalidFrame is a frame that breaks the format; Decode's errors
// wrap it with what was wrong.
var ErrInvalidFrame = errors.New("invalid DV frame")

// The bounds of a frame Decode decodes.
const (
	MaxWidth  = frameWidth
	MaxHeight = lines625
	MaxPixels = MaxWidth * MaxHeight
)

// Frame is a decoded frame, which belongs to the Decoder: the next
// Decode overwrites it. Concealed counts the video segments of the
// frame that kept the last frame's pixels.
type Frame struct {
	Picture   *image.YCbCr
	System    System
	Concealed int
}

// Decoder decodes one stream's frames. It belongs to one goroutine, and
// decodes a frame's DIF sequences on as many as GOMAXPROCS allows.
type Decoder struct {
	frame   Frame
	format  format
	layout  *layout
	picture *image.YCbCr
	workers []*worker
}

const (
	sectionHeader  = 0
	sectionShift   = 5
	dsfBit         = 0x80
	aptMask        = 0x07
	aptIEC61834    = 0
	fscBit         = 0x08
	dseqShift      = 4
	staShift       = 4
	qnoMask        = 0x0f
	blackLuma      = 16
	neutralChroma  = 128
	headerDataByte = 3
	headerAPTByte  = 4
)

func invalid(why string, args ...any) error {
	return fmt.Errorf("%s: %w", fmt.Sprintf(why, args...), ErrInvalidFrame)
}

// Decode decodes one frame, every DIF sequence of it.
func (d *Decoder) Decode(data []byte) (*Frame, error) {
	f, err := parseFormat(data)
	if err != nil {
		return nil, fmt.Errorf("dv: frame of %d bytes: %w", len(data), err)
	}
	if d.picture == nil || f != d.format {
		d.start(f)
	}
	d.frame = Frame{Picture: d.picture, System: f.system, Concealed: d.decode(data)}
	return &d.frame, nil
}

func parseFormat(data []byte) (format, error) {
	if len(data) < difBlockBytes {
		return format{}, invalid("shorter than a DIF block")
	}
	system := System525
	if data[headerDataByte]&dsfBit != 0 {
		system = System625
	}
	channelBytes := system.sequences() * difSequenceBytes
	f := format{system: system, ratio: image.YCbCrSubsampleRatio411, channels: len(data) / channelBytes}
	switch {
	case len(data)%channelBytes != 0 || f.channels < 1 || f.channels > 2:
		return format{}, invalid("%d bytes, not one or two channels of %d", len(data), channelBytes)
	case f.channels == 2:
		f.ratio = image.YCbCrSubsampleRatio422
	case system == System625 && data[headerAPTByte]&aptMask == aptIEC61834:
		f.ratio = image.YCbCrSubsampleRatio420
	}
	for c := range f.channels {
		for s := range system.sequences() {
			id := data[(c*system.sequences()+s)*difSequenceBytes:]
			if id[0]>>sectionShift != sectionHeader || int(id[1]>>dseqShift) != s || (id[1]&fscBit != 0) != (c == 1) {
				return format{}, invalid("DIF sequence %d of channel %d opens with ID %x, not its header", s, c, id[:3])
			}
		}
	}
	return f, nil
}

func (d *Decoder) start(f format) {
	d.format, d.layout = f, layoutOf(f)
	d.picture = image.NewYCbCr(image.Rect(0, 0, frameWidth, f.system.lines()), f.ratio)
	for i := range d.picture.Y {
		d.picture.Y[i] = blackLuma
	}
	for i := range d.picture.Cb {
		d.picture.Cb[i], d.picture.Cr[i] = neutralChroma, neutralChroma
	}
}

func (d *Decoder) decode(data []byte) int {
	jobs := d.format.channels * d.format.system.sequences()
	n := min(runtime.GOMAXPROCS(0), jobs)
	for len(d.workers) < n {
		d.workers = append(d.workers, newWorker())
	}
	var next atomic.Int64
	var concealed atomic.Int64
	var wg sync.WaitGroup
	for _, w := range d.workers[:n] {
		wg.Go(func() {
			for {
				job := int(next.Add(1) - 1)
				if job >= jobs {
					return
				}
				first := job * superblockMacroblocks * segmentMacroblocks
				for k := range superblockMacroblocks {
					seg := d.layout.macroblocks[first+k*segmentMacroblocks : first+(k+1)*segmentMacroblocks]
					if !w.segment(data, seg, d.layout.areas, d.picture) {
						concealed.Add(1)
					}
				}
			}
		})
	}
	wg.Wait()
	return int(concealed.Load())
}
