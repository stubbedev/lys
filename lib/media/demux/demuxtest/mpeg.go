package demuxtest

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"slices"

	"github.com/stubbedev/lys/lib/intconv"
)

// NoStamp is a timestamp a PES packet does not have.
const NoStamp = -1

const (
	stampMask   = 1<<33 - 1
	tsPacket    = 188
	tsPayload   = tsPacket - 4
	tsMapPID    = 0x1000
	tsFirstPID  = 0x100
	tsPAT       = 0
	tsPMT       = 2
	psPackSize  = 14
	psMaxPacket = 2025
)

// PES is one PES packet of a stream: its payload and its timestamps in
// ticks of 90 kHz, either of them NoStamp, wrapped to 33 bits when
// written.
type PES struct {
	Data     []byte
	PTS, DTS int64
}

// MPEGStream is an elementary stream to multiplex.
type MPEGStream struct {
	// Type is the stream_type the program map gives, Descriptors what
	// it says besides, and ID the stream_id of its PES packets.
	Type        byte
	Descriptors []byte
	ID          byte
	Packets     []PES
}

// TSOptions are how a transport stream is laid out.
type TSOptions struct {
	// Bluray writes the 192-byte packets of a BDAV stream, its program
	// registered as a disc's.
	Bluray bool
	// Before are programs of no video or sound the association lists
	// ahead of the one with the streams.
	Before int
}

// pesPacket is p as a PES packet; an MPEG-1 one where mpeg1 is set. A
// payload past what the length field holds has no length.
func pesPacket(id byte, p PES, mpeg1 bool) []byte {
	stamp := func(kind byte, v int64) []byte {
		v &= stampMask
		return []byte{kind<<4 | byte(v>>29)&0xe | 1, byte(v >> 22), byte(v>>14) | 1, byte(v >> 7), byte(v<<1) | 1} //nolint:gosec // the bits each byte holds
	}
	var stamps []byte
	flags := byte(0)
	switch {
	case p.PTS != NoStamp && p.DTS != NoStamp:
		flags = 3
		stamps = append(stamp(3, p.PTS), stamp(1, p.DTS)...)
	case p.PTS != NoStamp:
		flags = 2
		stamps = stamp(2, p.PTS)
	}
	head := []byte{0x80, flags << 6, byte(len(stamps))} //nolint:gosec // at most ten
	if mpeg1 {
		head = nil
		if flags == 0 {
			stamps = []byte{0x0f}
		}
	}
	n := len(head) + len(stamps) + len(p.Data)
	if n > 0xffff {
		n = 0
	}
	b := binary.BigEndian.AppendUint16([]byte{0, 0, 1, id}, intconv.Must[uint16](n))
	return append(append(append(b, head...), stamps...), p.Data...)
}

// inOrder are the packets of streams in the order they are written: by
// decoding time, one without following the one before it.
func inOrder(streams []MPEGStream) (packets []struct{ Stream, Packet int }) {
	type key struct {
		at             int64
		stream, packet int
	}
	var keys []key
	for i, s := range streams {
		last := int64(0)
		for k, p := range s.Packets {
			if at := max(p.PTS, p.DTS); at != NoStamp {
				last = at
				if p.DTS != NoStamp {
					last = p.DTS
				}
			}
			keys = append(keys, key{last, i, k})
		}
	}
	slices.SortStableFunc(keys, func(a, b key) int {
		if a.stream == b.stream {
			return cmp.Compare(a.packet, b.packet)
		}
		return cmp.Compare(a.at, b.at)
	})
	for _, k := range keys {
		packets = append(packets, struct{ Stream, Packet int }{k.stream, k.packet})
	}
	return packets
}

// tsSection is a table section with its checksum.
func tsSection(table byte, id uint16, body []byte) []byte {
	b := []byte{table}
	b = binary.BigEndian.AppendUint16(b, 0xb000|intconv.Must[uint16](len(body)+9))
	b = binary.BigEndian.AppendUint16(b, id)
	b = append(append(b, 0xc1, 0, 0), body...)
	crc := ^uint32(0)
	for _, c := range b {
		for i := 7; i >= 0; i-- {
			carry := crc>>31 ^ uint32(c)>>i&1
			crc <<= 1
			if carry != 0 {
				crc ^= 0x04c11db7
			}
		}
	}
	return binary.BigEndian.AppendUint32(b, crc)
}

// TS is an MPEG transport stream of one program of streams, whose PIDs
// count from 0x100, its tables again before every sixteenth PES packet.
func TS(streams []MPEGStream, o TSOptions) []byte {
	var out []byte
	continuity := map[uint16]byte{}
	write := func(pid uint16, payload []byte) {
		for first := true; first || len(payload) > 0; first = false {
			if o.Bluray {
				out = append(out, 0, 0, 0, 0)
			}
			head := pid
			if first {
				head |= 0x4000
			}
			n := min(len(payload), tsPayload)
			out = binary.BigEndian.AppendUint16(append(out, 0x47), head)
			control := byte(0x10) | continuity[pid]
			continuity[pid] = (continuity[pid] + 1) & 15
			if pad := tsPayload - n; pad > 0 {
				out = append(out, control|0x20, byte(pad-1))
				if pad > 1 {
					out = append(append(out, 0), bytes.Repeat([]byte{0xff}, pad-2)...)
				}
			} else {
				out = append(out, control)
			}
			out = append(out, payload[:n]...)
			payload = payload[n:]
		}
	}
	var pat []byte
	number := uint16(1)
	for ; int(number) <= o.Before; number++ {
		pat = binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(pat, number), 0xe000|(tsMapPID+number))
	}
	pat = binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(pat, number), 0xe000|(tsMapPID+number))
	pmt := []byte{0xe1, 0, 0xf0, 0}
	if o.Bluray {
		pmt = append([]byte{0xe1, 0, 0xf0, 6, 5, 4}, "HDMV"...)
	}
	for i, s := range streams {
		pmt = binary.BigEndian.AppendUint16(append(pmt, s.Type), 0xe000|(tsFirstPID+intconv.Must[uint16](i)))
		pmt = append(binary.BigEndian.AppendUint16(pmt, 0xf000|intconv.Must[uint16](len(s.Descriptors))), s.Descriptors...)
	}
	for n, k := range inOrder(streams) {
		if n%16 == 0 {
			write(0, append([]byte{0}, tsSection(tsPAT, 1, pat)...))
			for i := uint16(1); i < number; i++ {
				write(tsMapPID+i, append([]byte{0}, tsSection(tsPMT, i, []byte{0xff, 0xff, 0xf0, 0, 0x05, 0xf0, 0, 0xf0, 0})...))
			}
			write(tsMapPID+number, append([]byte{0}, tsSection(tsPMT, number, pmt)...))
		}
		s := streams[k.Stream]
		write(tsFirstPID+intconv.Must[uint16](k.Stream), pesPacket(s.ID, s.Packets[k.Packet], false))
	}
	return out
}

// PSOptions are how a program stream is laid out: as an MPEG-1 system
// stream, or with a program stream map.
type PSOptions struct {
	MPEG1, Map bool
}

// PS is an MPEG program stream of streams, a pack for each packet. A PES
// packet longer than a pack of 2048 bytes takes several, the ones after
// the first without timestamps.
func PS(streams []MPEGStream, o PSOptions) []byte {
	var out []byte
	pack := func(at int64) {
		at = max(at, 0) & stampMask
		out = append(out, 0, 0, 1, 0xba)
		if o.MPEG1 {
			out = append(out, 0x21|byte(at>>29)&0xe, byte(at>>22), byte(at>>14)|1, byte(at>>7), byte(at<<1)|1, 0x80, 0, 1) //nolint:gosec // the bits each byte holds
			return
		}
		out = append(out, 0x44|byte(at>>27)&0x38|byte(at>>28)&3, byte(at>>20), byte(at>>12)&0xf8|4|byte(at>>13)&3, byte(at>>5), byte(at<<3)&0xf8|4, 1, 0, 0, 3, 0xf8) //nolint:gosec // the bits each byte holds
	}
	last := int64(0)
	for n, k := range inOrder(streams) {
		s := streams[k.Stream]
		p := s.Packets[k.Packet]
		if n == 0 && o.Map {
			var types []byte
			for _, s := range streams {
				types = append(binary.BigEndian.AppendUint16(append(types, s.Type, s.ID), intconv.Must[uint16](len(s.Descriptors))), s.Descriptors...)
			}
			pack(max(p.PTS, p.DTS))
			out = binary.BigEndian.AppendUint16(append(out, 0, 0, 1, 0xbc), intconv.Must[uint16](len(types)+10))
			out = binary.BigEndian.AppendUint16(append(out, 0xe0, 0xff, 0, 0), intconv.Must[uint16](len(types)))
			out = append(append(out, types...), 0, 0, 0, 0)
		}
		for first := true; first || len(p.Data) > 0; first = false {
			last = max(last, p.DTS)
			pack(last)
			size := min(len(p.Data), psMaxPacket-psPackSize)
			out = append(out, pesPacket(s.ID, PES{Data: p.Data[:size], PTS: p.PTS, DTS: p.DTS}, o.MPEG1)...)
			p = PES{Data: p.Data[size:], PTS: NoStamp, DTS: NoStamp}
		}
	}
	return append(out, 0, 0, 1, 0xb9)
}
