package demux

import (
	"encoding/binary"
	"fmt"
	"io"
	"time"
)

const (
	cafPacketTableHeader = 24
	// maxVarintBytes is the longest packet size a packet table codes:
	// seven bits a byte reach past maxPacketBytes.
	maxVarintBytes = 4
)

// cafPacketFile is a CAF file of packets of varying size and a constant
// count of frames, Apple Lossless: one track whose packets its packet
// table places back to back in the data chunk, every one a keyframe.
type cafPacketFile struct {
	src  *source
	info []Track
	// data is where the first packet starts, offsets where each
	// starts past it and where the last ends.
	data    int64
	offsets []int64
	// framesPerPacket is the frames each packet holds, priming those
	// of the first the stream drops, and valid those past them that
	// it plays.
	framesPerPacket int64
	priming         int64
	valid           int64
	rate            uint64
	pos             int
	meta            metadata
}

// openCAFPackets makes the file of a CAF file of Apple Lossless: its
// description, data chunk, magic cookie (kuki) and packet table (pakt),
// which sizes each packet in a variable-length integer.
func openCAFPackets(src *source, desc cafDesc, data riffChunk, kuki, pakt []byte, meta metadata) (*cafPacketFile, error) {
	track := Track{Kind: Audio, Codec: ALAC, CodecName: desc.format}
	if kuki == nil {
		return nil, fmt.Errorf("%s packets without their kuki chunk: %w", desc.format, ErrMalformed)
	}
	if err := track.takeALACCookie(kuki); err != nil {
		return nil, fmt.Errorf("kuki chunk: %w", err)
	}
	if desc.bytesPerPacket != 0 || desc.framesPerPacket == 0 {
		return nil, fmt.Errorf("%s packets of %d bytes and %d frames: %w", desc.format, desc.bytesPerPacket, desc.framesPerPacket, ErrMalformed)
	}
	if len(pakt) < cafPacketTableHeader {
		return nil, fmt.Errorf("%s packets with a pakt chunk of %d bytes: %w", desc.format, len(pakt), ErrMalformed)
	}
	table := pakt[cafPacketTableHeader:]
	count := binary.BigEndian.Uint64(pakt)
	if count > uint64(len(table)) {
		return nil, fmt.Errorf("pakt chunk of %d packets in %d bytes: %w", count, len(table), ErrMalformed)
	}
	f := &cafPacketFile{
		src:             src,
		data:            data.data,
		offsets:         make([]int64, count+1),
		framesPerPacket: int64(desc.framesPerPacket),
		valid:           int64(binary.BigEndian.Uint64(pakt[8:])),         //nolint:gosec // a negative count is checked below
		priming:         int64(int32(binary.BigEndian.Uint32(pakt[16:]))), //nolint:gosec // a signed count
		rate:            uint64(track.SampleRate),                         //nolint:gosec // alacconfig checks the rate
		meta:            meta,
	}
	remainder := int64(int32(binary.BigEndian.Uint32(pakt[20:]))) //nolint:gosec // a signed count
	held := int64(count) * f.framesPerPacket                      //nolint:gosec // count is bounded by the table's bytes
	if f.valid < 0 || f.priming < 0 || remainder < 0 || f.priming+f.valid+remainder > held {
		return nil, fmt.Errorf("pakt chunk of %d frames past %d primed and %d left over in %d packets of %d: %w", f.valid, f.priming, remainder, count, f.framesPerPacket, ErrMalformed)
	}
	for i := range f.offsets[1:] {
		size, n := cafVarint(table)
		if n == 0 || size > maxPacketBytes {
			return nil, fmt.Errorf("pakt chunk: the size of packet %d: %w", i, ErrMalformed)
		}
		table = table[n:]
		f.offsets[i+1] = f.offsets[i] + size
		if f.offsets[i+1] > data.size {
			return nil, fmt.Errorf("pakt chunk: packet %d ends past the %d-byte data chunk: %w", i, data.size, ErrMalformed)
		}
	}
	track.Duration = f.time(f.valid)
	track.CodecDelay = f.time(f.priming)
	f.info = []Track{track}
	return f, nil
}

// cafVarint reads a packet table's variable-length integer: seven bits
// a byte, most significant first, the last byte's top bit clear. n is
// zero for one cut short or past maxVarintBytes.
func cafVarint(b []byte) (v int64, n int) {
	for i, c := range b[:min(len(b), maxVarintBytes)] {
		v = v<<7 | int64(c&0x7f)
		if c&0x80 == 0 {
			return v, i + 1
		}
	}
	return 0, 0
}

func (f *cafPacketFile) time(frames int64) time.Duration { return ticksToTime(frames, f.rate) }

// start is the frame packet i starts at, its first frame played zero.
func (f *cafPacketFile) start(i int) int64 { return int64(i)*f.framesPerPacket - f.priming }

func (f *cafPacketFile) tracks() []Track { return f.info }

func (f *cafPacketFile) duration() time.Duration { return f.info[0].Duration }

func (f *cafPacketFile) packets() int { return len(f.offsets) - 1 }

func (f *cafPacketFile) next(selected []bool, buf []byte) (Packet, error) {
	if !selected[0] || f.pos >= f.packets() {
		return Packet{}, io.EOF
	}
	i := f.pos
	data, err := f.src.appendAt(buf, f.data+f.offsets[i], f.offsets[i+1]-f.offsets[i])
	if err != nil {
		return Packet{}, err
	}
	f.pos++
	start := f.time(f.start(i))
	end := f.time(max(min(f.start(i+1), f.valid), f.start(i)))
	return Packet{PTS: start, Duration: end - start, Key: true, Data: data}, nil
}

// seek starts at the packet holding the frame presented at t, the last
// packet for a t past the end.
func (f *cafPacketFile) seek(_ int, t time.Duration, _ []bool) (time.Duration, error) {
	if f.packets() == 0 {
		return 0, fmt.Errorf("no packets: %w", io.EOF)
	}
	frame := min(timeToTicks(t, f.rate), uint64(f.valid)) + uint64(f.priming) //nolint:gosec // both are checked non-negative
	f.pos = int(min(frame/uint64(f.framesPerPacket), uint64(f.packets()-1)))  //nolint:gosec // bounded by the packet count
	return f.time(f.start(f.pos)), nil
}

func (f *cafPacketFile) metadata() *metadata { return &f.meta }
