package demux_test

import (
	"bytes"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/lpcm"
)

func aviFrames(n int) [][]byte {
	frames := make([][]byte, n)
	for i := range frames {
		frames[i] = fmt.Appendf(nil, "\xff\xd8frame %d%s\xff\xd9", i, bytes.Repeat([]byte{'x'}, i))
	}
	return frames
}

// An AVI file of Motion JPEG and uncompressed sound, its chunks bare, in
// rec lists or split by OpenDML past the second frame, is a Motion JPEG
// track and a PCM track whose packets are the chunks in file order, the
// frames at the stream's rate and the sound at its samples; a seek lands
// on the frame.
func TestReadsAVI(t *testing.T) {
	frames := aviFrames(5)
	tone := demuxtest.Tone()[:4000]
	sound := &demuxtest.Sound{Coding: lpcm.S16LE, Rate: demuxtest.ToneRate, Channels: 1, Samples: tone}
	coded := demuxtest.Encode(lpcm.S16LE, tone)
	v := demuxtest.Video{Codec: "MJPG", Width: 32, Height: 16, Frames: frames, Duration: 1, Timescale: 10}
	for _, o := range []demuxtest.AVIOptions{{Sound: sound}, {Sound: sound, Records: true}, {Sound: sound, Extended: true}} {
		name := fmt.Sprintf("records %v, extended %v", o.Records, o.Extended)
		f := open(t, demuxtest.AVI(v, o), name)
		tr := f.Tracks()
		if f.Format() != demux.AVI || len(tr) != 2 || tr[0].Kind != demux.Video || tr[0].Codec != demux.MJPEG || tr[0].CodecName != "MJPG" || tr[0].Width != 32 || tr[0].Height != 16 || tr[0].Duration != 500*time.Millisecond {
			t.Fatalf("%s: tracks %+v", name, tr)
		}
		if tr[1].Kind != demux.Audio || tr[1].Codec != demux.PCM || tr[1].Sample != lpcm.S16LE || tr[1].SampleRate != demuxtest.ToneRate || tr[1].Channels != 1 || tr[1].Duration != 500*time.Millisecond {
			t.Fatalf("%s: sound track %+v", name, tr[1])
		}
		var video [][]byte
		var pcm []byte
		for i, p := range packets(t, f) {
			want := time.Duration(i/2) * 100 * time.Millisecond
			if p.PTS != want || !p.Key || p.Track != i%2 {
				t.Errorf("%s: packet %d of track %d at %v, want track %d at %v", name, i, p.Track, p.PTS, i%2, want)
			}
			if p.Track == 0 {
				video = append(video, p.Data)
			} else {
				pcm = append(pcm, p.Data...)
			}
		}
		if len(video) != len(frames) || !bytes.Equal(bytes.Join(video, nil), bytes.Join(frames, nil)) || !bytes.Equal(pcm, coded) {
			t.Errorf("%s: %d frames and %d bytes of sound, want %d and %d", name, len(video), len(pcm), len(frames), len(coded))
		}
		at, err := f.Seek(250 * time.Millisecond)
		p, rerr := f.ReadPacket()
		if err != nil || rerr != nil || at != 200*time.Millisecond || !bytes.Equal(p.Data, frames[2]) {
			t.Errorf("%s: a seek to 250ms landed at %v on %q: %v, %v", name, at, p.Data, err, rerr)
		}
	}
}

// A video stream of a FourCC no decoder reads is a track of that codec
// unknown, named by its FourCC; a chunk of no bytes, a dropped frame,
// keeps its time but holds no packet.
func TestAVIUnknownCodecsAndDroppedFrames(t *testing.T) {
	frames := aviFrames(3)
	f := open(t, demuxtest.AVI(demuxtest.Video{Codec: "DIVX", Width: 32, Height: 16, Frames: frames, Duration: 1, Timescale: 10}, demuxtest.AVIOptions{}), "divx")
	if tr := f.Tracks()[0]; tr.Codec != demux.Unknown || tr.CodecName != `AVI "DIVX"` {
		t.Errorf("track %+v", tr)
	}
	frames[1] = nil
	f = open(t, demuxtest.AVI(demuxtest.Video{Codec: "MJPG", Width: 32, Height: 16, Frames: frames, Duration: 1, Timescale: 10}, demuxtest.AVIOptions{}), "dropped")
	got := packets(t, f)
	if len(got) != 2 || got[1].PTS != 200*time.Millisecond || f.Tracks()[0].Duration != 300*time.Millisecond {
		t.Errorf("%d packets, the second at %v, lasting %v", len(got), got[len(got)-1].PTS, f.Tracks()[0].Duration)
	}
}

// An AVI file without its hdrl list, with its movi list first, of a
// strh cut short or a clock of no rate, whose chunk runs past its list,
// or cut short, fails with ErrMalformed.
func TestBrokenAVIFails(t *testing.T) {
	avi := demuxtest.AVI(demuxtest.Video{Codec: "MJPG", Width: 32, Height: 16, Frames: aviFrames(3), Duration: 1, Timescale: 10}, demuxtest.AVIOptions{})
	patched := func(id string, at int, v ...byte) []byte {
		b := bytes.Clone(avi)
		copy(b[bytes.Index(b, []byte(id))+at:], v)
		return b
	}
	movi := bytes.Index(avi, []byte("movi")) - 8
	hdrl := bytes.Index(avi, []byte("hdrl")) - 8
	moviFirst := append(bytes.Clone(avi[:hdrl]), append(bytes.Clone(avi[movi:]), avi[hdrl:movi]...)...)
	for name, b := range map[string][]byte{
		"no hdrl":               patched("hdrl", 0, 'j', 'u', 'n', 'k'),
		"movi before hdrl":      moviFirst,
		"a strh of 8 bytes":     patched("strh", 4, 8, 0, 0, 0),
		"a clock of no rate":    patched("strh", 8+24, 0, 0, 0, 0),
		"a chunk past its list": patched("00dc", 4, 0xff, 0xff, 0, 0),
		"cut short":             avi[:len(avi)-20],
	} {
		if _, err := demux.Open(bytes.NewReader(b), int64(len(b)), name); !errors.Is(err, demux.ErrMalformed) {
			t.Errorf("%s: %v, want ErrMalformed", name, err)
		}
	}
}

func FuzzOpenAVI(f *testing.F) {
	sound := &demuxtest.Sound{Coding: lpcm.S16LE, Rate: 8000, Channels: 1, Samples: demuxtest.Tone()[:800]}
	v := demuxtest.Video{Codec: "MJPG", Width: 32, Height: 16, Frames: aviFrames(4), Duration: 1, Timescale: 10}
	for _, o := range []demuxtest.AVIOptions{{Sound: sound}, {Sound: sound, Records: true, Extended: true}} {
		f.Add(demuxtest.AVI(v, o))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		file, err := demux.Open(bytes.NewReader(b), int64(len(b)), "fuzz")
		if err != nil {
			return
		}
		for range 100 {
			if _, err := file.ReadPacket(); err != nil {
				break
			}
		}
		if _, err := file.Seek(150 * time.Millisecond); err == nil {
			_, _ = file.ReadPacket()
		}
	})
}
