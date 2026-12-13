// Package alac decodes Apple Lossless (ALAC) packets to interleaved
// signed 16-bit PCM, in pure Go, as Apple's reference decoder does, for
// a container that carries them: MP4 (M4A) or CAF. Single channel, LFE
// and channel pair elements of up to eight channels, 16, 20, 24 and
// 32-bit samples, compressed and escaped (uncompressed) frames, partial
// frames, and the data stream and fill elements between them decode.
// Samples deeper than 16 bits keep their 16 most significant (the
// truncation FFmpeg's conversion to 16 bits makes), so 16-bit streams
// decode bit for bit. Channels come in the stream's element order,
// which for more than two is AAC's.
//
//	d, err := alac.NewDecoder(track.Config) // the magic cookie
//	pcm, err = d.Decode(pcm[:0], packet.Data)
package alac

import (
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/lib/media/internal/alacconfig"
	"github.com/stubbedev/lys/lib/media/internal/msb"
)

// ErrInvalidPacket is a packet that breaks the format or the stream's
// config; Decode's errors wrap it with what was wrong.
var ErrInvalidPacket = errors.New("invalid ALAC packet")

// The element types.
const (
	elemSingle = iota
	elemPair
	elemCoupling
	elemLFE
	elemData
	elemProgram
	elemFill
	elemEnd
)

const (
	maxOrder      = 31
	maxShiftBytes = 2
	// fillEscape is the fill element's count that a byte of count
	// follows, dataEscape the data stream element's.
	fillEscape = 15
	dataEscape = 255
)

// Decoder decodes one stream's packets. Packets are independent of each
// other, so a Decoder decodes any packet in any order; it belongs to one
// goroutine.
type Decoder struct {
	cfg alacconfig.Config
	r   msb.Reader
	// pred holds a channel's residuals, mix an element's channels
	// before they unmix, and shift their low bits, interleaved.
	pred  []int32
	mix   [2][]int32
	shift []uint16
	// out holds the packet's samples, interleaved at the stream's
	// depth.
	out []int32
}

// NewDecoder reads the stream's magic cookie, which a demuxer's ALAC
// track Config holds.
func NewDecoder(cookie []byte) (*Decoder, error) {
	cfg, err := alacconfig.Parse(cookie)
	if err != nil {
		return nil, fmt.Errorf("alac: %w", err)
	}
	n := cfg.FrameLength
	return &Decoder{
		cfg:   cfg,
		pred:  make([]int32, n),
		mix:   [2][]int32{make([]int32, n), make([]int32, n)},
		shift: make([]uint16, 2*n),
		out:   make([]int32, n*cfg.Channels),
	}, nil
}

// SampleRate is the stream's rate in frames per second.
func (d *Decoder) SampleRate() int { return d.cfg.SampleRate }

// Channels is the stream's channel count.
func (d *Decoder) Channels() int { return d.cfg.Channels }

// Reset does nothing: no state carries from one packet to the next. It
// is there for the callers that reset every decoder after a seek.
func (d *Decoder) Reset() {}

// Decode decodes one packet and appends its interleaved signed 16-bit
// samples to dst.
func (d *Decoder) Decode(dst []int16, packet []byte) ([]int16, error) {
	n, err := d.decode(packet)
	if err != nil {
		return dst, fmt.Errorf("alac: packet of %d bytes: %w", len(packet), err)
	}
	shift := uint(d.cfg.BitDepth - 16)
	at := len(dst)
	samples := d.out[:n*d.cfg.Channels]
	dst = slices.Grow(dst, len(samples))[:at+len(samples)]
	for i, v := range samples {
		dst[at+i] = int16(v >> shift) //nolint:gosec // the 16 most significant bits of the sample
	}
	return dst, nil
}

func invalid(why string, args ...any) error {
	return fmt.Errorf("%s: %w", fmt.Sprintf(why, args...), ErrInvalidPacket)
}

// decode decodes packet into out and returns the frames it holds: its
// elements in order until every channel has its samples.
func (d *Decoder) decode(packet []byte) (int, error) {
	r := &d.r
	r.Reset(packet)
	frames := -1
	for ch := 0; ch < d.cfg.Channels; {
		switch typ := r.Read(3); typ {
		case elemSingle, elemLFE, elemPair:
			width := 1
			if typ == elemPair {
				width = 2
			}
			if ch+width > d.cfg.Channels {
				return 0, invalid("an element of %d channels after %d of the stream's %d", width, ch, d.cfg.Channels)
			}
			n, err := d.element(ch, width)
			if err != nil {
				return 0, err
			}
			if frames >= 0 && n != frames {
				return 0, invalid("an element of %d samples after one of %d", n, frames)
			}
			frames = n
			ch += width
		case elemData:
			r.Skip(4)
			aligned := r.Read(1) == 1
			count := r.Read(8)
			if count == dataEscape {
				count += r.Read(8)
			}
			if aligned {
				r.Align()
			}
			r.Skip(uint(8 * count))
		case elemFill:
			count := r.Int(4)
			if count == fillEscape {
				count += r.Int(8) - 1
			}
			r.Skip(uint(8 * count))
		case elemEnd:
			return 0, invalid("the packet ends after %d of its %d channels", ch, d.cfg.Channels)
		default:
			return 0, invalid("element type %d", typ)
		}
		if r.Overrun() {
			return 0, invalid("its elements run past it")
		}
	}
	return frames, nil
}

// channelCoding is how one channel of a compressed element is coded:
// its prediction mode, the coefficients' shift and the residuals'
// history multiplier factor, and the coefficients.
type channelCoding struct {
	mode, denShift, pbFactor uint32
	order                    int
	coefs                    [maxOrder]int16
}

// element decodes a single channel, LFE or channel pair element whose
// type was read into out from channel ch on, width of them, and returns
// the frames it holds.
func (d *Decoder) element(ch, width int) (int, error) {
	r := &d.r
	r.Skip(4)
	if unused := r.Read(12); unused != 0 {
		return 0, invalid("header bits %#x set where none are", unused)
	}
	partial := r.Read(1) == 1
	shiftBytes := r.Int(2)
	escaped := r.Read(1) == 1
	n := d.cfg.FrameLength
	if partial {
		if v := r.Int(32); v <= n {
			n = v
		} else {
			return 0, invalid("a frame of %d samples past the stream's %d", v, n)
		}
	}
	if escaped {
		d.verbatim(width, n)
		d.place(ch, width, n, 0, 0, 0)
		return n, nil
	}
	if shiftBytes > maxShiftBytes {
		return 0, invalid("%d bytes shifted out", shiftBytes)
	}
	mixBits := uint32(r.Read(8))     //nolint:gosec // a byte
	mixRes := int32(int8(r.Read(8))) //nolint:gosec // a signed byte
	var codings [2]channelCoding
	for i := range codings[:width] {
		c := &codings[i]
		h := uint32(r.Read(8)) //nolint:gosec // a byte
		c.mode, c.denShift = h>>4, h&0xf
		h = uint32(r.Read(8)) //nolint:gosec // a byte
		c.pbFactor, c.order = h>>5, int(h&0x1f)
		for k := range c.order {
			c.coefs[k] = int16(r.Read(16)) //nolint:gosec // a coefficient's two's complement bits
		}
		if c.denShift == 0 && c.order != 0 && c.order != firstOrder {
			return 0, invalid("coefficients of no fractional bits")
		}
	}
	chanBits := d.cfg.BitDepth - 8*shiftBytes + width - 1
	if chanBits < 1 || chanBits > 32 {
		return 0, invalid("%d-bit samples in a %d-bit stream of %d bytes shifted out", chanBits, d.cfg.BitDepth, shiftBytes)
	}
	shiftAt := r.Pos()
	r.Skip(uint(8 * shiftBytes * width * n))
	for i := range codings[:width] {
		c := &codings[i]
		pred := d.pred[:n]
		params := riceParams{historyMult: d.cfg.HistoryMult * c.pbFactor / 4, initialHistory: d.cfg.InitialHistory, limit: d.cfg.RiceLimit}
		if !decompress(r, pred, params, uint(chanBits)) {
			return 0, invalid("the residuals of channel %d run past the packet or the frame", ch+i)
		}
		if c.mode != 0 {
			unpredict(pred, pred, nil, firstOrder, uint(chanBits), 0)
		}
		unpredict(pred, d.mix[i][:n], c.coefs[:], c.order, uint(chanBits), uint(c.denShift))
	}
	if shiftBytes > 0 {
		end := r.Pos()
		r.Seek(shiftAt)
		for i := range width * n {
			d.shift[i] = uint16(r.Read(uint(8 * shiftBytes))) //nolint:gosec // at most 16 bits
		}
		r.Seek(end)
	}
	d.place(ch, width, n, uint(8*shiftBytes), mixBits, mixRes)
	return n, nil
}

// verbatim reads the samples of an escaped element into mix,
// interleaved as it holds them at the stream's depth.
func (d *Decoder) verbatim(width, n int) {
	depth := uint(d.cfg.BitDepth)
	for j := range n {
		for i := range width {
			d.mix[i][j] = int32(d.r.Signed(depth)) //nolint:gosec // a sample of at most 32 bits
		}
	}
}

// place writes an element's n frames from mix into out from channel ch
// on: a pair unmixed by mixBits and mixRes, the low shift bits of a 24
// or 32-bit stream's samples from shift, each wrapped to the stream's
// depth.
func (d *Decoder) place(ch, width, n int, shift uint, mixBits uint32, mixRes int32) {
	channels := d.cfg.Channels
	depth := uint(d.cfg.BitDepth)
	if depth <= 20 {
		shift = 0
	}
	wrap := 32 - depth
	compose := func(v int32, low uint16) int32 {
		if shift > 0 {
			v = v<<shift | int32(low)
		}
		return v << wrap >> wrap
	}
	u, v := d.mix[0][:n], d.mix[1][:n]
	if width == 1 {
		for j, s := range u {
			d.out[j*channels+ch] = compose(s, d.shift[j])
		}
		return
	}
	for j := range n {
		l, r := u[j], v[j]
		if mixRes != 0 {
			l = u[j] + v[j] - (mixRes*v[j])>>mixBits
			r = l - v[j]
		}
		d.out[j*channels+ch] = compose(l, d.shift[2*j])
		d.out[j*channels+ch+1] = compose(r, d.shift[2*j+1])
	}
}
