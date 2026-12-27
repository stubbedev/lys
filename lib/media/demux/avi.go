package demux

import (
	"encoding/binary"
	"fmt"
	"io"
	"sort"
	"time"

	"github.com/stubbedev/lys/lib/filemagic"
	"github.com/stubbedev/lys/lib/internal/nal"
	"github.com/stubbedev/lys/lib/media/internal/msmpeg4head"
	"github.com/stubbedev/lys/lib/media/vp6/vp6head"
)

const (
	aviForm        = "AVI "
	aviExtension   = "AVIX"
	aviListHeader  = 4
	aviStrhSize    = 48
	aviContainer   = "AVI"
	aviMaxStreams  = 100
	aviMaxPackets  = 1 << 22
	aviVideoStream = "vids"
	aviAudioStream = "auds"
	// aviStreamDigits is the two ASCII digits a movi chunk's ID opens
	// with, naming its stream.
	aviStreamDigits = 2
	// aviIndexEntry is an idx1 entry's size: the chunk's ID, flags,
	// offset and size.
	aviIndexEntry = 16
	aviKeyframe   = 0x10
)

// aviStream is one stream of an AVI file: its track, its clock (the
// strh's rate and scale), and what times its chunks: the sample size
// of an audio stream's bytes, and the chunks or samples before the one
// read next.
type aviStream struct {
	track      Track
	scale      uint32
	rate       uint32
	sampleSize int64
	before     int64
	packets    []int
	// mpeg is an MPEG audio stream's chunks, nil for any other.
	mpeg *mpegStream
}

// aviPacket is one chunk of a stream's data: where it lies, whose it
// is, when it presents and for how long, and whether a decoder can start
// at it.
type aviPacket struct {
	off    int64
	size   int64
	stream int
	pts    time.Duration
	dur    time.Duration
	key    bool
	// unlisted is a video chunk no index says is a keyframe or not.
	unlisted bool
	// spans are the runs of chunks an MPEG audio frame lies in when it
	// crosses chunks, nil when it lies in one at off.
	spans []aviSpan
}

// aviFile is an AVI file, OpenDML's extensions included: its streams
// from the hdrl list, and every chunk of their data in file order,
// indexed when it opens by one walk of the movi lists' chunk headers.
// The keyframes are those the idx1 index flags; a chunk past the ones it
// lists, or of a file without one, is one unless its picture predicts from
// others.
type aviFile struct {
	src *source
	// movi is where the first movi list's type lies, which idx1
	// offsets count from, moviEnd where that list ends, and idx1 the
	// index, nil if the file has none.
	movi, moviEnd int64
	idx1          []byte
	streams       []*aviStream
	info          []Track
	packets       []aviPacket
	pos           int
	dur           time.Duration
	meta          metadata
}

// openAVI reads a RIFF AVI file and the RIFF AVIX files OpenDML appends
// past 1 GiB.
func openAVI(src *source) (*aviFile, error) {
	f := &aviFile{src: src}
	err := eachChunk(src, 0, binary.LittleEndian, headerSize, func(c riffChunk) (bool, error) {
		if c.id != filemagic.RIFF || c.size < aviListHeader {
			return false, nil
		}
		form, err := src.view(c.data, aviListHeader)
		if err != nil {
			return false, err
		}
		switch string(form) {
		case aviForm:
			return false, f.readRIFF(c, true)
		case aviExtension:
			return false, f.readRIFF(c, false)
		}
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	if f.streams == nil {
		return nil, fmt.Errorf("an AVI file without its hdrl list: %w", ErrMalformed)
	}
	for n, s := range f.streams {
		if s.mpeg == nil {
			continue
		}
		if err := f.repacketise(n); err != nil {
			return nil, fmt.Errorf("stream %d: %w", n, err)
		}
	}
	f.order()
	if err := f.flagKeyframes(); err != nil {
		return nil, err
	}
	f.info = make([]Track, len(f.streams))
	for i, s := range f.streams {
		s.track.Index = i
		s.track.Duration = s.time(s.before)
		f.info[i] = s.track
		f.dur = max(f.dur, s.track.Duration)
	}
	return f, nil
}

// readRIFF reads the lists of one RIFF chunk: the hdrl of the first,
// the movi of each.
func (f *aviFile) readRIFF(riff riffChunk, first bool) error {
	return aviChunks(f.src, riff.data+aviListHeader, riff.data+riff.size, func(c riffChunk, list string) error {
		switch {
		case c.id == "LIST" && list == "hdrl" && first && f.streams == nil:
			return f.readHeader(c)
		case c.id == "LIST" && list == "movi":
			if f.streams == nil {
				return fmt.Errorf("a movi list at offset %d before the hdrl: %w", c.data, ErrMalformed)
			}
			if first && f.movi == 0 {
				f.movi, f.moviEnd = c.data, c.data+c.size
			}
			return f.readMovi(c)
		case c.id == "idx1" && first && f.idx1 == nil:
			b, err := f.src.load(c.data, c.size, "idx1 chunk")
			f.idx1 = b
			return err
		}
		return nil
	})
}

// aviChunks calls fn with each chunk from off to end, and the list type
// of those that are lists; a chunk running past end is malformed.
func aviChunks(src *source, off, end int64, fn func(c riffChunk, list string) error) error {
	for off+chunkHeaderSize <= end {
		h, err := src.view(off, chunkHeaderSize)
		if err != nil {
			return err
		}
		c := riffChunk{id: string(h[:4]), data: off + chunkHeaderSize, size: int64(binary.LittleEndian.Uint32(h[4:]))}
		if c.size > end-c.data {
			return fmt.Errorf("chunk %q of %d bytes at offset %d past its list's end at %d: %w", c.id, c.size, off, end, ErrMalformed)
		}
		list := ""
		if c.id == "LIST" {
			if c.size < aviListHeader {
				return fmt.Errorf("a LIST of %d bytes at offset %d: %w", c.size, off, ErrMalformed)
			}
			t, err := src.view(c.data, aviListHeader)
			if err != nil {
				return err
			}
			list = string(t)
		}
		if err := fn(c, list); err != nil {
			return err
		}
		off = c.next()
	}
	return nil
}

// readHeader reads the hdrl list: a stream of each strl list in it.
func (f *aviFile) readHeader(hdrl riffChunk) error {
	f.streams = []*aviStream{}
	return aviChunks(f.src, hdrl.data+aviListHeader, hdrl.data+hdrl.size, func(c riffChunk, list string) error {
		if c.id != "LIST" || list != "strl" {
			return nil
		}
		if len(f.streams) == aviMaxStreams {
			return fmt.Errorf("more than %d streams: %w", aviMaxStreams, ErrMalformed)
		}
		s, err := f.readStream(c)
		if err != nil {
			return fmt.Errorf("stream %d: %w", len(f.streams), err)
		}
		f.streams = append(f.streams, s)
		return nil
	})
}

// readStream reads one strl list: its strh header and its strf format.
func (f *aviFile) readStream(strl riffChunk) (*aviStream, error) {
	var strh, strf []byte
	err := aviChunks(f.src, strl.data+aviListHeader, strl.data+strl.size, func(c riffChunk, _ string) error {
		var err error
		switch c.id {
		case "strh":
			strh, err = f.src.load(c.data, c.size, "strh chunk")
		case "strf":
			strf, err = f.src.load(c.data, c.size, "strf chunk")
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if len(strh) < aviStrhSize {
		return nil, fmt.Errorf("a strh of %d bytes: %w", len(strh), ErrMalformed)
	}
	s := &aviStream{
		scale:      binary.LittleEndian.Uint32(strh[20:]),
		rate:       binary.LittleEndian.Uint32(strh[24:]),
		sampleSize: int64(binary.LittleEndian.Uint32(strh[44:])),
	}
	if s.scale == 0 || s.rate == 0 {
		return nil, fmt.Errorf("a clock of %d/%d: %w", s.scale, s.rate, ErrMalformed)
	}
	switch kind, handler := string(strh[:4]), string(strh[4:8]); kind {
	case aviVideoStream:
		format, ok := parseBitmapFormat(strf)
		if !ok {
			return nil, fmt.Errorf("a video format of %d bytes: %w", len(strf), ErrMalformed)
		}
		if codec, name := videoFourCC(format.tag); codec == Unknown && name == "" {
			if codec, _ := videoFourCC(handler); codec != Unknown {
				format.tag = handler
			}
		}
		s.track = Track{Kind: Video, Width: format.width, Height: format.height}
		format.describe(&s.track, aviContainer)
	case aviAudioStream:
		w, err := parseWaveFormat(strf)
		if err != nil {
			return nil, err
		}
		s.track = Track{Kind: Audio, Codec: Unknown, CodecName: fmt.Sprintf("WAVE format 0x%04x", w.tag), SampleRate: w.rate, Channels: w.channels, Speakers: w.speakers}
		switch w.tag {
		case aviMP3:
			s.track.Codec, s.mpeg = MP3, &mpegStream{}
		case aviMP2:
			s.track.Codec, s.mpeg = MP2, &mpegStream{}
		}
		if w.describeWMA(&s.track) {
			if s.track.Config, err = waveExtra(strf); err != nil {
				return nil, err
			}
		}
		if sample := w.sample(); sample.Valid() {
			if err := checkPCMLayout(w.rate, w.channels); err != nil {
				return nil, err
			}
			s.track.Codec, s.track.Sample = PCM, sample
			s.sampleSize, s.scale, s.rate = int64(w.blockAlign), 1, uint32(w.rate) //nolint:gosec // checkPCMLayout bounds the rate
		}
	default:
		s.track = Track{Kind: Other, CodecName: fmt.Sprintf("AVI %q stream", kind)}
	}
	return s, nil
}

// readMovi indexes a movi list's chunks, and those of its rec lists.
func (f *aviFile) readMovi(movi riffChunk) error {
	return aviChunks(f.src, movi.data+aviListHeader, movi.data+movi.size, func(c riffChunk, list string) error {
		if c.id == "LIST" {
			if list != "rec " {
				return nil
			}
			return f.readMovi(c)
		}
		n, ok := streamNumber(c.id)
		if !ok || n >= len(f.streams) {
			return nil
		}
		if len(f.packets) == aviMaxPackets {
			return fmt.Errorf("more than %d chunks: %w", aviMaxPackets, ErrMalformed)
		}
		s := f.streams[n]
		if s.mpeg != nil {
			if len(s.mpeg.chunks) == aviMaxPackets {
				return fmt.Errorf("more than %d chunks: %w", aviMaxPackets, ErrMalformed)
			}
			s.mpeg.add(aviSpan{off: c.data, size: c.size})
			return nil
		}
		units := int64(1)
		if s.sampleSize > 0 {
			units = c.size / s.sampleSize
		}
		start := s.before
		s.before += units
		if c.size == 0 {
			// The picture before goes on.
			if len(s.packets) > 0 {
				last := &f.packets[s.packets[len(s.packets)-1]]
				last.dur = s.time(s.before) - last.pts
			}
			return nil
		}
		s.packets = append(s.packets, len(f.packets))
		f.packets = append(f.packets, aviPacket{off: c.data, size: c.size, stream: n, pts: s.time(start), dur: s.time(s.before) - s.time(start), key: true})
		return nil
	})
}

// streamNumber is the stream a movi chunk's ID names in its two digits.
func streamNumber(id string) (int, bool) {
	n := 0
	for _, c := range id[:aviStreamDigits] {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

// time is units of the stream's clock as a duration.
func (s *aviStream) time(units int64) time.Duration {
	return ticksToTime(units*int64(s.scale), uint64(s.rate))
}

func (f *aviFile) tracks() []Track { return f.info }

func (f *aviFile) duration() time.Duration { return f.dur }

func (f *aviFile) vfw(int) bool { return true }

func (f *aviFile) rewind() { f.pos = 0 }

func (f *aviFile) next(selected []bool, buf []byte) (Packet, error) {
	for ; f.pos < len(f.packets); f.pos++ {
		p := f.packets[f.pos]
		if !selected[p.stream] {
			continue
		}
		data, err := f.packetData(&p, buf)
		if err != nil {
			return Packet{}, err
		}
		f.pos++
		return Packet{Track: p.stream, PTS: p.pts, Duration: p.dur, Key: f.keyframe(&p), Data: data}, nil
	}
	return Packet{}, io.EOF
}

// packetData appends p's bytes to buf, from each span it crosses.
func (f *aviFile) packetData(p *aviPacket, buf []byte) ([]byte, error) {
	if p.spans == nil {
		return f.src.appendAt(buf, p.off, p.size)
	}
	for _, s := range p.spans {
		var err error
		if buf, err = f.src.appendAt(buf, s.off, s.size); err != nil {
			return nil, err
		}
	}
	return buf, nil
}

// order puts the packets in file order, MPEG audio frames by where they
// start, and indexes each stream's.
func (f *aviFile) order() {
	sort.SliceStable(f.packets, func(i, j int) bool { return f.packets[i].off < f.packets[j].off })
	for _, s := range f.streams {
		s.packets = s.packets[:0]
	}
	for i, p := range f.packets {
		s := f.streams[p.stream]
		s.packets = append(s.packets, i)
	}
}

// seek starts at the track's last keyframe presented at or before t, its
// first chunk for a t before any; the other streams resume at their
// chunks after it.
func (f *aviFile) seek(track int, t time.Duration, _ []bool) error {
	s := f.streams[track]
	if len(s.packets) == 0 {
		return fmt.Errorf("no chunks of stream %d: %w", track, io.EOF)
	}
	i := max(sort.Search(len(s.packets), func(i int) bool { return f.packets[s.packets[i]].pts > t })-1, 0)
	for i > 0 && !f.keyframe(&f.packets[s.packets[i]]) {
		i--
	}
	f.pos = s.packets[i]
	return nil
}

// flagKeyframes marks the video chunks idx1 lists keyframes or not by
// its flags, the others of the first movi list not at all; every sound
// packet is a keyframe. idx1 counts its
// offsets from the first movi list's type, or, as some writers did,
// from the file's start: the first entry tells which.
func (f *aviFile) flagKeyframes() error {
	if f.idx1 == nil {
		for i, p := range f.packets {
			f.packets[i].unlisted = f.streams[p.stream].track.Kind == Video
		}
		return nil
	}
	if len(f.idx1)%aviIndexEntry != 0 {
		return fmt.Errorf("an idx1 of %d bytes: %w", len(f.idx1), ErrMalformed)
	}
	at := make(map[int64]int, len(f.packets))
	for i, p := range f.packets {
		at[p.off] = i
	}
	base := f.movi
	if len(f.idx1) > 0 {
		if _, ok := at[base+int64(binary.LittleEndian.Uint32(f.idx1[8:]))+chunkHeaderSize]; !ok {
			base = 0
		}
	}
	listed := make([]bool, len(f.packets))
	keys := make([]bool, len(f.packets))
	for e := f.idx1; len(e) > 0; e = e[aviIndexEntry:] {
		i, ok := at[base+int64(binary.LittleEndian.Uint32(e[8:]))+chunkHeaderSize]
		if !ok {
			continue
		}
		listed[i], keys[i] = true, binary.LittleEndian.Uint32(e[4:])&aviKeyframe != 0
	}
	for i, p := range f.packets {
		if f.streams[p.stream].track.Kind != Video {
			continue
		}
		if listed[i] || p.off < f.moviEnd {
			f.packets[i].key = keys[i]
			continue
		}
		f.packets[i].unlisted = true
	}
	return nil
}

// aviPictureHead is how much of a chunk is searched for its picture's
// header, past the headers of the sequence.
const aviPictureHead = 4096

// keyframe reports whether a decoder can start at p, from the type of its
// picture where no index lists it.
func (f *aviFile) keyframe(p *aviPacket) bool {
	if !p.unlisted {
		return p.key
	}
	track := &f.streams[p.stream].track
	codec := track.Codec
	if codec != MPEG2 && codec != MPEG4 && codec != MSMPEG4 && codec != H264 && codec != VP6 {
		return true
	}
	head, err := f.src.upTo(p.off, int(min(p.size, aviPictureHead)))
	if err != nil {
		return false
	}
	if version, ok := msmpeg4head.Of(track.CodecName); ok {
		return version.Keyframe(head)
	}
	if flavour, ok := vp6head.FlavourOf(track.CodecName); ok {
		return flavour.IsKeyframeStart(head)
	}
	intra := false
	startUnits(head, func(_ int, unit []byte) bool {
		switch {
		case codec == MPEG4 && len(unit) > 1 && unit[0] == mpeg4VOP:
			intra = unit[1]>>6 == 0
		case codec == MPEG2 && len(unit) > 2 && unit[0] == mpeg2Picture:
			intra = unit[2]>>3&7 == mpeg2IntraPicture
		case codec == H264 && len(unit) > 0 && nal.H264Type(unit) == nal.H264NALIDR:
			intra = true
		default:
			return true
		}
		return false
	})
	return intra
}

func (f *aviFile) metadata() *metadata { return &f.meta }
