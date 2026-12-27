package demux_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/media/demux"
)

const wma2Tag = 0x0161

// wmaWAV is a WAV file of data in WMA 2 blocks of align bytes at byteRate
// bytes a second.
func wmaWAV(align, byteRate int, data []byte) []byte {
	le := binary.LittleEndian
	chunk := func(id string, b []byte) []byte {
		return append(le.AppendUint32([]byte(id), intconv.Must[uint32](len(b))), b...)
	}
	format := le.AppendUint16(nil, wma2Tag)
	format = le.AppendUint16(format, 1)
	format = le.AppendUint32(format, 16000)
	format = le.AppendUint32(format, intconv.Must[uint32](byteRate))
	format = le.AppendUint16(format, intconv.Must[uint16](align))
	format = le.AppendUint16(format, 16)
	format = append(le.AppendUint16(format, 6), "config"...)
	return chunk("RIFF", append([]byte("WAVE"), append(chunk("fmt ", format), chunk("data", data)...)...))
}

// Windows Media Audio in a WAV file is a packet a block, timed by the byte
// rate; the piece of a block at the end is dropped.
func TestWMAInWAVIsAPacketABlock(t *testing.T) {
	f := open(t, wmaWAV(4, 16, []byte("aaaabbbbccccdddde")), "wma")
	track := f.Tracks()[0]
	if track.Codec != demux.WMA2 || string(track.Config) != "config" || track.Wave.BlockAlign != 4 || f.Duration() != time.Second {
		t.Fatalf("track %+v of %v", track, f.Duration())
	}
	read := func(want string, pts time.Duration) {
		t.Helper()
		p, err := f.ReadPacket()
		if err != nil || string(p.Data) != want || p.PTS != pts || p.Duration != 250*time.Millisecond || !p.Key {
			t.Errorf("packet %q at %v for %v (key %v): %v, want %q at %v", p.Data, p.PTS, p.Duration, p.Key, err, want, pts)
		}
	}
	for i, want := range []string{"aaaa", "bbbb", "cccc", "dddd"} {
		read(want, time.Duration(i)*250*time.Millisecond)
	}
	if _, err := f.ReadPacket(); !errors.Is(err, io.EOF) {
		t.Errorf("past the last block: %v", err)
	}
	for at, want := range map[time.Duration]string{0: "aaaa", 600 * time.Millisecond: "cccc", time.Minute: "dddd"} {
		if err := f.Seek(at); err != nil {
			t.Fatal(err)
		}
		read(want, min(at, 750*time.Millisecond).Truncate(250*time.Millisecond))
	}
}

func TestWMAInWAVWithoutItsBlocksFails(t *testing.T) {
	for name, b := range map[string][]byte{
		"no block size": wmaWAV(0, 16, []byte("aaaa")),
		"no byte rate":  wmaWAV(4, 0, []byte("aaaa")),
	} {
		if _, err := demux.Open(bytes.NewReader(b), int64(len(b)), name); !errors.Is(err, demux.ErrMalformed) {
			t.Errorf("%s: %v, want ErrMalformed", name, err)
		}
	}
}
