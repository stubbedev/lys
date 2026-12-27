package demux

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"sort"
	"time"

	"github.com/stubbedev/lys/lib/intconv"
)

const (
	// asfDataFixed is the data object before its packets: the file's ID,
	// how many packets there are and two reserved bytes.
	asfDataFixed = asfObjectHeader + 26
	// asfIndexFixed is a simple index object before its entries, the
	// interval between which and whose count end it.
	asfIndexFixed    = asfObjectHeader + 32
	asfIndexInterval = asfObjectHeader + 16
	asfIndexCount    = asfIndexFixed - 4
	asfIndexEntry    = 6
	// asfTick is the unit of the header's times.
	asfTick = 100 * time.Nanosecond

	// The flags of a data packet (section 5.2).
	asfCorrected      = 0x80
	asfCorrectionSize = 0x0f
	asfCorrectionType = 0x60
	asfMultiple       = 1
	asfPayloadCount   = 0x3f
	asfKeyBit         = 0x80
	// asfReplicated is the least replicated data: an object's size and
	// time. A single byte of it marks a payload of whole small objects.
	asfReplicated = 8
	asfCompressed = 1

	// asfMinPacket is less than any packet with a payload takes.
	asfMinPacket = 16
	// asfProbe is how many packets are read for the time of a broadcast's
	// first object and for the first of a stream.
	asfProbe = 256
)

// asfPayload is a piece of an object of a stream, or a whole one, in the
// packet read last.
type asfPayload struct {
	stream int
	key    bool
	object uint32
	offset uint32
	// size is the whole object's.
	size uint32
	pts  time.Duration
	data []byte
}

// starts reports the first piece of an object with any bytes.
func (p *asfPayload) starts() bool { return p.offset == 0 && p.size > 0 }

// asfPlace is where an object of a stream starts, its packet and the
// payload in it, and when it presents.
type asfPlace struct {
	packet  int64
	payload int
	pts     time.Duration
}

// asfSpread is how an audio stream's objects are scrambled (section
// 9.1.1): the chunks of span virtual packets, sent a column at a time.
type asfSpread struct {
	span, packet, chunk int
}

// applies reports whether an object of n bytes is scrambled.
func (s asfSpread) applies(n int) bool {
	return s.span > 1 && s.chunk > 0 && s.packet > s.chunk && s.packet%s.chunk == 0 && n == s.span*s.packet
}

// restore appends the object b in its own order to dst.
func (s asfSpread) restore(dst, b []byte) []byte {
	columns := s.packet / s.chunk
	for i := range columns * s.span {
		at := (i/s.span + i%s.span*columns) * s.chunk
		dst = append(dst, b[at:at+s.chunk]...)
	}
	return dst
}

// asfIndex is a simple index object: where its entries lie, how many
// there are and the time between them.
type asfIndex struct {
	entries  int64
	count    int64
	interval time.Duration
}

// asfStream is one track of an ASF file.
type asfStream struct {
	track  Track
	number uint8
	spread asfSpread
	index  asfIndex
	// annexB makes the length-prefixed packets of an H.264 stream whose
	// objects have start codes, nil for any other.
	annexB *startCodes

	// object is what came so far of the object the payload begun started,
	// while open.
	object []byte
	begun  asfPayload
	open   bool
}

// asfFile is an Advanced Systems Format file, as WMV and WMA files are:
// packets of one fixed size, each with pieces of its streams' objects.
type asfFile struct {
	src     *source
	streams []*asfStream
	info    []Track
	meta    metadata
	dur     time.Duration
	// data is where the first of packets data packets of size bytes lies.
	data    int64
	packets int64
	size    int64
	// base is when the file starts by the clock of its objects.
	base time.Duration

	// packet is the bytes of the packet loaded, payloads what it holds.
	packet   []byte
	loaded   int64
	payloads []asfPayload
	// pos is the packet read next, payload the next payload of the one
	// before it.
	pos     int64
	payload int

	// seeking is the track the last seek was for, -1 before any: its
	// objects start at key, the others' at the time floor.
	seeking int
	key     asfPlace
	floor   time.Duration
}

// isASF reports whether a file's first 16 bytes start an ASF file.
func isASF(head []byte) bool {
	return len(head) >= len(asfGUIDHeader) && string(head[:len(asfGUIDHeader)]) == asfGUIDHeader
}

func openASF(src *source) (*asfFile, error) {
	head, err := src.view(0, asfHeaderFixed)
	if err != nil {
		return nil, fmt.Errorf("ASF header: %w", err)
	}
	size := binary.LittleEndian.Uint64(head[16:])
	if size < asfHeaderFixed || size > uint64(src.size) { //nolint:gosec // a size is positive
		return nil, fmt.Errorf("an ASF header of %d bytes: %w", size, ErrMalformed)
	}
	data := int64(size) //nolint:gosec // bounded above
	b, err := src.load(asfHeaderFixed, data-asfHeaderFixed, "ASF header")
	if err != nil {
		return nil, err
	}
	h, err := parseASFHeader(b)
	if err != nil {
		return nil, err
	}
	a := &asfFile{src: src, streams: h.streams, meta: h.meta, size: int64(h.packetSize), loaded: -1, seeking: -1}
	if err := a.locate(data, h); err != nil {
		return nil, err
	}
	if err := a.setClock(h); err != nil {
		return nil, err
	}
	if err := a.sentFirst(); err != nil {
		return nil, err
	}
	a.info = make([]Track, len(a.streams))
	for i, s := range a.streams {
		if s.annexB != nil {
			if err := a.describeH264(i); err != nil {
				return nil, fmt.Errorf("stream %d: %w", s.number, err)
			}
		}
		s.track.Index = i
		a.info[i] = s.track
	}
	a.restart(0)
	return a, nil
}

// sentFirst puts the streams with an object in the first packets before
// those without: a recording of a stream offered at several bitrates lists
// them all and holds the one that was sent.
func (a *asfFile) sentFirst() error {
	sent := make([]bool, len(a.streams))
	missing := len(a.streams)
	for n := range min(a.packets, asfProbe) {
		if missing == 0 {
			return nil
		}
		if err := a.load(n); err != nil {
			return err
		}
		for i := range a.payloads {
			if at := a.payloads[i].stream; at >= 0 && !sent[at] {
				sent[at] = true
				missing--
			}
		}
	}
	streams := make([]*asfStream, 0, len(a.streams))
	for _, want := range []bool{true, false} {
		for i, s := range a.streams {
			if sent[i] == want {
				streams = append(streams, s)
			}
		}
	}
	// The payloads loaded name their streams by the order before.
	a.streams, a.loaded = streams, -1
	return nil
}

// locate finds the packets of the data object at off, and the simple
// indexes after it.
func (a *asfFile) locate(off int64, h *asfHeader) error {
	b, err := a.src.view(off, asfDataFixed)
	if err != nil {
		return fmt.Errorf("the ASF data object: %w", err)
	}
	if string(b[:16]) != asfGUIDData {
		return fmt.Errorf("an ASF file without its data object at offset %d: %w", off, ErrMalformed)
	}
	// A recorder that streams, or that broke off, leaves the data's size
	// unset or past the file's end.
	end := off + min(intconv.Clamp[int64](binary.LittleEndian.Uint64(b[16:])), a.src.size-off)
	whole := end > off+asfDataFixed
	if !whole {
		end = a.src.size
	}
	a.data = off + asfDataFixed
	a.packets = (end - a.data) / a.size
	if n := intconv.Clamp[int64](h.packets); n > 0 && !h.broadcast {
		a.packets = min(a.packets, n)
	}
	if whole {
		return a.readIndexes(end)
	}
	return nil
}

// readIndexes gives the file's video streams, by their numbers, the simple
// indexes among the objects from off on.
func (a *asfFile) readIndexes(off int64) error {
	var video []*asfStream
	for _, s := range a.streams {
		if s.track.Kind == Video {
			video = append(video, s)
		}
	}
	sort.Slice(video, func(i, j int) bool { return video[i].number < video[j].number })
	for len(video) > 0 && off+asfIndexFixed <= a.src.size {
		b, err := a.src.view(off, asfIndexFixed)
		if err != nil {
			return err
		}
		size := binary.LittleEndian.Uint64(b[16:])
		if size < asfObjectHeader || size > uint64(a.src.size-off) { //nolint:gosec // off is within the file
			return nil
		}
		if string(b[:16]) == asfGUIDSimpleIndex {
			index := asfIndex{
				entries:  off + asfIndexFixed,
				interval: asfTime(binary.LittleEndian.Uint64(b[asfIndexInterval:])),
				count:    int64(binary.LittleEndian.Uint32(b[asfIndexCount:])),
			}
			if index.interval > 0 && index.count <= (int64(size)-asfIndexFixed)/asfIndexEntry { //nolint:gosec // bounded above
				video[0].index = index
			}
			video = video[1:]
		}
		off += int64(size) //nolint:gosec // bounded above
	}
	return nil
}

// asfTime is a time of the header.
func asfTime(ticks uint64) time.Duration {
	return time.Duration(min(ticks, math.MaxInt64/uint64(asfTick))) * asfTick
}

// setClock finds when the file starts and how long it is: from its header,
// or for a broadcast, which starts anywhere on its clock and does not know
// its length, from its first and last objects.
func (a *asfFile) setClock(h *asfHeader) error {
	a.base = time.Duration(min(h.preroll, math.MaxUint32)) * time.Millisecond
	a.dur = asfTime(h.play) - a.base
	if !h.broadcast && a.dur > 0 {
		return nil
	}
	if h.broadcast {
		first := time.Duration(math.MaxInt64)
		for n := range min(a.packets, asfProbe) {
			if err := a.load(n); err != nil {
				return err
			}
			for i := range a.payloads {
				first = min(first, a.payloads[i].pts)
			}
			if first != math.MaxInt64 {
				break
			}
		}
		if first != math.MaxInt64 {
			a.base += first
			a.loaded = -1
		}
	}
	a.dur = 0
	for n := a.packets - 1; n >= max(a.packets-asfProbe, 0) && a.dur == 0; n-- {
		if err := a.load(n); err != nil {
			return err
		}
		for i := range a.payloads {
			a.dur = max(a.dur, a.payloads[i].pts)
		}
	}
	return nil
}

// describeH264 takes the parameter sets of an H.264 stream with start
// codes from its codec data and its first object.
func (a *asfFile) describeH264(stream int) error {
	s := a.streams[stream]
	selected := make([]bool, len(a.streams))
	selected[stream] = true
	a.restart(0)
	units := append([]byte(nil), s.track.Config...)
	limit := min(a.packets, asfProbe)
	for a.pos < limit || a.payload < len(a.payloads) {
		p, err := a.nextObject(selected)
		if err != nil {
			return err
		}
		units = append(units, p...)
		s.annexB.reset()
		if _, ok := s.annexB.frame(units, true); ok && s.annexB.describe(&s.track) {
			return nil
		}
		units = units[:len(s.track.Config)]
	}
	return fmt.Errorf("H.264 without parameter sets in its first packets: %w", ErrMalformed)
}

func (a *asfFile) tracks() []Track { return a.info }

func (a *asfFile) duration() time.Duration { return a.dur }

func (a *asfFile) metadata() *metadata { return &a.meta }

// restart makes packet n the next read.
func (a *asfFile) restart(n int64) {
	a.pos, a.payloads, a.payload, a.loaded = n, a.payloads[:0], 0, -1
	for _, s := range a.streams {
		s.open = false
	}
}

// sized is a field of the size a two-bit length type gives it: none, one,
// two or four bytes.
func (f *littleFields) sized(kind uint8) uint32 {
	switch kind & 3 {
	case 1:
		return uint32(f.u8())
	case 2:
		return uint32(f.u16())
	case 3:
		return f.u32()
	}
	return 0
}

// load reads data packet n and lists its payloads (section 5.2).
func (a *asfFile) load(n int64) error {
	if n == a.loaded {
		return nil
	}
	a.loaded, a.payloads = -1, a.payloads[:0]
	var err error
	if a.packet, err = a.src.appendAt(a.packet[:0], a.data+n*a.size, a.size); err != nil {
		return err
	}
	malformed := func(what string) error {
		return fmt.Errorf("data packet %d: %s: %w", n, what, ErrMalformed)
	}
	f := littleFields{fields{b: a.packet}}
	flags := f.u8()
	if flags&asfCorrected != 0 {
		if flags&asfCorrectionType != 0 {
			return malformed("error correction of a reserved kind")
		}
		f.skip(int(flags & asfCorrectionSize))
		flags = f.u8()
	}
	sizes := f.u8()
	length := int64(f.sized(flags >> 5))
	f.sized(flags >> 1)
	padding := int64(f.sized(flags >> 3))
	send := f.u32()
	const duration = 2
	f.skip(duration)
	if length > 0 {
		// A packet shorter than the fixed size is padded up to it.
		padding += a.size - length
	}
	if f.short || length > a.size || padding > int64(len(f.b)) {
		return malformed(fmt.Sprintf("%d bytes with %d of padding", length, padding))
	}
	f.b = f.b[:int64(len(f.b))-padding]
	count, lengths := uint8(1), uint8(0)
	if flags&asfMultiple != 0 {
		b := f.u8()
		count, lengths = b&asfPayloadCount, b>>6
		if lengths == 0 {
			return malformed("payloads without their lengths")
		}
	}
	for i := range count {
		if !a.readPayload(&f, sizes, lengths, send) {
			return malformed(fmt.Sprintf("payload %d of %d", i, count))
		}
	}
	a.loaded = n
	return nil
}

// readPayload lists the payload that f starts with: the sizes of its
// fields are sizes, its length's lengths, zero where it takes the rest of
// the packet, which was sent at send. It returns false for a malformed one.
func (a *asfFile) readPayload(f *littleFields, sizes, lengths uint8, send uint32) bool {
	b := f.u8()
	p := asfPayload{key: b&asfKeyBit != 0, object: f.sized(sizes >> 4), offset: f.sized(sizes >> 2)}
	replicated := littleFields{fields{b: f.take(int(f.sized(sizes)))}}
	kind := len(replicated.b)
	size := len(f.b)
	if lengths != 0 {
		size = int(f.sized(lengths))
	}
	p.data = f.take(size)
	if f.short || kind > asfCompressed && kind < asfReplicated {
		return false
	}
	p.stream = a.stream(b & asfNumberMask)
	if p.stream < 0 {
		return true
	}
	p.key = p.key || a.streams[p.stream].track.Kind == Audio
	if kind == asfCompressed {
		at, delta := a.time(p.offset), time.Duration(replicated.u8())*time.Millisecond
		for rest := (fields{b: p.data}); len(rest.b) > 0; at += delta {
			data := rest.take(int(rest.u8()))
			if rest.short {
				return false
			}
			a.payloads = append(a.payloads, asfPayload{stream: p.stream, key: p.key, size: uint32(len(data)), pts: at, data: data}) //nolint:gosec // at most 255 bytes
		}
		return true
	}
	if kind == 0 {
		// Nothing says how long the object is: it is this payload, or
		// lost where it goes on from another.
		p.pts, p.size = a.time(send), uint32(len(p.data)) //nolint:gosec // within a packet
		if p.offset == 0 {
			a.payloads = append(a.payloads, p)
		}
		return true
	}
	p.size, p.pts = replicated.u32(), a.time(replicated.u32())
	if p.size > maxPacketBytes || uint64(p.offset)+uint64(len(p.data)) > uint64(p.size) {
		return false
	}
	a.payloads = append(a.payloads, p)
	return true
}

// time is a payload's time, in milliseconds, since the file's start.
func (a *asfFile) time(ms uint32) time.Duration { return time.Duration(ms)*time.Millisecond - a.base }

// stream is the track of a stream number, -1 for none.
func (a *asfFile) stream(number uint8) int {
	for i, s := range a.streams {
		if s.number == number {
			return i
		}
	}
	return -1
}

func (a *asfFile) next(selected []bool, buf []byte) (Packet, error) {
	object, err := a.nextObject(selected)
	if err != nil {
		return Packet{}, err
	}
	p := &a.payloads[a.payload-1]
	s := a.streams[p.stream]
	switch {
	case s.annexB != nil:
		buf = s.annexB.render(buf, object)
	case s.spread.applies(len(object)):
		buf = s.spread.restore(buf, object)
	default:
		buf = append(buf, object...)
	}
	return Packet{Track: p.stream, PTS: p.pts, Key: p.key, Data: buf}, nil
}

// nextObject is the next whole object of the selected streams, valid until
// the next call, whose last payload is the one read last. An object that
// misses a piece, as one does where a broadcast lost a packet, is passed
// over.
func (a *asfFile) nextObject(selected []bool) ([]byte, error) {
	for {
		for a.payload < len(a.payloads) {
			p := &a.payloads[a.payload]
			at := asfPlace{packet: a.pos - 1, payload: a.payload}
			a.payload++
			if p.size == 0 || !selected[p.stream] || !a.wanted(p, at) {
				continue
			}
			if object, ok := a.streams[p.stream].join(p); ok {
				return object, nil
			}
		}
		if a.pos >= a.packets {
			return nil, io.EOF
		}
		if err := a.load(a.pos); err != nil {
			return nil, err
		}
		a.pos++
		a.payload = 0
	}
}

// join adds the piece p to its object, and returns the object once whole.
func (s *asfStream) join(p *asfPayload) ([]byte, bool) {
	if p.offset == 0 {
		s.begun, s.object, s.open = *p, s.object[:0], true
		if len(p.data) == int(p.size) {
			s.open = false
			return p.data, true
		}
	}
	if !s.open || p.object != s.begun.object || p.size != s.begun.size || int(p.offset) != len(s.object) {
		s.open = false
		return nil, false
	}
	s.object = append(s.object, p.data...)
	if len(s.object) < int(p.size) {
		return nil, false
	}
	s.open = false
	return s.object, true
}

// wanted drops what a seek skips: the seek track's objects before its key,
// the other tracks' presented before it less their pre-roll.
func (a *asfFile) wanted(p *asfPayload, at asfPlace) bool {
	switch a.seeking {
	case -1:
		return true
	case p.stream:
		return at.packet > a.key.packet || at.packet == a.key.packet && at.payload >= a.key.payload
	}
	return p.pts >= a.floor-a.streams[p.stream].track.SeekPreRoll
}

func (a *asfFile) seek(track int, at time.Duration, selected []bool) error {
	key, err := a.keyObject(track, at)
	if err != nil {
		return err
	}
	start := key.packet
	for i, s := range a.streams {
		if !selected[i] || i == track {
			continue
		}
		n, err := a.after(i, key.pts-s.track.SeekPreRoll-1)
		if err != nil {
			return err
		}
		start = min(start, max(n-1, 0))
	}
	a.seeking, a.key, a.floor = track, key, key.pts
	a.restart(start)
	return nil
}

// eachStart calls fn with the start of each of the stream's objects from
// packet from up to packet to, and whether a decoder can start at it, until
// fn returns false.
func (a *asfFile) eachStart(stream int, from, to int64, fn func(at asfPlace, key bool) (more bool)) error {
	for n := from; n < to; n++ {
		if err := a.load(n); err != nil {
			return err
		}
		for i := range a.payloads {
			p := &a.payloads[i]
			if p.stream == stream && p.starts() && !fn(asfPlace{packet: n, payload: i, pts: p.pts}, p.key) {
				return nil
			}
		}
	}
	return nil
}

// after bisects for the first packet from which on the stream's next
// object presents after t.
func (a *asfFile) after(stream int, t time.Duration) (int64, error) {
	var broken error
	n := sort.Search(int(a.packets), func(i int) bool {
		later := true
		err := a.eachStart(stream, int64(i), a.packets, func(at asfPlace, _ bool) bool {
			later = at.pts > t
			return false
		})
		if err != nil {
			broken = err
		}
		return later || broken != nil
	})
	return int64(n), broken
}

// keyObject is the stream's last key object presented at or before t, else
// its first.
func (a *asfFile) keyObject(stream int, t time.Duration) (asfPlace, error) {
	key, found, err := a.indexedKey(stream, t)
	if err != nil || found {
		return key, err
	}
	last, err := a.after(stream, t)
	if err != nil {
		return key, err
	}
	block := max(windowSize/a.size, 1)
	for to := last; to > 0 && !found; to -= block {
		err := a.eachStart(stream, max(to-block, 0), to, func(at asfPlace, starts bool) bool {
			if starts && at.pts <= t {
				key, found = at, true
			}
			return true
		})
		if err != nil {
			return key, err
		}
	}
	if found {
		return key, nil
	}
	err = a.eachStart(stream, 0, a.packets, func(at asfPlace, starts bool) bool {
		key, found = at, starts
		return !starts
	})
	if err == nil && !found {
		err = fmt.Errorf("stream %d has no key object: %w", a.streams[stream].number, io.EOF)
	}
	return key, err
}

// indexedKey is keyObject by the stream's simple index: the entry of t's
// interval leads to a key object, from which later ones may follow. found
// is false without an index, or one that does not lead to a key object
// before t.
func (a *asfFile) indexedKey(stream int, t time.Duration) (key asfPlace, found bool, err error) {
	index := a.streams[stream].index
	if index.count == 0 || t < 0 {
		return key, false, nil
	}
	n := min(int64(t/index.interval), index.count-1)
	b, err := a.src.view(index.entries+n*asfIndexEntry, asfIndexEntry)
	if err != nil {
		return key, false, err
	}
	err = a.eachStart(stream, int64(binary.LittleEndian.Uint32(b)), a.packets, func(at asfPlace, starts bool) bool {
		if at.pts > t {
			return false
		}
		if starts {
			key, found = at, true
		}
		return true
	})
	return key, found, err
}
