package demux

import (
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/media/internal/mpa"
)

// The WAVE format tags of MPEG audio: aviMP2 is Layer I and II, aviMP3
// Layer III.
const (
	aviMP2 = 0x0050
	aviMP3 = 0x0055
)

// aviSpan is a run of a chunk's bytes.
type aviSpan struct {
	off, size int64
}

// mpegStream is the MPEG audio of an AVI stream: its chunks, which a
// writer cut with no regard for the frames, as one run of bytes.
type mpegStream struct {
	chunks []aviSpan
	starts []int64
	size   int64
}

func (m *mpegStream) add(c aviSpan) {
	m.chunks = append(m.chunks, c)
	m.starts = append(m.starts, m.size)
	m.size += c.size
}

// spans are the chunk runs that hold the stream's n bytes from at on.
func (m *mpegStream) spans(at, n int64) []aviSpan {
	var out []aviSpan
	i := max(searchStarts(m.starts, at), 0)
	for n > 0 && i < len(m.chunks) {
		c := m.chunks[i]
		skip := at - m.starts[i]
		take := min(c.size-skip, n)
		out = append(out, aviSpan{off: c.off + skip, size: take})
		at, n = at+take, n-take
		i++
	}
	return out
}

// searchStarts is the index of the chunk holding byte at.
func searchStarts(starts []int64, at int64) int {
	lo, hi := 0, len(starts)
	for lo < hi {
		mid := (lo + hi) / 2
		if starts[mid] <= at {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo - 1
}

// bytes are the stream's n bytes from at on.
func (m *mpegStream) bytes(src *source, at int64, n int) ([]byte, error) {
	var out []byte
	for _, s := range m.spans(at, int64(n)) {
		var err error
		if out, err = src.appendAt(out, s.off, s.size); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// syncWindow is how many bytes a resync reads at a time.
const syncWindow = 4096

// nextSync is where the first byte that may start a frame lies from at
// on, the stream's end if none does.
func (m *mpegStream) nextSync(src *source, at int64) (int64, error) {
	for at < m.size {
		b, err := m.bytes(src, at, int(min(syncWindow, m.size-at)))
		if err != nil {
			return 0, err
		}
		for i, c := range b {
			if c == 0xff {
				return at + int64(i), nil
			}
		}
		at += int64(len(b))
	}
	return m.size, nil
}

// repacketise splits stream n's MPEG audio into its frames of the
// layer its format tag names, each a packet of the spans that hold it, timed by the frames before
// it: bytes between frames are skipped as a decoder resyncs, every frame
// must follow the first's version, rate and channels, and a frame cut
// short at the end is left out. The track takes the first frame's rate
// and channels.
func (f *aviFile) repacketise(n int) error {
	s := f.streams[n]
	m := s.mpeg
	var first mpa.Header
	var frames int64
	for at := int64(0); at+mpa.HeaderSize <= m.size; {
		b, err := m.bytes(f.src, at, mpa.HeaderSize)
		if err != nil {
			return err
		}
		h, err := mpa.Parse(b)
		if err != nil || (h.Layer == 3) != (s.track.Codec == MP3) || frames > 0 && !h.Compatible(first) {
			if at, err = m.nextSync(f.src, at+1); err != nil {
				return err
			}
			continue
		}
		size := int64(h.Size())
		if at+size > m.size {
			break
		}
		if frames == 0 {
			first = h
			s.track.SampleRate, s.track.Channels = h.SampleRate, h.Channels()
		}
		if len(f.packets) == aviMaxPackets {
			return fmt.Errorf("more than %d packets: %w", aviMaxPackets, ErrMalformed)
		}
		spans := m.spans(at, size)
		samples := int64(h.Samples())
		p := aviPacket{off: spans[0].off, size: size, stream: n, pts: s.mpegTime(frames*samples, first), dur: s.mpegTime((frames+1)*samples, first) - s.mpegTime(frames*samples, first), key: true}
		if len(spans) > 1 {
			p.spans = spans
		}
		f.packets = append(f.packets, p)
		frames++
		at += size
	}
	if frames > 0 {
		s.before = frames * int64(first.Samples())
		s.scale, s.rate = 1, uint32(first.SampleRate) //nolint:gosec // a rate of the MPEG tables
	}
	return nil
}

// mpegTime is samples of MPEG audio at h's rate as a duration.
func (s *aviStream) mpegTime(samples int64, h mpa.Header) time.Duration {
	return ticksToTime(samples, uint64(h.SampleRate)) //nolint:gosec // a rate of the MPEG tables
}
