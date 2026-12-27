package demux

import (
	"bytes"
	"fmt"
	"io"
	"slices"
)

const (
	// psPack1Size is an MPEG-1 pack header, psPack2Size an MPEG-2 one up
	// to its stuffing.
	psPack1Size = 12
	psPack2Size = 14
	// psConfirm is how many packets in a row make a file a program
	// stream, psScanBytes how much one step searches for the next.
	psConfirm   = 3
	psScanBytes = 1 << 20
	// psScanPadding is the longest run of zeros between two packets.
	psScanPadding = 4 << 10

	// The substreams of private stream 1 on a DVD-Video disc, by the
	// first byte of a packet's payload, and those HD DVD adds.
	dvdSubpictures = 0x20
	dvdSubpicEnd   = 0x3f
	dvdAC3         = 0x80
	dvdDTS         = 0x88
	dvdLPCMFirst   = 0xa0
	dvdTrueHD      = 0xb0
	dvdEAC3        = 0xc0
	dvdEnd         = 0xd0
	// dvdHeader is what follows the substream's number of AC-3 and DTS:
	// the count of frames and where the first starts; LPCM has the
	// emphasis, the layout and the dynamic range after it.
	dvdHeader     = 4
	dvdLPCMHeader = 7
)

// psNext is the length of the pack header or packet at off; ok is false
// where none starts. One cut short by the file's end counts.
func psNext(src *source, off int64) (size int64, ok bool) {
	b, err := src.upTo(off, psPack2Size)
	if err != nil || len(b) < 4 || !startCode(b) {
		return 0, false
	}
	switch id := b[3]; {
	case id == psEndCode:
		return 4, true
	case id == psPack:
		if len(b) >= psPack2Size && b[4]>>6 == 1 && b[4]&4 != 0 && b[6]&4 != 0 && b[8]&4 != 0 {
			return psPack2Size + int64(b[13]&7), true
		}
		if len(b) >= psPack1Size && b[4]>>4 == 2 && b[4]&1 != 0 && b[6]&1 != 0 && b[8]&1 != 0 {
			return psPack1Size, true
		}
		return 0, false
	case id > psPack && len(b) >= pesStartSize:
		return pesStartSize + (int64(b[4])<<8 | int64(b[5])), true
	}
	return 0, false
}

// psPadded is where the zeros from off on, which fill up a sector, end:
// two before a one start the next start code.
func psPadded(src *source, off int64) int64 {
	b, err := src.upTo(off, psScanPadding)
	if err != nil {
		return off
	}
	n := len(b) - len(bytes.TrimLeft(b, "\x00"))
	if n < len(b) {
		n = max(n-2, 0)
	}
	return off + int64(n)
}

// psChain reports whether n packets follow each other from off on, or as
// many as the file holds.
func psChain(src *source, off int64, n int) bool {
	for i := range n {
		if i > 0 {
			off = psPadded(src, off)
		}
		if i > 0 && off >= src.size {
			return true
		}
		size, ok := psNext(src, off)
		if !ok {
			return false
		}
		off += size
	}
	return true
}

// isPS reports an MPEG-1 system stream or MPEG-2 program stream, or an
// MPEG-1 or MPEG-2 video stream on its own.
func isPS(src *source) bool { return psChain(src, 0, psConfirm) || isVideoStream(src) }

// isVideoStream reports a file that starts with a sequence header and
// goes on with what may follow one.
func isVideoStream(src *source) bool {
	const sequenceSize, matrices = 12, 2 * 64
	b, err := src.upTo(0, sequenceSize+matrices+4)
	if err != nil || !startCode(b) {
		return false
	}
	if _, ok := parseMPEG2Sequence(b[startCodeSize:]); !ok {
		return false
	}
	next := nextStartCode(b, startCodeSize)
	if next < sequenceSize || next+startCodeSize >= len(b) {
		return false
	}
	switch b[next+startCodeSize] {
	case mpeg2Extension, mpeg2UserData, mpeg2GOP, mpeg2Picture:
		return true
	}
	return false
}

// psFile is an MPEG-1 system stream (ISO/IEC 11172-1) or an MPEG-2
// program stream (13818-1), or a bare video stream.
type psFile struct {
	program
}

func openPS(src *source) (*psFile, error) {
	f := &psFile{}
	f.size = src.size
	if isVideoStream(src) {
		v, err := newVideoStream(src)
		if err != nil {
			return nil, err
		}
		f.mux, f.streams, f.listed = v, []*elementary{v.stream}, true
	} else {
		f.mux = &psStream{src: src, file: &f.program, growing: true, ids: map[uint16]*elementary{}}
	}
	if err := f.probe(); err != nil {
		return nil, err
	}
	if m, ok := f.mux.(*psStream); ok {
		m.growing = false
	}
	return f, nil
}

// psStream reads the packets of a program stream.
type psStream struct {
	src  *source
	file *program
	pos  int64
	// synced is set while packets follow each other.
	synced bool
	// growing is set while the streams found become the file's.
	growing bool
	// ids are the streams by stream_id, with the substream's number in
	// the upper byte for private stream 1; nil for one passed over.
	ids map[uint16]*elementary
	// types are the stream types the program stream map gives.
	types [256]byte
}

func (s *psStream) position() int64 { return s.pos }

func (s *psStream) seekTo(off int64) { s.pos, s.synced = max(off, 0), false }

func (s *psStream) step(c *chunk) error {
	*c = chunk{}
	if s.synced {
		s.pos = psPadded(s.src, s.pos)
	}
	if s.pos+4 > s.src.size {
		return io.EOF
	}
	size, ok := psNext(s.src, s.pos)
	if !ok || !s.synced && !psChain(s.src, s.pos, psConfirm) {
		return s.resync()
	}
	s.synced = true
	off := s.pos
	id, err := s.src.view(off+3, 1)
	if err != nil {
		return err
	}
	code := id[0]
	if code != psStreamMap && code != psPrivate1 && code != psExtended && (code < psAudioFirst || code > psVideoLast) {
		s.pos += size
		return nil
	}
	if size == pesStartSize {
		// A packet of unknown length ends where the next starts.
		s.pos += size
		s.synced = false
		return nil
	}
	b, err := s.src.upTo(off, int(min(size, windowSize)))
	if err != nil {
		return err
	}
	s.pos += size
	if code == psStreamMap {
		s.streamMap(b)
		return nil
	}
	h, need := parsePES(b)
	if need != 0 {
		return nil
	}
	// What of a packet of the greatest length lies past the window is
	// not worth a second read: none is that long but by corruption.
	b = b[h.size:]
	c.start, c.mark = true, mark{off: off, pts: h.pts, dts: h.dts}
	if code == psPrivate1 {
		s.private(b, c)
		return nil
	}
	c.stream, c.data = s.stream(uint16(code), func() *elementary { return s.newStream(code) }), b
	return nil
}

// resync goes to the next place packets follow each other, psScanBytes
// at a time. Zeros before it are padding; anything else is a loss.
func (s *psStream) resync() error {
	lost := false
	for end := s.pos + psScanBytes; s.pos < end; {
		b, err := s.src.upTo(s.pos, windowSize)
		if err != nil {
			return io.EOF
		}
		i := nextStartCode(b, 0)
		skipped := len(b) - startCodeSize + 1
		if i >= 0 {
			skipped = i
		}
		lost = lost || len(bytes.TrimLeft(b[:max(skipped, 0)], "\x00")) > 0
		if i < 0 {
			if skipped <= 0 {
				s.pos = s.src.size
				break
			}
			s.pos += int64(skipped)
			continue
		}
		s.pos += int64(i)
		if psChain(s.src, s.pos, psConfirm) {
			s.synced = true
			break
		}
		lost = true
		s.pos++
	}
	if lost {
		for _, e := range s.file.streams {
			e.interrupt()
		}
	}
	return nil
}

// streamMap reads a program stream map (2.5.4): the types of the
// streams.
func (s *psStream) streamMap(b []byte) {
	const fixed = 10
	if len(b) < fixed {
		return
	}
	info := int(b[8])<<8 | int(b[9])
	if len(b) < fixed+info+2 {
		return
	}
	b = b[fixed+info:]
	n := int(b[0])<<8 | int(b[1])
	b = b[2:]
	b = b[:min(n, len(b))]
	for len(b) >= 4 {
		s.types[b[1]] = b[0]
		n := 4 + (int(b[2])<<8 | int(b[3]))
		if n > len(b) {
			return
		}
		b = b[n:]
	}
}

// stream is the stream of key, which create makes if it is new.
func (s *psStream) stream(key uint16, create func() *elementary) *elementary {
	e, ok := s.ids[key]
	if !ok && s.growing {
		if e = create(); e != nil {
			s.file.streams = append(s.file.streams, e)
		}
		s.ids[key] = e
	}
	return e
}

// newStream is a stream by its stream_id: of the type the map gives,
// else of what its bytes say.
func (s *psStream) newStream(id byte) *elementary {
	name := fmt.Sprintf("program stream 0x%02x", id)
	if kind := s.types[id]; kind != 0 {
		if e := newElementary(kind, nil, false); e.track.Kind != Other {
			if e.track.Codec != Unknown {
				e.track.CodecName = name
			}
			return e
		}
	}
	switch {
	case id == psExtended:
		return listedStream(Track{Kind: Video, Codec: VC1, CodecName: name}, newStartCodes(&vc1Syntax{}))
	case id >= psVideoFirst:
		return &elementary{track: Track{Kind: Video, CodecName: name}, sniff: sniffVideo}
	}
	return &elementary{track: Track{Kind: Audio, CodecName: name}, sniff: sniffSound}
}

// sniffSound is the framer of the sound stream b is of, nil while
// nothing in it tells: MPEG audio or AAC, by the first frame a second
// follows.
func sniffSound(b []byte) framer {
	for at := range b {
		if b[at] != 0xff {
			continue
		}
		for _, s := range [...]soundSyntax{mpaSyntax{}, adtsSyntax{}} {
			f, ok := parseSound(s, b[at:])
			if !ok || at+f.size > len(b) {
				continue
			}
			if g, ok := parseSound(s, b[at+f.size:]); ok && g.kind == f.kind {
				return &soundFrames{syntax: s}
			}
		}
	}
	return nil
}

func parseSound(s soundSyntax, b []byte) (soundFrame, bool) {
	if len(b) < s.headerSize() {
		return soundFrame{}, false
	}
	return s.parse(b)
}

// private takes the payload of a packet of private stream 1: that of a
// DVD's substream, by its number, or AC-3 on its own.
func (s *psStream) private(b []byte, c *chunk) {
	if len(b) < 2 {
		return
	}
	if b[0] == ac3Sync>>8 && b[1] == ac3Sync&0xff || s.types[psPrivate1] != 0 && s.ids[psPrivate1] != nil {
		c.stream = s.stream(psPrivate1, func() *elementary {
			return newElementary(max(s.types[psPrivate1], streamAC3), nil, false)
		})
		c.data = b
		return
	}
	sub := b[0]
	if sub >= dvdSubpictures && sub <= dvdSubpicEnd || sub < dvdAC3 || sub >= dvdEnd || len(b) < dvdHeader {
		return
	}
	first := max(int(b[2])<<8|int(b[3])-1, 0)
	head := dvdHeader
	lpcm := sub >= dvdLPCMFirst && sub < dvdTrueHD
	if lpcm {
		head = dvdLPCMHeader
		first = max(first-(dvdLPCMHeader-dvdHeader), 0)
		if len(b) < dvdLPCMHeader {
			return
		}
	}
	c.stream = s.stream(psPrivate1|uint16(sub)<<8, func() *elementary {
		name := fmt.Sprintf("DVD substream 0x%02x", sub)
		other := func(name string) *elementary {
			e := listedStream(Track{Kind: Audio, CodecName: name}, opaque{})
			e.whole = true
			return e
		}
		switch {
		case lpcm:
			l, ok := parseDVDLPCM(b[dvdHeader:])
			if !ok {
				return other("DVD LPCM of a reserved sample size")
			}
			e := listedStream(Track{Kind: Audio, Codec: PCM, CodecName: name}, l)
			e.grain = l.group()
			return e
		case sub >= dvdEAC3:
			return listedStream(Track{Kind: Audio, Codec: EAC3, CodecName: name}, &soundFrames{syntax: ac3Syntax{enhanced: true}})
		case sub >= dvdTrueHD:
			return other("TrueHD")
		case sub >= dvdDTS && sub < dvdDTS+8:
			return other("DTS")
		case sub < dvdDTS:
			return listedStream(Track{Kind: Audio, Codec: AC3, CodecName: name}, &soundFrames{syntax: ac3Syntax{}})
		}
		return nil
	})
	c.data = b[head:]
	if lpcm {
		c.first = first
	}
}

// videoStream is a bare MPEG-1 or MPEG-2 video stream, read as if each
// run of pictures from a keyframe to the next were a packet stamped with
// the time the frames before it take.
type videoStream struct {
	src    *source
	stream *elementary
	pos    int64
	// keys are where the runs start, their pts the keyframe's.
	keys []mark
}

// newVideoStream reads the file through for its keyframes and times.
func newVideoStream(src *source) (*videoStream, error) {
	v := &videoStream{src: src, stream: listedStream(Track{Kind: Video, Codec: MPEG2}, newStartCodes(&mpeg2Syntax{}))}
	e := &elementary{framer: newStartCodes(&mpeg2Syntax{}), open: true, clock: unitClock{set: true}}
	var none timeline
	for off := int64(0); ; {
		n := min(windowSize, src.size-off)
		if n > 0 {
			b, err := src.view(off, int(n))
			if err != nil {
				return nil, err
			}
			e.push(&chunk{data: b})
			if !e.open {
				return nil, fmt.Errorf("a picture of more than %d bytes at offset %d: %w", maxAccessUnit, off, ErrMalformed)
			}
			off += n
		}
		for {
			u, ok := e.next(&none, n <= 0)
			if !ok {
				break
			}
			if u.key {
				v.keys = append(v.keys, mark{off: e.base + int64(e.head-u.end+u.start), pts: timeToStamp(u.pts) & (stampRange - 1), dts: noStamp})
			}
		}
		if n <= 0 {
			break
		}
	}
	if len(v.keys) == 0 {
		return nil, fmt.Errorf("a video stream without a keyframe: %w", ErrMalformed)
	}
	return v, nil
}

func (v *videoStream) position() int64 { return v.pos }

func (v *videoStream) seekTo(off int64) {
	i, _ := slices.BinarySearchFunc(v.keys, off, func(k mark, off int64) int {
		if k.off < off {
			return -1
		}
		return 1
	})
	v.pos = v.src.size
	if i < len(v.keys) {
		v.pos = v.keys[i].off
	}
}

func (v *videoStream) step(c *chunk) error {
	*c = chunk{}
	if v.pos >= v.src.size {
		return io.EOF
	}
	i, starts := slices.BinarySearchFunc(v.keys, v.pos, func(k mark, off int64) int {
		switch {
		case k.off < off:
			return -1
		case k.off > off:
			return 1
		}
		return 0
	})
	end := v.src.size
	if starts {
		c.start, c.mark = true, v.keys[i]
		i++
	}
	if i < len(v.keys) {
		end = v.keys[i].off
	}
	b, err := v.src.view(v.pos, int(min(end-v.pos, windowSize)))
	if err != nil {
		return err
	}
	v.pos += int64(len(b))
	c.stream, c.data = v.stream, b
	return nil
}
