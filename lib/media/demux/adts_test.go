package demux_test

import (
	"bytes"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
)

// adtsFrame is an ADTS frame of AAC-LC at 44.1 kHz holding data, with a
// CRC where crc is set and in blocks raw data blocks.
func adtsFrame(data []byte, channels, blocks int, crc bool) []byte {
	size := 7 + len(data)
	b := []byte{0xff, 0xf1, 1<<6 | 4<<2 | byte(channels>>2), byte(channels << 6), 0, 0x1f, 0xfc | byte(blocks-1)}
	if crc {
		size += 2
		b[1] &^= 1
		b = append(b, 0xab, 0xcd)
	}
	b[3] |= byte(size >> 11)
	b[4] = byte(size >> 3)
	b[5] |= byte(size << 5)
	return append(b, data...)
}

func TestADTSFrames(t *testing.T) {
	payloads := [][]byte{{1, 2, 3}, bytes.Repeat([]byte{0xff}, 700), {4}, {5, 6}, {7, 8, 9}}
	file := func(channels, blocks int, crc bool, between ...byte) []byte {
		var b []byte
		for i, p := range payloads {
			if i == 3 {
				b = append(b, between...)
			}
			b = append(b, adtsFrame(p, channels, blocks, crc)...)
		}
		return b
	}
	tag := demuxtest.ID3v2(demux.Tags{Title: "Clip"})
	trailer := append([]byte("TAG"), make([]byte, 125)...)
	for _, c := range []struct {
		name  string
		b     []byte
		title string
	}{
		{"plain", file(2, 1, false), ""},
		{"with checksums", file(2, 1, true), ""},
		{"after ID3v2 tags", slices.Concat(tag, tag, file(2, 1, false)), "Clip"},
		{"before an ID3v1 tag", append(file(2, 1, false), trailer...), ""},
		{"with garbage between frames", file(2, 1, false, 0xff, 0xf1, 0, 0xff, 9, 9, 9), ""},
		{"cut short", append(file(2, 1, false), adtsFrame(make([]byte, 90), 2, 1, false)[:50]...), ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := openMPEG(t, c.b)
			tr := f.Tracks()[0]
			if tr.Codec != demux.AAC || tr.SampleRate != 44100 || tr.Channels != 2 || !bytes.Equal(tr.Config, []byte{0x12, 0x10}) {
				t.Errorf("track %+v", tr)
			}
			if f.Tags().Title != c.title {
				t.Errorf("title %q, want %q", f.Tags().Title, c.title)
			}
			got := packetsOf(t, f, 0)
			if len(got) != len(payloads) {
				t.Fatalf("%d packets, want %d", len(got), len(payloads))
			}
			for i, p := range got {
				if !bytes.Equal(p.Data, payloads[i]) || p.PTS != time.Duration(i)*1024*time.Second/44100 || !p.Key {
					t.Errorf("packet %d at %v is % x", i, p.PTS, p.Data)
				}
				if err := f.Seek(p.PTS); err != nil {
					t.Fatal(err)
				}
				if q, err := f.ReadPacket(); err != nil || q.PTS != p.PTS {
					t.Errorf("seek to %v reads the packet at %v, %v", p.PTS, q.PTS, err)
				}
			}
		})
	}
	for name, b := range map[string][]byte{
		"AAC of 2 raw data blocks an ADTS frame":            file(2, 2, false),
		"AAC of 4 raw data blocks an ADTS frame":            file(0, 4, true),
		"AAC with its channels in a program config element": file(0, 1, false),
	} {
		if tr := openMPEG(t, b).Tracks()[0]; tr.Codec != demux.Unknown || tr.CodecName != name || tr.Config != nil {
			t.Errorf("%s: track %+v", name, tr)
		}
	}
}

func TestADIFIsRefusedByName(t *testing.T) {
	_, err := openStream(append([]byte("ADIF"), make([]byte, 64)...))
	if !errors.Is(err, demux.ErrUnknownFormat) || !strings.Contains(err.Error(), "ADIF") {
		t.Errorf("an ADIF file: %v", err)
	}
}

// ADTS and MPEG audio start with the same sync, and either may come
// after an ID3v2 tag: each is taken for what it is.
func TestADTSAndMP3AreToldApart(t *testing.T) {
	mp3, err := os.ReadFile("testdata/tone.mp3")
	if err != nil {
		t.Fatal(err)
	}
	if f, err := openStream(mp3); err != nil || f.Format() != demux.MPEGAudio {
		t.Errorf("an MP3 file is no MPEG audio: %v", err)
	}
	aac := bytes.Repeat(adtsFrame([]byte{1, 2, 3}, 2, 1, false), 8)
	if f, err := demux.Open(bytes.NewReader(aac), int64(len(aac)), "a.aac"); err == nil && f.Format() == demux.MPEGAudio {
		t.Error("an ADTS file opens as MP3")
	}
}
