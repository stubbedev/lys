// Package dv decodes DV video frames in pure Go, as MOV and AVI files
// carry them: DV25 (IEC 61834 and SMPTE 314M, 4:1:1 at 525 lines,
// 4:2:0 or 4:1:1 at 625), DVCPRO50 (SMPTE 314M, 4:2:2) and DVCPRO HD
// (SMPTE 370M, 4:2:2 at 1080 and 720 lines), into 8-bit limited-range
// pictures.
//
// The decoding follows Recommendation ITU-R BT.1618-1 (03/2011), which
// sets out SMPTE 314M's compression, for 4:2:0 the macroblocks of US
// patents 5,585,930 and 5,680,266, and SMPTE 370M-2006 for DVCPRO HD. A
// frame's size is fixed by its header and its VAUX source pack, and
// checked before anything is allocated for it. A video segment whose
// data is flagged as an error, or does not decode, keeps the pixels the
// last frame left there, as the standards' concealment does, and is
// counted in Frame.Concealed.
//
// A 720-line DIF frame carries two video frames; AppendVideoFrames
// splits it into the two, which Decode decodes one at a time.
//
// AppendSounds finds the stereo pairs of sound a DIF frame carries, whose
// samples Sound.AppendPCM puts back in order; Describe tells the frames
// of a raw stream apart.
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
	MaxWidth  = width1080i50
	MaxHeight = lines1080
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
	fspBit         = 0x04
	thirdChannel   = 2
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

// Decode decodes one video frame, every DIF sequence of it.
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

// AppendVideoFrames appends to frames the video frames of the DIF frame
// data, in the order they are output, and returns the extended slice.
// A 720-line DIF frame of four channels carries two, each two channels,
// which its VAUX source control pack's FF and FS flags order or repeat
// (SMPTE 370M Table 17); any other frame is one.
func AppendVideoFrames(frames [][]byte, data []byte) ([][]byte, error) {
	s, err := systemOf(data)
	if err != nil {
		return frames, fmt.Errorf("dv: frame of %d bytes: %w", len(data), err)
	}
	spec := systems[s]
	half := spec.channels[1] * spec.sequences * difSequenceBytes
	if spec.videoFrames == 1 || len(data) != spec.videoFrames*half {
		return append(frames, data), nil
	}
	first, second := data[:half], data[half:]
	both, firstFirst := true, true
	if vsc, ok := vauxPack(data, packSourceControl); ok {
		both, firstFirst = vsc[packFlagsByte]&ffBit != 0, vsc[packFlagsByte]&fsBit != 0
	}
	switch {
	case both && firstFirst:
		return append(frames, first, second), nil
	case both:
		return append(frames, second, first), nil
	case firstFirst:
		return append(frames, first, first), nil
	}
	return append(frames, second, second), nil
}

// Aspect is the display aspect ratio the DIF frame data states, in
// reduced form: 16:9 for DVCPRO HD, whose systems are all 16:9 (SMPTE
// 370M), else as its VAUX source control pack's DISP field has it
// (BT.1618-1 and SMPTE 314M, IEC 61834 for APT 0), 16:9 for full-format
// 16:9 and 4:3 otherwise; 0:0 for a frame without the pack.
func Aspect(data []byte) (x, y int, err error) {
	s, err := systemOf(data)
	if err != nil {
		return 0, 0, fmt.Errorf("dv: frame of %d bytes: %w", len(data), err)
	}
	if systems[s].hd() {
		return 16, 9, nil
	}
	vsc, ok := vauxPack(data, packSourceControl)
	if !ok {
		return 0, 0, nil
	}
	wide := byte(disp16x9SMPTE314)
	if data[headerAPTByte]&aptMask == aptIEC61834 {
		wide = disp16x9IEC61834
	}
	if vsc[dispByte]&dispMask == wide {
		return 16, 9, nil
	}
	return 4, 3, nil
}

func parseFormat(data []byte) (format, error) {
	s, err := systemOf(data)
	if err != nil {
		return format{}, err
	}
	spec := systems[s]
	channelBytes := spec.sequences * difSequenceBytes
	f := format{system: s, ratio: image.YCbCrSubsampleRatio422, channels: len(data) / channelBytes}
	switch {
	case len(data)%channelBytes != 0:
		return format{}, invalid("%d bytes, not whole channels of %d", len(data), channelBytes)
	case spec.videoFrames > 1 && f.channels == spec.videoFrames*spec.channels[1]:
		return format{}, invalid("a %v DIF frame of %d video frames, which AppendVideoFrames splits", s, spec.videoFrames)
	case f.channels < spec.channels[0] || f.channels > spec.channels[1]:
		return format{}, invalid("%d channels of a %v frame, not %d to %d", f.channels, s, spec.channels[0], spec.channels[1])
	case spec.hd():
		if data[1]&fspBit == 0 {
			f.first = thirdChannel
		}
	case f.channels == 1 && s == System625 && data[headerAPTByte]&aptMask == aptIEC61834:
		f.ratio = image.YCbCrSubsampleRatio420
	case f.channels == 1:
		f.ratio = image.YCbCrSubsampleRatio411
	}
	if f.first+f.channels > spec.videoFrames*spec.channels[1] {
		return format{}, invalid("channels %d to %d of a %v frame", f.first, f.first+f.channels-1, s)
	}
	for c := range f.channels {
		channel := f.first + c
		for q := range spec.sequences {
			id := data[(c*spec.sequences+q)*difSequenceBytes:]
			fsp := id[1]&fspBit != 0
			if id[0]>>sectionShift != sectionHeader || int(id[1]>>dseqShift) != q || (id[1]&fscBit != 0) != (channel%2 == 1) || (spec.hd() && fsp != (channel < 2)) {
				return format{}, invalid("DIF sequence %d of channel %d opens with ID %x, not its header", q, channel, id[:3])
			}
		}
	}
	return f, nil
}

func systemOf(data []byte) (System, error) {
	if len(data) < leadingBlocks*difBlockBytes {
		return 0, invalid("shorter than a DIF sequence's leading blocks")
	}
	hz50 := data[headerDataByte]&dsfBit != 0
	vs, ok := vauxPack(data, packSource)
	if !ok {
		return sdSystem(hz50), nil
	}
	switch stype := vs[packFlagsByte] & stypeMask; {
	case stype == stype1080 && hz50:
		return System1080i50, nil
	case stype == stype1080:
		return System1080i60, nil
	case stype == stype1035 && !hz50:
		return System1035i60, nil
	case stype == stype720 && hz50:
		return System720p50, nil
	case stype == stype720:
		return System720p60, nil
	case stype&stypeHD != 0:
		return 0, invalid("signal type %05b with DSF %v", stype, hz50)
	}
	return sdSystem(hz50), nil
}

func sdSystem(hz50 bool) System {
	if hz50 {
		return System625
	}
	return System525
}

// SMPTE 370M § 3.5.2, Tables 14 and 15.
const (
	vauxFirstBlock    = 3
	vauxBlocks        = 3
	packsPerBlock     = 15
	packBytes         = 5
	packSource        = 0x60
	packSourceControl = 0x61
	packFlagsByte     = 3
	stypeMask         = 0x1f
	stypeHD           = 0x10
	stype1080         = 0x14
	stype1035         = 0x15
	stype720          = 0x18
	ffBit             = 0x80
	fsBit             = 0x40
)

// SMPTE 314M's DISP field of the VAUX source control pack, and IEC
// 61834's.
const (
	dispByte         = 2
	dispMask         = 0x07
	disp16x9SMPTE314 = 0x02
	disp16x9IEC61834 = 0x07
)

func vauxPack(data []byte, kind byte) ([]byte, bool) {
	for b := range vauxBlocks {
		block := data[(vauxFirstBlock+b)*difBlockBytes : (vauxFirstBlock+b+1)*difBlockBytes]
		for p := range packsPerBlock {
			pack := block[headerDataByte+p*packBytes : headerDataByte+(p+1)*packBytes]
			if pack[0] == kind {
				return pack, true
			}
		}
	}
	return nil, false
}

func (d *Decoder) start(f format) {
	d.format, d.layout = f, layoutOf(f)
	spec := systems[f.system]
	d.picture = image.NewYCbCr(image.Rect(0, 0, spec.width, spec.lines), f.ratio)
	for i := range d.picture.Y {
		d.picture.Y[i] = blackLuma
	}
	for i := range d.picture.Cb {
		d.picture.Cb[i], d.picture.Cr[i] = neutralChroma, neutralChroma
	}
}

func (d *Decoder) decode(data []byte) int {
	segments := len(d.layout.macroblocks) / segmentMacroblocks
	jobs := (segments + superblockMacroblocks - 1) / superblockMacroblocks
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
				for g := job * superblockMacroblocks; g < min((job+1)*superblockMacroblocks, segments); g++ {
					seg := d.layout.macroblocks[g*segmentMacroblocks : (g+1)*segmentMacroblocks]
					if !w.segment(data, seg, d.layout.coding, d.picture) {
						concealed.Add(1)
					}
				}
			}
		})
	}
	wg.Wait()
	return int(concealed.Load())
}
