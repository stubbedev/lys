package demux

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/stubbedev/lys/lib/media/internal/mp4audio"
)

const (
	// adtsHeaderSize is an ADTS header without its CRC, adtsCRCSize the
	// CRC's length.
	adtsHeaderSize = 7
	adtsCRCSize    = 2
	aacSamples     = 1024
	adifMagic      = "ADIF"
	// adtsConfirm is how many frames must follow each other for a file
	// to be one of them.
	adtsConfirm = 3
)

var errADIF = errors.New("AAC in ADIF, which has no frame headers to read it by, is not supported")

// adtsSyntax is AAC in the frames of an audio data transport stream
// (ISO/IEC 13818-7, 6.2).
type adtsSyntax struct{}

func (adtsSyntax) headerSize() int { return adtsHeaderSize }

func (adtsSyntax) parse(b []byte) (soundFrame, bool) {
	if len(b) < adtsHeaderSize || b[0] != 0xff || b[1]&0xf6 != 0xf0 {
		return soundFrame{}, false
	}
	channels := int(b[2]&1)<<2 | int(b[3]>>6)
	f := soundFrame{
		size:     int(b[3]&3)<<11 | int(b[4])<<3 | int(b[5]>>5),
		header:   adtsHeaderSize,
		channels: channels,
		// The ID, the profile, the rate and the channels.
		kind: uint32(b[1]&8)<<13 | uint32(b[2]&0xfd)<<8 | uint32(b[3]&0xc0),
	}
	if channels == 7 {
		f.channels = 8
	}
	if b[1]&1 == 0 {
		f.header += adtsCRCSize
	}
	var ok bool
	f.rate, ok = mp4audio.SampleRate(int(b[2] >> 2 & 15))
	blocks := int(b[6]&3) + 1
	f.samples = blocks * aacSamples
	switch {
	case blocks > 1:
		f.refused = fmt.Sprintf("AAC of %d raw data blocks an ADTS frame", blocks)
	case channels == 0:
		f.refused = "AAC with its channels in a program config element"
	}
	return f, ok && f.size > f.header
}

func (adtsSyntax) track(_ soundFrame, b []byte, t *Track) {
	t.Codec = AAC
	if t.CodecName == "" {
		t.CodecName = "ADTS"
	}
	t.Config = adtsConfig(b)
}

// adtsConfig is the AudioSpecificConfig (ISO/IEC 14496-3, 1.6.2.1) of
// the frame whose header b is: the object type one past the profile,
// the frequency index and the channel configuration.
func adtsConfig(b []byte) []byte {
	object, rate, channels := b[2]>>6+1, b[2]>>2&15, b[2]&1<<2|b[3]>>6
	return []byte{object<<3 | rate>>1, rate<<7 | channels<<3}
}

// adtsFile is an ADTS stream: its frames back to back after any ID3v2
// tags, up to an APEv2 or ID3v1 tag.
type adtsFile struct {
	src     *source
	end     int64
	info    []Track
	samples int64
	// index is where every frame starts.
	index []int64
	frame int
	meta  metadata
}

// isADTS reports a file that, past any ID3v2 tags, starts with ADTS
// frames that follow each other, or an ADIF header, which openADTS
// refuses by name.
func isADTS(src *source) bool {
	off, err := skipID3(src, nil)
	if err != nil {
		return false
	}
	if b, err := src.upTo(off, len(adifMagic)); err == nil && string(b) == adifMagic {
		return true
	}
	return adtsChain(src, off, src.size, adtsConfirm)
}

// adtsChain reports whether n frames of one stream follow each other
// from off on, or as many as there are up to end.
func adtsChain(src *source, off, end int64, n int) bool {
	var kind uint32
	for i := range n {
		if i > 0 && off == end {
			return true
		}
		f, err := adtsFrame(src, off, end)
		if err != nil || i > 0 && f.kind != kind {
			return false
		}
		kind = f.kind
		off += int64(f.size)
	}
	return true
}

func adtsFrame(src *source, off, end int64) (soundFrame, error) {
	b, err := src.upTo(off, adtsHeaderSize)
	if err != nil {
		return soundFrame{}, err
	}
	f, ok := adtsSyntax{}.parse(b)
	if !ok || int64(f.size) > end-off {
		return soundFrame{}, fmt.Errorf("no ADTS frame at offset %d: %w", off, ErrMalformed)
	}
	return f, nil
}

func openADTS(src *source) (*adtsFile, error) {
	a := &adtsFile{src: src}
	off, err := a.meta.offerLeadingID3(src)
	if err != nil {
		return nil, err
	}
	if b, err := src.upTo(off, len(adifMagic)); err == nil && string(b) == adifMagic {
		return nil, fmt.Errorf("%w: %w", errADIF, ErrUnknownFormat)
	}
	if a.end, err = a.meta.offerTrailingTags(src); err != nil {
		return nil, err
	}
	if err := a.buildIndex(off); err != nil {
		return nil, err
	}
	return a, nil
}

// buildIndex lists every frame's offset; bytes between frames, and
// frames of another rate or channels than the first, are passed over,
// as is one cut short at the end.
func (a *adtsFile) buildIndex(off int64) error {
	var first soundFrame
	synced := false
	for off < a.end {
		f, err := adtsFrame(a.src, off, a.end)
		if err != nil && !errors.Is(err, ErrMalformed) {
			return err
		}
		if err != nil || len(a.index) > 0 && f.kind != first.kind || !synced && !adtsChain(a.src, off, a.end, adtsConfirm) {
			synced = false
			off++
			continue
		}
		if len(a.index) == 0 {
			first = f
			b, err := a.src.view(off, adtsHeaderSize)
			if err != nil {
				return err
			}
			t := Track{Kind: Audio, SampleRate: f.rate, Channels: f.channels}
			adtsSyntax{}.track(f, b, &t)
			if f.refused != "" {
				t.Codec, t.CodecName, t.Config = Unknown, f.refused, nil
			}
			a.info, a.samples = []Track{t}, int64(f.samples)
		}
		synced = true
		a.index = append(a.index, off)
		off += int64(f.size)
	}
	if len(a.index) == 0 {
		return fmt.Errorf("no ADTS frame: %w", ErrMalformed)
	}
	a.info[0].Duration = a.time(len(a.index))
	return nil
}

// time is when frame i presents.
func (a *adtsFile) time(i int) time.Duration {
	return ticksToTime(int64(i)*a.samples, uint64(a.info[0].SampleRate)) //nolint:gosec // a rate of the table
}

func (a *adtsFile) tracks() []Track { return a.info }

func (a *adtsFile) duration() time.Duration { return a.info[0].Duration }

func (a *adtsFile) metadata() *metadata { return &a.meta }

func (a *adtsFile) next(selected []bool, buf []byte) (Packet, error) {
	if !selected[0] || a.frame >= len(a.index) {
		return Packet{}, io.EOF
	}
	off := a.index[a.frame]
	f, err := adtsFrame(a.src, off, a.end)
	if err != nil {
		return Packet{}, err
	}
	data, err := a.src.appendAt(buf, off+int64(f.header), int64(f.size-f.header))
	if err != nil {
		return Packet{}, err
	}
	at := a.time(a.frame)
	a.frame++
	return Packet{PTS: at, Duration: a.time(a.frame) - at, Key: true, Data: data}, nil
}

// seek starts at the frame that presents at t.
func (a *adtsFile) seek(_ int, t time.Duration, _ []bool) error {
	at := int64(timeToTicks(t, uint64(a.info[0].SampleRate))) / a.samples //nolint:gosec // bounded by the index below
	a.frame = int(min(max(at, 0), int64(len(a.index)-1)))
	if a.frame+1 < len(a.index) && a.time(a.frame+1) <= t {
		a.frame++
	}
	return nil
}
