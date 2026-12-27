package demux

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"time"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/media/internal/flacstream"
	"github.com/stubbedev/lys/lib/media/internal/ogg"
	"github.com/stubbedev/lys/lib/media/internal/opustoc"
	"github.com/stubbedev/lys/lib/media/internal/theorahead"
	"github.com/stubbedev/lys/lib/media/third_party/speex/speexhead"
)

const (
	oggMagic       = "OggS"
	oggNoGranule   = -1
	oggMaxSegments = 255
	opusHeadSize   = 19
	oggFLACHead    = 13
	vorbisIDSize   = 30
)

// oggCodec is how a logical stream's packets are timed.
type oggCodec uint8

const (
	oggOther oggCodec = iota
	oggVorbis
	oggOpus
	oggFLAC
	oggTheora
	oggSpeex
)

// oggStream is one logical stream of an Ogg file.
type oggStream struct {
	serial uint32
	codec  oggCodec
	// identified is set once the first packet has named the codec.
	identified bool
	info       Track
	// A position in the stream counts samples, or frames of Theora, rate
	// of them in scale seconds.
	rate, scale uint64
	theora      theorahead.Info
	speex       speexhead.Header
	// offset is the position of time zero: Opus's pre-skip. begins is the
	// first packet's: before zero where the encoder is late.
	offset, begins int64
	// headerPackets is how many packets lead the stream before its
	// data, skip how many of them are still to come.
	headerPackets, skip int
	headers             [][]byte
	modes               vorbisModes
	// prevBlock is the Vorbis block size of the packet before, zero
	// when unknown.
	prevBlock int
	// last is the position at the end of the packet the previous page
	// completed, oggNoGranule when unknown.
	last    int64
	pending []byte
	// resync drops the packet a page continues from one this stream
	// did not read (the stream was not selected, or a seek skipped
	// it).
	resync bool
	// skipThrough is the offset of the last page whose packets a seek
	// drops; pages from there on play.
	skipThrough int64
	// resume is the position a seek drops the packets before.
	resume int64
	// keyframes are a Theora stream's, once the file is indexed.
	keyframes []oggKeyframe
}

// position is the position a page's granule position gives.
func (s *oggStream) position(granule int64) int64 {
	if granule == oggNoGranule || s.codec != oggTheora {
		return granule
	}
	return s.theora.Frames(granule)
}

// time is when the stream's position p presents.
func (s *oggStream) time(p int64) time.Duration {
	scale := int64(s.scale) //nolint:gosec // scale has 32 bits
	limit := math.MaxInt64 / scale
	return ticksToTime(max(-limit, min(p-s.offset, limit))*scale, s.rate)
}

// oggKeyframe is where a Theora keyframe starts: its position and its
// page.
type oggKeyframe struct {
	position int64
	off      int64
}

// oggPacket is a packet of the page read last, its data in the file's
// arena.
type oggPacket struct {
	track      int
	start, end int
	from, to   int64
	key        bool
}

// oggPage is a page of the index a seek searches.
type oggPage struct {
	off      int64
	serial   uint32
	position int64
}

type oggFile struct {
	src     *source
	streams []*oggStream
	infos   []Track
	dur     time.Duration
	pos     int64
	queue   []oggPacket
	arena   []byte
	index   []oggPage
	meta    metadata
	// page is the page read last: its header fields and segments.
	flags   byte
	granule int64
	serial  uint32
	lacing  []byte
	body    []byte
	pageOff int64
}

var errChained = errors.New("chained Ogg streams are not supported")

func openOgg(src *source) (*oggFile, error) {
	o := &oggFile{src: src}
	if err := o.readHeaders(); err != nil {
		return nil, err
	}
	o.infos = make([]Track, len(o.streams))
	for i, s := range o.streams {
		last, err := o.lastGranule(s.serial)
		if err != nil {
			return nil, err
		}
		if s.rate > 0 && last > 0 {
			s.info.Duration = max(s.time(s.position(last)), 0)
		}
		o.dur = max(o.dur, s.info.Duration)
		o.infos[i] = s.info
	}
	o.restart()
	return o, nil
}

// readPage reads the page at off into the file's page fields,
// checking its checksum, and returns the offset after it.
func (o *oggFile) readPage(off int64) (int64, error) {
	h, err := o.src.view(off, ogg.HeaderSize)
	if err != nil {
		return 0, fmt.Errorf("the Ogg page at offset %d: %w", off, err)
	}
	if string(h[:4]) != oggMagic || h[4] != 0 {
		return 0, fmt.Errorf("no Ogg page at offset %d: %w", off, ErrMalformed)
	}
	nseg := int(h[26])
	seg, err := o.src.view(off+ogg.HeaderSize, nseg)
	if err != nil {
		return 0, fmt.Errorf("the Ogg page at offset %d: %w", off, err)
	}
	size := ogg.HeaderSize + nseg
	for _, l := range seg {
		size += int(l)
	}
	page, err := o.src.view(off, size)
	if err != nil {
		return 0, fmt.Errorf("the Ogg page at offset %d: %w", off, err)
	}
	if got, want := ogg.Checksum(page), binary.LittleEndian.Uint32(page[22:]); got != want {
		return 0, fmt.Errorf("the Ogg page at offset %d: checksum %08x, header says %08x: %w", off, got, want, ErrMalformed)
	}
	o.flags = page[5]
	o.granule = intconv.Int64Bits(binary.LittleEndian.Uint64(page[6:]))
	o.serial = binary.LittleEndian.Uint32(page[14:])
	o.lacing = page[ogg.HeaderSize : ogg.HeaderSize+nseg]
	o.body = page[ogg.HeaderSize+nseg:]
	o.pageOff = off
	return off + int64(size), nil
}

func (o *oggFile) stream(serial uint32) (int, *oggStream) {
	for i, s := range o.streams {
		if s.serial == serial {
			return i, s
		}
	}
	return -1, nil
}

// eachPacket calls fn with each packet of stream s the page read last
// completes, joining those that span pages in s.pending, and keeps the
// packet it leaves unfinished.
func (o *oggFile) eachPacket(s *oggStream, fn func(p []byte) error) error {
	continued := o.flags&ogg.Continued != 0
	switch {
	case continued && len(s.pending) == 0:
		s.resync = true
	case !continued && len(s.pending) > 0:
		return fmt.Errorf("the Ogg page at offset %d does not continue the packet before: %w", o.pageOff, ErrMalformed)
	}
	at := 0
	for i := 0; i < len(o.lacing); {
		start := at
		for i < len(o.lacing) {
			l := int(o.lacing[i])
			at += l
			i++
			if l < oggMaxSegments {
				break
			}
		}
		chunk := o.body[start:at]
		if i == len(o.lacing) && o.lacing[i-1] == oggMaxSegments {
			if !s.resync {
				s.pending = append(s.pending, chunk...)
			}
			return nil
		}
		p := chunk
		if len(s.pending) > 0 {
			s.pending = append(s.pending, chunk...)
			p = s.pending
		}
		if s.resync {
			s.resync = false
			continue
		}
		if err := fn(p); err != nil {
			return err
		}
		s.pending = s.pending[:0]
	}
	return nil
}

// readHeaders reads the pages that begin the streams, which come
// first, and the pages after them up to every stream's last header
// packet.
func (o *oggFile) readHeaders() error {
	beginning := true
	for off := int64(0); ; {
		if off >= o.src.size {
			return fmt.Errorf("the Ogg file ends before its streams' headers: %w", ErrMalformed)
		}
		next, err := o.readPage(off)
		if err != nil {
			return err
		}
		_, s := o.stream(o.serial)
		switch bos := o.flags&ogg.BOS != 0; {
		case bos && s == nil && !beginning:
			return fmt.Errorf("the Ogg stream %08x begins at offset %d after the others' data: %w", o.serial, off, errChained)
		case bos && s == nil:
			s = &oggStream{serial: o.serial, last: oggNoGranule}
			s.info.Index = len(o.streams)
			o.streams = append(o.streams, s)
		case s == nil:
			return fmt.Errorf("the Ogg page at offset %d of stream %08x, which never began: %w", off, o.serial, ErrMalformed)
		case !bos:
			beginning = false
		}
		if err := o.eachPacket(s, func(p []byte) error { return o.header(s, p) }); err != nil {
			return err
		}
		off = next
		if !beginning && o.headersDone() {
			return nil
		}
	}
}

func (o *oggFile) headersDone() bool {
	for _, s := range o.streams {
		if s.codec != oggOther && (len(s.headers) == 0 || len(s.headers) < s.headerPackets) {
			return false
		}
	}
	return true
}

// header takes packet p of stream s while its headers are still to
// come.
func (o *oggFile) header(s *oggStream, p []byte) error {
	if !s.identified {
		if err := o.identify(s, p); err != nil {
			return fmt.Errorf("the Ogg stream %08x: %w", s.serial, err)
		}
		s.identified = true
	}
	if s.codec == oggOther || len(s.headers) >= s.headerPackets && len(s.headers) > 0 {
		return nil
	}
	if s.codec == oggFLAC && len(s.headers) > 0 && len(p) > 0 && p[0] == 0xff {
		s.headerPackets = len(s.headers)
		return nil
	}
	s.headers = append(s.headers, bytes.Clone(p))
	var err error
	switch {
	case s.codec == oggVorbis && len(s.headers) == 2:
		err = o.meta.offerComments(trimPrefix(p, "\x03vorbis"))
	case s.codec == oggOpus && len(s.headers) == 2:
		err = o.meta.offerComments(trimPrefix(p, "OpusTags"))
	case s.codec == oggSpeex && len(s.headers) == 2:
		err = o.meta.offerComments(p)
	case s.codec == oggTheora && len(s.headers) == 2:
		var comments []byte
		if comments, err = theorahead.Body(p, theorahead.Comment); err != nil {
			err = fmt.Errorf("%w: %w", ErrMalformed, err)
			break
		}
		err = o.meta.offerComments(comments)
	case s.codec == oggFLAC && len(s.headers) > 1:
		err = flacstream.EachBlock(p, func(typ int, body []byte) error {
			switch typ {
			case flacstream.BlockPicture:
				return o.meta.offerFLAC(body)
			case flacstream.BlockVorbisComment:
				if err := o.meta.offerComments(body); err != nil {
					return err
				}
				mask, err := commentSpeakers(body)
				s.info.Speakers = cmp.Or(s.info.Speakers, mask)
				return err
			}
			return nil
		})
	}
	if err != nil {
		return fmt.Errorf("the Ogg stream %08x header %d: %w", s.serial, len(s.headers)-1, err)
	}
	if len(s.headers) < xiphHeaders {
		return nil
	}
	switch s.codec {
	case oggVorbis:
		if err := s.modes.parse(s.headers[2]); err != nil {
			return fmt.Errorf("the Ogg stream %08x: %w", s.serial, err)
		}
		s.info.Config = laceXiphHeaders([xiphHeaders][]byte(s.headers))
	case oggTheora:
		s.info.Config = laceXiphHeaders([xiphHeaders][]byte(s.headers))
	}
	return nil
}

func trimPrefix(p []byte, prefix string) []byte {
	b, _ := bytes.CutPrefix(p, []byte(prefix))
	return b
}

// identify reads the codec of stream s from its first packet p.
func (o *oggFile) identify(s *oggStream, p []byte) error {
	s.info.Kind, s.info.Codec, s.scale = Other, Unknown, 1
	switch {
	case bytes.HasPrefix(p, []byte("\x01vorbis")):
		if len(p) < vorbisIDSize {
			return fmt.Errorf("the Vorbis identification header of %d bytes: %w", len(p), ErrMalformed)
		}
		s.codec, s.headerPackets = oggVorbis, xiphHeaders
		s.info.Kind, s.info.Codec, s.info.CodecName = Audio, Vorbis, "Vorbis"
		s.info.Channels = int(p[11])
		s.info.SampleRate = int(binary.LittleEndian.Uint32(p[12:]))
		s.modes.blocks = [2]int{1 << (p[28] & 15), 1 << (p[28] >> 4)}
	case bytes.HasPrefix(p, []byte("OpusHead")):
		if len(p) < opusHeadSize {
			return fmt.Errorf("OpusHead of %d bytes: %w", len(p), ErrMalformed)
		}
		s.codec, s.headerPackets = oggOpus, commentHeaders
		s.info.Kind, s.info.Codec, s.info.CodecName = Audio, Opus, "Opus"
		s.info.Config = bytes.Clone(p)
		s.info.Channels, s.info.SampleRate = int(p[9]), opusRate
		s.offset = int64(binary.LittleEndian.Uint16(p[10:]))
		s.info.CodecDelay = ticksToTime(s.offset, opusRate)
		s.info.SeekPreRoll = opusPreRoll
	case bytes.HasPrefix(p, []byte("\x7fFLAC")):
		if len(p) < oggFLACHead+flacstream.BlockHeaderSize || string(p[9:13]) != flacMagic {
			return fmt.Errorf("the Ogg FLAC header of %d bytes: %w", len(p), ErrMalformed)
		}
		var streamInfo []byte
		if err := flacstream.EachBlock(p[oggFLACHead:], func(typ int, body []byte) error {
			if typ == flacstream.BlockStreamInfo {
				streamInfo = bytes.Clone(body)
			}
			return nil
		}); err != nil {
			return fmt.Errorf("%w: %w", ErrMalformed, err)
		}
		info, err := flacstream.ParseStreamInfo(streamInfo)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrMalformed, err)
		}
		s.codec, s.headerPackets = oggFLAC, int(binary.BigEndian.Uint16(p[7:]))+1
		if s.headerPackets == 1 {
			s.headerPackets = maxOggFLACHeaders
		}
		s.info.Kind, s.info.Codec, s.info.CodecName = Audio, FLAC, "FLAC"
		s.info.Config = streamInfo
		s.info.Channels, s.info.SampleRate = info.Channels, info.SampleRate
	case bytes.HasPrefix(p, []byte(theorahead.Magic)):
		info, err := theorahead.Parse(p)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrMalformed, err)
		}
		s.codec, s.headerPackets, s.theora = oggTheora, xiphHeaders, info
		s.rate, s.scale = uint64(info.RateNum), uint64(info.RateDen)
		s.info = theoraTrack(s.info.Index, info)
		return nil
	case bytes.HasPrefix(p, []byte("OVP80")):
		s.info.Kind, s.info.CodecName = Video, "VP8 in Ogg"
	case bytes.HasPrefix(p, []byte(speexhead.Magic)):
		s.info.Kind, s.info.CodecName = Audio, Speex.String()
		h, err := speexhead.ParseHeader(p)
		if errors.Is(err, errors.ErrUnsupported) {
			break
		}
		if err != nil {
			return fmt.Errorf("%w: %w", ErrMalformed, err)
		}
		if h.ExtraHeaders > maxSpeexHeaders {
			return fmt.Errorf("%d Speex headers: %w", h.ExtraHeaders, ErrMalformed)
		}
		s.codec, s.speex, s.headerPackets = oggSpeex, h, commentHeaders+h.ExtraHeaders
		s.begins = -int64(h.Mode.EncoderDelay())
		s.info.Codec, s.info.Config = Speex, bytes.Clone(p)
		s.info.Channels, s.info.SampleRate = h.Channels, h.SampleRate
	case bytes.HasPrefix(p, []byte("fishead\x00")):
		s.info.CodecName = "Ogg Skeleton"
	default:
		s.info.CodecName = fmt.Sprintf("Ogg stream %q", p[:min(len(p), 8)])
	}
	s.rate = uint64(max(s.info.SampleRate, 0))
	return nil
}

const (
	// commentHeaders is the header packets of a stream that has the one
	// that names the codec and the comments.
	commentHeaders = 2
	// maxSpeexHeaders bounds the packets a Speex stream puts before its
	// sound.
	maxSpeexHeaders = 64
)

// maxOggFLACHeaders stands for an unknown count of FLAC header
// packets: they run until the first frame.
const maxOggFLACHeaders = 1 << 16

// lastGranule is the granule position of serial's last page.
func (o *oggFile) lastGranule(serial uint32) (int64, error) {
	const step = windowSize
	for end := o.src.size; end > 0; end -= step - ogg.HeaderSize {
		start := max(end-step, 0)
		b, err := o.src.view(start, int(end-start))
		if err != nil {
			return 0, err
		}
		for at := len(b) - ogg.HeaderSize; at >= 0; at-- {
			if b[at] != 'O' || string(b[at:at+4]) != oggMagic || binary.LittleEndian.Uint32(b[at+14:]) != serial {
				continue
			}
			if g := intconv.Int64Bits(binary.LittleEndian.Uint64(b[at+6:])); g >= 0 {
				return g, nil
			}
		}
		if start == 0 {
			break
		}
	}
	return 0, nil
}

// restart positions the file at its start, its header packets to be
// skipped again.
func (o *oggFile) restart() {
	o.pos, o.queue = 0, o.queue[:0]
	for _, s := range o.streams {
		s.skip, s.prevBlock, s.last = len(s.headers), 0, oggNoGranule
		s.pending, s.resync, s.skipThrough, s.resume = s.pending[:0], false, -1, math.MinInt64
	}
}

func (o *oggFile) tracks() []Track { return o.infos }

func (o *oggFile) duration() time.Duration { return o.dur }

func (o *oggFile) next(selected []bool, _ []byte) (Packet, error) {
	for len(o.queue) == 0 {
		if o.pos >= o.src.size {
			for i, s := range o.streams {
				if selected[i] && len(s.pending) > 0 && !s.resync {
					return Packet{}, fmt.Errorf("the Ogg stream %08x ends inside a packet: %w", s.serial, ErrMalformed)
				}
			}
			return Packet{}, io.EOF
		}
		if err := o.readData(selected); err != nil {
			return Packet{}, err
		}
	}
	q := o.queue[0]
	o.queue = o.queue[1:]
	s := o.streams[q.track]
	pts := s.time(q.from)
	return Packet{
		Track: q.track, PTS: pts, Duration: s.time(q.to) - pts,
		Key: q.key, Data: o.arena[q.start:q.end],
	}, nil
}

// readData reads the next page and queues the packets it completes of
// the selected streams, timed from the page's granule position.
func (o *oggFile) readData(selected []bool) error {
	next, err := o.readPage(o.pos)
	if err != nil {
		return err
	}
	o.pos = next
	i, s := o.stream(o.serial)
	switch {
	case s == nil && o.flags&ogg.BOS != 0:
		return fmt.Errorf("the Ogg stream %08x begins at offset %d: %w", o.serial, o.pageOff, errChained)
	case s == nil:
		return fmt.Errorf("the Ogg page at offset %d of stream %08x, which never began: %w", o.pageOff, o.serial, ErrMalformed)
	case !selected[i] || s.codec == oggOther:
		s.pending, s.resync = s.pending[:0], false
		return nil
	}
	o.queue, o.arena = o.queue[:0], o.arena[:0]
	skipping := o.pageOff <= s.skipThrough
	err = o.eachPacket(s, func(p []byte) error {
		if s.skip > 0 {
			s.skip--
			return nil
		}
		if skipping || s.codec == oggTheora && theorahead.IsHeader(p) {
			return nil
		}
		dur, err := s.packetSamples(p)
		if err != nil {
			return fmt.Errorf("the Ogg stream %08x, page at offset %d: %w", s.serial, o.pageOff, err)
		}
		start := len(o.arena)
		o.arena = append(o.arena, p...)
		o.queue = append(o.queue, oggPacket{track: i, start: start, end: len(o.arena), to: dur, key: s.codec != oggTheora || theorahead.IsKeyframe(p)})
		return nil
	})
	if err != nil {
		return err
	}
	position := s.position(o.granule)
	if position == oggNoGranule {
		return nil
	}
	if skipping {
		s.last, s.prevBlock = position, 0
		return nil
	}
	if len(o.queue) == 0 {
		return nil
	}
	s.place(o.queue, position, o.flags&ogg.EOS != 0)
	s.last = position
	for len(o.queue) > 0 && o.queue[0].from < s.resume {
		o.queue = o.queue[1:]
	}
	return nil
}

// place turns the durations queued in to into the packets' positions:
// back from the page's, where the last packet ends, or, on the last
// page, which may end the stream early, on from the page before's, or
// from where the stream begins.
func (s *oggStream) place(queue []oggPacket, end int64, last bool) {
	at := s.last
	if at == oggNoGranule {
		at = s.begins
		var length int64
		for _, q := range queue {
			length += q.to
		}
		last = last && end-length < at
	}
	if last {
		for i := range queue {
			q := &queue[i]
			q.from = at
			at += q.to
			q.to = max(min(at, end), q.from)
		}
		return
	}
	at = end
	for i := len(queue) - 1; i >= 0; i-- {
		q := &queue[i]
		q.from, q.to = at-q.to, at
		at = q.from
	}
}

// packetSamples is how many samples packet p adds to its stream.
func (s *oggStream) packetSamples(p []byte) (int64, error) {
	switch s.codec {
	case oggOpus:
		n, ok := opustoc.Samples(p)
		if !ok {
			return 0, fmt.Errorf("an Opus packet of %d bytes without a valid TOC: %w", len(p), ErrMalformed)
		}
		return int64(n), nil
	case oggFLAC:
		h, err := flacstream.ParseHeader(p)
		if err != nil {
			return 0, fmt.Errorf("%w: %w", ErrMalformed, err)
		}
		return int64(h.BlockSize), nil
	case oggVorbis:
		block, err := s.modes.blockSize(p)
		if err != nil {
			return 0, err
		}
		n := 0
		if s.prevBlock > 0 {
			n = s.prevBlock/4 + block/4
		}
		s.prevBlock = block
		return int64(n), nil
	case oggTheora:
		return 1, nil
	case oggSpeex:
		return int64(s.speex.PacketSamples(p)), nil
	}
	return 0, nil
}

// buildIndex lists every page's offset, stream and position, and the
// Theora streams' keyframes.
func (o *oggFile) buildIndex() error {
	scans := make([]theoraScan, len(o.streams))
	var lacing [oggMaxSegments]byte
	for off := int64(0); off < o.src.size; {
		h, err := o.src.view(off, ogg.HeaderSize)
		if err != nil {
			return fmt.Errorf("the Ogg page at offset %d: %w", off, err)
		}
		if string(h[:4]) != oggMagic {
			return fmt.Errorf("no Ogg page at offset %d: %w", off, ErrMalformed)
		}
		nseg := int(h[26])
		granule := intconv.Int64Bits(binary.LittleEndian.Uint64(h[6:]))
		page := oggPage{off: off, serial: binary.LittleEndian.Uint32(h[14:]), position: granule}
		seg, err := o.src.view(off+ogg.HeaderSize, nseg)
		if err != nil {
			return fmt.Errorf("the Ogg page at offset %d: %w", off, err)
		}
		size := int64(ogg.HeaderSize + nseg)
		for _, l := range seg {
			size += int64(l)
		}
		if i, s := o.stream(page.serial); s != nil {
			page.position = s.position(granule)
			if s.codec == oggTheora {
				if err := scans[i].page(o.src, s, page, lacing[:copy(lacing[:], seg)]); err != nil {
					return err
				}
			}
		}
		o.index = append(o.index, page)
		off += size
	}
	return nil
}

// theoraScan finds a Theora stream's keyframes page by page, from the
// first byte of each packet.
type theoraScan struct {
	// open is set while a packet goes on from the page before; frame and
	// key say whether it is a frame and a keyframe, off the page it
	// starts on.
	open, frame, key bool
	off              int64
	// found are the keyframes the page completes, by the frame of the
	// page they are.
	found []oggKeyframe
}

func (t *theoraScan) page(src *source, s *oggStream, page oggPage, lacing []byte) error {
	at := page.off + ogg.HeaderSize + int64(len(lacing))
	t.found = t.found[:0]
	frames := int64(0)
	for i := 0; i < len(lacing); {
		start := at
		ends := false
		for !ends && i < len(lacing) {
			at += int64(lacing[i])
			ends = lacing[i] < oggMaxSegments
			i++
		}
		if !t.open {
			first, err := src.view(start, int(min(at-start, 1)))
			if err != nil {
				return fmt.Errorf("the Ogg page at offset %d: %w", page.off, err)
			}
			t.frame, t.key, t.off = !theorahead.IsHeader(first), theorahead.IsKeyframe(first), page.off
		}
		t.open = !ends
		if !ends || !t.frame {
			continue
		}
		if t.key {
			t.found = append(t.found, oggKeyframe{position: frames, off: t.off})
		}
		frames++
	}
	if page.position == oggNoGranule {
		return nil
	}
	for _, k := range t.found {
		k.position += page.position - frames
		s.keyframes = append(s.keyframes, k)
	}
	return nil
}

// seek starts each selected stream after its last page that ends at
// or before the time it is to resume from, the packets on that page
// and the pages before dropped, and a Theora one at its last keyframe
// presented by then.
func (o *oggFile) seek(track int, at time.Duration, selected []bool) error {
	if o.index == nil {
		if err := o.buildIndex(); err != nil {
			return err
		}
	}
	o.restart()
	main := o.streams[track]
	start, landed, ok := o.seekStream(main, at)
	if !ok {
		o.restart()
		return nil
	}
	for i, s := range o.streams {
		if i == track || !selected[i] || s.codec == oggOther {
			continue
		}
		off, _, ok := o.seekStream(s, landed-s.info.SeekPreRoll)
		if !ok {
			if main.codec != oggTheora {
				o.restart()
				return nil
			}
			off = 0
		}
		start = min(start, off)
	}
	o.pos = start
	return nil
}

// seekStream readies s to resume at t, and returns the offset to read it
// from and the time it resumes at; ok is false for a stream to be read
// from its start.
func (o *oggFile) seekStream(s *oggStream, t time.Duration) (off int64, landed time.Duration, ok bool) {
	if s.codec == oggTheora {
		i := sort.Search(len(s.keyframes), func(i int) bool { return s.time(s.keyframes[i].position) > t }) - 1
		if i < 0 {
			return 0, 0, false
		}
		k := s.keyframes[i]
		s.skip, s.skipThrough, s.resume = 0, k.off-1, k.position
		return k.off, s.time(k.position), true
	}
	target := intconv.Clamp[int64](timeToTicks(t, s.rate)) + s.offset
	found, last := -1, -1
	for i, p := range o.index {
		if p.serial != s.serial || p.position == oggNoGranule || p.position <= s.offset {
			continue
		}
		if p.position <= target {
			found = i
		}
		last = i
	}
	if found == last {
		found = o.previousPage(s, last)
	}
	if found < 0 {
		return 0, 0, false
	}
	p := o.index[found]
	s.skip, s.skipThrough = 0, p.off
	return p.off, s.time(p.position), true
}

// previousPage is the index of the page of stream s before the one at
// index i that ends a packet past the stream's start, -1 when there is
// none.
func (o *oggFile) previousPage(s *oggStream, i int) int {
	for i--; i >= 0; i-- {
		if p := o.index[i]; p.serial == s.serial && p.position != oggNoGranule && p.position > s.offset {
			return i
		}
	}
	return -1
}

func (o *oggFile) metadata() *metadata { return &o.meta }

// theoraTrack is the track of a Theora stream.
func theoraTrack(index int, info theorahead.Info) Track {
	t := Track{Index: index, Kind: Video, Codec: Theora, CodecName: "theora", Width: info.Width, Height: info.Height}
	if info.AspectNum > 0 && info.AspectDen > 0 {
		x, y := uint64(info.Width)*uint64(info.AspectNum), uint64(info.Height)*uint64(info.AspectDen) //nolint:gosec // a picture's size is positive
		g := gcd(x, y)
		t.AspectX, t.AspectY = int(x/g), int(y/g) //nolint:gosec // at most 48 bits
	}
	// The codes of ISO/IEC 23091-2 for the colour spaces of the Theora I
	// specification's section 4.3: both take BT.709's transfer function
	// and BT.601's matrix.
	switch info.ColorSpace {
	case theorahead.Color470M:
		t.ColorPrimaries, t.TransferCharacteristics, t.MatrixCoefficients = 4, 1, 6
	case theorahead.Color470BG:
		t.ColorPrimaries, t.TransferCharacteristics, t.MatrixCoefficients = 5, 1, 5
	}
	return t
}
