package demux_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/internal/nal"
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
		if err := f.Seek(250 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
		if p, err := f.ReadPacket(); err != nil || p.PTS != 200*time.Millisecond || !bytes.Equal(p.Data, frames[2]) {
			t.Errorf("%s: a seek to 250ms landed at %v on %q: %v", name, p.PTS, p.Data, err)
		}
	}
}

// A video stream of a FourCC no decoder reads is a track of that codec
// unknown, named by its FourCC; a chunk of no bytes, a dropped frame,
// keeps its time but holds no packet.
func TestAVIUnknownCodecsAndDroppedFrames(t *testing.T) {
	frames := aviFrames(3)
	f := open(t, demuxtest.AVI(demuxtest.Video{Codec: "IV50", Width: 32, Height: 16, Frames: frames, Duration: 1, Timescale: 10}, demuxtest.AVIOptions{}), "indeo")
	if tr := f.Tracks()[0]; tr.Codec != demux.Unknown || tr.CodecName != `AVI "IV50"` {
		t.Errorf("track %+v", tr)
	}
	frames[1] = nil
	f = open(t, demuxtest.AVI(demuxtest.Video{Codec: "MJPG", Width: 32, Height: 16, Frames: frames, Duration: 1, Timescale: 10}, demuxtest.AVIOptions{}), "dropped")
	got := packets(t, f)
	if len(got) != 2 || got[1].PTS != 200*time.Millisecond || f.Tracks()[0].Duration != 300*time.Millisecond {
		t.Errorf("%d packets, the second at %v, lasting %v", len(got), got[len(got)-1].PTS, f.Tracks()[0].Duration)
	}
}

// An AVI file's DV streams, named by their handler or their format's
// FourCC, are DV.
func TestReadsDVInAVI(t *testing.T) {
	for _, fourcc := range []string{"dvsd", "DVSD", "dv25", "dv50", "CDVC", "dvh1"} {
		frames := aviFrames(2)
		f := open(t, demuxtest.AVI(demuxtest.Video{Codec: fourcc, Width: 720, Height: 576, Frames: frames, Duration: 1, Timescale: 25}, demuxtest.AVIOptions{}), fourcc)
		if tr := f.Tracks()[0]; tr.Codec != demux.DV || tr.CodecName != fourcc || tr.Width != 720 || tr.Height != 576 {
			t.Errorf("%s: track %+v, want DV", fourcc, tr)
		}
		if got := packets(t, f); len(got) != len(frames) || !bytes.Equal(got[1].Data, frames[1]) {
			t.Errorf("%s: %d packets, want the frames", fourcc, len(got))
		}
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
	sps, pps := interlacedH264()
	h264 := demuxtest.Video{Codec: "H264", Width: 64, Height: 64, Duration: 1, Timescale: 25, Frames: [][]byte{
		nal.AnnexB(sps, pps, h264Field(0x65, 0, 0, false), h264Field(0x61, 0, 1, true)),
		nal.AnnexB(h264Field(0x61, 1, 4, false), h264Field(0x61, 1, 5, true)),
		nal.AnnexB(h264Field(0x01, 2, 2, false), h264Field(0x01, 2, 3, true)),
	}}
	f.Add(demuxtest.AVI(h264, demuxtest.AVIOptions{}))
	f.Add(demuxtest.VFWMKV(h264, []bool{true, false, false}))
	sound := &demuxtest.Sound{Coding: lpcm.S16LE, Rate: 8000, Channels: 1, Samples: demuxtest.Tone()[:800]}
	v := demuxtest.Video{Codec: "MJPG", Width: 32, Height: 16, Frames: aviFrames(4), Duration: 1, Timescale: 10}
	var stream []byte
	for _, p := range mp3Frames(f)[:6] {
		stream = append(stream, p.Data...)
	}
	mp3 := &demuxtest.MP3Sound{Data: stream, Rate: 8000, Channels: 1}
	for _, o := range []demuxtest.AVIOptions{{Sound: sound}, {Sound: sound, Records: true, Extended: true}, {MP3: mp3, Keyframes: []bool{true, false, true, false}}} {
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
		if err := file.Seek(150 * time.Millisecond); err == nil {
			_, _ = file.ReadPacket()
		}
	})
}

// An AVI file's idx1 index flags which chunks are keyframes, its offsets
// counted from the movi list or from the file's start, in bare chunks or
// rec lists: the packets carry the flags, and a seek lands on the last
// keyframe at or before its target. Without an index every chunk is a
// keyframe.
func TestAVIKeyframesFromItsIndex(t *testing.T) {
	keys := []bool{true, false, false, true, false}
	sound := &demuxtest.Sound{Coding: lpcm.S16LE, Rate: 8000, Channels: 1, Samples: demuxtest.Tone()[:4000]}
	v := demuxtest.Video{Codec: "DIVX", Width: 32, Height: 16, Frames: aviFrames(5), Duration: 1, Timescale: 10}
	for _, o := range []demuxtest.AVIOptions{
		{Keyframes: keys},
		{Keyframes: keys, AbsoluteIndex: true},
		{Keyframes: keys, Sound: sound, Records: true},
	} {
		name := fmt.Sprintf("absolute %v, records %v", o.AbsoluteIndex, o.Records)
		f := open(t, demuxtest.AVI(v, o), name)
		var got []bool
		for _, p := range packets(t, f) {
			if p.Track == 0 {
				got = append(got, p.Key)
			} else if !p.Key {
				t.Errorf("%s: a sound chunk at %v is no keyframe", name, p.PTS)
			}
		}
		if fmt.Sprint(got) != fmt.Sprint(keys) {
			t.Errorf("%s: keyframes %v, want %v", name, got, keys)
		}
		if err := f.Select(0); err != nil {
			t.Fatal(err)
		}
		for _, c := range []struct{ target, at time.Duration }{{250 * time.Millisecond, 0}, {350 * time.Millisecond, 300 * time.Millisecond}, {time.Second, 300 * time.Millisecond}} {
			if err := f.Seek(c.target); err != nil {
				t.Fatal(err)
			}
			if p, err := f.ReadPacket(); err != nil || p.PTS != c.at || !p.Key {
				t.Errorf("%s: a seek to %v landed at %v (key %v), want the keyframe at %v: %v", name, c.target, p.PTS, p.Key, c.at, err)
			}
		}
	}
	v.Codec = "MJPG"
	for _, p := range packets(t, open(t, demuxtest.AVI(v, demuxtest.AVIOptions{}), "unindexed")) {
		if !p.Key {
			t.Errorf("an unindexed chunk at %v is no keyframe", p.PTS)
		}
	}
}

// An idx1 whose size is no whole number of entries fails with
// ErrMalformed.
func TestABrokenAVIIndexFails(t *testing.T) {
	avi := demuxtest.AVI(demuxtest.Video{Codec: "DIVX", Width: 32, Height: 16, Frames: aviFrames(2), Duration: 1, Timescale: 10}, demuxtest.AVIOptions{Keyframes: []bool{true, false}})
	at := bytes.Index(avi, []byte("idx1"))
	cut := bytes.Clone(avi[:at+8+20])
	binary.LittleEndian.PutUint32(cut[at+4:], 20)
	binary.LittleEndian.PutUint32(cut[4:], uint32(len(cut)-8))
	if _, err := demux.Open(bytes.NewReader(cut), int64(len(cut)), "cut"); !errors.Is(err, demux.ErrMalformed) {
		t.Errorf("an idx1 of 20 bytes: %v, want ErrMalformed", err)
	}
}

// mp3Frames are the frames of the MP3 fixture, as its own demuxer reads
// them.
func mp3Frames(t testing.TB) []demux.Packet {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "cbr.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	f := open(t, data, "cbr.mp3")
	var all []demux.Packet
	for {
		p, err := f.ReadPacket()
		if errors.Is(err, io.EOF) {
			return all
		}
		if err != nil {
			t.Fatal(err)
		}
		p.Data = bytes.Clone(p.Data)
		all = append(all, p)
	}
}

// An AVI file's MP3 sound, its chunks cut across the frames and with
// junk between two of them, reads as the MP3 file's frames, each a
// packet at its samples' time, the track at the frames' rate and
// channels.
func TestReadsMP3InAVI(t *testing.T) {
	frames := mp3Frames(t)
	var stream []byte
	for i, f := range frames {
		stream = append(stream, f.Data...)
		if i == 3 {
			stream = append(stream, 0, 0, 0xff, 0x12, 0, 0, 0)
		}
	}
	v := demuxtest.Video{Codec: "MJPG", Width: 32, Height: 16, Frames: aviFrames(7), Duration: 1, Timescale: 7}
	f := open(t, demuxtest.AVI(v, demuxtest.AVIOptions{MP3: &demuxtest.MP3Sound{Data: stream, Rate: 8000, Channels: 1}}), "mp3.avi")
	tr := f.Tracks()[1]
	if tr.Codec != demux.MP3 || tr.SampleRate != 8000 || tr.Channels != 1 || tr.Duration != time.Duration(len(frames))*72*time.Millisecond {
		t.Fatalf("track %+v", tr)
	}
	if err := f.Select(1); err != nil {
		t.Fatal(err)
	}
	got := packets(t, f)
	if len(got) != len(frames) {
		t.Fatalf("%d packets, want the %d frames", len(got), len(frames))
	}
	for i, p := range got {
		if !bytes.Equal(p.Data, frames[i].Data) || p.PTS != time.Duration(i)*72*time.Millisecond || !p.Key {
			t.Errorf("packet %d: %d bytes at %v, want frame %d of %d bytes at %v", i, len(p.Data), p.PTS, i, len(frames[i].Data), time.Duration(i)*72*time.Millisecond)
		}
	}
}

// A chunk no index lists is a keyframe where its picture is intra coded.
func TestAVIWithoutAnIndexSeeksToIntraPictures(t *testing.T) {
	vop := func(kind byte) []byte { return []byte{0, 0, 1, 0xb6, kind << 6, 0} }
	picture := func(kind byte) []byte { return []byte{0, 0, 1, 0, 0, kind << 3, 0} }
	vp6 := func(inter byte) []byte { return []byte{inter << 7, 0x46, 9, 11, 9, 11, 0} }
	for codec, frames := range map[string][][]byte{
		"VP62": {vp6(0), vp6(1), vp6(1), vp6(0), vp6(1), vp6(1)},
		"XVID": {vop(0), vop(1), vop(2), vop(0), vop(1), vop(1)},
		"mpg2": {picture(1), picture(2), picture(3), picture(1), picture(2), picture(2)},
	} {
		b := demuxtest.AVI(demuxtest.Video{Codec: codec, Width: 16, Height: 16, Frames: frames, Duration: 1, Timescale: 25}, demuxtest.AVIOptions{})
		f, err := demux.Open(bytes.NewReader(b), int64(len(b)), codec)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Seek(200 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
		if p, err := f.ReadPacket(); err != nil || p.PTS != 120*time.Millisecond || !p.Key {
			t.Errorf("%s: a seek to the last frame lands at %v, key %v: %v, want the intra picture at 120ms", codec, p.PTS, p.Key, err)
		}
		if p, err := f.ReadPacket(); err != nil || p.Key {
			t.Errorf("%s: the predicted picture at %v is a keyframe: %v", codec, p.PTS, err)
		}
	}
}
