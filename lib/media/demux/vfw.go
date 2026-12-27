package demux

import (
	"encoding/binary"
	"errors"
	"io"
	"slices"
	"time"
)

// Video for Windows has no picture that presents after a later one: a
// container that takes its formats, as AVI and Matroska's VFW tracks do,
// stores H.264 in decoding order, one time after the other, and mostly in
// the byte stream format.

const (
	// vfwProbe is how many packets are read for the parameter sets.
	vfwProbe = 64
	// maxReorder is how many pictures may precede another in decoding
	// order and follow it in display order (H.264, A.3.1).
	maxReorder = 16
)

// vfwContainer is a container with Video for Windows' formats.
type vfwContainer interface {
	container
	// vfw reports whether a track is stored as Video for Windows does.
	vfw(track int) bool
	// rewind makes the file's first packet the next.
	rewind()
}

// vfwPacket is a packet read ahead, in a buffer of its own.
type vfwPacket struct {
	Packet
	vfwOrder
}

// vfwSlot is a time stored with a packet, and how long it lasts.
type vfwSlot struct{ at, length time.Duration }

// vfwOrder is a picture's place in display order: its position among
// those of its sequence, which an IDR picture starts, and the slot stored
// with it.
type vfwOrder struct {
	stored             vfwSlot
	sequence, position int
	// ordered is false for a picture that presents as it decodes.
	ordered bool
}

// before reports whether o presents before p does.
func (o vfwOrder) before(p vfwOrder) bool {
	return o.ordered && p.ordered && o.sequence == p.sequence && o.position < p.position
}

// vfwTrack is an H.264 track of a vfwContainer.
type vfwTrack struct {
	syntax h264Syntax
	// lengthSize is the size of the lengths before the packets' units,
	// zero where they have start codes.
	lengthSize int
	// running is set once a picture came since the start or a seek; base
	// is the position the next counts from, in sequence.
	running        bool
	base, sequence int
	// shown are the pictures handed out last, after the slots of those
	// that follow the one being timed.
	shown []vfwOrder
	after []vfwSlot
}

// vfwFile hands out the H.264 packets of a vfwContainer as MP4 has them:
// length-prefixed, with the times they present at.
//
// The pictures present in the stored slots, in display order. So a
// picture's slot is the one stored as many pictures later as follow it and
// present before it, less as many as precede it and present after it.
type vfwFile struct {
	vfwContainer
	info []Track
	// h264 is the state of each H.264 track, nil for the others.
	h264 []*vfwTrack
	// queue is the packets read ahead, in file order, free the buffers
	// they need no more, and end why there are none after them.
	queue []vfwPacket
	free  [][]byte
	end   error
}

// withH264 is c with its H.264 tracks as MP4 has them.
func withH264(c vfwContainer) (container, error) {
	stored := func(t Track) bool { return t.Codec == H264 && c.vfw(t.Index) }
	if !slices.ContainsFunc(c.tracks(), stored) {
		return c, nil
	}
	f := &vfwFile{vfwContainer: c, info: slices.Clone(c.tracks()), h264: make([]*vfwTrack, len(c.tracks()))}
	for i := range f.info {
		if t := &f.info[i]; stored(*t) {
			s := &vfwTrack{}
			ok, err := s.describe(c, t)
			if err != nil {
				return nil, err
			}
			if ok {
				f.h264[i] = s
			} else {
				t.Codec, t.CodecName, t.Config = Unknown, "H.264 without parameter sets", nil
			}
		}
	}
	return f, nil
}

// describe fills in t from its parameter sets, those of its configuration
// or of its first packets, and reports whether there are any.
func (s *vfwTrack) describe(c vfwContainer, t *Track) (bool, error) {
	if len(t.Config) > avcLengthAt && t.Config[0] == avcCVersion {
		s.lengthSize = int(t.Config[avcLengthAt]&3) + 1
		for unit := range avcSets(t.Config) {
			s.syntax.parameters(unit)
		}
		return true, t.configure(t.Config)
	}
	s.read(t.Config)
	selected := make([]bool, len(c.tracks()))
	selected[t.Index] = true
	defer c.rewind()
	c.rewind()
	var buf []byte
	for range vfwProbe {
		p, err := c.next(selected, buf[:0])
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return false, err
		}
		buf = p.Data
		s.read(p.Data)
		if s.syntax.describe(t) {
			return true, nil
		}
	}
	return false, nil
}

// units calls fn with each NAL unit of a packet.
func (s *vfwTrack) units(packet []byte, fn func(unit []byte)) {
	if s.lengthSize == 0 {
		startUnits(packet, func(_ int, unit []byte) bool {
			fn(unit)
			return true
		})
		return
	}
	for len(packet) >= s.lengthSize {
		var size [4]byte
		copy(size[len(size)-s.lengthSize:], packet)
		packet = packet[s.lengthSize:]
		n := min(uint64(binary.BigEndian.Uint32(size[:])), uint64(len(packet)))
		fn(packet[:n])
		packet = packet[n:]
	}
}

// read is the access unit that packet is.
func (s *vfwTrack) read(packet []byte) (u accessUnit) {
	s.units(packet, func(unit []byte) { s.syntax.add(unit, s.syntax.role(unit)) })
	s.syntax.finish(&u)
	return u
}

// place is where the picture of an access unit, stored in a slot, is in
// display order.
func (s *vfwTrack) place(u *accessUnit, stored vfwSlot) vfwOrder {
	o := vfwOrder{stored: stored, ordered: u.order.span > 0}
	if o.ordered {
		if u.order.restart || !s.running {
			s.sequence++
			s.base = 0
			if !u.order.restart {
				s.base = u.order.position
			}
		}
		s.running = true
		o.position = u.order.near(s.base)
		if !u.order.disposable {
			s.base = o.position
		}
	}
	o.sequence = s.sequence
	return o
}

func (f *vfwFile) tracks() []Track { return f.info }

// drop forgets what was read ahead.
func (f *vfwFile) drop() {
	for i := range f.queue {
		f.free = append(f.free, f.queue[i].Data)
	}
	f.queue, f.end = f.queue[:0], nil
	for _, s := range f.h264 {
		if s != nil {
			s.running, s.shown = false, s.shown[:0]
		}
	}
}

// read adds the file's next packet to the queue.
func (f *vfwFile) read(selected []bool) {
	p := vfwPacket{}
	if p.Packet, f.end = f.fetch(selected); f.end != nil {
		return
	}
	if s := f.h264[p.Track]; s != nil {
		u := s.read(p.Data)
		p.vfwOrder = s.place(&u, vfwSlot{p.PTS, p.Duration})
		if s.lengthSize == 0 {
			data := s.syntax.render(f.buffer(), p.Data)
			f.free = append(f.free, p.Data)
			p.Data = data
		}
	}
	f.queue = append(f.queue, p)
}

// fetch is the container's next packet, in a buffer of its own.
func (f *vfwFile) fetch(selected []bool) (Packet, error) {
	buf := f.buffer()
	p, err := f.vfwContainer.next(selected, buf)
	if err != nil {
		f.free = append(f.free, buf)
	}
	return p, err
}

// buffer is an empty buffer, one needed no more if there is any.
func (f *vfwFile) buffer() []byte {
	n := len(f.free) - 1
	if n < 0 {
		return nil
	}
	b := f.free[n]
	f.free = f.free[:n]
	return b[:0]
}

// settle reads ahead until the time of the packet at i of the queue is
// certain, and sets it.
func (f *vfwFile) settle(i int, selected []bool) {
	if s := f.h264[f.queue[i].Track]; s != nil && f.queue[i].ordered {
		slot := f.presents(i, s, selected)
		f.queue[i].PTS, f.queue[i].Duration = slot.at, slot.length
	}
}

func (f *vfwFile) presents(i int, s *vfwTrack, selected []bool) vfwSlot {
	at := f.queue[i]
	earlier := 0
	for _, o := range s.shown {
		if at.before(o) {
			earlier++
		}
	}
	s.after = s.after[:0]
	later := 0
	for k := i + 1; len(s.after) < maxReorder; k++ {
		for k >= len(f.queue) && f.end == nil {
			f.read(selected)
		}
		if k >= len(f.queue) {
			break
		}
		p := &f.queue[k]
		if p.Track != at.Track {
			continue
		}
		if !p.ordered || p.sequence != at.sequence {
			break
		}
		s.after = append(s.after, p.stored)
		if p.before(at.vfwOrder) {
			later++
		}
	}
	switch shift := later - earlier; {
	case shift > 0:
		return s.after[shift-1]
	case shift < 0:
		return s.shown[len(s.shown)+shift].stored
	}
	return at.stored
}

func (f *vfwFile) next(selected []bool, buf []byte) (Packet, error) {
	for {
		if len(f.queue) == 0 && f.end == nil {
			f.read(selected)
		}
		if len(f.queue) == 0 {
			return Packet{}, f.end
		}
		f.settle(0, selected)
		p := f.queue[0]
		f.queue = slices.Delete(f.queue, 0, 1)
		if s := f.h264[p.Track]; s != nil {
			if len(s.shown) == maxReorder {
				s.shown = slices.Delete(s.shown, 0, 1)
			}
			s.shown = append(s.shown, p.vfwOrder)
		}
		if selected[p.Track] {
			// The caller has the packet's buffer from here on, and this
			// file the caller's.
			f.free = append(f.free, buf)
			return p.Packet, nil
		}
		f.free = append(f.free, p.Data)
	}
}

// seek goes on at the last keyframe that presents at or before t. The
// container finds the last stored by then, which presents later where
// pictures that follow it present before it.
func (f *vfwFile) seek(track int, t time.Duration, selected []bool) error {
	landed := time.Duration(-1)
	for at := t; ; at = landed - 1 {
		if err := f.vfwContainer.seek(track, at, selected); err != nil {
			return err
		}
		f.drop()
		if f.h264[track] == nil {
			return nil
		}
		i := -1
		for i < 0 && f.end == nil {
			f.read(selected)
			i = slices.IndexFunc(f.queue, func(p vfwPacket) bool { return p.Track == track })
		}
		if i < 0 {
			return nil
		}
		f.settle(i, selected)
		p := &f.queue[i]
		if p.PTS <= t || p.stored.at <= 0 || p.stored.at == landed {
			return nil
		}
		landed = p.stored.at
	}
}
