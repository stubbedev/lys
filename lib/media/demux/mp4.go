package demux

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"slices"
	"sort"
	"time"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/internal/isobmff"
	"github.com/stubbedev/lys/lib/media/lpcm"
	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// mp4TopLevel are box types an MP4 file starts with.
var mp4TopLevel = []string{"ftyp", "styp", "moov", "mdat", "free", "skip", "wide", "pnot", "uuid"}

func isMP4Box(typ []byte) bool { return slices.Contains(mp4TopLevel, string(typ)) }

// mp4Sample is one sample of the index: where its bytes are, when it
// decodes and presents in its track's ticks, and whether it is a sync
// sample.
type mp4Sample struct {
	off  int64
	dts  int64
	cts  int32
	size uint32
	dur  uint32
	key  bool
}

func (s *mp4Sample) pts() int64 { return s.dts + int64(s.cts) }

type mp4Defaults struct {
	dur, size, flags uint32
}

// mp4Edit is one entry of a track's edit list (ISO/IEC 14496-12
// 8.6.6): a media segment, or an empty edit that leaves a gap in the
// presentation timeline.
type mp4Edit struct {
	// presStart and dur are the entry's position and length in the
	// presentation timeline.
	presStart time.Duration
	dur       time.Duration
	// mediaStart and mediaDur are the segment's first media tick and
	// its length in media ticks; -1 for an unbounded segment.
	mediaStart int64
	mediaDur   int64
	empty      bool
}

type mp4Track struct {
	info      Track
	id        uint32
	timescale uint64
	// shift is the edit list's media time, subtracted from every
	// timestamp, and delay its leading empty edit.
	shift   int64
	delay   time.Duration
	edits   []mp4Edit
	enabled bool
	trex    mp4Defaults
	samples []mp4Sample
	nextDTS int64
	cursor  int
	stbl    []byte
}

func (t *mp4Track) time(ticks int64) time.Duration {
	if len(t.edits) == 0 {
		return ticksToTime(ticks-t.shift, t.timescale) + t.delay
	}
	var first, last *mp4Edit
	for i := range t.edits {
		e := &t.edits[i]
		if e.empty {
			continue
		}
		if first == nil {
			first = e
		}
		last = e
		if ticks >= e.mediaStart && (e.mediaDur < 0 || ticks < e.mediaStart+e.mediaDur) {
			return e.presStart + ticksToTime(ticks-e.mediaStart, t.timescale)
		}
	}
	if first == nil {
		return t.delay
	}
	if ticks < first.mediaStart {
		// Encoder priming before the first edit's media time keeps its
		// negative presentation time, as CodecDelay states it.
		return first.presStart + ticksToTime(ticks-first.mediaStart, t.timescale)
	}
	return last.presStart + ticksToTime(ticks-last.mediaStart, t.timescale)
}

type mp4File struct {
	src      *source
	trs      []*mp4Track
	infos    []Track
	movieDur time.Duration
	meta     metadata
}

// box is an ISO BMFF box: its type and payload.
type box struct {
	typ     string
	payload []byte
}

// eachBox calls fn for each box in b, failing on a box whose size runs
// past b.
func eachBox(b []byte, fn func(box) error) error {
	for len(b) > 0 {
		if len(b) < 8 {
			return fmt.Errorf("%d bytes left, short of a box header: %w", len(b), ErrMalformed)
		}
		size, hdr := uint64(binary.BigEndian.Uint32(b)), 8
		typ := string(b[4:8])
		switch size {
		case 0:
			size = uint64(len(b))
		case 1:
			if len(b) < 16 {
				return fmt.Errorf("box %q: short of its 64-bit size: %w", typ, ErrMalformed)
			}
			size, hdr = binary.BigEndian.Uint64(b[8:]), 16
		}
		if size < uint64(hdr) || size > uint64(len(b)) {
			return fmt.Errorf("box %q of %d bytes in %d: %w", typ, size, len(b), ErrMalformed)
		}
		if err := fn(box{typ: typ, payload: b[hdr:size]}); err != nil {
			return err
		}
		b = b[size:]
	}
	return nil
}

// child is the payload of b's first child box of type typ, nil when
// there is none.
func child(b []byte, typ string) ([]byte, error) {
	var found []byte
	err := eachBox(b, func(x box) error {
		if found == nil && x.typ == typ {
			found = x.payload
		}
		return nil
	})
	return found, err
}

func openMP4(src *source) (*mp4File, error) {
	m := &mp4File{src: src}
	var moov []byte
	type moof struct {
		off int64
		b   []byte
	}
	var moofs []moof
	for off := int64(0); off < src.size; {
		h, err := src.upTo(off, 16)
		if err != nil {
			return nil, err
		}
		if len(h) < 8 {
			return nil, fmt.Errorf("%d bytes at offset %d, short of a box header: %w", len(h), off, ErrMalformed)
		}
		size, hdr := int64(binary.BigEndian.Uint32(h)), int64(8)
		typ := string(h[4:8])
		switch size {
		case 0:
			size = src.size - off
		case 1:
			if len(h) < 16 {
				return nil, fmt.Errorf("box %q at offset %d: short of its 64-bit size: %w", typ, off, ErrMalformed)
			}
			large := binary.BigEndian.Uint64(h[8:])
			if large > math.MaxInt64 {
				return nil, fmt.Errorf("box %q at offset %d of %d bytes: %w", typ, off, large, ErrMalformed)
			}
			size, hdr = int64(large), 16
		}
		if size < hdr || size > src.size-off {
			return nil, fmt.Errorf("box %q at offset %d of %d bytes in a %d-byte file: %w", typ, off, size, src.size, ErrMalformed)
		}
		switch typ {
		case "moov":
			if moov != nil {
				return nil, fmt.Errorf("second moov at offset %d: %w", off, ErrMalformed)
			}
			if moov, err = src.load(off+hdr, size-hdr, "moov"); err != nil {
				return nil, err
			}
		case "moof":
			b, err := src.load(off+hdr, size-hdr, "moof")
			if err != nil {
				return nil, err
			}
			moofs = append(moofs, moof{off: off, b: b})
		}
		off += size
	}
	if moov == nil {
		return nil, fmt.Errorf("no moov box: %w", ErrMalformed)
	}
	if err := m.parseMoov(moov); err != nil {
		return nil, err
	}
	for _, f := range moofs {
		if err := m.parseMoof(f.off, f.b); err != nil {
			return nil, fmt.Errorf("moof at offset %d: %w", f.off, err)
		}
	}
	for _, t := range m.trs {
		t.applyEditList()
	}
	enabled := make([]*mp4Track, 0, len(m.trs))
	for _, t := range m.trs {
		if t.enabled {
			enabled = append(enabled, t)
		}
	}
	if len(enabled) > 0 {
		m.trs = enabled
	}
	m.infos = make([]Track, len(m.trs))
	for i, t := range m.trs {
		t.info.Index = i
		if t.info.Duration == 0 && len(t.samples) > 0 {
			last := &t.samples[len(t.samples)-1]
			t.info.Duration = t.time(last.pts() + int64(last.dur))
		}
		m.infos[i] = t.info
	}
	return m, nil
}

func (m *mp4File) parseMoov(moov []byte) error {
	var movieScale uint64
	err := eachBox(moov, func(x box) error {
		switch x.typ {
		case "mvhd":
			f := fields{b: x.payload}
			v := f.u8()
			f.skip(3)
			var dur uint64
			if v == 1 {
				f.skip(16)
				movieScale = uint64(f.u32())
				dur = f.u64()
			} else {
				f.skip(8)
				movieScale = uint64(f.u32())
				dur = uint64(f.u32())
			}
			if f.short || movieScale == 0 {
				return fmt.Errorf("mvhd: timescale %d: %w", movieScale, ErrMalformed)
			}
			if dur != math.MaxUint32 && dur != math.MaxUint64 {
				m.movieDur = ticksToTime(intconv.Clamp[int64](dur), movieScale)
			}
		case "udta":
			return eachBox(trimQuickTimeEnd(x.payload), func(y box) error {
				if y.typ != "meta" {
					return nil
				}
				return m.parseMeta(y.payload)
			})
		case "meta":
			return m.parseMeta(x.payload)
		case "trak":
			if movieScale == 0 {
				return fmt.Errorf("trak before mvhd: %w", ErrMalformed)
			}
			t, err := parseTrak(x.payload, movieScale)
			if err != nil {
				return fmt.Errorf("trak %d: %w", len(m.trs), err)
			}
			t.info.Index = len(m.trs)
			m.trs = append(m.trs, t)
		case "mvex":
			return eachBox(x.payload, func(y box) error {
				if y.typ != "trex" {
					return nil
				}
				f := fields{b: y.payload}
				f.skip(4)
				id := f.u32()
				f.skip(4)
				d := mp4Defaults{dur: f.u32(), size: f.u32(), flags: f.u32()}
				if f.short {
					return fmt.Errorf("trex: %w", ErrMalformed)
				}
				if t := m.track(id); t != nil {
					t.trex = d
				}
				return nil
			})
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(m.trs) == 0 {
		return fmt.Errorf("moov has no tracks: %w", ErrMalformed)
	}
	for _, t := range m.trs {
		if err := t.indexSampleTable(m.src.size); err != nil {
			return fmt.Errorf("track %d: %w", t.info.Index, err)
		}
	}
	return nil
}

func (m *mp4File) track(id uint32) *mp4Track {
	for _, t := range m.trs {
		if t.id == id {
			return t
		}
	}
	return nil
}

func parseTrak(trak []byte, movieScale uint64) (*mp4Track, error) {
	t := &mp4Track{}
	err := eachBox(trak, func(x box) error {
		switch x.typ {
		case "tkhd":
			f := fields{b: x.payload}
			v := f.u8()
			flags := uint32(f.u8())<<16 | uint32(f.u8())<<8 | uint32(f.u8())
			if v == 1 {
				f.skip(16)
			} else {
				f.skip(8)
			}
			t.id = f.u32()
			if f.short {
				return fmt.Errorf("tkhd: %w", ErrMalformed)
			}
			t.enabled = flags&1 != 0
			f.skip(4)
			if v == 1 {
				f.skip(8)
			} else {
				f.skip(4)
			}
			f.skip(16)
			var matrix [9]int32
			for i := range matrix {
				matrix[i] = intconv.Int32Bits(f.u32())
			}
			if f.short {
				return fmt.Errorf("tkhd: %w", ErrMalformed)
			}
			t.info.Rotation = trackRotation(matrix)
		case "edts":
			elst, err := child(x.payload, "elst")
			if err != nil || elst == nil {
				return err
			}
			return t.parseEditList(elst, movieScale)
		case "mdia":
			return t.parseMdia(x.payload)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if t.timescale == 0 {
		return nil, fmt.Errorf("no mdhd: %w", ErrMalformed)
	}
	t.prepareEdits()
	t.info.CodecDelay = ticksToTime(t.shift, t.timescale)
	return t, nil
}

func (t *mp4Track) parseEditList(elst []byte, movieScale uint64) error {
	f := fields{b: elst}
	v := f.u8()
	f.skip(3)
	n := f.u32()
	if f.short || (v != 0 && v != 1) {
		return fmt.Errorf("elst version %d of %d bytes: %w", v, len(elst), ErrMalformed)
	}
	entry := 12
	if v == 1 {
		entry = 20
	}
	if uint64(n)*uint64(entry) > uint64(len(f.b)) {
		return fmt.Errorf("elst of %d entries in %d bytes: %w", n, len(f.b), ErrMalformed)
	}
	var pres time.Duration
	mediaSeen := false
	for range n {
		var dur uint64
		var media int64
		if v == 1 {
			dur, media = f.u64(), intconv.Int64Bits(f.u64())
		} else {
			dur, media = uint64(f.u32()), int64(intconv.Int32Bits(f.u32()))
		}
		f.skip(4)
		if dur > math.MaxInt64 {
			return fmt.Errorf("elst entry duration %d: %w", dur, ErrMalformed)
		}
		if media < -1 {
			return fmt.Errorf("elst entry media time %d: %w", media, ErrMalformed)
		}
		d := ticksToTime(intconv.Clamp[int64](dur), movieScale)
		if d > math.MaxInt64-pres {
			return fmt.Errorf("elst entries past %v: %w", pres, ErrMalformed)
		}
		e := mp4Edit{presStart: pres, dur: d, mediaStart: media, mediaDur: -1, empty: media == -1}
		if e.empty {
			if !mediaSeen {
				t.delay += d
			}
		} else if !mediaSeen {
			mediaSeen = true
			t.shift = media
		}
		t.edits = append(t.edits, e)
		pres += d
	}
	return nil
}

// prepareEdits finishes the edit list once the media timescale is known.
func (t *mp4Track) prepareEdits() {
	for i := range t.edits {
		e := &t.edits[i]
		if e.empty {
			continue
		}
		if e.dur == 0 {
			e.mediaDur = -1
			continue
		}
		m := timeToTicks(e.dur, t.timescale)
		if m == 0 {
			m = 1
		}
		if m > math.MaxInt64 {
			e.mediaDur = math.MaxInt64
		} else {
			e.mediaDur = int64(m)
		}
	}
}

// applyEditList trims the samples an edit list leaves out of the
// presentation, keeping encoder priming before the first media edit,
// and sets the track's presentation duration.
func (t *mp4Track) applyEditList() {
	if len(t.edits) == 0 {
		return
	}
	var first *mp4Edit
	for i := range t.edits {
		if !t.edits[i].empty {
			first = &t.edits[i]
			break
		}
	}
	if first == nil {
		t.samples = nil
		return
	}
	kept := t.samples[:0]
	for i := range t.samples {
		s := &t.samples[i]
		pts := s.pts()
		if pts < first.mediaStart {
			kept = append(kept, *s)
			continue
		}
		for j := range t.edits {
			e := &t.edits[j]
			if e.empty {
				continue
			}
			if pts >= e.mediaStart && (e.mediaDur < 0 || pts < e.mediaStart+e.mediaDur) {
				kept = append(kept, *s)
				break
			}
		}
	}
	t.samples = kept
	last := &t.edits[len(t.edits)-1]
	if last.dur > 0 {
		t.info.Duration = last.presStart + last.dur
	} else if t.info.Duration > 0 || len(t.samples) > 0 {
		// An unbounded final edit presents the rest of the media.
		for i := len(t.edits) - 1; i >= 0; i-- {
			if e := &t.edits[i]; !e.empty && e.mediaDur < 0 {
				if len(t.samples) > 0 {
					end := &t.samples[len(t.samples)-1]
					t.info.Duration = t.time(end.pts() + int64(end.dur))
				}
				break
			}
		}
	}
}

func (t *mp4Track) parseMdia(mdia []byte) error {
	var handler string
	var minf []byte
	err := eachBox(mdia, func(x box) error {
		switch x.typ {
		case "mdhd":
			f := fields{b: x.payload}
			v := f.u8()
			f.skip(3)
			var dur uint64
			if v == 1 {
				f.skip(16)
				t.timescale = uint64(f.u32())
				dur = f.u64()
			} else {
				f.skip(8)
				t.timescale = uint64(f.u32())
				dur = uint64(f.u32())
			}
			if f.short || t.timescale == 0 {
				return fmt.Errorf("mdhd: timescale %d: %w", t.timescale, ErrMalformed)
			}
			if dur != 0 && dur != math.MaxUint32 && dur != math.MaxUint64 {
				t.info.Duration = ticksToTime(intconv.Clamp[int64](dur), t.timescale)
			}
		case "hdlr":
			f := fields{b: x.payload}
			f.skip(8)
			handler = string(f.take(4))
		case "minf":
			minf = x.payload
		}
		return nil
	})
	if err != nil {
		return err
	}
	switch handler {
	case "vide":
		t.info.Kind = Video
	case "soun":
		t.info.Kind = Audio
	case "subt", "text", "sbtl":
		t.info.Kind = Subtitle
	}
	if minf == nil {
		return fmt.Errorf("no minf: %w", ErrMalformed)
	}
	stbl, err := child(minf, "stbl")
	if err != nil {
		return err
	}
	if stbl == nil {
		return fmt.Errorf("no stbl: %w", ErrMalformed)
	}
	t.stbl = stbl
	stsd, err := child(stbl, "stsd")
	if err != nil {
		return err
	}
	if len(stsd) < 8 {
		return fmt.Errorf("stsd of %d bytes: %w", len(stsd), ErrMalformed)
	}
	if binary.BigEndian.Uint32(stsd[4:]) == 0 {
		return fmt.Errorf("stsd has no sample entry: %w", ErrMalformed)
	}
	return eachBox(stsd[8:], func(x box) error {
		if t.info.CodecName != "" {
			return nil
		}
		return t.parseSampleEntry(x)
	})
}

func mp4Codec(kind Kind, sampleEntry string) Codec {
	switch kind {
	case Audio:
		switch sampleEntry {
		case "Opus":
			return Opus
		case "mp4a":
			return AAC
		case "fLaC":
			return FLAC
		case ".mp3":
			return MP3
		case ".mp1", ".mp2":
			return MP2
		case "alac":
			return ALAC
		case "ac-3":
			return AC3
		case "ec-3":
			return EAC3
		case "samr":
			return AMR
		}
		return Unknown
	case Video:
		return mp4VideoCodec(sampleEntry)
	}
	return Unknown
}

func mp4VideoCodec(sampleEntry string) Codec {
	switch sampleEntry {
	case "avc1", "avc3":
		return H264
	case "hvc1", "hev1", "dvh1", "dvhe":
		return H265
	case "av01":
		return AV1
	case "vp08":
		return VP8
	case "vp09":
		return VP9
	case "apco", "apcs", "apcn", "apch", "ap4h", "ap4x":
		return ProRes
	case "jpeg", "mjpa", "AVDJ", "dmb1":
		return MJPEG
	case "png ":
		return PNG
	case "rle ":
		return RLE
	case "raw ", "2vuy", "yuv2", "v210":
		return Raw
	case "mp4v":
		return MPEG4
	case "h263", "s263":
		return H263
	case "dvc ", "dvcp", "dvpn", "dvpp", "dv5n", "dv5p", "dvh2", "dvh3", "dvh5", "dvh6", "dvhp", "dvhq":
		return DV
	case "m1v ", "mpg1", "m2v1", "mp2v", "mpg2":
		return MPEG2
	}
	if len(sampleEntry) == 4 && slices.Contains(mpeg2Families, sampleEntry[:3]) {
		return MPEG2
	}
	return Unknown
}

// mpeg2Families are the QuickTime sample entries of camcorders' MPEG-2 but
// for the last letter, which names the size and rate: HDV, XDCAM HD,
// XDCAM HD422 and IMX.
var mpeg2Families = []string{"hdv", "xdv", "xd5", "mx3", "mx4", "mx5"}

const (
	visualEntryBytes = 78
	audioEntryBytes  = 28
	fullBoxHeader    = 4
)

type audioSampleLayout struct {
	format         string
	version        uint16
	bits           int
	flags          uint32
	bytesPerSample int
	little         bool
}

func (t *mp4Track) parseSampleEntry(x box) error {
	t.info.CodecName = x.typ
	t.info.Codec = mp4Codec(t.info.Kind, x.typ)
	var kids []byte
	layout := audioSampleLayout{format: x.typ}
	var paspX, paspY uint32
	var clapW, clapH [2]uint64
	hasPasp, hasClap := false, false
	//exhaustive:enforce
	switch t.info.Kind {
	case Video:
		f := fields{b: x.payload}
		f.skip(24)
		t.info.Width, t.info.Height = int(f.u16()), int(f.u16())
		if f.short || len(x.payload) < visualEntryBytes {
			return fmt.Errorf("visual sample entry %q of %d bytes: %w", x.typ, len(x.payload), ErrMalformed)
		}
		t.info.Depth = int(binary.BigEndian.Uint16(x.payload[74:]))
		kids = x.payload[visualEntryBytes:]
	case Audio:
		f := fields{b: x.payload}
		f.skip(8)
		version := f.u16()
		f.skip(6)
		channels := int(f.u16())
		bits := int(f.u16())
		f.skip(4)
		rate := int(f.u32() >> 16)
		extra := 0
		switch version {
		case 0:
		case 1:
			extra = 16
		case 2:
			extra = 36
		default:
			return fmt.Errorf("audio sample entry %q version %d: %w", x.typ, version, ErrMalformed)
		}
		if f.short || len(x.payload) < audioEntryBytes+extra {
			return fmt.Errorf("audio sample entry %q of %d bytes: %w", x.typ, len(x.payload), ErrMalformed)
		}
		if version == 2 {
			e := fields{b: x.payload[audioEntryBytes:]}
			e.skip(4)
			rateF := math.Float64frombits(e.u64())
			channels = int(e.u32())
			e.skip(4)
			bits = int(e.u32())
			flags := e.u32()
			bytesPerPacket := e.u32()
			framesPerPacket := e.u32()
			if e.short {
				return fmt.Errorf("audio sample entry %q of %d bytes: %w", x.typ, len(x.payload), ErrMalformed)
			}
			if rateF >= 1 && rateF <= maxPCMRate {
				rate = int(math.Round(rateF))
			}
			layout.version, layout.bits, layout.flags = 2, bits, flags
			if framesPerPacket > 0 && channels > 0 && bytesPerPacket%framesPerPacket == 0 {
				bytesPerFrame := bytesPerPacket / framesPerPacket
				if bytesPerFrame%uint32(channels) == 0 { //nolint:gosec // channels > 0
					layout.bytesPerSample = int(bytesPerFrame / uint32(channels)) //nolint:gosec // channels > 0
				}
			}
		} else {
			layout.version, layout.bits = version, bits
		}
		t.info.Channels, t.info.SampleRate = channels, rate
		if t.info.SampleRate == 0 {
			t.info.SampleRate = int(min(t.timescale, math.MaxInt32))
		}
		kids = x.payload[audioEntryBytes+extra:]
	case Other, Subtitle:
		return nil
	}
	err := eachBox(trimQuickTimeEnd(kids), func(y box) error {
		switch {
		case y.typ == "avcC" && t.info.Codec == H264,
			y.typ == "hvcC" && t.info.Codec == H265,
			y.typ == "av1C" && t.info.Codec == AV1:
			t.info.Config = y.payload
		case y.typ == "vpcC" && t.info.Codec == VP9:
			t.info.Config = y.payload
		case y.typ == "dfLa" && t.info.Codec == FLAC:
			if len(y.payload) < 4 {
				return fmt.Errorf("dfLa of %d bytes: %w", len(y.payload), ErrMalformed)
			}
			info, err := flacStreamInfo(y.payload[4:])
			if err != nil {
				return fmt.Errorf("dfLa: %w", err)
			}
			if t.info.Speakers, err = flacBlockSpeakers(y.payload[4:]); err != nil {
				return fmt.Errorf("dfLa: %w", err)
			}
			t.info.Config = info
		case y.typ == "dOps" && t.info.Codec == Opus:
			return t.parseDOps(y.payload)
		case y.typ == "esds" && (t.info.Codec == AAC || t.info.Codec == MPEG4):
			return t.parseESDS(y.payload)
		case y.typ == "alac" && t.info.Codec == ALAC:
			return t.parseALAC(y.payload)
		case y.typ == "wave":
			return eachBox(trimQuickTimeEnd(y.payload), func(z box) error {
				switch z.typ {
				case "enda":
					if len(z.payload) >= 2 {
						layout.little = binary.BigEndian.Uint16(z.payload) == 1
					}
				case "frma":
					if len(z.payload) >= 4 {
						layout.format = string(z.payload[:4])
					}
				case "alac":
					if t.info.Codec == ALAC {
						return t.parseALAC(z.payload)
					}
				}
				return nil
			})
		case y.typ == "enda":
			if len(y.payload) >= 2 {
				layout.little = binary.BigEndian.Uint16(y.payload) == 1
			}
		case y.typ == "frma":
			if len(y.payload) >= 4 {
				layout.format = string(y.payload[:4])
			}
		case y.typ == "pasp" && t.info.Kind == Video:
			if len(y.payload) < 8 {
				return fmt.Errorf("pasp of %d bytes: %w", len(y.payload), ErrMalformed)
			}
			paspX, paspY = binary.BigEndian.Uint32(y.payload), binary.BigEndian.Uint32(y.payload[4:])
			hasPasp = paspX > 0 && paspY > 0
		case y.typ == "clap" && t.info.Kind == Video:
			if len(y.payload) < 32 {
				return fmt.Errorf("clap of %d bytes: %w", len(y.payload), ErrMalformed)
			}
			wN, wD := uint64(binary.BigEndian.Uint32(y.payload)), uint64(binary.BigEndian.Uint32(y.payload[4:]))
			hN, hD := uint64(binary.BigEndian.Uint32(y.payload[8:])), uint64(binary.BigEndian.Uint32(y.payload[12:]))
			if wN > 0 && wD > 0 && hN > 0 && hD > 0 {
				clapW, clapH, hasClap = [2]uint64{wN, wD}, [2]uint64{hN, hD}, true
			}
		case y.typ == "colr" && t.info.Kind == Video:
			if len(y.payload) < 4 {
				return fmt.Errorf("colr of %d bytes: %w", len(y.payload), ErrMalformed)
			}
			kind := string(y.payload[:4])
			switch kind {
			case "nclc":
				if len(y.payload) < 10 {
					return fmt.Errorf("colr %s of %d bytes: %w", kind, len(y.payload), ErrMalformed)
				}
			case "nclx":
				if len(y.payload) < 11 {
					return fmt.Errorf("colr %s of %d bytes: %w", kind, len(y.payload), ErrMalformed)
				}
			}
			if kind == "nclc" || kind == "nclx" {
				t.info.ColorPrimaries = binary.BigEndian.Uint16(y.payload[4:])
				t.info.TransferCharacteristics = binary.BigEndian.Uint16(y.payload[6:])
				t.info.MatrixCoefficients = binary.BigEndian.Uint16(y.payload[8:])
				if kind == "nclx" {
					t.info.FullRange = y.payload[10]&0x80 != 0
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if t.info.Kind == Audio && t.info.Codec == Unknown {
		if sample := mp4SoundCoding(layout); sample.Valid() {
			t.info.Codec, t.info.Sample = PCM, sample
		}
	}
	if t.info.Kind == Video && (hasPasp || hasClap) {
		t.setAspect(paspX, paspY, hasPasp, clapW, clapH, hasClap)
	}
	return nil
}

func mp4SoundCoding(l audioSampleLayout) lpcm.Format {
	size := (l.bits + 7) / 8
	switch l.format {
	case "lpcm":
		if l.version == 2 {
			if l.bits <= 0 || (l.bytesPerSample > 0 && l.bytesPerSample != size) {
				return 0
			}
			if l.flags&1 != 0 {
				switch {
				case l.bits == 32 && l.flags&2 != 0:
					return lpcm.F32BE
				case l.bits == 32:
					return lpcm.F32LE
				case l.bits == 64 && l.flags&2 != 0:
					return lpcm.F64BE
				case l.bits == 64:
					return lpcm.F64LE
				}
				return 0
			}
			if l.bits%8 != 0 || (l.flags&8 == 0 && l.bits != 8*size) {
				return 0
			}
			if l.flags&4 != 0 {
				if l.flags&2 != 0 {
					return aiffInteger(size, lpcm.S8, lpcm.S16BE, lpcm.S24BE, lpcm.S32BE)
				}
				return aiffInteger(size, lpcm.S8, lpcm.S16LE, lpcm.S24LE, lpcm.S32LE)
			}
			if size == 1 {
				return lpcm.U8
			}
			return 0
		}
		if l.bits <= 0 {
			return 0
		}
		size = (l.bits + 7) / 8
		if l.little {
			return aiffInteger(size, lpcm.S8, lpcm.S16LE, lpcm.S24LE, lpcm.S32LE)
		}
		return aiffInteger(size, lpcm.S8, lpcm.S16BE, lpcm.S24BE, lpcm.S32BE)
	case "sowt":
		if l.bits <= 0 {
			l.bits = 16
		}
		return aiffInteger((l.bits+7)/8, lpcm.S8, lpcm.S16LE, lpcm.S24LE, lpcm.S32LE)
	case "twos":
		if l.bits <= 0 {
			l.bits = 16
		}
		return aiffInteger((l.bits+7)/8, lpcm.S8, lpcm.S16BE, lpcm.S24BE, lpcm.S32BE)
	case "raw ":
		return lpcm.U8
	case "in24":
		if l.little {
			return lpcm.S24LE
		}
		return lpcm.S24BE
	case "in32":
		if l.little {
			return lpcm.S32LE
		}
		return lpcm.S32BE
	case "fl32", "FL32":
		if l.little {
			return lpcm.F32LE
		}
		return lpcm.F32BE
	case "fl64", "FL64":
		if l.little {
			return lpcm.F64LE
		}
		return lpcm.F64BE
	case "ulaw", "ULAW":
		return lpcm.ULaw
	case "alaw", "ALAW":
		return lpcm.ALaw
	case "ima4":
		return lpcm.IMA4
	}
	return 0
}

func trackRotation(m [9]int32) int {
	if m[0] == 0 && m[1] == 0 {
		return 0
	}
	deg := int(math.Round(gomath.Atan2(float64(m[1]), float64(m[0])) * 180 / math.Pi))
	return ((deg % 360) + 360) % 360
}

func (t *mp4Track) setAspect(paspX, paspY uint32, hasPasp bool, clapW, clapH [2]uint64, hasClap bool) {
	if !hasPasp {
		paspX, paspY = 1, 1
	}
	var wN, wD, hN, hD uint64
	if hasClap {
		wN, wD, hN, hD = clapW[0], clapW[1], clapH[0], clapH[1]
	} else {
		if t.info.Width <= 0 || t.info.Height <= 0 {
			return
		}
		wN, wD, hN, hD = uint64(t.info.Width), 1, uint64(t.info.Height), 1
	}
	g := gcd(wN, wD)
	wN, wD = wN/g, wD/g
	g = gcd(hN, hD)
	hN, hD = hN/g, hD/g
	x, ok := mulUint64(uint64(paspX), hD)
	if !ok {
		return
	}
	if x, ok = mulUint64(x, wN); !ok {
		return
	}
	y, ok := mulUint64(uint64(paspY), wD)
	if !ok {
		return
	}
	if y, ok = mulUint64(y, hN); !ok {
		return
	}
	g = gcd(x, y)
	x, y = x/g, y/g
	if x > uint64(math.MaxInt) || y > uint64(math.MaxInt) {
		return
	}
	t.info.AspectX, t.info.AspectY = int(x), int(y)
}

func gcd(a, b uint64) uint64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func mulUint64(a, b uint64) (uint64, bool) {
	if b != 0 && a > math.MaxUint64/b {
		return 0, false
	}
	return a * b, true
}

// parseALAC takes the magic cookie of an alac box, a full box holding
// the ALACSpecificConfig, and the rate and channels it gives, which the
// sample entry cannot hold past 65535 Hz.
func (t *mp4Track) parseALAC(b []byte) error {
	if len(b) < fullBoxHeader {
		return fmt.Errorf("alac box of %d bytes: %w", len(b), ErrMalformed)
	}
	return t.info.takeALACCookie(b[fullBoxHeader:])
}

// trimQuickTimeEnd drops the four zero bytes QuickTime may end an atom
// list with, after its last box: a udta's, or a sample entry's.
func trimQuickTimeEnd(b []byte) []byte {
	rest := b
	for len(rest) >= 8 {
		size := binary.BigEndian.Uint32(rest)
		if size < 8 || uint64(size) > uint64(len(rest)) {
			break
		}
		rest = rest[size:]
	}
	if len(rest) == 4 && binary.BigEndian.Uint32(rest) == 0 {
		return b[:len(b)-4]
	}
	return b
}

// ilstTags are the item list's items naming each tag.
var ilstTags = [...]struct {
	item string
	tag  tag
}{{"\xa9nam", tagTitle}, {"\xa9ART", tagArtist}, {"\xa9alb", tagAlbum}}

// ilstUTF8 is the type of a data box holding UTF-8 text.
const ilstUTF8 = 1

// parseMeta takes the cover and the tags of a metadata box: the first
// image of its item list's covr item and the UTF-8 text of its title,
// artist and album items. ISO BMFF makes meta a full box, QuickTime a
// plain one, its first child the hdlr.
func (m *mp4File) parseMeta(b []byte) error {
	if len(b) < 8 || string(b[4:8]) != "hdlr" {
		if len(b) < 4 {
			return fmt.Errorf("meta of %d bytes: %w", len(b), ErrMalformed)
		}
		b = b[4:]
	}
	ilst, err := child(b, "ilst")
	if err != nil {
		return fmt.Errorf("meta: %w", err)
	}
	err = eachBox(ilst, func(item box) error {
		return eachBox(item.payload, func(x box) error {
			if x.typ != "data" {
				return nil
			}
			if len(x.payload) < 8 {
				return fmt.Errorf("%q data of %d bytes: %w", item.typ, len(x.payload), ErrMalformed)
			}
			m.offerItem(item.typ, binary.BigEndian.Uint32(x.payload), x.payload[8:])
			return nil
		})
	})
	if err != nil {
		return fmt.Errorf("meta: ilst: %w", err)
	}
	return nil
}

// offerItem takes the value of one data box of an item list's item.
func (m *mp4File) offerItem(item string, typ uint32, value []byte) {
	if item == "covr" {
		m.meta.offerPicture(value, false)
		return
	}
	if typ != ilstUTF8 {
		return
	}
	for _, t := range ilstTags {
		if t.item == item {
			m.meta.offerTag(t.tag, validUTF8(value))
		}
	}
}

func (m *mp4File) metadata() *metadata { return &m.meta }

const opusRate = 48000

// parseDOps turns an MP4 Opus specific box into the OpusHead Ogg and
// Matroska carry, so the decoder sees one layout.
func (t *mp4Track) parseDOps(b []byte) error {
	f := fields{b: b}
	if v := f.u8(); v != 0 {
		return fmt.Errorf("dOps version %d: %w", v, ErrMalformed)
	}
	channels := f.u8()
	preSkip := f.u16()
	rate := f.u32()
	gain := f.u16()
	family := f.u8()
	var table []byte
	if family != 0 {
		table = f.take(2 + int(channels))
	}
	if f.short {
		return fmt.Errorf("dOps of %d bytes: %w", len(b), ErrMalformed)
	}
	head := append([]byte("OpusHead"), 1, channels)
	head = binary.LittleEndian.AppendUint16(head, preSkip)
	head = binary.LittleEndian.AppendUint32(head, rate)
	head = binary.LittleEndian.AppendUint16(head, gain)
	head = append(head, family)
	t.info.Config = append(head, table...)
	t.info.Channels = int(channels)
	t.info.SampleRate = opusRate
	t.info.SeekPreRoll = opusPreRoll
	return nil
}

const opusPreRoll = 80 * time.Millisecond

// descriptor reads an MPEG-4 descriptor's tag and payload (ISO/IEC
// 14496-1 8.3.3).
func descriptor(f *fields) (tag uint8, payload []byte) {
	tag = f.u8()
	n := 0
	for range 4 {
		c := f.u8()
		n = n<<7 | int(c&0x7f)
		if c&0x80 == 0 {
			break
		}
	}
	return tag, f.take(n)
}

const (
	tagES            = 3
	tagDecoderConfig = 4
	tagDecoderInfo   = 5
)

func mp4ObjectTypeCodec(oti uint8) Codec {
	switch oti {
	case 0x40, 0x66, 0x67, 0x68:
		return AAC
	case 0x69, 0x6b:
		return MP3
	case 0xdd:
		return Vorbis
	}
	return Unknown
}

// mp4VisualObjectCodec is the codec of an mp4v sample entry, by its object
// type.
func mp4VisualObjectCodec(oti uint8) Codec {
	switch oti {
	case 0x20:
		return MPEG4
	case 0x60, 0x61, 0x62, 0x63, 0x64, 0x65, 0x6a:
		return MPEG2
	case 0x6c:
		return MJPEG
	}
	return Unknown
}

func (t *mp4Track) parseESDS(b []byte) error {
	f := fields{b: b}
	f.skip(4)
	tag, es := descriptor(&f)
	if f.short || tag != tagES {
		return fmt.Errorf("esds: no ES descriptor: %w", ErrMalformed)
	}
	e := fields{b: es}
	e.skip(2)
	flags := e.u8()
	if flags&0x80 != 0 {
		e.skip(2)
	}
	if flags&0x40 != 0 {
		e.skip(int(e.u8()))
	}
	if flags&0x20 != 0 {
		e.skip(2)
	}
	tag, dc := descriptor(&e)
	if e.short || tag != tagDecoderConfig {
		return fmt.Errorf("esds: no decoder config descriptor: %w", ErrMalformed)
	}
	d := fields{b: dc}
	oti := d.u8()
	d.skip(12)
	if d.short {
		return fmt.Errorf("esds: decoder config of %d bytes: %w", len(dc), ErrMalformed)
	}
	if t.info.Codec == MPEG4 {
		if codec := mp4VisualObjectCodec(oti); codec != MPEG4 {
			t.info.Codec, t.info.CodecName = codec, fmt.Sprintf("mp4v.%02x", oti)
		}
		if len(d.b) > 0 {
			if tag, info := descriptor(&d); !d.short && tag == tagDecoderInfo {
				t.info.Config = info
			}
		}
		return nil
	}
	t.info.Codec = mp4ObjectTypeCodec(oti)
	if t.info.Codec == Unknown {
		t.info.CodecName = fmt.Sprintf("mp4a.%02x", oti)
		return nil
	}
	if len(d.b) > 0 {
		if tag, info := descriptor(&d); !d.short && tag == tagDecoderInfo {
			t.info.Config = info
		}
	}
	return nil
}

// indexSampleTable builds the sample index from the stbl tables
// (ISO/IEC 14496-12 8.6, 8.7). A fragmented file's moov has empty
// tables, and its samples come from the moofs.
func (t *mp4Track) indexSampleTable(fileSize int64) error {
	tables := map[string][]byte{}
	if err := eachBox(t.stbl, func(x box) error {
		if _, dup := tables[x.typ]; !dup {
			tables[x.typ] = x.payload
		}
		return nil
	}); err != nil {
		return err
	}
	t.stbl = nil
	sizes, err := sampleSizes(tables, fileSize)
	if err != nil {
		return err
	}
	n := sizes.count
	if n == 0 {
		return nil
	}
	chunks, err := chunkOffsets(tables)
	if err != nil {
		return err
	}
	t.samples = make([]mp4Sample, n)
	if err := t.placeSamples(tables["stsc"], chunks, sizes); err != nil {
		return err
	}
	if err := t.timeSamples(tables["stts"], tables["ctts"]); err != nil {
		return err
	}
	if err := t.markSync(tables["stss"]); err != nil {
		return err
	}
	last := &t.samples[n-1]
	t.nextDTS = last.dts + int64(last.dur)
	return nil
}

type stsz struct {
	fixed uint32
	count int
	list  []uint32
}

func (s stsz) size(i int) uint32 {
	if s.list == nil {
		return s.fixed
	}
	return s.list[i]
}

func sampleSizes(tables map[string][]byte, fileSize int64) (stsz, error) {
	if b, ok := tables["stsz"]; ok {
		f := fields{b: b}
		f.skip(4)
		fixed, n := f.u32(), f.u32()
		if f.short {
			return stsz{}, fmt.Errorf("stsz of %d bytes: %w", len(b), ErrMalformed)
		}
		if fixed != 0 {
			if uint64(n)*uint64(fixed) > intconv.Must[uint64](fileSize) {
				return stsz{}, fmt.Errorf("stsz: %d samples of %d bytes in a %d-byte file: %w", n, fixed, fileSize, ErrMalformed)
			}
			return stsz{fixed: fixed, count: int(n)}, nil
		}
		if uint64(n)*4 > uint64(len(f.b)) {
			return stsz{}, fmt.Errorf("stsz: %d sizes in %d bytes: %w", n, len(f.b), ErrMalformed)
		}
		list := make([]uint32, n)
		for i := range list {
			list[i] = f.u32()
		}
		return stsz{list: list, count: int(n)}, nil
	}
	b, ok := tables["stz2"]
	if !ok {
		return stsz{}, fmt.Errorf("no stsz or stz2: %w", ErrMalformed)
	}
	f := fields{b: b}
	f.skip(7)
	width, n := f.u8(), f.u32()
	if f.short || (width != 4 && width != 8 && width != 16) {
		return stsz{}, fmt.Errorf("stz2 field size %d: %w", width, ErrMalformed)
	}
	if uint64(n)*uint64(width) > 8*uint64(len(f.b)) {
		return stsz{}, fmt.Errorf("stz2: %d sizes in %d bytes: %w", n, len(f.b), ErrMalformed)
	}
	list := make([]uint32, n)
	for i := range list {
		switch width {
		case 4:
			v := f.b[i/2]
			if i%2 == 0 {
				list[i] = uint32(v >> 4)
			} else {
				list[i] = uint32(v & 0xf)
			}
		case 8:
			list[i] = uint32(f.b[i])
		case 16:
			list[i] = uint32(binary.BigEndian.Uint16(f.b[2*i:]))
		}
	}
	return stsz{list: list, count: int(n)}, nil
}

func chunkOffsets(tables map[string][]byte) ([]int64, error) {
	b, wide := tables["co64"]
	if !wide {
		var ok bool
		if b, ok = tables["stco"]; !ok {
			return nil, fmt.Errorf("no stco or co64: %w", ErrMalformed)
		}
	}
	f := fields{b: b}
	f.skip(4)
	n := f.u32()
	entry := uint64(4)
	if wide {
		entry = 8
	}
	if f.short || uint64(n)*entry > uint64(len(f.b)) {
		return nil, fmt.Errorf("chunk offset table: %d entries in %d bytes: %w", n, len(f.b), ErrMalformed)
	}
	offs := make([]int64, n)
	for i := range offs {
		if wide {
			v := f.u64()
			if v > math.MaxInt64 {
				return nil, fmt.Errorf("co64: chunk %d at offset %d: %w", i, v, ErrMalformed)
			}
			offs[i] = int64(v)
		} else {
			offs[i] = int64(f.u32())
		}
	}
	return offs, nil
}

func (t *mp4Track) placeSamples(stsc []byte, chunks []int64, sizes stsz) error {
	f := fields{b: stsc}
	f.skip(4)
	n := f.u32()
	if f.short || uint64(n)*12 > uint64(len(f.b)) || n == 0 {
		return fmt.Errorf("stsc: %d entries in %d bytes: %w", n, len(f.b), ErrMalformed)
	}
	type run struct{ first, perChunk uint32 }
	runs := make([]run, n)
	for i := range runs {
		runs[i] = run{first: f.u32(), perChunk: f.u32()}
		f.skip(4)
		if runs[i].first == 0 || (i > 0 && runs[i].first <= runs[i-1].first) {
			return fmt.Errorf("stsc entry %d starts at chunk %d: %w", i, runs[i].first, ErrMalformed)
		}
	}
	s := 0
	for r, cur := range runs {
		end := uint64(len(chunks))
		if r+1 < len(runs) {
			end = min(end, uint64(runs[r+1].first-1))
		}
		for c := uint64(cur.first - 1); c < end; c++ {
			off := chunks[c]
			for range cur.perChunk {
				if s == len(t.samples) {
					return fmt.Errorf("stsc places more samples than the %d stsz sizes: %w", len(t.samples), ErrMalformed)
				}
				size := sizes.size(s)
				t.samples[s].off, t.samples[s].size = off, size
				off += int64(size)
				s++
			}
		}
	}
	if s != len(t.samples) {
		return fmt.Errorf("stsc places %d of the %d samples: %w", s, len(t.samples), ErrMalformed)
	}
	return nil
}

func (t *mp4Track) timeSamples(stts, ctts []byte) error {
	f := fields{b: stts}
	f.skip(4)
	n := f.u32()
	if f.short || uint64(n)*8 > uint64(len(f.b)) {
		return fmt.Errorf("stts: %d entries in %d bytes: %w", n, len(f.b), ErrMalformed)
	}
	s, dts := 0, int64(0)
	for range n {
		count, delta := f.u32(), f.u32()
		for range count {
			if s == len(t.samples) {
				return fmt.Errorf("stts times more than the %d samples: %w", len(t.samples), ErrMalformed)
			}
			t.samples[s].dts, t.samples[s].dur = dts, delta
			dts += int64(delta)
			s++
		}
	}
	if s != len(t.samples) {
		return fmt.Errorf("stts times %d of the %d samples: %w", s, len(t.samples), ErrMalformed)
	}
	if ctts == nil {
		return nil
	}
	f = fields{b: ctts}
	f.skip(4)
	n = f.u32()
	if f.short || uint64(n)*8 > uint64(len(f.b)) {
		return fmt.Errorf("ctts: %d entries in %d bytes: %w", n, len(f.b), ErrMalformed)
	}
	s = 0
	for range n {
		count, off := f.u32(), intconv.Int32Bits(f.u32())
		for range count {
			if s == len(t.samples) {
				return fmt.Errorf("ctts offsets more than the %d samples: %w", len(t.samples), ErrMalformed)
			}
			t.samples[s].cts = off
			s++
		}
	}
	return nil
}

func (t *mp4Track) markSync(stss []byte) error {
	if stss == nil {
		for i := range t.samples {
			t.samples[i].key = true
		}
		return nil
	}
	f := fields{b: stss}
	f.skip(4)
	n := f.u32()
	if f.short || uint64(n)*4 > uint64(len(f.b)) {
		return fmt.Errorf("stss: %d entries in %d bytes: %w", n, len(f.b), ErrMalformed)
	}
	for range n {
		i := f.u32()
		if i == 0 || uint64(i) > uint64(len(t.samples)) {
			return fmt.Errorf("stss names sample %d of %d: %w", i, len(t.samples), ErrMalformed)
		}
		t.samples[i-1].key = true
	}
	return nil
}

// parseMoof adds a movie fragment's samples to the index (ISO/IEC
// 14496-12 8.8).
func (m *mp4File) parseMoof(moofOff int64, moof []byte) error {
	dataEnd := moofOff
	return eachBox(moof, func(x box) error {
		if x.typ != "traf" {
			return nil
		}
		var err error
		dataEnd, err = m.parseTraf(moofOff, dataEnd, x.payload)
		return err
	})
}

func (m *mp4File) parseTraf(moofOff, prevEnd int64, traf []byte) (int64, error) {
	tfhd, err := child(traf, "tfhd")
	if err != nil {
		return 0, err
	}
	f := fields{b: tfhd}
	flags := f.u32() & 0xffffff
	id := f.u32()
	t := m.track(id)
	if f.short || t == nil {
		return 0, fmt.Errorf("tfhd names track %d: %w", id, ErrMalformed)
	}
	base := prevEnd
	if flags&isobmff.TfhdDefaultBaseIsMoof != 0 {
		base = moofOff
	}
	if flags&isobmff.TfhdBaseDataOffset != 0 {
		v := f.u64()
		if v > math.MaxInt64 {
			return 0, fmt.Errorf("tfhd base data offset %d: %w", v, ErrMalformed)
		}
		base = int64(v)
	}
	if flags&isobmff.TfhdSampleDescription != 0 {
		f.skip(4)
	}
	d := t.trex
	if flags&isobmff.TfhdDefaultSampleDuration != 0 {
		d.dur = f.u32()
	}
	if flags&isobmff.TfhdDefaultSampleSize != 0 {
		d.size = f.u32()
	}
	if flags&isobmff.TfhdDefaultSampleFlags != 0 {
		d.flags = f.u32()
	}
	if f.short {
		return 0, fmt.Errorf("tfhd of %d bytes: %w", len(tfhd), ErrMalformed)
	}
	end := base
	err = eachBox(traf, func(x box) error {
		switch x.typ {
		case "tfdt":
			g := fields{b: x.payload}
			v := g.u8()
			g.skip(3)
			var dts uint64
			if v == 1 {
				dts = g.u64()
			} else {
				dts = uint64(g.u32())
			}
			if g.short || dts > math.MaxInt64 {
				return fmt.Errorf("tfdt: %w", ErrMalformed)
			}
			t.nextDTS = int64(dts)
		case "trun":
			var err error
			end, err = t.parseTrun(x.payload, base, d, m.src.size)
			return err
		}
		return nil
	})
	return end, err
}

func (t *mp4Track) parseTrun(b []byte, base int64, d mp4Defaults, fileSize int64) (int64, error) {
	f := fields{b: b}
	vf := f.u32()
	version, flags := vf>>24, vf&0xffffff
	n := f.u32()
	off := base
	if flags&isobmff.TrunDataOffset != 0 {
		off += int64(intconv.Int32Bits(f.u32()))
	}
	firstFlags, hasFirst := d.flags, flags&isobmff.TrunFirstSampleFlags != 0
	if hasFirst {
		firstFlags = f.u32()
	}
	if f.short {
		return 0, fmt.Errorf("trun of %d bytes: %w", len(b), ErrMalformed)
	}
	per := 0
	for _, bit := range []uint32{isobmff.TrunSampleDuration, isobmff.TrunSampleSize, isobmff.TrunSampleFlags, isobmff.TrunSampleCTSOffset} {
		if flags&bit != 0 {
			per += 4
		}
	}
	switch {
	case per > 0 && uint64(n)*uint64(per) > uint64(len(f.b)):
		return 0, fmt.Errorf("trun: %d samples of %d bytes in %d: %w", n, per, len(f.b), ErrMalformed)
	case flags&isobmff.TrunSampleSize == 0 && (d.size == 0 || uint64(n)*uint64(d.size) > intconv.Must[uint64](fileSize)):
		return 0, fmt.Errorf("trun: %d samples of the default %d bytes: %w", n, d.size, ErrMalformed)
	}
	t.samples = growSamples(t.samples, int(n))
	for i := range n {
		s := mp4Sample{off: off, dts: t.nextDTS, dur: d.dur, size: d.size}
		sflags := d.flags
		if i == 0 && hasFirst {
			sflags = firstFlags
		}
		if flags&isobmff.TrunSampleDuration != 0 {
			s.dur = f.u32()
		}
		if flags&isobmff.TrunSampleSize != 0 {
			s.size = f.u32()
		}
		if flags&isobmff.TrunSampleFlags != 0 {
			sflags = f.u32()
		}
		if flags&isobmff.TrunSampleCTSOffset != 0 {
			c := f.u32()
			if version == 0 && c > math.MaxInt32 {
				return 0, fmt.Errorf("trun: sample %d composition offset %d: %w", i, c, ErrMalformed)
			}
			s.cts = intconv.Int32Bits(c)
		}
		s.key = sflags&isobmff.SampleNonSync == 0
		if s.off < 0 || s.off > fileSize {
			return 0, fmt.Errorf("trun: sample %d at offset %d: %w", i, s.off, ErrMalformed)
		}
		t.samples = append(t.samples, s)
		off += int64(s.size)
		t.nextDTS += int64(s.dur)
	}
	return off, nil
}

func growSamples(s []mp4Sample, n int) []mp4Sample {
	if cap(s)-len(s) >= n {
		return s
	}
	grown := make([]mp4Sample, len(s), max(2*cap(s), len(s)+n))
	copy(grown, s)
	return grown
}

func (m *mp4File) tracks() []Track { return m.infos }

func (m *mp4File) duration() time.Duration {
	if m.movieDur > 0 {
		return m.movieDur
	}
	var d time.Duration
	for _, t := range m.infos {
		d = max(d, t.Duration)
	}
	return d
}

func (m *mp4File) next(selected []bool, buf []byte) (Packet, error) {
	var t *mp4Track
	for i, c := range m.trs {
		if !selected[i] || c.cursor >= len(c.samples) {
			continue
		}
		if t == nil || c.samples[c.cursor].off < t.samples[t.cursor].off {
			t = c
		}
	}
	if t == nil {
		return Packet{}, io.EOF
	}
	s := &t.samples[t.cursor]
	t.cursor++
	if s.size > maxPacketBytes {
		return Packet{}, fmt.Errorf("track %d sample %d of %d bytes is past the %d-byte bound: %w", t.info.Index, t.cursor-1, s.size, maxPacketBytes, ErrMalformed)
	}
	total, ticks := uint64(s.size), int64(s.dur)
	if frame := t.info.Sample.Size() * t.info.Channels; t.info.Codec == PCM && frame > 0 && int(s.size)%frame == 0 {
		for t.cursor < len(t.samples) {
			n := &t.samples[t.cursor]
			if n.off != s.off+int64(total) || n.pts() != s.pts()+ticks || n.cts != s.cts || !n.key || int(n.size)%frame != 0 ||
				total+uint64(n.size) > maxPacketBytes || (total+uint64(n.size))/uint64(frame) > pcmPacketFrames {
				break
			}
			total += uint64(n.size)
			ticks += int64(n.dur)
			t.cursor++
		}
	}
	data, err := m.src.appendAt(buf, s.off, int64(total))
	if err != nil {
		return Packet{}, fmt.Errorf("track %d sample %d: %w", t.info.Index, t.cursor-1, err)
	}
	return Packet{
		Track: t.info.Index, PTS: t.time(s.pts()),
		Duration: ticksToTime(ticks, t.timescale), Key: s.key, Data: data,
	}, nil
}

func (m *mp4File) seek(track int, at time.Duration, selected []bool) error {
	t := m.trs[track]
	if len(t.samples) == 0 {
		return fmt.Errorf("track %d has no samples: %w", track, io.EOF)
	}
	key := t.keyAtOrBefore(at)
	if key < 0 {
		return fmt.Errorf("track %d has no sync sample: %w", track, ErrMalformed)
	}
	t.cursor = key
	landed := t.time(t.samples[key].pts())
	for i, o := range m.trs {
		if i == track || !selected[i] {
			continue
		}
		from := landed - o.info.SeekPreRoll
		o.cursor = sort.Search(len(o.samples), func(j int) bool {
			return o.time(o.samples[j].pts()) >= from
		})
	}
	return nil
}

// keyAtOrBefore is the index of the sync sample presented last at or
// before at, else the first sync sample; -1 when there is none.
func (t *mp4Track) keyAtOrBefore(at time.Duration) int {
	end := sort.Search(len(t.samples), func(j int) bool { return t.time(t.samples[j].dts) > at })
	for i := end - 1; i >= 0; i-- {
		s := &t.samples[i]
		if s.key && t.time(s.pts()) <= at {
			return i
		}
	}
	for i := range t.samples {
		if t.samples[i].key {
			return i
		}
	}
	return -1
}
