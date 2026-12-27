// SPDX-License-Identifier: LGPL-2.1-or-later

// Package streamtest writes and reads the streams the tests of the Windows
// Media Audio Lossless and Voice decoders share with FFmpeg: ASF files of
// one sound, whose syntax is written bit by bit.
package streamtest

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg"
)

// Bits is a bitstream, the highest bit of each field first.
type Bits struct {
	B []byte
	N int
}

// Put appends the lowest size bits of v.
func (w *Bits) Put(v uint64, size int) {
	for i := size - 1; i >= 0; i-- {
		if w.N%8 == 0 {
			w.B = append(w.B, 0)
		}
		w.B[w.N/8] |= byte(v>>i&1) << (7 - w.N%8)
		w.N++
	}
}

// Flag appends one bit and returns it.
func (w *Bits) Flag(v bool) bool {
	if v {
		w.Put(1, 1)
	} else {
		w.Put(0, 1)
	}
	return v
}

// Copy appends the bits of b from bit from up to bit to.
func (w *Bits) Copy(b []byte, from, to int) {
	for i := from; i < to; i++ {
		w.Put(uint64(b[i/8]>>(7-i%8)), 1)
	}
}

// packetTime is what every packet of a file is said to last.
const packetTime = 100 * time.Millisecond

// ASF is an ASF file of one sound of the WAVE format wave.
func ASF(wave uint16, format ffmpeg.Sound, packets [][]byte) []byte {
	largest := 0
	objects := make([]demuxtest.ASFObject, len(packets))
	for i, p := range packets {
		objects[i] = demuxtest.ASFObject{Stream: 1, Key: true, Time: time.Duration(i) * packetTime, Data: p}
		largest = max(largest, len(p))
	}
	const overhead = 64
	return demuxtest.ASF([]demuxtest.ASFStream{{
		Number: 1, Wave: wave, Channels: format.Channels, Rate: format.SampleRate, BlockAlign: format.BlockAlign, Extra: format.Extra,
	}}, objects, demuxtest.ASFOptions{PacketSize: largest + overhead})
}

// Open reads the sound of the ASF file b whose blocks are of blockAlign
// bytes: its format and its packets.
func Open(b []byte, blockAlign int) (ffmpeg.Sound, [][]byte, error) {
	f, err := demux.Open(bytes.NewReader(b), int64(len(b)), "sound.asf")
	if err != nil {
		return ffmpeg.Sound{}, nil, err
	}
	tracks := f.Tracks()
	if len(tracks) != 1 {
		return ffmpeg.Sound{}, nil, fmt.Errorf("a file of %d tracks", len(tracks))
	}
	if err := f.Select(0); err != nil {
		return ffmpeg.Sound{}, nil, err
	}
	format := ffmpeg.Sound{SampleRate: tracks[0].SampleRate, Channels: tracks[0].Channels, BlockAlign: blockAlign, Extra: tracks[0].Config}
	var packets [][]byte
	for {
		p, err := f.ReadPacket()
		if errors.Is(err, io.EOF) {
			return format, packets, nil
		}
		if err != nil {
			return ffmpeg.Sound{}, nil, err
		}
		packets = append(packets, bytes.Clone(p.Data))
	}
}
