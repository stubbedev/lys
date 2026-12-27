package demux

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
)

const (
	tsPacketSize = 188
	// m2tsPacketSize is a packet of a BDAV stream, m2tsLead the arrival
	// time before each of its transport packets.
	m2tsPacketSize = 192
	m2tsLead       = m2tsPacketSize - tsPacketSize
	tsSync         = 0x47
	tsPATPID       = 0
	// tsConfirm is how many packets in a row make a file a transport
	// stream, tsResync how many find the sync again, or are a file that
	// holds no more.
	tsConfirm = 5
	tsResync  = 3
	// tsScanBytes is how much one step searches for the sync.
	tsScanBytes = 1 << 20

	tsTablePAT = 0
	tsTablePMT = 2
	// tsSectionHeader is a table section's header up to its length,
	// tsSectionFixed the rest of one with the long syntax, tsCRCSize its
	// checksum, and tsMaxSection the longest.
	tsSectionHeader = 3
	tsSectionFixed  = 5
	tsCRCSize       = 4
	tsMaxSection    = 1024
	tsMaxStreams    = 64
	tsMaxPrograms   = 1024
)

// The stream_type values (ISO/IEC 13818-1, Table 2-34, and those ATSC
// and Blu-ray discs assign).
const (
	streamMPEG1Video   = 0x01
	streamMPEG2Video   = 0x02
	streamMPEG1Audio   = 0x03
	streamMPEG2Audio   = 0x04
	streamPrivate      = 0x06
	streamAAC          = 0x0f
	streamMPEG4Video   = 0x10
	streamAACLATM      = 0x11
	streamH264         = 0x1b
	streamH265         = 0x24
	streamVVC          = 0x33
	streamAC3          = 0x81
	streamEAC3ATSC     = 0x87
	streamBlurayLPCM   = 0x80
	streamBlurayDTS    = 0x82
	streamBlurayTrueHD = 0x83
	streamBlurayEAC3   = 0x84
	streamBlurayDTSHD  = 0x85
	streamBlurayDTSMA  = 0x86
	streamBlurayPGS    = 0x90
	streamBlurayEAC3B  = 0xa1
	streamBlurayDTSB   = 0xa2
	streamVC1          = 0xea
)

// The descriptors (ISO/IEC 13818-1, 2.6, and ETSI EN 300 468) that say
// what a private stream is.
const (
	descriptorRegistration = 0x05
	descriptorTeletext     = 0x56
	descriptorSubtitling   = 0x59
	descriptorAC3          = 0x6a
	descriptorEAC3         = 0x7a
	descriptorDTS          = 0x7b
	descriptorAAC          = 0x7c

	registrationBluray = "HDMV"
)

// tsDescriptors calls fn with each descriptor of b.
func tsDescriptors(b []byte, fn func(tag byte, body []byte)) {
	for len(b) >= 2 && len(b) >= 2+int(b[1]) {
		fn(b[0], b[2:2+int(b[1])])
		b = b[2+int(b[1]):]
	}
}

// listedStream is a stream the multiplex says t of.
func listedStream(t Track, f framer) *elementary {
	return &elementary{track: t, kind: t.Kind, codec: t.Codec, framer: f}
}

// newElementary is the stream of a stream_type, with its descriptors;
// bluray is set where the program registers itself as a disc's.
func newElementary(kind byte, descriptors []byte, bluray bool) *elementary {
	name := fmt.Sprintf("stream type 0x%02x", kind)
	video := func(c Codec, s pictureSyntax) *elementary {
		return listedStream(Track{Kind: Video, Codec: c, CodecName: name}, newStartCodes(s))
	}
	sound := func(c Codec, s soundSyntax) *elementary {
		return listedStream(Track{Kind: Audio, Codec: c, CodecName: name}, &soundFrames{syntax: s})
	}
	other := func(k Kind, name string) *elementary {
		e := listedStream(Track{Kind: k, CodecName: name}, opaque{})
		e.whole = true
		return e
	}
	switch kind {
	case streamMPEG1Video, streamMPEG2Video:
		return video(MPEG2, &mpeg2Syntax{})
	case streamMPEG1Audio, streamMPEG2Audio:
		return sound(MP2, mpaSyntax{})
	case streamAAC:
		return sound(AAC, adtsSyntax{})
	case streamMPEG4Video:
		return video(MPEG4, &mpeg4Syntax{})
	case streamAACLATM:
		return other(Audio, "AAC in LATM")
	case streamH264:
		return video(H264, &h264Syntax{})
	case streamH265:
		return video(H265, &hevcSyntax{})
	case streamVVC:
		return other(Video, "H.266")
	case streamVC1:
		return video(VC1, &vc1Syntax{})
	case streamAC3:
		return sound(AC3, ac3Syntax{})
	}
	if bluray {
		switch kind {
		case streamBlurayLPCM:
			e := listedStream(Track{Kind: Audio, Codec: PCM, CodecName: "Blu-ray LPCM"}, &blurayLPCM{})
			e.whole = true
			return e
		case streamBlurayDTS, streamBlurayDTSB:
			return other(Audio, "DTS")
		case streamBlurayDTSHD, streamBlurayDTSMA:
			return other(Audio, "DTS-HD")
		case streamBlurayTrueHD:
			return other(Audio, "TrueHD")
		case streamBlurayEAC3, streamBlurayEAC3B:
			return sound(EAC3, ac3Syntax{enhanced: true})
		case streamBlurayPGS:
			return other(Subtitle, "Blu-ray PGS")
		}
	}
	if kind == streamEAC3ATSC {
		return sound(EAC3, ac3Syntax{enhanced: true})
	}
	found := other(Other, name)
	if kind != streamPrivate {
		return found
	}
	tsDescriptors(descriptors, func(tag byte, body []byte) {
		switch tag {
		case descriptorAC3:
			found = sound(AC3, ac3Syntax{})
		case descriptorEAC3:
			found = sound(EAC3, ac3Syntax{enhanced: true})
		case descriptorDTS:
			found = other(Audio, "DTS")
		case descriptorAAC:
			found = other(Audio, "AAC in LATM")
		case descriptorTeletext:
			found = other(Subtitle, "teletext")
		case descriptorSubtitling:
			found = other(Subtitle, "DVB subtitles")
		case descriptorRegistration:
			if len(body) < 4 {
				return
			}
			switch id := string(body[:4]); id {
			case "AC-3":
				found = sound(AC3, ac3Syntax{})
			case "EAC3":
				found = sound(EAC3, ac3Syntax{enhanced: true})
			case "HEVC":
				found = video(H265, &hevcSyntax{})
			case "VC-1":
				found = video(VC1, &vc1Syntax{})
			case "DTS1", "DTS2", "DTS3":
				found = other(Audio, "DTS")
			case "Opus":
				found = other(Audio, "Opus in a transport stream")
			}
		}
	})
	return found
}

// tsStreamInfo is one elementary stream a program map lists.
type tsStreamInfo struct {
	pid         uint16
	kind        byte
	descriptors []byte
}

// tsProgram is one program: its number, the PID of its map, and the map
// once it came.
type tsProgram struct {
	number uint16
	pid    uint16
	mapped bool
	bluray bool
	info   []tsStreamInfo
}

// tsPID is what is read of one PID.
type tsPID struct {
	// stream is nil for the PID of a table, whose section gathers in
	// section and which raw was last read of.
	stream       *elementary
	section, raw []byte

	seen       bool
	continuity byte
	// open is set while a PES packet's payload comes, left its bytes to
	// come, negative where it does not say. header gathers a header that
	// is not whole, of the packet at off.
	open   bool
	left   int
	header []byte
	off    int64
}

func (p *tsPID) reset() {
	p.section, p.seen, p.open, p.header = p.section[:0], false, false, p.header[:0]
}

// tsFile is an MPEG transport stream (ISO/IEC 13818-1): the first
// program that has video, else the first that has sound.
type tsFile struct {
	program
	src *source
	// packet is the size of a packet, lead the bytes before its sync.
	packet, lead int64
	pos          int64
	pids         map[uint16]*tsPID
	programs     []tsProgram
	// chosen is the number of the program read, picked once one is.
	chosen uint16
	picked bool
	// version is the program association table's.
	version byte
}

// tsLayout is how long a transport stream's packets are and where in
// them the sync is; ok is false for a file that is none. A file cut out
// of a stream may start in the middle of a packet.
func tsLayout(src *source) (packet, lead int64, ok bool) {
	for _, l := range [...]struct{ packet, lead int64 }{{tsPacketSize, 0}, {m2tsPacketSize, m2tsLead}} {
		b, err := src.upTo(0, int(l.packet)*(tsConfirm+1))
		if err != nil {
			return 0, 0, false
		}
		if n := src.size / l.packet; n >= tsResync && src.size%l.packet == 0 && tsPacketsAt(b, l.packet, l.lead, int(min(n, tsConfirm))) {
			return l.packet, l.lead, true
		}
		for at := range min(l.packet, int64(len(b))) {
			if tsPacketsAt(b[at:], l.packet, l.lead, tsConfirm) {
				return l.packet, l.lead, true
			}
		}
	}
	return 0, 0, false
}

// tsPacketsAt reports whether n packets follow each other in b.
func tsPacketsAt(b []byte, packet, lead int64, n int) bool {
	for i := range int64(n) {
		at := i*packet + lead
		if at+tsPacketSize > int64(len(b)) {
			return false
		}
		// A sync byte, and an adaptation field control that is not the
		// reserved one.
		if b[at] != tsSync || b[at+3]&0x30 == 0 {
			return false
		}
	}
	return true
}

func isTS(src *source) bool {
	_, _, ok := tsLayout(src)
	return ok
}

func openTS(src *source) (*tsFile, error) {
	packet, lead, ok := tsLayout(src)
	if !ok {
		return nil, fmt.Errorf("no transport packets: %w", ErrUnknownFormat)
	}
	f := &tsFile{src: src, packet: packet, lead: lead, pids: map[uint16]*tsPID{tsPATPID: {}}}
	f.mux, f.size, f.listed = f, src.size, true
	if err := f.pick(); err != nil {
		return nil, err
	}
	if err := f.probe(); err != nil {
		return nil, err
	}
	return f, nil
}

// pick reads the program tables until it can tell the first program
// with video, and takes that or, without one, the first with sound.
func (f *tsFile) pick() error {
	f.seekTo(0)
	limit := int64(probeBytes)
	for {
		at := f.position()
		p, sure := f.first()
		if sure || at >= limit && p != nil || at >= probeLimit {
			if p == nil {
				return fmt.Errorf("no program with video or sound in the first %d bytes: %w", at, ErrMalformed)
			}
			f.take(p)
			return nil
		}
		if err := f.step(&f.piece); errors.Is(err, io.EOF) {
			limit = 0
			if p == nil {
				return fmt.Errorf("no program map with video or sound: %w", ErrMalformed)
			}
		} else if err != nil {
			return err
		}
	}
}

// first is the program to read among those mapped so far, and whether
// the ones still to come cannot change that.
func (f *tsFile) first() (*tsProgram, bool) {
	var sound *tsProgram
	complete := len(f.programs) > 0
	for i := range f.programs {
		p := &f.programs[i]
		if !p.mapped {
			complete = false
			continue
		}
		var video, audio bool
		for _, s := range p.info {
			k := newElementary(s.kind, s.descriptors, p.bluray).track.Kind
			video, audio = video || k == Video, audio || k == Audio
		}
		if video {
			return p, complete || !slices.ContainsFunc(f.programs[:i], func(p tsProgram) bool { return !p.mapped })
		}
		if audio && sound == nil {
			sound = p
		}
	}
	return sound, complete && sound != nil
}

// take makes the streams of p the file's.
func (f *tsFile) take(p *tsProgram) {
	f.chosen, f.picked = p.number, true
	for _, s := range p.info {
		if at := f.pids[s.pid]; at != nil && (at.stream != nil || s.pid == tsPATPID || s.pid == p.pid) {
			continue
		}
		e := newElementary(s.kind, s.descriptors, p.bluray)
		f.streams = append(f.streams, e)
		f.pids[s.pid] = &tsPID{stream: e}
	}
}

// follow moves the file's streams to the PIDs of a new map of the
// program, each to the first of its stream type and place among them. A
// PID that goes on with its stream type keeps its stream.
func (f *tsFile) follow(p *tsProgram) {
	if len(p.info) == 0 {
		return
	}
	listed := make([]Track, len(p.info))
	free := slices.Clone(f.streams)
	kept := make(map[uint16]bool, len(p.info))
	for i, s := range p.info {
		listed[i] = newElementary(s.kind, s.descriptors, p.bluray).track
		if at := f.pids[s.pid]; at != nil && at.stream != nil && at.stream.listedAs(&listed[i]) {
			kept[s.pid] = true
			free = slices.DeleteFunc(free, func(e *elementary) bool { return e == at.stream })
		}
	}
	for pid, at := range f.pids {
		if at.stream != nil && !kept[pid] {
			at.stream.interrupt()
			delete(f.pids, pid)
		}
	}
	for i, s := range p.info {
		if f.pids[s.pid] != nil {
			continue
		}
		k := slices.IndexFunc(free, func(e *elementary) bool { return e.listedAs(&listed[i]) })
		if k < 0 {
			continue
		}
		f.pids[s.pid] = &tsPID{stream: free[k]}
		free = slices.Delete(free, k, k+1)
	}
}

// listedAs reports whether t, as a program map lists it, is what e was
// listed as.
func (e *elementary) listedAs(t *Track) bool { return e.kind == t.Kind && e.codec == t.Codec }

func (f *tsFile) position() int64 { return f.pos }

func (f *tsFile) seekTo(off int64) {
	f.pos = max(off, 0)
	for _, p := range f.pids {
		p.reset()
	}
}

// step reads one transport packet, or searches for the next where the
// sync is lost.
func (f *tsFile) step(c *chunk) error {
	*c = chunk{}
	if f.pos+f.packet > f.src.size {
		return io.EOF
	}
	b, err := f.src.view(f.pos+f.lead, tsPacketSize)
	if err != nil {
		return err
	}
	if b[0] != tsSync {
		return f.resync()
	}
	off := f.pos
	f.pos += f.packet
	const transportError, hasField, hasPayload = 0x80, 0x20, 0x10
	pid := uint16(b[1]&0x1f)<<8 | uint16(b[2])
	p := f.pids[pid]
	if p == nil || b[1]&transportError != 0 || b[3]&hasPayload == 0 || b[3]>>6 != 0 {
		return nil
	}
	starts, continuity := b[1]&0x40 != 0, b[3]&15
	payload := b[4:]
	discontinuity := false
	if b[3]&hasField != 0 {
		n := int(payload[0])
		if n >= len(payload) {
			return nil
		}
		discontinuity = n > 0 && payload[1]&0x80 != 0
		payload = payload[1+n:]
	}
	if p.seen && !discontinuity {
		switch continuity {
		case p.continuity:
			return nil
		case (p.continuity + 1) & 15:
		default:
			p.reset()
			if p.stream != nil {
				p.stream.interrupt()
			}
		}
	}
	p.seen, p.continuity = true, continuity
	if p.stream == nil {
		f.table(pid, p, payload, starts)
		return nil
	}
	f.payload(p, payload, starts, off, c)
	return nil
}

// resync goes to the next place packets follow each other, tsScanBytes
// at a time.
func (f *tsFile) resync() error {
	for end := f.pos + tsScanBytes; f.pos < end; {
		b, err := f.src.upTo(f.pos+f.lead, windowSize)
		if err != nil {
			return io.EOF
		}
		i := bytes.IndexByte(b, tsSync)
		if i < 0 {
			f.pos += int64(len(b))
			continue
		}
		f.pos += int64(i)
		if f.syncedAt(f.pos) {
			return nil
		}
		f.pos++
	}
	return nil
}

// syncedAt reports whether tsResync packets, or those the file still
// holds, start at off.
func (f *tsFile) syncedAt(off int64) bool {
	n := min((f.src.size-off)/f.packet, tsResync)
	if n <= 0 {
		return false
	}
	b, err := f.src.view(off, int(n*f.packet))
	return err == nil && tsPacketsAt(b, f.packet, f.lead, int(n))
}

// payload takes a transport packet's payload into its PES packet.
func (f *tsFile) payload(p *tsPID, b []byte, starts bool, off int64, c *chunk) {
	if starts {
		p.header, p.open, p.off = p.header[:0], false, off
	} else if !p.open && len(p.header) == 0 {
		return
	}
	if !p.open {
		if len(p.header) > 0 {
			p.header = append(p.header, b...)
			b = p.header
		}
		h, need := parsePES(b)
		switch {
		case need < 0:
			p.header = p.header[:0]
			return
		case need > 0:
			if len(p.header) == 0 {
				p.header = append(p.header, b...)
			}
			return
		}
		p.header, p.open, p.left = p.header[:0], h.id != psPadding, h.body
		if !p.open {
			return
		}
		b = b[h.size:]
		c.start, c.mark = true, mark{off: p.off, pts: h.pts, dts: h.dts}
	}
	if p.left >= 0 {
		b = b[:min(len(b), p.left)]
		p.left -= len(b)
	}
	c.stream, c.data = p.stream, b
}

// table takes a transport packet's payload into the PID's table section
// and reads the ones it completes.
func (f *tsFile) table(pid uint16, p *tsPID, b []byte, starts bool) {
	if starts {
		if len(b) < 1 || int(b[0]) >= len(b) {
			p.section = p.section[:0]
			return
		}
		if len(p.section) > 0 {
			p.section = append(p.section, b[1:1+int(b[0])]...)
			f.sections(pid, p)
		}
		p.section = p.section[:0]
		b = b[1+int(b[0]):]
	} else if len(p.section) == 0 {
		return
	}
	p.section = append(p.section, b...)
	f.sections(pid, p)
}

// sections reads the whole sections gathered of a PID's.
func (f *tsFile) sections(pid uint16, p *tsPID) {
	b := p.section
	for len(b) >= tsSectionHeader && b[0] != 0xff {
		n := tsSectionHeader + (int(b[1]&15)<<8 | int(b[2]))
		if n > tsMaxSection {
			b = nil
			break
		}
		if len(b) < n {
			break
		}
		if s := b[:n]; n >= tsSectionHeader+tsSectionFixed+tsCRCSize && !bytes.Equal(s, p.raw) && mpegCRC(s) == 0 {
			p.raw = append(p.raw[:0], s...)
			f.section(pid, s[:n-tsCRCSize])
		}
		b = b[n:]
	}
	if len(b) > 0 && b[0] == 0xff {
		b = nil
	}
	p.section = p.section[:copy(p.section, b)]
}

// mpegCRC is the CRC-32 of a table section (ISO/IEC 13818-1, Annex A),
// zero over one that ends in its own.
func mpegCRC(b []byte) uint32 {
	crc := ^uint32(0)
	for _, c := range b {
		crc ^= uint32(c) << 24
		for range 8 {
			top := crc >> 31
			crc = crc<<1 ^ top*0x04c11db7
		}
	}
	return crc
}

// section reads a program association or map that is in force.
func (f *tsFile) section(pid uint16, s []byte) {
	const inForce = 1
	number := uint16(s[3])<<8 | uint16(s[4])
	if s[5]&inForce == 0 {
		return
	}
	body := s[tsSectionHeader+tsSectionFixed:]
	switch {
	case pid == tsPATPID && s[0] == tsTablePAT:
		// A table of one section, or of a new version, is the whole of it.
		version := s[5] >> 1 & 31
		f.association(body, s[7] == 0 || version != f.version)
		f.version = version
	case pid != tsPATPID && s[0] == tsTablePMT:
		f.programMap(pid, number, body)
	}
}

// association reads the programs of a PAT section; fresh starts the
// table over.
func (f *tsFile) association(b []byte, fresh bool) {
	old := f.programs
	if fresh {
		f.programs = nil
	}
	for ; len(b) >= 4 && len(f.programs) < tsMaxPrograms; b = b[4:] {
		number, pid := uint16(b[0])<<8|uint16(b[1]), uint16(b[2]&0x1f)<<8|uint16(b[3])
		if number == 0 || pid == tsPATPID {
			continue
		}
		p := tsProgram{number: number, pid: pid}
		is := func(o tsProgram) bool { return o.number == number && o.pid == pid }
		if slices.ContainsFunc(f.programs, is) {
			continue
		}
		if i := slices.IndexFunc(old, is); i >= 0 {
			p = old[i]
		}
		f.programs = append(f.programs, p)
		if at := f.pids[pid]; at == nil {
			f.pids[pid] = &tsPID{}
		}
	}
}

func (f *tsFile) programMap(pid, number uint16, b []byte) {
	i := slices.IndexFunc(f.programs, func(p tsProgram) bool { return p.number == number && p.pid == pid })
	if i < 0 || len(b) < 4 {
		return
	}
	n := int(b[2]&15)<<8 | int(b[3])
	if n > len(b)-4 {
		return
	}
	p := tsProgram{number: number, pid: pid, mapped: true}
	tsDescriptors(b[4:4+n], func(tag byte, body []byte) {
		p.bluray = p.bluray || tag == descriptorRegistration && bytes.HasPrefix(body, []byte(registrationBluray))
	})
	for b = b[4+n:]; len(b) >= 5 && len(p.info) < tsMaxStreams; {
		n := int(b[3]&15)<<8 | int(b[4])
		if n > len(b)-5 {
			break
		}
		p.info = append(p.info, tsStreamInfo{kind: b[0], pid: uint16(b[1]&0x1f)<<8 | uint16(b[2]), descriptors: bytes.Clone(b[5 : 5+n])})
		b = b[5+n:]
	}
	f.programs[i] = p
	if !f.picked {
		return
	}
	// A recording joined to another may number its program anew.
	gone := !slices.ContainsFunc(f.programs, func(p tsProgram) bool { return p.number == f.chosen })
	if number == f.chosen || gone && i == 0 {
		f.chosen = number
		f.follow(&f.programs[i])
	}
}
