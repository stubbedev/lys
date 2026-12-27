package demux

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"time"
)

const (
	flvMagic      = "FLV"
	flvHeaderSize = 9
	flvTagHeader  = 11
	// flvTagTrailer is the size after each tag of the tag before it.
	flvTagTrailer = 4
	// flvHead is the most of a tag read at once to learn what it holds.
	flvHead = 64

	flvAudioTag  = 8
	flvVideoTag  = 9
	flvScriptTag = 18
	flvTypeMask  = 0x1f
	flvEncrypted = 0x20
	flvReserved  = 0xc0

	// flvProbeTags is how many tags are read for the file's tracks,
	// whatever its header announces, and flvProbeTime how far past its
	// start they are read once it has both video and sound.
	flvProbeTags = 256
	flvProbeTime = 500 * time.Millisecond
	// flvTailTags is how many tags are looked at from the file's end for
	// the last with a time.
	flvTailTags = 64
	// flvInterleave is how far apart by time a file's tracks lie at most.
	flvInterleave = 10 * time.Second
)

// The frame types of a video tag.
const (
	flvKeyFrame       = 1
	flvGeneratedKey   = 4
	flvCommandFrame   = 5
	flvEnhancedVideo  = 0x80
	flvEnhancedAudio  = 9
	flvPacketsOfVideo = 6
	flvPacketsOfAudio = 5
	flvModEx          = 7
)

// The packet types of Enhanced RTMP, which AVC and AAC tags share the
// first three of.
const (
	flvSequenceStart = 0
	flvCodedFrames   = 1
	flvSequenceEnd   = 2
	flvCodedFramesX  = 3
)

// The multitrack types of Enhanced RTMP.
const (
	flvOneTrack   = 0
	flvManyCodecs = 2
)

// flvTag is one tag: where its header lies, what it is, how long its data
// is and its time.
type flvTag struct {
	off  int64
	typ  uint8
	size int64
	time time.Duration
}

func (t flvTag) data() int64 { return t.off + flvTagHeader }

func (t flvTag) end() int64 { return t.data() + t.size }

// next is where the tag after t starts.
func (t flvTag) next() int64 { return t.end() + flvTagTrailer }

// flvPart is what a tag holds for one track: the track's kind and
// multitrack ID, its codec, and a packet or a sequence header.
type flvPart struct {
	kind  Kind
	id    uint8
	codec flvCodec
	// config marks a sequence header, not a packet.
	config bool
	key    bool
	// sound is the first byte of an audio tag that is not enhanced, whose
	// low bits are the rate, size and channels of its samples.
	sound uint8
	// crop is what the VP6 tags give of the coded size that is not shown:
	// columns in its high bits, rows in its low ones.
	crop uint8
	off  int64
	size int64
	pts  time.Duration
}

// flvKey is where a tag a decoder can start at lies, and when it presents.
type flvKey struct {
	off int64
	pts time.Duration
}

// flvStream is one track of an FLV file.
type flvStream struct {
	track Track
	id    uint8
	codec flvCodec
	// config is the sequence header the track opened with.
	config []byte
	// known is set once the track has all its tags say of it.
	known   bool
	index   []flvKey
	indexed bool
}

// flvFile is a Flash Video file: tags of sound, video and script data in
// the order of their times, read as they come. Its tracks are those its
// first tags hold, not those its header announces. Times count from the
// first packet's, as a recording of a live stream starts at the stream's.
type flvFile struct {
	src     *source
	streams []*flvStream
	info    []Track
	// first is where the first tag lies.
	first  int64
	base   time.Duration
	dur    time.Duration
	script map[string]amfValue
	meta   metadata
	// listed are the keyframes the metadata places.
	listed []int64

	pos int64
	// tag is the tag read last, parts what it holds and part the next of
	// them.
	tag   flvTag
	parts []flvPart
	part  int
	// head is the bytes at headOff read outside the source's window.
	head    [flvHead]byte
	headOff int64
	headLen int
	sameBuf []byte

	// seeking is the track the last seek was for, -1 before any: its
	// packets start at the tag keyAt, the others' at the time floor.
	seeking int
	keyAt   int64
	floor   time.Duration
}

// isFLV reports whether a file's first 6 bytes start an FLV file.
func isFLV(head []byte) bool {
	const versions, highHeaderSize = 3, 5
	return len(head) > highHeaderSize && string(head[:versions]) == flvMagic && head[versions] < flvHeaderSize && head[highHeaderSize] == 0
}

func openFLV(src *source) (*flvFile, error) {
	h, err := src.view(0, flvHeaderSize)
	if err != nil {
		return nil, fmt.Errorf("FLV header: %w", err)
	}
	size := int64(binary.BigEndian.Uint32(h[5:]))
	if size < flvHeaderSize || size > src.size {
		return nil, fmt.Errorf("FLV header of %d bytes: %w", size, ErrMalformed)
	}
	f := &flvFile{src: src, first: size + flvTagTrailer, seeking: -1}
	if err := f.probe(); err != nil {
		return nil, err
	}
	if f.dur == 0 {
		if err := f.measure(); err != nil {
			return nil, err
		}
	}
	f.describe()
	f.info = make([]Track, len(f.streams))
	for i, s := range f.streams {
		s.track.Index = i
		f.info[i] = s.track
	}
	f.restart(f.first)
	return f, nil
}

// peek is the n bytes at off, at most flvHead, valid until the next read:
// from the source's window where they lie in it, else read alone, so that
// walking the tags does not read what they hold.
func (f *flvFile) peek(off int64, n int) ([]byte, error) {
	if off >= f.src.winOff && off+int64(n) <= f.src.winOff+int64(len(f.src.win)) {
		return f.src.view(off, n)
	}
	if off < f.headOff || off+int64(n) > f.headOff+int64(f.headLen) {
		if int64(n) > f.src.size-off {
			return nil, truncated(off, n, f.src.size)
		}
		f.headLen = 0
		size := int(min(flvHead, f.src.size-off))
		if err := f.src.fill(f.head[:size], off); err != nil {
			return nil, err
		}
		f.headOff, f.headLen = off, size
	}
	at := int(off - f.headOff)
	return f.head[at : at+n], nil
}

// tagAt is the tag at off. io.EOF ends the file: at its end, and at a tag
// it cuts short, as a recording that broke off leaves.
func (f *flvFile) tagAt(off int64) (flvTag, error) {
	if off+flvTagHeader > f.src.size {
		return flvTag{}, io.EOF
	}
	h, err := f.peek(off, flvTagHeader)
	if err != nil {
		return flvTag{}, err
	}
	t := flvTag{off: off, typ: h[0] & flvTypeMask, size: int64(uint24(h[1:]))}
	if h[0]&flvReserved != 0 || t.typ != flvAudioTag && t.typ != flvVideoTag && t.typ != flvScriptTag {
		return flvTag{}, fmt.Errorf("a tag of type %#02x at offset %d: %w", h[0], off, ErrMalformed)
	}
	if h[0]&flvEncrypted != 0 {
		return flvTag{}, fmt.Errorf("an encrypted tag at offset %d: %w", off, errors.ErrUnsupported)
	}
	// The time's top byte follows its low three, the whole signed.
	ms := int32(uint24(h[4:]) | uint32(h[7])<<24) //nolint:gosec // a signed time
	t.time = time.Duration(ms) * time.Millisecond
	if t.end() > f.src.size {
		return flvTag{}, io.EOF
	}
	return t, nil
}

func uint24(b []byte) uint32 { return uint32(b[0])<<16 | uint32(b[1])<<8 | uint32(b[2]) }

// flvCursor reads the headers inside a tag's data.
type flvCursor struct {
	f   *flvFile
	at  int64
	end int64
	err error
}

// take is the next n bytes, at most flvHead, valid until the next; nil
// past the tag's end, which err then says.
func (c *flvCursor) take(n int) []byte {
	if c.err != nil {
		return nil
	}
	if int64(n) > c.end-c.at {
		c.err = fmt.Errorf("a header past its tag's end at offset %d: %w", c.end, ErrMalformed)
		return nil
	}
	var b []byte
	b, c.err = c.f.peek(c.at, n)
	c.at += int64(n)
	return b
}

func (c *flvCursor) u8() uint8 {
	if b := c.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (c *flvCursor) u16() uint16 {
	if b := c.take(2); b != nil {
		return binary.BigEndian.Uint16(b)
	}
	return 0
}

func (c *flvCursor) u24() uint32 {
	if b := c.take(3); b != nil {
		return uint24(b)
	}
	return 0
}

func (c *flvCursor) fourCC() flvCodec {
	if b := c.take(4); b != nil {
		return flvCodec(binary.BigEndian.Uint32(b))
	}
	return 0
}

// composition is a composition time offset, signed milliseconds.
func (c *flvCursor) composition() time.Duration {
	return time.Duration(int32(c.u24()<<8)>>8) * time.Millisecond //nolint:gosec // a signed offset
}

// parse lists what t holds for each track in f.parts.
func (f *flvFile) parse(t flvTag) error {
	f.tag, f.parts, f.part = t, f.parts[:0], 0
	if t.size == 0 {
		return nil
	}
	c := flvCursor{f: f, at: t.data(), end: t.end()}
	switch t.typ {
	case flvAudioTag:
		f.parseAudio(&c)
	case flvVideoTag:
		f.parseVideo(&c)
	}
	if c.err != nil {
		f.parts = f.parts[:0]
		return fmt.Errorf("the tag at offset %d: %w", t.off, c.err)
	}
	return nil
}

// add lists the rest of c's tag as p's, whose kind, codec and marks are set.
func (f *flvFile) add(c *flvCursor, p flvPart) {
	p.off, p.size = c.at, c.end-c.at
	f.parts = append(f.parts, p)
}

// parseAudio reads an AUDIODATA tag (FLV File Format Specification E.4.2).
func (f *flvFile) parseAudio(c *flvCursor) {
	b := c.u8()
	p := flvPart{kind: Audio, codec: flvCodec(b >> 4), sound: b, key: true, pts: f.tag.time - f.base}
	switch p.codec {
	case flvEnhancedAudio:
		typ := f.parseEnhanced(c, p, b&0xf, flvPacketsOfAudio)
		f.keep(func(p *flvPart) bool {
			p.config = typ == flvSequenceStart
			return p.config || typ == flvCodedFrames
		})
		return
	case flvAAC:
		typ := c.u8()
		if typ > flvCodedFrames {
			c.err = fmt.Errorf("an AAC packet of type %d: %w", typ, ErrMalformed)
			return
		}
		p.config = typ == flvSequenceStart
	}
	f.add(c, p)
}

// parseVideo reads a VIDEODATA tag (FLV File Format Specification E.4.3).
func (f *flvFile) parseVideo(c *flvCursor) {
	b := c.u8()
	frame := b >> 4 & 7
	p := flvPart{kind: Video, codec: flvCodec(b&0xf) | flvVideoCodec, key: frame == flvKeyFrame || frame == flvGeneratedKey, pts: f.tag.time - f.base}
	if frame == flvCommandFrame {
		return
	}
	if b&flvEnhancedVideo != 0 {
		typ := f.parseEnhanced(c, p, b&0xf, flvPacketsOfVideo)
		f.keep(func(p *flvPart) bool {
			p.config = typ == flvSequenceStart
			if typ == flvCodedFrames && p.codec.composed() {
				h := flvCursor{f: f, at: p.off, end: p.off + p.size, err: c.err}
				p.pts += h.composition()
				p.off, p.size, c.err = h.at, h.end-h.at, h.err
			}
			return p.config || typ == flvCodedFrames || typ == flvCodedFramesX
		})
		return
	}
	if p.codec == flvAVC || p.codec == flvHEVC {
		typ := c.u8()
		p.pts += c.composition()
		if typ > flvSequenceEnd {
			c.err = fmt.Errorf("an AVC packet of type %d: %w", typ, ErrMalformed)
		}
		if typ == flvSequenceEnd || c.err != nil {
			return
		}
		p.config = typ == flvSequenceStart
	}
	if p.codec == flvVP6 || p.codec == flvVP6A {
		p.crop = c.u8()
	}
	f.add(c, p)
}

// keep drops the parts that fn does not want.
func (f *flvFile) keep(fn func(*flvPart) bool) {
	kept := f.parts[:0]
	for _, p := range f.parts {
		if fn(&p) {
			kept = append(kept, p)
		}
	}
	f.parts = kept
}

// parseEnhanced reads the header Enhanced RTMP puts after a tag's first
// byte, whose low bits are typ, and lists a part like p of each track it
// holds; multitrack is the packet type of a tag of several. It returns
// the packet type they share.
func (f *flvFile) parseEnhanced(c *flvCursor, p flvPart, typ, multitrack uint8) uint8 {
	const nanoseconds = 0
	for typ == flvModEx && c.err == nil {
		size := int64(c.u8()) + 1
		if size == 256 {
			size = int64(c.u16()) + 1
		}
		at := c.at
		var nanos uint32
		if size >= 3 {
			nanos = c.u24()
		}
		c.at = at + size
		b := c.u8()
		if b>>4 == nanoseconds {
			p.pts += time.Duration(nanos)
		}
		typ = b & 0xf
	}
	if typ != multitrack {
		p.codec = c.fourCC()
		f.add(c, p)
		return typ
	}
	b := c.u8()
	layout, typ := b>>4, b&0xf
	if layout != flvManyCodecs {
		p.codec = c.fourCC()
	}
	for c.at < c.end && c.err == nil {
		if layout == flvManyCodecs {
			p.codec = c.fourCC()
		}
		p.id = c.u8()
		if layout == flvOneTrack {
			f.add(c, p)
			break
		}
		size := int64(c.u24())
		if size > c.end-c.at {
			c.err = fmt.Errorf("a track of %d bytes past its tag's end at offset %d: %w", size, c.end, ErrMalformed)
			break
		}
		one := flvCursor{at: c.at, end: c.at + size}
		f.add(&one, p)
		c.at += size
	}
	return typ
}

// probe reads the first tags for the file's tracks, its script data and
// the time of its first packet.
func (f *flvFile) probe() error {
	base := time.Duration(math.MaxInt64)
	off := f.first
	for range flvProbeTags {
		t, err := f.tagAt(off)
		if errors.Is(err, io.EOF) || errors.Is(err, ErrMalformed) && base != math.MaxInt64 {
			break
		}
		if err != nil {
			return err
		}
		off = t.next()
		if t.typ == flvScriptTag {
			if err := f.readScript(t); err != nil {
				return err
			}
			continue
		}
		if err := f.parse(t); err != nil {
			return err
		}
		for i := range f.parts {
			p := &f.parts[i]
			if p.size == 0 {
				continue
			}
			n := f.stream(p)
			if n < 0 {
				n = len(f.streams)
				f.streams = append(f.streams, newFLVStream(p))
			}
			if !p.config {
				base = min(base, t.time)
			}
			if err := f.learn(f.streams[n], p); err != nil {
				return fmt.Errorf("the tag at offset %d: %w", t.off, err)
			}
		}
		if base != math.MaxInt64 && t.time-base >= flvProbeTime && f.complete() {
			break
		}
	}
	if len(f.streams) == 0 {
		return fmt.Errorf("an FLV file without video or sound in its first tags: %w", ErrMalformed)
	}
	if base != math.MaxInt64 {
		f.base = base
	}
	return nil
}

// complete reports that the file has both video and sound, and all their
// tags say of them.
func (f *flvFile) complete() bool {
	var video, sound bool
	for _, s := range f.streams {
		if !s.known {
			return false
		}
		video, sound = video || s.track.Kind == Video, sound || s.track.Kind == Audio
	}
	return video && sound
}

// stream is the track p is of, -1 for none.
func (f *flvFile) stream(p *flvPart) int {
	for i, s := range f.streams {
		if s.track.Kind == p.kind && s.id == p.id {
			return i
		}
	}
	return -1
}

// measure is the length of a file whose metadata gives none: up to its
// last tag with a time, found from the file's end or, where that does not
// end in a whole tag, by walking the tags.
func (f *flvFile) measure() error {
	end := f.src.size
	for range flvTailTags {
		t, ok := f.before(end)
		if !ok {
			break
		}
		if t.typ != flvScriptTag {
			f.dur = max(t.time-f.base, 0)
			return nil
		}
		end = t.off
	}
	last := f.base
	err := f.walk(f.first, func(t flvTag) (bool, error) {
		if t.typ != flvScriptTag {
			last = max(last, t.time)
		}
		return true, nil
	})
	f.dur = last - f.base
	if errors.Is(err, ErrMalformed) {
		return nil
	}
	return err
}

// before is the tag that ends at off, by the size after it; ok is false
// where that size leads to none.
func (f *flvFile) before(off int64) (flvTag, bool) {
	if off-flvTagTrailer < f.first {
		return flvTag{}, false
	}
	b, err := f.peek(off-flvTagTrailer, flvTagTrailer)
	if err != nil {
		return flvTag{}, false
	}
	at := off - flvTagTrailer - int64(binary.BigEndian.Uint32(b))
	if at < f.first {
		return flvTag{}, false
	}
	t, err := f.tagAt(at)
	return t, err == nil && t.next() == off
}

// walk calls fn with each tag from off on until it returns false.
func (f *flvFile) walk(off int64, fn func(flvTag) (more bool, err error)) error {
	for {
		t, err := f.tagAt(off)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		more, err := fn(t)
		if err != nil || !more {
			return err
		}
		off = t.next()
	}
}

func (f *flvFile) tracks() []Track { return f.info }

func (f *flvFile) duration() time.Duration { return f.dur }

func (f *flvFile) metadata() *metadata { return &f.meta }

// restart makes the tag at off the next read.
func (f *flvFile) restart(off int64) {
	f.pos, f.parts, f.part = off, f.parts[:0], 0
}

func (f *flvFile) next(selected []bool, buf []byte) (Packet, error) {
	for {
		for f.part < len(f.parts) {
			p := &f.parts[f.part]
			f.part++
			n := f.stream(p)
			if n < 0 || !selected[n] || p.size == 0 {
				continue
			}
			if err := f.sameCoding(f.streams[n], p); err != nil {
				return Packet{}, err
			}
			if p.config || !f.wanted(n, p) {
				continue
			}
			data, err := f.src.appendAt(buf, p.off, p.size)
			if err != nil {
				return Packet{}, err
			}
			return Packet{Track: n, PTS: p.pts, Key: p.key, Data: data}, nil
		}
		t, err := f.tagAt(f.pos)
		if err != nil {
			return Packet{}, err
		}
		if err := f.parse(t); err != nil {
			return Packet{}, err
		}
		f.pos = t.next()
	}
}

// sameCoding fails for a part of s that is not coded as the track says: a
// tag of another codec, or a sequence header that is not the track's.
func (f *flvFile) sameCoding(s *flvStream, p *flvPart) error {
	if p.codec != s.codec {
		return fmt.Errorf("the track turns from %s to %s at offset %d: %w", s.track.CodecName, p.codec.name(), f.tag.off, errors.ErrUnsupported)
	}
	// FLAC frames carry their own layout, and a writer that finishes the
	// STREAMINFO sends it again at the end.
	if !p.config || s.track.Codec == FLAC {
		return nil
	}
	var err error
	if f.sameBuf, err = f.src.appendAt(f.sameBuf[:0], p.off, p.size); err != nil {
		return err
	}
	if !bytes.Equal(f.sameBuf, s.config) {
		return fmt.Errorf("the configuration of the %s track changes at offset %d: %w", s.track.CodecName, f.tag.off, errors.ErrUnsupported)
	}
	return nil
}

// wanted drops what a seek skips: the seek track's packets before its
// keyframe, the other tracks' presented before that keyframe less their
// pre-roll.
func (f *flvFile) wanted(stream int, p *flvPart) bool {
	switch f.seeking {
	case -1:
		return true
	case stream:
		return f.tag.off >= f.keyAt
	}
	return p.pts >= f.floor-f.streams[stream].track.SeekPreRoll
}

func (f *flvFile) seek(track int, at time.Duration, selected []bool) error {
	key, err := f.keyframe(track, at)
	if err != nil {
		return err
	}
	start := key.off
	for i, s := range f.streams {
		if selected[i] && i != track {
			start = min(start, f.rewind(s, key))
		}
	}
	f.seeking, f.keyAt, f.floor = track, key.off, key.pts
	f.restart(start)
	return nil
}

// rewind is where to read from for the packets of s that present with key,
// or its pre-roll before, going back by the sizes after the tags: to an
// earlier one of its kind, or past flvInterleave of tags without.
func (f *flvFile) rewind(s *flvStream, key flvKey) int64 {
	kind := uint8(flvAudioTag)
	if s.track.Kind == Video {
		kind = flvVideoTag
	}
	from, off := key.pts-s.track.SeekPreRoll, key.off
	for {
		t, ok := f.before(off)
		at := t.time - f.base
		if !ok || at < from && t.typ == kind || at < from-flvInterleave {
			return off
		}
		off = t.off
	}
}

// keyframe is the track's last keyframe presented at or before at, else
// its first: from the keyframes the metadata lists where they are the
// file's, else from an index of every tag, built the first time.
func (f *flvFile) keyframe(track int, at time.Duration) (flvKey, error) {
	s := f.streams[track]
	if s.track.Kind == Video && len(f.listed) > 0 && !s.indexed {
		if key, ok := f.listedKeyframe(track, at); ok {
			return key, nil
		}
	}
	if !s.indexed {
		err := f.walk(f.first, func(t flvTag) (bool, error) {
			key, ok, err := f.keyOf(t, track)
			if ok {
				s.index = append(s.index, key)
			}
			return true, err
		})
		if err != nil && !errors.Is(err, ErrMalformed) {
			return flvKey{}, fmt.Errorf("scan the tags for keyframes: %w", err)
		}
		s.indexed = true
	}
	if len(s.index) == 0 {
		return flvKey{}, fmt.Errorf("track %d has no keyframe: %w", track, io.EOF)
	}
	return s.index[max(sort.Search(len(s.index), func(i int) bool { return s.index[i].pts > at })-1, 0)], nil
}

// keyOf is the keyframe of track that t holds, ok false for none.
func (f *flvFile) keyOf(t flvTag, track int) (key flvKey, ok bool, err error) {
	if (t.typ == flvVideoTag) != (f.streams[track].track.Kind == Video) || t.typ == flvScriptTag {
		return flvKey{}, false, nil
	}
	if err := f.parse(t); err != nil {
		return flvKey{}, false, err
	}
	for i := range f.parts {
		if p := &f.parts[i]; p.key && !p.config && p.size > 0 && f.stream(p) == track {
			return flvKey{off: t.off, pts: p.pts}, true, nil
		}
	}
	return flvKey{}, false, nil
}

// listedKeyframe bisects the keyframes the metadata lists by the times of
// the tags they lead to, and walks on from the one it finds for a later
// the list leaves out; ok is false where the list leads to no keyframe.
func (f *flvFile) listedKeyframe(track int, at time.Duration) (flvKey, bool) {
	broken := false
	n := sort.Search(len(f.listed), func(i int) bool {
		key, err := f.keyFrom(f.listed[i], track)
		broken = broken || err != nil
		return err != nil || key.pts > at
	})
	if broken {
		return flvKey{}, false
	}
	from := f.first
	if n > 0 {
		from = f.listed[n-1]
	}
	key, err := f.keyFrom(from, track)
	if err != nil {
		return flvKey{}, false
	}
	err = f.walk(key.off, func(t flvTag) (bool, error) {
		later, ok, err := f.keyOf(t, track)
		if ok && later.pts <= at {
			key = later
		}
		return t.time-f.base <= at, err
	})
	return key, err == nil
}

// keyFrom is the first keyframe of track at or after off, which follows it
// within the tags a sequence header and script data take.
func (f *flvFile) keyFrom(off int64, track int) (flvKey, error) {
	var key flvKey
	found, left := false, flvTailTags
	err := f.walk(off, func(t flvTag) (bool, error) {
		var err error
		key, found, err = f.keyOf(t, track)
		left--
		return !found && left > 0, err
	})
	if err == nil && !found {
		err = fmt.Errorf("no keyframe at offset %d: %w", off, ErrMalformed)
	}
	return key, err
}
