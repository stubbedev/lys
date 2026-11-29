package avif

import (
	"encoding/binary"
	"fmt"
	"math"

	"github.com/stubbedev/lys/lib/intconv"
)

// visualSampleEntryBytes is the VisualSampleEntry fields before a
// sample entry's boxes (ISO/IEC 14496-12 12.1.3).
const visualSampleEntryBytes = 78

// sample is one sample of a track: its bytes in the file, how long it
// shows in the track's timescale and whether a decoder can start at it.
type sample struct {
	data     []byte
	duration uint32
	sync     bool
}

// track is a trak box (ISO/IEC 14496-12 8.3), as far as an image
// sequence needs it (AVIF 3, HEIF 7).
type track struct {
	id            uint32
	handler       string
	width, height uint32
	// duration is the track's length in the movie's timescale;
	// indefinite when the file says it is unknown.
	duration   uint64
	indefinite bool
	timescale  uint32
	auxFor     uint32
	premBy     uint32
	// edits tells whether the track has an edit list, repeating that
	// it repeats (its flags' bit 0) and segment the length of its one
	// edit, in the movie's timescale.
	edits     bool
	repeating bool
	segment   uint64
	// entry is the first sample entry of a coding this package
	// decodes (av01), entryProps the boxes within it.
	entry      string
	entryProps []property
	samples    []sample
}

// parseMoov parses the movie box's tracks against the file they index.
func parseMoov(file []byte, bx box) ([]*track, error) {
	var tracks []*track
	err := eachBox(bx.body, bx.off, false, func(c box) error {
		if c.typ != "trak" {
			return nil
		}
		t, err := parseTrak(file, c)
		if err != nil {
			return fmt.Errorf("trak %d: %w", len(tracks)+1, err)
		}
		tracks = append(tracks, t)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("moov: %w", err)
	}
	if len(tracks) == 0 {
		return nil, malformed("moov holds no tracks")
	}
	return tracks, nil
}

func parseTrak(file []byte, bx box) (*track, error) {
	t := &track{}
	var tkhd, edts bool
	var stbl *box
	err := eachBox(bx.body, bx.off, false, func(c box) error {
		switch c.typ {
		case "tkhd":
			if tkhd {
				return malformed("a second tkhd")
			}
			tkhd = true
			return t.parseTkhd(c)
		case "tref":
			return t.parseTref(c)
		case "edts":
			if edts {
				return malformed("a second edts")
			}
			edts = true
			return t.parseEdts(c)
		case "mdia":
			return t.parseMdia(c, &stbl)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !tkhd {
		return nil, malformed("no tkhd")
	}
	if stbl != nil {
		if err := t.parseStbl(file, *stbl); err != nil {
			return nil, fmt.Errorf("track %d: %w", t.id, err)
		}
	}
	return t, nil
}

func (t *track) parseTkhd(bx box) error {
	f := newFields(bx)
	v, _ := f.fullVersion(0, 1)
	if v == 1 {
		f.take(16, "times")
		t.id = f.u32("track_ID")
		f.u32("reserved")
		t.duration = f.u64("duration")
		t.indefinite = t.duration == math.MaxUint64
	} else {
		f.take(8, "times")
		t.id = f.u32("track_ID")
		f.u32("reserved")
		d := f.u32("duration")
		t.duration, t.indefinite = uint64(d), d == math.MaxUint32
	}
	f.take(52, "layout")
	t.width, t.height = f.u32("width")>>16, f.u32("height")>>16
	return f.done(false)
}

// parseTref takes the first track an auxl and a prem reference names.
func (t *track) parseTref(bx box) error {
	return eachBox(bx.body, bx.off, false, func(c box) error {
		f := newFields(c)
		id := f.u32("track_IDs")
		if err := f.done(false); err != nil {
			return err
		}
		switch c.typ {
		case "auxl":
			t.auxFor = id
		case "prem":
			t.premBy = id
		}
		return nil
	})
}

// parseEdts reads the edit list (ISO/IEC 14496-12 8.6.6): an image
// sequence that repeats has one edit, which plays as often as fits the
// track's duration (HEIF 7.2.5).
func (t *track) parseEdts(bx box) error {
	var elst bool
	err := eachBox(bx.body, bx.off, false, func(c box) error {
		if c.typ != "elst" {
			return nil
		}
		if elst {
			return malformed("a second elst")
		}
		elst = true
		f := newFields(c)
		v, flags := f.fullVersion(0, 1)
		if f.err != nil || flags&1 == 0 {
			return f.done(false)
		}
		t.repeating = true
		if n := f.u32("entry_count"); f.err == nil && n != 1 {
			return unsupported("a repeating elst of %d entries", n)
		}
		if v == 1 {
			t.segment = f.u64("segment_duration")
		} else {
			t.segment = uint64(f.u32("segment_duration"))
		}
		if f.err == nil && t.segment == 0 {
			return malformed("elst segment_duration 0")
		}
		return f.done(false)
	})
	if err != nil {
		return err
	}
	if !elst {
		return malformed("edts holds no elst")
	}
	t.edits = true
	return nil
}

func (t *track) parseMdia(bx box, stbl **box) error {
	return eachBox(bx.body, bx.off, false, func(c box) error {
		switch c.typ {
		case "mdhd":
			f := newFields(c)
			v, _ := f.fullVersion(0, 1)
			if v == 1 {
				f.take(16, "times")
			} else {
				f.take(8, "times")
			}
			t.timescale = f.u32("timescale")
			return f.done(false)
		case "hdlr":
			h, err := parseHandler(c)
			t.handler = h
			return err
		case "minf":
			return eachBox(c.body, c.off, false, func(m box) error {
				if m.typ != "stbl" {
					return nil
				}
				if *stbl != nil {
					return malformed("a second stbl")
				}
				*stbl = &m
				return nil
			})
		}
		return nil
	})
}

// stbl are the sample table boxes of a track, by type.
type stbl map[string]box

func (t *track) parseStbl(file []byte, bx box) error {
	tables := stbl{}
	err := eachBox(bx.body, bx.off, false, func(c box) error {
		switch c.typ {
		case "stsd", "stts", "stsz", "stz2", "stsc", "stco", "co64", "stss":
			if _, ok := tables[c.typ]; ok {
				return malformed("a second %s", c.typ)
			}
			tables[c.typ] = c
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := t.parseStsd(tables); err != nil {
		return err
	}
	chunks, err := tables.chunkOffsets()
	if err != nil {
		return err
	}
	if len(chunks) == 0 {
		return nil
	}
	perChunk, total, err := tables.samplesPerChunk(len(chunks))
	if err != nil {
		return err
	}
	sizes, err := tables.sampleSizes(total, len(file))
	if err != nil {
		return err
	}
	t.samples = make([]sample, 0, total)
	for c, off := range chunks {
		for range perChunk[c] {
			n := sizes(len(t.samples))
			end, ok := checkedSum(off, uint64(n))
			if !ok || end > len(file) {
				return malformed("sample %d of %d bytes at %d runs past the %d-byte file", len(t.samples)+1, n, off, len(file))
			}
			t.samples = append(t.samples, sample{data: file[off:end:end]})
			off = intconv.Must[uint64](end)
		}
	}
	if err := tables.timeSamples(t.samples); err != nil {
		return err
	}
	return tables.markSync(t.samples)
}

// parseStsd takes the first av01 sample entry and its boxes.
func (t *track) parseStsd(tables stbl) error {
	bx, ok := tables["stsd"]
	if !ok {
		return malformed("no stsd")
	}
	f := newFields(bx)
	f.fullVersion(0, 1)
	n := f.u32("entry_count")
	if err := f.done(false); err != nil {
		return err
	}
	var seen uint32
	err := eachBox(f.b, bx.off+8, false, func(e box) error {
		seen++
		if e.typ != "av01" || t.entry != "" {
			return nil
		}
		if len(e.body) < visualSampleEntryBytes {
			return malformed("av01 sample entry of %d bytes", len(e.body))
		}
		t.entry = e.typ
		return eachBox(e.body[visualSampleEntryBytes:], e.off+visualSampleEntryBytes, false, func(p box) error {
			prop, err := parseProperty(p, true)
			if err != nil {
				return fmt.Errorf("av01 sample entry: %s: %w", p.typ, err)
			}
			t.entryProps = append(t.entryProps, prop)
			return nil
		})
	})
	if err != nil {
		return err
	}
	if seen != n {
		return malformed("stsd counts %d entries and holds %d", n, seen)
	}
	return nil
}

func (s stbl) chunkOffsets() ([]uint64, error) {
	bx, wide := s["co64"]
	if !wide {
		var ok bool
		if bx, ok = s["stco"]; !ok {
			return nil, malformed("no stco or co64")
		}
	}
	f := newFields(bx)
	f.fullVersion(0)
	n := f.u32("entry_count")
	entry := 4
	if wide {
		entry = 8
	}
	if f.err == nil && uint64(n)*uint64(entry) > uint64(len(f.b)) {
		return nil, malformed("%s counts %d chunks in %d bytes", bx.typ, n, len(f.b))
	}
	offs := make([]uint64, n)
	for i := range offs {
		offs[i] = f.uint(entry, "chunk_offset")
	}
	return offs, f.done(false)
}

// samplesPerChunk is how many samples each of chunks chunks holds, as
// stsc runs say, and their total.
func (s stbl) samplesPerChunk(chunks int) ([]uint32, int, error) {
	bx, ok := s["stsc"]
	if !ok {
		return nil, 0, malformed("no stsc")
	}
	f := newFields(bx)
	f.fullVersion(0)
	n := f.u32("entry_count")
	if f.err == nil && uint64(n)*12 > uint64(len(f.b)) {
		return nil, 0, malformed("stsc counts %d entries in %d bytes", n, len(f.b))
	}
	type run struct{ first, count uint32 }
	runs := make([]run, n)
	for i := range runs {
		runs[i] = run{f.u32("first_chunk"), f.u32("samples_per_chunk")}
		f.u32("sample_description_index")
		if f.err != nil {
			return nil, 0, f.err
		}
		if (i == 0 && runs[i].first != 1) || (i > 0 && runs[i].first <= runs[i-1].first) {
			return nil, 0, malformed("stsc entry %d starts at chunk %d", i+1, runs[i].first)
		}
	}
	per := make([]uint32, chunks)
	for i, r := range runs {
		end := intconv.Must[uint64](chunks)
		if i+1 < len(runs) {
			end = min(end, uint64(runs[i+1].first-1))
		}
		for c := uint64(r.first - 1); c < end; c++ {
			per[c] = r.count
		}
	}
	total := 0
	for c, k := range per {
		if k == 0 {
			return nil, 0, malformed("chunk %d holds no samples", c+1)
		}
		if uint64(total)+uint64(k) > maxSamples {
			return nil, 0, unsupported("more than %d samples", maxSamples)
		}
		total += int(k)
	}
	return per, total, f.done(false)
}

// sampleSizes is the size of each of the count samples stsz or stz2 lists,
// none of them past a file of fileSize bytes in all.
func (s stbl) sampleSizes(count, fileSize int) (func(int) uint32, error) {
	n, size := intconv.Must[uint64](count), intconv.Must[uint64](fileSize)
	if bx, ok := s["stsz"]; ok {
		f := newFields(bx)
		f.fullVersion(0)
		fixed, listed := f.u32("sample_size"), f.u32("sample_count")
		if err := f.done(false); err != nil {
			return nil, err
		}
		if fixed != 0 {
			if n*uint64(fixed) > size {
				return nil, malformed("stsz: %d samples of %d bytes in a %d-byte file", n, fixed, fileSize)
			}
			return func(int) uint32 { return fixed }, nil
		}
		if uint64(listed) < n || uint64(listed)*4 > uint64(len(f.b)) {
			return nil, malformed("stsz lists %d sizes in %d bytes for %d samples", listed, len(f.b), n)
		}
		list := f.b
		return func(i int) uint32 { return binary.BigEndian.Uint32(list[4*i:]) }, nil
	}
	bx, ok := s["stz2"]
	if !ok {
		return nil, malformed("no stsz or stz2")
	}
	f := newFields(bx)
	f.fullVersion(0)
	f.take(3, "reserved")
	width, listed := f.u8("field_size"), f.u32("sample_count")
	if err := f.done(false); err != nil {
		return nil, err
	}
	if width != 4 && width != 8 && width != 16 {
		return nil, malformed("stz2 field size %d", width)
	}
	if uint64(listed) < n || (uint64(listed)*uint64(width)+7)/8 > uint64(len(f.b)) {
		return nil, malformed("stz2 lists %d sizes in %d bytes for %d samples", listed, len(f.b), n)
	}
	list := f.b
	switch width {
	case 4:
		return func(i int) uint32 { return uint32(list[i/2] >> (4 * (1 - i%2)) & 0xf) }, nil
	case 8:
		return func(i int) uint32 { return uint32(list[i]) }, nil
	}
	return func(i int) uint32 { return uint32(binary.BigEndian.Uint16(list[2*i:])) }, nil
}

// timeSamples gives each sample its stts delta, the last entry's
// standing for samples past the table, 1 without a table (as libavif).
func (s stbl) timeSamples(samples []sample) error {
	bx, ok := s["stts"]
	if !ok {
		for i := range samples {
			samples[i].duration = 1
		}
		return nil
	}
	f := newFields(bx)
	f.fullVersion(0)
	n := f.u32("entry_count")
	if f.err == nil && uint64(n)*8 > uint64(len(f.b)) {
		return malformed("stts counts %d entries in %d bytes", n, len(f.b))
	}
	i, delta := 0, uint32(1)
	for range n {
		count := f.u32("sample_count")
		delta = f.u32("sample_delta")
		for ; count > 0 && i < len(samples); count-- {
			samples[i].duration = delta
			i++
		}
	}
	for ; i < len(samples); i++ {
		samples[i].duration = delta
	}
	return f.done(false)
}

// markSync marks the samples stss lists, every sample without the box,
// and the first in any case.
func (s stbl) markSync(samples []sample) error {
	bx, ok := s["stss"]
	if !ok {
		for i := range samples {
			samples[i].sync = true
		}
		return nil
	}
	f := newFields(bx)
	f.fullVersion(0)
	n := f.u32("entry_count")
	if f.err == nil && uint64(n)*4 > uint64(len(f.b)) {
		return malformed("stss counts %d entries in %d bytes", n, len(f.b))
	}
	for range n {
		k := f.u32("sample_number")
		if f.err != nil {
			break
		}
		if k == 0 || uint64(k) > uint64(len(samples)) {
			return malformed("stss names sample %d of %d", k, len(samples))
		}
		samples[k-1].sync = true
	}
	if len(samples) > 0 {
		samples[0].sync = true
	}
	return f.done(false)
}
