package demux

import (
	"fmt"
	"io"
	"time"
)

// blockFile is a WAV file of Windows Media Audio: blocks of one size back
// to back, each a packet, timed by the bytes before it at the format's
// byte rate.
type blockFile struct {
	src    *source
	info   []Track
	data   int64
	blocks int64
	block  int64
	meta   metadata
}

func newBlockFile(src *source, track Track, data riffChunk, meta metadata) (*blockFile, error) {
	size := int64(track.Wave.BlockAlign)
	if size == 0 || track.Wave.ByteRate == 0 {
		return nil, fmt.Errorf("%s in blocks of %d bytes at %d bytes a second: %w", track.CodecName, size, track.Wave.ByteRate, ErrMalformed)
	}
	b := &blockFile{src: src, info: []Track{track}, data: data.data, blocks: data.size / size, meta: meta}
	b.info[0].Duration = b.time(b.blocks)
	return b, nil
}

// time is when block n starts.
func (b *blockFile) time(n int64) time.Duration {
	w := b.info[0].Wave
	return ticksToTime(n*int64(w.BlockAlign), uint64(w.ByteRate)) //nolint:gosec // parsed from an unsigned field
}

func (b *blockFile) tracks() []Track { return b.info }

func (b *blockFile) duration() time.Duration { return b.info[0].Duration }

func (b *blockFile) next(selected []bool, buf []byte) (Packet, error) {
	if !selected[0] || b.block >= b.blocks {
		return Packet{}, io.EOF
	}
	size := int64(b.info[0].Wave.BlockAlign)
	data, err := b.src.appendAt(buf, b.data+b.block*size, size)
	if err != nil {
		return Packet{}, err
	}
	start := b.time(b.block)
	b.block++
	return Packet{PTS: start, Duration: b.time(b.block) - start, Key: true, Data: data}, nil
}

// seek starts at the block presented at t, the last block for a t past the
// end.
func (b *blockFile) seek(_ int, t time.Duration, _ []bool) error {
	if b.blocks == 0 {
		return fmt.Errorf("no blocks: %w", io.EOF)
	}
	w := b.info[0].Wave
	at := timeToTicks(t, uint64(w.ByteRate)) / uint64(w.BlockAlign) //nolint:gosec // parsed from unsigned fields
	b.block = int64(min(at, uint64(b.blocks-1)))                    //nolint:gosec // bounded by the block count
	return nil
}

func (b *blockFile) metadata() *metadata { return &b.meta }
