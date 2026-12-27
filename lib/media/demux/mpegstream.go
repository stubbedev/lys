package demux

import (
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/media/internal/mpa"
	"github.com/stubbedev/lys/lib/media/internal/msb"
	"github.com/stubbedev/lys/lib/media/lpcm"
)

const (
	// mpegClock is the rate of a PES packet's timestamps, stampRange
	// where their 33 bits wrap and noStamp one that is not there.
	mpegClock  = 90000
	stampRange = 1 << 33
	noStamp    = -1
	// maxAccessUnit bounds what a stream buffers in search of one.
	maxAccessUnit = 32 << 20
	// probeBytes is how much of a file's head is read for every track's
	// parameters, probeLimit how much for the first's, and probeStreams
	// how much for the streams of a multiplex that does not list them.
	probeBytes   = 8 << 20
	probeLimit   = 64 << 20
	probeStreams = 2 << 20
	// probePictures is how many pictures after the first keyframe are
	// looked at for the earliest presented.
	probePictures = 16
	// seekSpan is how close a seek bisects before it reads the stream.
	seekSpan = 256 << 10
	// tailBytes is how much of a file's end is read first for the last
	// timestamps, tailLimit the most.
	tailBytes = 1 << 20
	tailLimit = 16 << 20
)

// wrapped is a difference of two timestamps, the shorter way round.
func wrapped(d int64) int64 {
	d &= stampRange - 1
	if d >= stampRange/2 {
		d -= stampRange
	}
	return d
}

// stampTime is ticks of mpegClock as a duration.
func stampTime(ticks int64) time.Duration { return ticksToTime(ticks, mpegClock) }

// pesHeader is a PES packet's header: its stream_id, its length and the
// payload's, -1 where the packet does not say, and its timestamps.
type pesHeader struct {
	id       byte
	size     int
	body     int
	pts, dts int64
}

const (
	pesStartSize = 6
	// pesFixedSize is an MPEG-2 PES header up to its optional fields.
	pesFixedSize = 9
	// pes1MaxSize is the longest MPEG-1 PES header: stuffing, the buffer
	// size and two timestamps.
	pes1MaxSize = pesStartSize + 16 + 2 + 10
)

// The stream_id values (ISO/IEC 13818-1, Table 2-22) with a meaning of
// their own.
const (
	psEndCode         = 0xb9
	psPack            = 0xba
	psSystemHeader    = 0xbb
	psStreamMap       = 0xbc
	psPrivate1        = 0xbd
	psPadding         = 0xbe
	psPrivate2        = 0xbf
	psAudioFirst      = 0xc0
	psAudioLast       = 0xdf
	psVideoFirst      = 0xe0
	psVideoLast       = 0xef
	psECM             = 0xf0
	psEMM             = 0xf1
	psDSMCC           = 0xf2
	psH2221E          = 0xf8
	psExtended        = 0xfd
	psStreamDirectory = 0xff
)

// startCode reports a start code prefix at b's start.
func startCode(b []byte) bool { return len(b) >= 3 && b[0] == 0 && b[1] == 0 && b[2] == 1 }

// parsePES reads the PES packet header at b's start. need is zero when
// it is whole, more than len(b) when that many bytes are needed, and
// negative when none starts there.
func parsePES(b []byte) (h pesHeader, need int) {
	if len(b) < pesStartSize {
		return h, pesStartSize
	}
	if !startCode(b) || b[3] < psStreamMap {
		return h, -1
	}
	length := int(b[4])<<8 | int(b[5])
	h = pesHeader{id: b[3], size: pesStartSize, pts: noStamp, dts: noStamp}
	switch h.id {
	case psStreamMap, psPadding, psPrivate2, psECM, psEMM, psDSMCC, psH2221E, psStreamDirectory:
		h.body = length
		return h, 0
	}
	end := pesStartSize + length
	if length == 0 {
		end = math.MaxInt
	}
	if len(b) < min(pesFixedSize, end) {
		return h, min(pesFixedSize, end)
	}
	if end >= pesFixedSize && b[6]&0xc0 == 0x80 {
		h.size = pesFixedSize + int(b[8])
		if h.size > end {
			return h, -1
		}
		if len(b) < h.size {
			return h, h.size
		}
		h.pts, h.dts = pesStamps(b[7]>>6, b[pesFixedSize:h.size])
	} else {
		if len(b) < min(pes1MaxSize, end) {
			return h, min(pes1MaxSize, end)
		}
		n := pes1Header(b[pesStartSize:min(len(b), end)], &h)
		if n < 0 {
			return h, -1
		}
		h.size += n
	}
	h.body = -1
	if length > 0 {
		h.body = end - h.size
	}
	return h, 0
}

// pes1Header reads the rest of an MPEG-1 packet's header (ISO/IEC
// 11172-1, 2.4.3.3) and returns its length, negative for none.
func pes1Header(b []byte, h *pesHeader) int {
	i := 0
	for i < len(b) && i < 16 && b[i] == 0xff {
		i++
	}
	if i+2 <= len(b) && b[i]>>6 == 1 {
		i += 2
	}
	if i >= len(b) {
		return -1
	}
	kind, size := b[i]>>4, 0
	switch {
	case kind == 2:
		size = 5
	case kind == 3:
		size = 10
	case b[i] == 0x0f:
		return i + 1
	default:
		return -1
	}
	if i+size > len(b) {
		return -1
	}
	h.pts, h.dts = pesStamps(kind, b[i:])
	return i + size
}

// pesStamps reads the timestamps flags (PTS_DTS_flags) says are there.
func pesStamps(flags byte, b []byte) (pts, dts int64) {
	pts, dts = noStamp, noStamp
	if flags&2 != 0 && len(b) >= 5 {
		pts = pesStamp(b)
	}
	if flags&3 == 3 && len(b) >= 10 && pts != noStamp {
		dts = pesStamp(b[5:])
	}
	return pts, dts
}

// pesStamp is the timestamp of the five bytes at b's start, noStamp
// where a marker bit is missing.
func pesStamp(b []byte) int64 {
	if b[0]&b[2]&b[4]&1 == 0 {
		return noStamp
	}
	return int64(b[0]>>1&7)<<30 | int64(b[1])<<22 | int64(b[2]>>1)<<15 | int64(b[3])<<7 | int64(b[4]>>1)
}

// mark is a PES packet's start: where its payload is in the elementary
// stream and the packet in the file, and its timestamps.
type mark struct {
	pos, off int64
	pts, dts int64
}

// decode is the timestamp that does not go back in the stream.
func (m mark) decode() int64 {
	if m.dts != noStamp {
		return m.dts
	}
	return m.pts
}

// accessUnit is one access unit in the bytes a framer was given.
type accessUnit struct {
	start, end int
	// stamp is the byte whose PES packet's timestamps are the unit's.
	stamp int
	// second is where the second field of its picture starts, zero
	// without one: the timestamps up to there are none of a later unit's.
	second int
	key    bool
	// duration is how long it presents, zero where the stream does not
	// say.
	duration time.Duration
	order    pictureOrder
}

// pictureOrder is a picture's place in display order. The zero value is
// a unit that presents after the one before it.
type pictureOrder struct {
	// span is how many positions a picture takes, zero in decode order,
	// and modulo where the positions wrap.
	position, span, modulo int
	// restart is set where the positions start again from zero.
	restart bool
	// disposable is set for a picture no other's position counts from.
	disposable bool
}

// near is the position closest to base that wraps to o's.
func (o pictureOrder) near(base int) int {
	if o.modulo == 0 {
		return o.position
	}
	d := (o.position - base) % o.modulo
	if d < 0 {
		d += o.modulo
	}
	if d > o.modulo/2 {
		d -= o.modulo
	}
	return base + d
}

// framer finds an elementary stream's access units.
type framer interface {
	// frame is the first access unit of b, which starts where the last
	// one ended; last says that nothing follows b. Without one, the
	// bytes before the unit's start are not needed again.
	frame(b []byte, last bool) (accessUnit, bool)
	// describe fills in what the units framed so far say of the track,
	// and reports whether that is all a decoder needs.
	describe(t *Track) bool
	// render appends the packet of unit, the bytes of an access unit.
	render(dst, unit []byte) []byte
	// reset forgets the unit begun; parameters stay.
	reset()
}

// elementary is one stream of a multiplex: the payload read and not yet
// framed, with the marks of its PES packets, and its clock.
type elementary struct {
	track Track
	// kind and codec are what the multiplex lists the stream as.
	kind   Kind
	codec  Codec
	framer framer
	// sniff finds the framer of a stream the multiplex does not name,
	// nil while the bytes do not tell.
	sniff func(b []byte) framer
	// whole is set where each PES packet's payload is a unit, grain,
	// where nonzero, the bytes a unit is a multiple of.
	whole     bool
	grain     int
	described bool

	buf   []byte
	head  int
	base  int64
	marks []mark
	// open is set once a PES packet started since the last loss.
	open bool

	clock unitClock
	// decode is the last decoding timestamp in ticks since the file's
	// start, step what the one before it was less, both meaningless
	// unless timed. suspect is the offset of the join decode was
	// learned with.
	decode, step int64
	timed        bool
	suspect      int64

	// from is the time packets are handed out from, a video's from its
	// first keyframe on, which keyed says has come. pictures counts the
	// ones since, while probing.
	from     time.Duration
	keyed    bool
	pictures int
}

// unitClock times access units by the ones with timestamps.
type unitClock struct {
	set bool
	// next is when a unit after the last starts.
	next time.Duration
	// at is when the last picture, at position, presents; base is the
	// position of the last one that others may refer to, which positions
	// wrap around, and top the highest taken since they restarted.
	at                  time.Duration
	position, base, top int
	// total is how long the last count pictures present.
	total time.Duration
	count int
}

// time is when u presents: at stamp where stamped, else as far from the
// last one stamped as their display order says. ok is false before the
// first timestamp.
func (c *unitClock) time(u *accessUnit, stamp time.Duration, stamped bool) (t time.Duration, ok bool) {
	if !c.set && !stamped {
		return 0, false
	}
	t = c.next
	if stamped {
		t = stamp
	}
	if u.duration > 0 {
		if c.count == 64 {
			c.total, c.count = c.total/2, c.count/2
		}
		c.total, c.count = c.total+u.duration, c.count+1
	}
	if o := u.order; o.span > 0 && c.count > 0 {
		period := c.total / time.Duration(c.count*o.span)
		if o.restart {
			c.at = c.at + time.Duration(c.top-c.position)*period
			c.position, c.base, c.top = 0, 0, 0
		}
		position := o.near(c.base)
		if !stamped {
			t = c.at + time.Duration(position-c.position)*period
		}
		c.at, c.position = t, position
		if !o.disposable {
			c.base = position
		}
		c.top = max(c.top, position+o.span)
	}
	c.next, c.set = t+u.duration, true
	return t, true
}

// push takes a piece of the stream's payload.
func (e *elementary) push(c *chunk) {
	data := c.data
	if c.start {
		if !e.open {
			data = data[min(c.first, len(data)):]
			c.first = 0
		}
		e.open = true
		c.mark.pos = e.base + int64(len(e.buf)+c.first)
		e.marks = append(e.marks, c.mark)
	}
	if !e.open {
		return
	}
	if len(e.buf)-e.head+len(data) > maxAccessUnit {
		e.interrupt()
		return
	}
	if e.head > len(e.buf)/2 {
		n := copy(e.buf, e.buf[e.head:])
		e.base += int64(e.head)
		e.buf, e.head = e.buf[:n], 0
	}
	e.buf = append(e.buf, data...)
}

// interrupt drops the unit the stream lost bytes of; it goes on at the
// next PES packet.
func (e *elementary) interrupt() {
	e.base += int64(len(e.buf))
	e.buf, e.head, e.marks = e.buf[:0], 0, e.marks[:0]
	e.open, e.clock.set = false, false
	if e.framer != nil {
		e.framer.reset()
	}
}

// reset is interrupt at a place the stream was not read up to, packets
// handed out from from on.
func (e *elementary) reset(from time.Duration) {
	e.interrupt()
	e.clock = unitClock{}
	e.timed, e.keyed, e.from, e.pictures = false, false, from, 0
}

// timedUnit is an access unit with its time, where the PES packet it
// starts in lies in the file, and its bytes in the stream's buffer.
type timedUnit struct {
	accessUnit
	pts  time.Duration
	off  int64
	data []byte
}

// next is the stream's next access unit; those before the first
// timestamp are passed over. last says that nothing follows.
func (e *elementary) next(line *timeline, last bool) (timedUnit, bool) {
	for {
		b := e.buf[e.head:]
		if e.framer == nil {
			if e.framer = e.sniff(b); e.framer == nil {
				return timedUnit{}, false
			}
		}
		if e.whole || e.grain > 0 {
			n, ok := e.cut(last)
			if !ok {
				return timedUnit{}, false
			}
			b = b[:n]
		}
		u, ok := e.framer.frame(b, last || e.whole)
		if !ok {
			e.head += u.start
			if e.whole {
				continue
			}
			return timedUnit{}, false
		}
		if e.whole {
			u.end = len(b)
		}
		out := timedUnit{accessUnit: u, data: b[u.start:u.end]}
		var m mark
		out.off, m = e.claim(e.base+int64(e.head+u.start), e.base+int64(e.head+u.stamp), e.base+int64(e.head+u.second))
		e.head += u.end
		stamped := m.pts != noStamp
		var at time.Duration
		if stamped {
			at = stampTime(line.place(e, m))
		}
		if out.pts, ok = e.clock.time(&u, at, stamped); ok {
			return out, true
		}
	}
}

// cut is how many of the bytes buffered the next unit of a stream whose
// units the PES packets cut has, false if it is not whole.
func (e *elementary) cut(last bool) (int, bool) {
	have, next := len(e.buf)-e.head, -1
	for _, m := range e.marks {
		if d := m.pos - e.base - int64(e.head); d > 0 {
			next = int(d)
			break
		}
	}
	if e.whole {
		if next < 0 && last {
			next = have
		}
		return next, next > 0
	}
	n := have / e.grain * e.grain
	if next > 0 {
		n = min(n, (next+e.grain-1)/e.grain*e.grain)
	}
	return n, n > 0
}

// claim takes the timestamps of the unit that starts at position start
// and is stamped by the byte at at: those of the last PES packet to
// start by then that no unit has claimed. Those up to position second
// are no other unit's either. off is where the packet that holds its
// start lies.
func (e *elementary) claim(start, at, second int64) (off int64, m mark) {
	m.pts = noStamp
	held := -1
	for i, k := range e.marks {
		if k.pos > max(at, second) {
			break
		}
		if k.pos <= start || i == 0 {
			off = k.off
		}
		if k.pts != noStamp && k.pos <= at {
			m = k
		}
		held = i
	}
	if held >= 0 {
		e.marks[held].pts = noStamp
		e.marks = append(e.marks[:0], e.marks[held:]...)
	}
	return off, m
}

// giveUp makes the stream one of PES packets as they come, its codec
// unknown.
func (e *elementary) giveUp() {
	name := e.track.CodecName
	if e.track.Codec != Unknown {
		name = fmt.Sprintf("%s (%s) without its headers", e.track.Codec, name)
	}
	e.track = Track{Kind: e.track.Kind, CodecName: name}
	e.framer, e.whole, e.grain = opaque{}, true, 0
}

// opaque frames a stream nothing reads: each PES packet's payload is a
// packet.
type opaque struct{}

func (opaque) frame(b []byte, _ bool) (accessUnit, bool) {
	return accessUnit{end: len(b), key: true}, len(b) > 0
}
func (opaque) describe(*Track) bool           { return true }
func (opaque) render(dst, unit []byte) []byte { return append(dst, unit...) }
func (opaque) reset()                         {}

const (
	// joinBack and joinAhead are how far a stream's timestamps go back
	// or ahead from one to the next before it is a join of two
	// timelines.
	joinBack  = mpegClock / 2
	joinAhead = 10 * mpegClock
	maxJoins  = 4096
	// maxSampledJoins bounds the joins searched for when a file opens.
	maxSampledJoins = 64
	// lineSamples is how many places of a file are sampled for joins,
	// and slowSample how many times slower than the median a stretch
	// between two passes for one.
	lineSamples = 16
	slowSample  = 8
)

// anchor says that the timestamp raw at offset off of the file is at
// ticks after its start, and so the ones after it. lead is how much
// earlier it decodes than it presents.
type anchor struct {
	off, raw, at int64
	lead         int64
}

// timeline maps the timestamps of a file, which wrap and start again
// where recordings were joined, to one time from its start.
type timeline struct {
	anchors []anchor
	// shifted is told how much later the end is once a join is learned.
	shifted func(ticks int64)
}

// index is the anchor that holds at off.
func (l *timeline) index(off int64) int {
	i, _ := slices.BinarySearchFunc(l.anchors, off, func(a anchor, off int64) int {
		if a.off <= off {
			return -1
		}
		return 1
	})
	return max(i-1, 0)
}

func (l *timeline) at(i int, raw int64) int64 {
	a := l.anchors[i]
	return a.at + wrapped(raw-a.raw)
}

func smooth(d int64) bool { return d >= -joinBack && d <= joinAhead }

// place is when m presents in ticks from the file's start. Timestamps
// that jump from the stream's last are those of the timeline before or
// after, where streams change over at offsets of their own, else the
// first of a join, which the timeline learns.
func (l *timeline) place(e *elementary, m mark) int64 {
	raw := m.decode()
	if len(l.anchors) == 0 {
		l.anchors = append(l.anchors, anchor{off: m.off, raw: raw})
	}
	i := l.index(m.off)
	at := l.at(i, raw)
	if e.timed && (e.track.Kind == Video || e.track.Kind == Audio) && !smooth(at-e.decode) {
		switch {
		case i > 0 && smooth(l.at(i-1, raw)-e.decode):
			at = l.at(i-1, raw)
			if l.anchors[i].off == e.suspect {
				l.shift(i+1, at-l.at(i, raw))
				l.anchors = slices.Delete(l.anchors, i, i+1)
			}
		case i+1 < len(l.anchors) && smooth(l.at(i+1, raw)-e.decode):
			at = l.at(i+1, raw)
		case len(l.anchors) < maxJoins:
			next := e.decode + e.step
			l.shift(i+1, next-at)
			l.anchors = slices.Insert(l.anchors, i+1, anchor{off: m.off, raw: raw, at: next})
			at, e.suspect = next, m.off
		}
	}
	if d := at - e.decode; e.timed && d > 0 && d <= joinAhead {
		e.step = d
	}
	e.decode, e.timed = at, true
	return at + wrapped(m.pts-raw)
}

// shift moves the anchors from i on, and the file's end.
func (l *timeline) shift(i int, ticks int64) {
	for k := i; k < len(l.anchors); k++ {
		l.anchors[k].at += ticks
	}
	if l.shifted != nil {
		l.shifted(ticks)
	}
}

// chunk is a piece of a stream's payload as the multiplex holds it.
type chunk struct {
	// stream is nil for a step that found none.
	stream *elementary
	data   []byte
	// start is set on the first piece of a PES packet, which mark is of;
	// first is where the first unit that starts in it does.
	start bool
	first int
	mark  mark
}

// multiplexer reads a multiplex's packets in file order.
type multiplexer interface {
	// seekTo goes on at the first packet at or after off.
	seekTo(off int64)
	position() int64
	// step reads one packet, or io.EOF; what it returns is valid until
	// the next.
	step(c *chunk) error
}

// program is a file of multiplexed MPEG elementary streams, whatever
// multiplexes them: the part of a container its kinds share.
type program struct {
	mux     multiplexer
	size    int64
	streams []*elementary
	// listed is set where the multiplex lists its streams.
	listed bool
	line   timeline
	info   []Track
	// current is the stream whose units are being handed out, flushed
	// how many streams were after the last packet, eof once it was read;
	// piece and unit are what was read last.
	current *elementary
	flushed int
	eof     bool
	piece   chunk
	unit    timedUnit
	meta    metadata
}

// described reports whether every stream is, or any of them.
func (p *program) described() (all, any bool) {
	all = true
	for _, e := range p.streams {
		all = all && e.described && (e.track.Kind != Video || e.pictures >= probePictures)
		any = any || e.described
	}
	return all, any
}

// probe reads the file's head until its tracks are known, finds where
// its time starts and ends, and goes back to its start.
func (p *program) probe() error {
	p.mux.seekTo(0)
	first := int64(math.MaxInt64)
	drain := func(e *elementary, last bool) {
		for {
			u, ok := e.next(&p.line, last)
			if !ok {
				return
			}
			if !e.described {
				e.described = e.framer.describe(&e.track)
			}
			e.keyed = e.keyed || u.key
			if !e.keyed || e.track.Kind != Video && e.track.Kind != Audio {
				continue
			}
			e.pictures++
			first = min(first, int64(u.pts))
		}
	}
	for {
		at := p.mux.position()
		all, some := p.described()
		if at >= probeLimit || some && (at >= probeBytes || all && (p.listed || at >= probeStreams)) {
			break
		}
		err := p.mux.step(&p.piece)
		if errors.Is(err, io.EOF) {
			for _, e := range p.streams {
				drain(e, true)
			}
			break
		}
		if err != nil {
			return err
		}
		if e := p.piece.stream; e != nil {
			e.push(&p.piece)
			drain(e, false)
		}
	}
	if len(p.streams) == 0 {
		return fmt.Errorf("no stream in the first %d bytes: %w", min(p.size, probeLimit), ErrMalformed)
	}
	for i, e := range p.streams {
		if !e.described {
			e.giveUp()
		}
		e.track.Index = i
	}
	if first != math.MaxInt64 {
		p.line.shift(0, -timeToStamp(time.Duration(first)))
	}
	return p.measure()
}

// timeToStamp is t in ticks of mpegClock, to the nearest.
func timeToStamp(t time.Duration) int64 {
	neg := t < 0
	ticks := int64(timeToTicks(max(t, -t)+time.Second/(2*mpegClock), mpegClock)) //nolint:gosec // a file's times are far from the range's end
	if neg {
		return -ticks
	}
	return ticks
}

// main is the stream the file is timed by: its first video, else its
// first sound, nil without either.
func (p *program) main() *elementary {
	var sound *elementary
	for _, e := range p.streams {
		if e.track.Codec == Unknown {
			continue
		}
		if e.track.Kind == Video {
			return e
		}
		if sound == nil && e.track.Kind == Audio {
			sound = e
		}
	}
	return sound
}

// measure charts the file's timeline and takes its tracks' ends from
// its last timestamps.
func (p *program) measure() error {
	if e := p.main(); e != nil && len(p.line.anchors) > 0 {
		if err := p.chart(e); err != nil {
			return err
		}
	}
	ends := make([]time.Duration, len(p.streams))
	for n := int64(tailBytes); ; n *= 4 {
		start := max(p.size-n, 0)
		clear(ends)
		err := p.read(start, nil, func(e *elementary, u *timedUnit) bool {
			d := u.duration
			if d == 0 {
				d = stampTime(e.step)
			}
			ends[e.track.Index] = max(ends[e.track.Index], u.pts+d)
			return true
		})
		if err != nil {
			return err
		}
		missing := slices.ContainsFunc(p.streams, func(e *elementary) bool { return e.track.Codec != Unknown && ends[e.track.Index] == 0 })
		if start == 0 || n >= tailLimit || !missing {
			break
		}
	}
	p.info = make([]Track, len(p.streams))
	for i, e := range p.streams {
		e.track.Duration = ends[i]
		p.info[i] = e.track
	}
	p.line.shifted = p.extend
	p.rewind(0)
	return nil
}

// extend moves the tracks' ends by ticks.
func (p *program) extend(ticks int64) {
	for i := range p.info {
		if p.info[i].Duration > 0 {
			p.info[i].Duration = max(p.info[i].Duration+stampTime(ticks), 0)
		}
	}
}

// read calls fn with the units of the streams from offset off on, or of
// only if it is not nil, until fn returns false or the file ends.
func (p *program) read(off int64, only *elementary, fn func(*elementary, *timedUnit) bool) error {
	p.rewind(off)
	drain := func(e *elementary, last bool) bool {
		for {
			var ok bool
			if p.unit, ok = e.next(&p.line, last); !ok {
				return true
			}
			if !fn(e, &p.unit) {
				return false
			}
		}
	}
	for {
		err := p.mux.step(&p.piece)
		if errors.Is(err, io.EOF) {
			for _, e := range p.streams {
				if (only == nil || only == e) && !drain(e, true) {
					return nil
				}
			}
			return nil
		}
		if err != nil {
			return err
		}
		e := p.piece.stream
		if e == nil || only != nil && only != e {
			continue
		}
		e.push(&p.piece)
		if !drain(e, false) {
			return nil
		}
	}
}

// rewind goes on at offset off, every packet handed out.
func (p *program) rewind(off int64) {
	p.mux.seekTo(off)
	p.current, p.flushed, p.eof = nil, 0, false
	for _, e := range p.streams {
		e.reset(math.MinInt64)
	}
}

// stampAt is e's first decoding timestamp in a PES packet that starts
// at or after off and before end; ok is false for none.
func (p *program) stampAt(e *elementary, off, end int64) (a anchor, ok bool, err error) {
	p.mux.seekTo(off)
	for p.mux.position() < end {
		if err := p.mux.step(&p.piece); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return anchor{}, false, err
		}
		if c := &p.piece; c.stream == e && c.start && c.mark.pts != noStamp {
			if c.mark.off >= end {
				break
			}
			return anchor{off: c.mark.off, raw: c.mark.decode(), lead: wrapped(c.mark.pts - c.mark.decode())}, true, nil
		}
	}
	return anchor{}, false, nil
}

// chart samples e's timestamps over the file and anchors the timeline at
// each, finding the joins between two that do not follow each other.
func (p *program) chart(e *elementary) error {
	samples := make([]anchor, 0, lineSamples)
	from := p.line.anchors[0].off
	for i := range int64(lineSamples) {
		at := from + (p.size-from)/lineSamples*i
		if n := len(samples); n > 0 && samples[n-1].off >= at {
			continue
		}
		a, ok, err := p.stampAt(e, at, p.size)
		if err != nil {
			return err
		}
		if !ok {
			break
		}
		samples = append(samples, a)
	}
	var rates []float64
	for i := 1; i < len(samples); i++ {
		if d := wrapped(samples[i].raw - samples[i-1].raw); d > 0 {
			rates = append(rates, float64(d)/float64(samples[i].off-samples[i-1].off))
		}
	}
	slices.Sort(rates)
	median := 0.0
	if len(rates) > 0 {
		median = rates[len(rates)/2]
	}
	if len(samples) == 0 {
		return nil
	}
	samples[0].at = p.line.at(p.line.index(samples[0].off), samples[0].raw)
	p.line.anchors = append(p.line.anchors[:0], samples[0])
	joins := 0
	for _, s := range samples[1:] {
		last := p.line.anchors[len(p.line.anchors)-1]
		for {
			d := wrapped(s.raw - last.raw)
			if joins == maxSampledJoins || d >= -joinBack && (d <= joinAhead || float64(d) <= slowSample*median*float64(s.off-last.off)) {
				break
			}
			before, after, found, err := p.findJoin(e, last, s)
			if err != nil {
				return err
			}
			if !found {
				break
			}
			joins++
			end, err := p.joinedAt(e, before, after)
			if err != nil {
				return err
			}
			after.at = max(end-after.lead, before.at)
			p.line.anchors = append(p.line.anchors, after)
			last = after
		}
		if s.off > last.off {
			d := wrapped(s.raw - last.raw)
			if d < -joinBack {
				d = 0
			}
			s.at = last.at + d
			p.line.anchors = append(p.line.anchors, s)
		}
	}
	return nil
}

// joinedAt is when the last of e's units before after presents to: the
// ones from before on, the last timestamp ahead of it, which more units
// may follow.
func (p *program) joinedAt(e *elementary, before, after anchor) (int64, error) {
	// The read passes the join, which the timeline must not learn yet.
	anchors := slices.Clone(p.line.anchors)
	end := before.at
	err := p.read(before.off, e, func(_ *elementary, u *timedUnit) bool {
		if u.off >= after.off {
			return false
		}
		end = max(end, timeToStamp(u.pts+u.duration))
		return true
	})
	p.line.anchors = anchors
	return end, err
}

// findJoin finds two neighbouring timestamps between a and b that do not
// follow each other: the last of a's timeline, its at filled in, and the
// first of the one after.
func (p *program) findJoin(e *elementary, a, b anchor) (before, after anchor, found bool, err error) {
	lo, hi, end := a, b, b.off
	for end-lo.off > seekSpan {
		mid := lo.off + (end-lo.off)/2
		m, ok, err := p.stampAt(e, mid, end)
		switch {
		case err != nil:
			return a, b, false, err
		case !ok:
			end = mid
		default:
			back, ahead := wrapped(m.raw-lo.raw), wrapped(hi.raw-m.raw)
			if back >= -joinBack && back < max(ahead, -ahead) {
				m.at = lo.at + back
				lo = m
			} else {
				hi, end = m, m.off
			}
		}
	}
	for lo.off < b.off {
		next, ok, err := p.stampAt(e, lo.off+1, b.off+1)
		if err != nil || !ok {
			return a, b, false, err
		}
		d := wrapped(next.raw - lo.raw)
		if !smooth(d) {
			return lo, next, true, nil
		}
		next.at = lo.at + d
		lo = next
	}
	return a, b, false, nil
}

func (p *program) tracks() []Track { return p.info }

func (p *program) duration() time.Duration {
	var d time.Duration
	for _, t := range p.info {
		d = max(d, t.Duration)
	}
	return d
}

func (p *program) metadata() *metadata { return &p.meta }

func (p *program) next(selected []bool, buf []byte) (Packet, error) {
	for {
		if e := p.current; e != nil {
			u, ok := e.next(&p.line, p.eof)
			if !ok {
				p.current = nil
				continue
			}
			if !e.wants(&u) {
				continue
			}
			return Packet{Track: e.track.Index, PTS: u.pts, Duration: u.duration, Key: u.key, Data: e.framer.render(buf, u.data)}, nil
		}
		if p.eof {
			if p.flushed == len(p.streams) {
				return Packet{}, io.EOF
			}
			if selected[p.flushed] {
				p.current = p.streams[p.flushed]
			}
			p.flushed++
			continue
		}
		err := p.mux.step(&p.piece)
		if errors.Is(err, io.EOF) {
			p.eof = true
			continue
		}
		if err != nil {
			return Packet{}, err
		}
		if e := p.piece.stream; e != nil && selected[e.track.Index] {
			e.push(&p.piece)
			p.current = e
		}
	}
}

// wants reports whether u is handed out: a video's from the keyframe it
// starts at on, any other's from the time it does.
func (e *elementary) wants(u *timedUnit) bool {
	if e.track.Kind != Video {
		return u.pts >= e.from
	}
	e.keyed = e.keyed || u.key && u.pts >= e.from
	return e.keyed
}

// seek bisects the file by the track's timestamps to where they pass t,
// and reads the stream back from there, twice as far each time, for the
// last keyframe presented by t. It then reads on from where that read
// began, so the packets come out as they did, and hands them out from
// the keyframe on. A t before the first keyframe goes to the start.
func (p *program) seek(track int, t time.Duration, _ []bool) error {
	e := p.streams[track]
	if len(p.line.anchors) == 0 {
		return fmt.Errorf("no timestamps: %w", ErrMalformed)
	}
	lo, hi := int64(0), p.size
	for hi-lo > seekSpan {
		mid := lo + (hi-lo)/2
		a, ok, err := p.stampAt(e, mid, hi)
		if err != nil {
			return err
		}
		if !ok || stampTime(p.line.at(p.line.index(a.off), a.raw)) > t {
			hi = mid
		} else {
			lo = a.off
		}
	}
	start, stop := lo, p.size
	for span := int64(seekSpan); ; span *= 2 {
		key, found, err := p.lastKey(e, start, stop, t)
		if err != nil {
			return err
		}
		if found {
			p.rewind(start)
			for _, s := range p.streams {
				s.from = key
				if s != e {
					s.from -= s.track.SeekPreRoll
				}
			}
			return nil
		}
		if start == 0 {
			p.rewind(0)
			return nil
		}
		start, stop = max(start-span, 0), start
	}
}

// lastKey is when e's last keyframe presented by t presents, of those
// that start in the PES packets from start to stop.
func (p *program) lastKey(e *elementary, start, stop int64, t time.Duration) (key time.Duration, found bool, err error) {
	err = p.read(start, e, func(_ *elementary, u *timedUnit) bool {
		if u.off >= stop || stampTime(e.decode) > t {
			return false
		}
		if u.key && u.pts <= t {
			key, found = u.pts, true
		}
		return true
	})
	return key, found, err
}

// soundFrame is what a sound frame's header says: its length, and of it
// the header a packet leaves out; its samples; and kind, which the
// frames of one stream have in common.
type soundFrame struct {
	size, header            int
	samples, rate, channels int
	kind                    uint32
	// joined is set on a frame that belongs to the unit before it,
	// extends on one such frames may follow.
	joined, extends bool
	// refused is why the stream is none that can be split into units.
	refused string
}

// soundSyntax reads one codec's frame headers.
type soundSyntax interface {
	// headerSize is how many bytes parse needs.
	headerSize() int
	parse(b []byte) (soundFrame, bool)
	// track is what the frame at b's start says of its track.
	track(f soundFrame, b []byte, t *Track)
}

// soundFrames frames a stream of sound frames back to back, passing over
// bytes that are none.
type soundFrames struct {
	syntax soundSyntax
	synced bool
	last   soundFrame
	first  []byte
}

func (s *soundFrames) reset() { s.synced = false }

func (s *soundFrames) frame(b []byte, last bool) (accessUnit, bool) {
	head := s.syntax.headerSize()
	for at := 0; ; {
		if at+head > len(b) {
			if last {
				at = len(b)
			}
			return accessUnit{start: at}, false
		}
		f, ok := s.syntax.parse(b[at:])
		ok = ok && !f.joined
		if ok && (!s.synced || f.kind != s.last.kind) {
			s.synced = false
			switch next := at + f.size; {
			case next+head <= len(b):
				g, follows := s.syntax.parse(b[next:])
				ok = follows && g.kind == f.kind
			case !last:
				return accessUnit{start: at}, false
			default:
				ok = next <= len(b)
			}
		}
		if !ok {
			s.synced = false
			at++
			continue
		}
		end := at + f.size
		for f.extends && end+head <= len(b) {
			g, more := s.syntax.parse(b[end:])
			if !more || !g.joined {
				break
			}
			end += g.size
		}
		if end > len(b) || f.extends && !last && end+head > len(b) {
			if last {
				at = len(b)
			}
			return accessUnit{start: at}, false
		}
		s.synced, s.last = true, f
		s.first = append(s.first[:0], b[at:at+head]...)
		return accessUnit{start: at, end: end, stamp: at, key: true, duration: ticksToTime(int64(f.samples), uint64(f.rate))}, true //nolint:gosec // a rate of the codec's tables
	}
}

func (s *soundFrames) describe(t *Track) bool {
	t.Kind, t.SampleRate, t.Channels = Audio, s.last.rate, s.last.channels
	s.syntax.track(s.last, s.first, t)
	if s.last.refused != "" {
		t.Codec, t.CodecName, t.Config = Unknown, s.last.refused, nil
	}
	return true
}

func (s *soundFrames) render(dst, unit []byte) []byte { return append(dst, unit[s.last.header:]...) }

// mpaSyntax is MPEG audio, of any layer.
type mpaSyntax struct{}

func (mpaSyntax) headerSize() int { return mpa.HeaderSize }

func (mpaSyntax) parse(b []byte) (soundFrame, bool) {
	h, err := mpa.Parse(b)
	if err != nil {
		return soundFrame{}, false
	}
	kind := uint32(h.Version)<<24 | uint32(h.Layer)<<20 | uint32(h.SampleRate) //nolint:gosec // of the header's tables
	if h.Mode == mpa.Mono {
		kind |= 1 << 31
	}
	return soundFrame{size: h.Size(), samples: h.Samples(), rate: h.SampleRate, channels: h.Channels(), kind: kind}, true
}

func (mpaSyntax) track(_ soundFrame, b []byte, t *Track) {
	h, err := mpa.Parse(b)
	if err != nil {
		return
	}
	t.Codec, t.CodecName = MP2, h.Name()
	if h.Layer == 3 {
		t.Codec = MP3
	}
}

const (
	ac3Sync       = 0x0b77
	ac3HeaderSize = 8
	ac3Samples    = 256
	// ac3MaxID is the last bsid of AC-3; those past it to eac3MaxID are
	// E-AC-3's.
	ac3MaxID  = 10
	eac3MaxID = 16
)

var (
	ac3Rates    = [3]int{48000, 44100, 32000}
	ac3Bitrates = [19]int{32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384, 448, 512, 576, 640}
	ac3Channels = [8]int{2, 1, 2, 3, 3, 4, 4, 5}
	eac3Blocks  = [4]int{1, 2, 3, 6}
)

// ac3Syntax is AC-3 and E-AC-3 (ETSI TS 102 366): an access unit of the
// latter is independent substream 0, or an AC-3 frame, with the
// substreams that extend it or run beside it.
type ac3Syntax struct {
	// enhanced is set where the multiplex says E-AC-3.
	enhanced bool
}

func (ac3Syntax) headerSize() int { return ac3HeaderSize }

func (s ac3Syntax) parse(b []byte) (soundFrame, bool) {
	var r msb.Reader
	r.Reset(b[:ac3HeaderSize])
	if r.Read(16) != ac3Sync {
		return soundFrame{}, false
	}
	id := int(b[5] >> 3)
	switch {
	case id <= ac3MaxID:
		r.Skip(16)
		rate, size := r.Int(2), r.Int(6)
		if rate == 3 || size >= 2*len(ac3Bitrates) {
			return soundFrame{}, false
		}
		f := soundFrame{samples: 6 * ac3Samples, rate: ac3Rates[rate], extends: s.enhanced}
		f.size = 2 * (ac3Bitrates[size/2] * 1000 * f.samples / f.rate / 16)
		if f.rate == 44100 {
			f.size += 2 * (size & 1)
		}
		f.rate >>= max(id-8, 0)
		r.Skip(8)
		mode := r.Int(3)
		if mode&1 != 0 && mode != 1 {
			r.Skip(2)
		}
		if mode&4 != 0 {
			r.Skip(2)
		}
		if mode == 2 {
			r.Skip(2)
		}
		f.channels = ac3Channels[mode] + r.Int(1)
		f.kind = uint32(f.rate) //nolint:gosec // of the table
		return f, true
	case id <= eac3MaxID:
		kind, substream := r.Int(2), r.Int(3)
		f := soundFrame{size: 2 * (r.Int(11) + 1), extends: true}
		rate, blocks := r.Int(2), 3
		if rate == 3 {
			low := r.Int(2)
			if low == 3 {
				return soundFrame{}, false
			}
			f.rate = ac3Rates[low] / 2
		} else {
			blocks = r.Int(2)
			f.rate = ac3Rates[rate]
		}
		if kind == 3 || f.size < ac3HeaderSize {
			return soundFrame{}, false
		}
		f.samples = eac3Blocks[blocks] * ac3Samples
		f.channels = ac3Channels[r.Int(3)] + r.Int(1)
		f.joined = kind == 1 || substream != 0
		f.kind = uint32(f.rate) //nolint:gosec // of the table
		return f, true
	}
	return soundFrame{}, false
}

func (s ac3Syntax) track(_ soundFrame, b []byte, t *Track) {
	t.Codec = AC3
	if s.enhanced || b[5]>>3 > ac3MaxID {
		t.Codec = EAC3
	}
}

// blurayLayouts are the channels of a Blu-ray LPCM stream by its
// channel_assignment: how many, their speakers, and the place in the
// stream of each channel in the speakers' order.
var blurayLayouts = [12]struct {
	channels int
	speakers Speakers
	order    [8]uint8
}{
	1:  {1, 0x4, [8]uint8{0}},
	3:  {2, 0x3, [8]uint8{0, 1}},
	4:  {3, 0x7, [8]uint8{0, 1, 2}},
	5:  {3, 0x103, [8]uint8{0, 1, 2}},
	6:  {4, 0x107, [8]uint8{0, 1, 2, 3}},
	7:  {4, 0x603, [8]uint8{0, 1, 2, 3}},
	8:  {5, 0x607, [8]uint8{0, 1, 2, 3, 4}},
	9:  {6, 0x60f, [8]uint8{0, 1, 2, 5, 3, 4}},
	10: {7, 0x637, [8]uint8{0, 1, 2, 4, 5, 3, 6}},
	11: {8, 0x63f, [8]uint8{0, 1, 2, 7, 4, 5, 3, 6}},
}

const blurayHeaderSize = 4

// blurayLPCM is the LPCM of Blu-ray discs: each PES packet a header and
// big-endian samples, a silent channel after an odd number, those of 20
// bits in 24.
type blurayLPCM struct {
	header [blurayHeaderSize]byte
	known  bool
	size   int
	rate   int
	layout uint8
}

func (l *blurayLPCM) reset() {}

func (l *blurayLPCM) frame(b []byte, _ bool) (accessUnit, bool) {
	none := accessUnit{start: len(b)}
	if len(b) <= blurayHeaderSize {
		return none, false
	}
	layout, size, rate := b[2]>>4, 3, 0
	switch b[2] & 15 {
	case 1:
		rate = 48000
	case 4:
		rate = 96000
	case 5:
		rate = 192000
	}
	bits := b[3] >> 6
	if bits == 1 {
		size = 2
	}
	if bits == 0 || rate == 0 || int(layout) >= len(blurayLayouts) || blurayLayouts[layout].channels == 0 {
		return none, false
	}
	if l.known && (l.header[2] != b[2] || l.header[3]>>6 != bits) {
		return none, false
	}
	copy(l.header[:], b)
	l.known, l.layout, l.size, l.rate = true, layout, size, rate
	samples := (len(b) - blurayHeaderSize) / l.stride()
	if samples == 0 {
		return none, false
	}
	return accessUnit{end: len(b), key: true, duration: ticksToTime(int64(samples), uint64(rate))}, true
}

// stride is the bytes of one sample of every channel in the stream.
func (l *blurayLPCM) stride() int {
	return (blurayLayouts[l.layout].channels + 1) &^ 1 * l.size
}

func (l *blurayLPCM) describe(t *Track) bool {
	v := blurayLayouts[l.layout]
	t.Kind, t.Codec, t.SampleRate, t.Channels, t.Speakers = Audio, PCM, l.rate, v.channels, v.speakers
	t.Sample = lpcm.S24BE
	if l.size == 2 {
		t.Sample = lpcm.S16BE
	}
	return true
}

func (l *blurayLPCM) render(dst, unit []byte) []byte {
	v := &blurayLayouts[l.layout]
	stride := l.stride()
	for b := unit[blurayHeaderSize:]; len(b) >= stride; b = b[stride:] {
		for _, c := range v.order[:v.channels] {
			dst = append(dst, b[int(c)*l.size:(int(c)+1)*l.size]...)
		}
	}
	return dst
}

// dvdLPCM is the LPCM of DVD-Video: big-endian samples, those past 16
// bits in groups of two a channel, whose upper 16 bits come before the
// rest.
type dvdLPCM struct {
	bits, rate, channels int
}

// parseDVDLPCM reads the three bytes that say what the samples of an
// LPCM pack are.
func parseDVDLPCM(b []byte) (*dvdLPCM, bool) {
	l := &dvdLPCM{bits: 16 + 4*int(b[1]>>6), rate: [4]int{48000, 96000, 44100, 32000}[b[1]>>4&3], channels: int(b[1]&7) + 1}
	return l, l.bits <= 24
}

func (l *dvdLPCM) samples() int {
	if l.bits == 16 {
		return 1
	}
	return 2
}

// group is the bytes of the least samples that stand alone.
func (l *dvdLPCM) group() int { return l.samples() * l.channels * l.bits / 8 }

func (l *dvdLPCM) reset() {}

func (l *dvdLPCM) frame(b []byte, _ bool) (accessUnit, bool) {
	samples := len(b) / l.group() * l.samples()
	return accessUnit{end: len(b), key: true, duration: ticksToTime(int64(samples), uint64(l.rate))}, true //nolint:gosec // one of four rates
}

func (l *dvdLPCM) describe(t *Track) bool {
	t.Kind, t.Codec, t.SampleRate, t.Channels = Audio, PCM, l.rate, l.channels
	t.Sample = lpcm.S24BE
	if l.bits == 16 {
		t.Sample = lpcm.S16BE
	}
	return true
}

func (l *dvdLPCM) render(dst, unit []byte) []byte {
	if l.bits == 16 {
		return append(dst, unit...)
	}
	n := 2 * l.channels
	for g := l.group(); len(unit) >= g; unit = unit[g:] {
		low := unit[2*n : g]
		for i := range n {
			last := byte(0)
			switch {
			case l.bits == 24:
				last = low[i]
			case i&1 == 0:
				last = low[i/2] & 0xf0
			default:
				last = low[i/2] << 4
			}
			dst = append(dst, unit[2*i], unit[2*i+1], last)
		}
	}
	return dst
}
