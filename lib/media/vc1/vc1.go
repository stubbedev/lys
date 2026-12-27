// Package vc1 decodes VC-1 video (SMPTE 421M) in pure Go: the Simple and
// Main profiles that ASF and AVI files carry as WMV3, and the Advanced
// profile, WVC1.
//
// Every size a stream states is checked against MaxWidth, MaxHeight and
// MaxPixels before anything is allocated for it. Data that breaks the
// format fails with ErrInvalidFrame, and what the package does not decode
// with an error wrapping errors.ErrUnsupported that names it.
//
//	d, err := vc1.NewDecoder("WMV3", config, width, height)
//	pics, err := d.Decode(packet.Data, packet.PTS)
//	rest := d.Flush()
package vc1

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/media/internal/fourcc"
	"github.com/stubbedev/lys/lib/media/yuv"
)

// ErrInvalidFrame is data that breaks the format; the errors of this
// package wrap it with what was wrong.
var ErrInvalidFrame = errors.New("invalid VC-1 data")

// The bounds of a picture Decode decodes: 8K UHD and any picture no
// larger.
const (
	MaxWidth  = 8192
	MaxHeight = 8192
	MaxPixels = 8192 * 4320
)

// Decoder decodes one stream. It belongs to one goroutine, and rebuilds a
// picture on as many as GOMAXPROCS allows.
type Decoder struct {
	// base is the sequence header, and seq what the entry point after it
	// makes of it.
	base, seq sequence
	ready     bool
	split     splitter
	pic       picture
	crew      crew

	frames []*frame
	// past and next are the last two anchors in decoding order, held
	// whether next is yet to be returned.
	past, next *frame
	held       bool
	pics       []*yuv.Picture
}

// NewDecoder makes a decoder of the FourCC and codec configuration a
// container states: the sequence header STRUCT_C for WMV3, whose pictures
// are width x height, and the sequence and entry point headers for WVC1.
func NewDecoder(tag string, config []byte, width, height int) (*Decoder, error) {
	d := &Decoder{}
	d.pic.t = sharedVLCs()
	d.pic.seq = &d.seq
	var err error
	switch tag {
	case fourcc.WMV3:
		d.seq, err = parseMainSequence(config, width, height)
		d.ready = true
	case fourcc.WVC1:
		d.seq.profile = profileAdvanced
		err = d.headers(config)
	default:
		err = unsupported("FourCC %q", tag)
	}
	if err != nil {
		return nil, fmt.Errorf("vc1: configuration of %d bytes: %w", len(config), err)
	}
	return d, nil
}

func (d *Decoder) headers(config []byte) error {
	for _, u := range d.split.split(config, unitFrame) {
		if err := d.header(u); err != nil {
			return err
		}
	}
	return nil
}

// header takes a sequence or entry point header, dropping the anchors
// where the coded size changes.
func (d *Decoder) header(u unit) error {
	switch u.kind {
	case unitSequence:
		s, err := parseSequence(u.data)
		if err != nil {
			return err
		}
		d.base, d.ready = s, false
	case unitEntry:
		if d.base.width == 0 {
			return invalid("an entry point before its sequence header")
		}
		s := d.base
		if err := s.parseEntry(u.data); err != nil {
			return err
		}
		if s.width != d.seq.width || s.height != d.seq.height {
			d.drain()
		}
		d.seq, d.ready = s, true
	}
	return nil
}

// Decode decodes a packet of the stream and returns the pictures it
// completes, in display order. They are valid until the next call. A
// packet that fails leaves the decoder as it was before it.
func (d *Decoder) Decode(packet []byte, pts time.Duration) ([]*yuv.Picture, error) {
	d.release()
	var err error
	if d.seq.profile == profileAdvanced {
		err = d.decodeUnits(packet, pts)
	} else {
		err = d.decodeMain(packet, pts)
	}
	if err != nil {
		return d.pics, fmt.Errorf("vc1: packet of %d bytes: %w", len(packet), err)
	}
	return d.pics, nil
}

// Flush returns the picture held back for reordering, if any.
func (d *Decoder) Flush() []*yuv.Picture {
	d.release()
	d.drain()
	return d.pics
}

// Reset drops what was decoded, for a seek. Decoding goes on at the next
// I picture; packets before it return nothing.
func (d *Decoder) Reset() {
	d.release()
	d.past, d.next, d.held = nil, nil, false
}

// release takes back the pictures the last call returned.
func (d *Decoder) release() {
	d.pics = d.pics[:0]
	for _, f := range d.frames {
		f.lent = false
	}
}

func (d *Decoder) emit(f *frame) {
	f.lent = true
	d.pics = append(d.pics, &f.out)
}

// drain returns the held anchor and ends prediction from both.
func (d *Decoder) drain() {
	if d.held {
		d.emit(d.next)
	}
	d.past, d.next, d.held = nil, nil, false
}

// spare is a frame nothing holds, laid out for the current picture.
func (d *Decoder) spare() *frame {
	var free *frame
	for _, f := range d.frames {
		if f != d.past && f != d.next && !f.lent {
			free = f
			break
		}
	}
	if free == nil {
		free = &frame{}
		d.frames = append(d.frames, free)
	}
	free.layout(&d.seq, &d.pic.h)
	return free
}

// skippedSize is the most bytes a skipped picture of the Simple and Main
// profiles has.
const skippedSize = 1

func (d *Decoder) decodeMain(packet []byte, pts time.Duration) error {
	p := &d.pic
	if len(packet) <= skippedSize {
		d.repeat(pts)
		return nil
	}
	if d.next != nil {
		p.h.respic = d.next.respic
	}
	p.r.Reset(packet)
	if err := p.h.readMain(&p.r, p.t, &d.seq); err != nil {
		return err
	}
	switch p.h.typ {
	case pictureI, pictureBI:
		p.h.rnd = 1
	case pictureP:
		p.h.rnd ^= 1
	}
	return d.decodePicture(pts, nil)
}

// decodeUnits decodes the units of a packet of the Advanced profile, each
// frame with the slices behind it.
func (d *Decoder) decodeUnits(packet []byte, pts time.Duration) error {
	units := d.split.split(packet, unitFrame)
	for len(units) > 0 {
		u := units[0]
		units = units[1:]
		switch u.kind {
		case unitSequence, unitEntry:
			if err := d.header(u); err != nil {
				return err
			}
		case unitFrame:
			n := 0
			for n < len(units) && (units[n].kind == unitSlice || units[n].kind == unitField) {
				n++
			}
			if err := d.decodeAdvanced(u.data, units[:n], pts); err != nil {
				return err
			}
			units = units[n:]
		case unitSlice, unitField:
		}
	}
	return nil
}

// decodeAdvanced decodes the frame that starts with data, rest being its
// other units.
func (d *Decoder) decodeAdvanced(data []byte, rest []unit, pts time.Duration) error {
	if !d.ready {
		return invalid("a picture before its entry point header")
	}
	p := &d.pic
	p.r.Reset(data)
	if err := p.h.readAdvanced(&p.r, p.t, &d.seq); err != nil {
		return err
	}
	switch {
	case p.h.typ == pictureSkipped:
		d.repeat(pts)
		return nil
	case p.h.coding == codedFieldInterlaced:
		return d.decodeFields(rest, pts)
	}
	return d.decodePicture(pts, rest)
}

// repeat makes a skipped picture: the last anchor once more.
func (d *Decoder) repeat(pts time.Duration) {
	if d.next == nil {
		return
	}
	h := &d.pic.h
	h.typ, h.coding, h.respic = pictureSkipped, d.next.coding, d.next.respic
	f := d.spare()
	f.copyFrom(d.next)
	d.place(f, pts)
}

// decodable reports whether what a frame that starts with a picture of a
// type refers to is there. It is not after a seek or a cut.
func (d *Decoder) decodable(t pictureType) bool {
	switch t {
	case pictureP, pictureBI:
		return d.next != nil
	case pictureB:
		return d.past != nil
	case pictureI, pictureSkipped:
	}
	return true
}

// decodePicture decodes the frame whose header has been read, or passes it
// over where it is not decodable.
func (d *Decoder) decodePicture(pts time.Duration, slices []unit) error {
	p := &d.pic
	if !d.decodable(p.h.typ) {
		return nil
	}
	f := d.spare()
	if err := d.decodeInto(f, field{}, slices); err != nil {
		return err
	}
	d.place(f, pts)
	return nil
}

// decodeFields decodes the frame of two fields whose header has been read,
// rest being its units after the first.
func (d *Decoder) decodeFields(rest []unit, pts time.Duration) error {
	p := &d.pic
	if !d.decodable(p.h.typ) {
		return nil
	}
	second := slices.IndexFunc(rest, func(u unit) bool { return u.kind == unitField })
	if second < 0 {
		return invalid("a frame of one field")
	}
	var before [2]remap
	if d.next != nil {
		before = d.next.remap
	}
	f := d.spare()
	first := field{bottom: p.h.bottomFirst}
	err := d.decodeField(f, first, rest[:second])
	if err == nil {
		p.r.Reset(rest[second].data)
		err = d.decodeField(f, field{second: true, bottom: !first.bottom}, rest[second+1:])
	}
	if err != nil {
		if d.next != nil {
			d.next.remap = before
		}
		return err
	}
	d.place(f, pts)
	return nil
}

func (d *Decoder) decodeField(f *frame, half field, slices []unit) error {
	p := &d.pic
	if err := p.h.readField(&p.r, p.t, &d.seq, half); err != nil {
		return err
	}
	return d.decodeInto(f, half, slices)
}

// decodeInto decodes the picture whose header has been read into f, or the
// one field of it.
func (d *Decoder) decodeInto(f *frame, half field, slices []unit) error {
	p := &d.pic
	if err := d.refer(f, half); err != nil {
		return err
	}
	p.begin(f, half)
	if err := p.read(slices); err != nil {
		return err
	}
	for _, refs := range p.refs {
		for i, ref := range refs {
			if ref == nil {
				continue
			}
			ref.matchRange(p.h.rangeRed)
			if c := &p.h.intensities[i]; c.on && p.h.typ == pictureP {
				ref.remap[i].compensate(*c)
			}
		}
	}
	d.crew.rebuild(p)
	f.rangeRed = p.h.rangeRed
	return nil
}

// refer sets what the picture whose header has been read refers to. The
// second field of a frame refers to the first where that is not for later
// ones to (10.3.3 and 10.4).
func (d *Decoder) refer(f *frame, half field) error {
	p := &d.pic
	p.refs = [2][2]*frame{}
	switch p.h.typ {
	case pictureP:
		p.refs[forward] = [2]*frame{d.next, d.next}
	case pictureB:
		co := half.parity()
		if (p.h.coding == codedFieldInterlaced) != (d.next.coding == codedFieldInterlaced) {
			return unsupported("a B picture of frames before one of fields, or the other way around")
		}
		p.refs = [2][2]*frame{{d.past, d.past}, {d.next, d.next}}
		p.colocated, p.colocatedHalves = d.next.mbs[co], d.next.halves[co]
	case pictureI, pictureBI, pictureSkipped:
		return nil
	}
	for _, refs := range p.refs {
		if refs[0] != nil && refs[0].respic != p.h.respic {
			return invalid("a reference of another resolution")
		}
	}
	if half.second {
		p.refs[forward][half.parity()^1] = f
	}
	return nil
}

// place returns the picture f or holds it back, by where it comes in
// display order.
func (d *Decoder) place(f *frame, pts time.Duration) {
	h := &d.pic.h
	f.finish(&d.seq)
	f.out.PTS = pts
	if !h.typ.anchor() {
		d.emit(f)
		return
	}
	if d.held {
		d.emit(d.next)
	}
	d.past, d.next = d.next, f
	d.held = d.seq.profile == profileAdvanced || d.seq.maxBFrames > 0
	if !d.held {
		d.emit(f)
	}
}
