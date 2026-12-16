package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/media/amrnb"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
)

// amrSampleEntry is a QuickTime samr sound sample entry of 8 kHz mono.
func amrSampleEntry() []byte {
	entry := make([]byte, 6)
	entry = binary.BigEndian.AppendUint16(entry, 1)
	entry = append(entry, make([]byte, 8)...)
	entry = binary.BigEndian.AppendUint16(entry, 1)  // channels
	entry = binary.BigEndian.AppendUint16(entry, 16) // bits
	entry = append(entry, make([]byte, 4)...)
	entry = binary.BigEndian.AppendUint32(entry, 8000<<16)
	b := binary.BigEndian.AppendUint32(nil, uint32(8+len(entry)))
	b = append(b, "samr"...)
	return append(b, entry...)
}

// amrFrames encodes a 440 Hz tone into count AMR-NB storage frames
// (ToC octet and speech bits, without RFC 4867's CMR octet).
func amrFrames(t *testing.T, count int) [][]byte {
	t.Helper()
	enc, err := amrnb.NewEncoder(amrnb.EncoderConfig{Mode: amrnb.Mode1220, OctetAligned: true})
	if err != nil {
		t.Fatal(err)
	}
	frames := make([][]byte, 0, count)
	for i := range count {
		pcm := make([]int16, amrnb.FrameSamples)
		for j := range pcm {
			s := float64(i*amrnb.FrameSamples+j) / amrnb.SampleRate
			pcm[j] = int16(8000 * math.Sin(2*math.Pi*440*s))
		}
		payload, err := enc.Encode(pcm)
		if err != nil {
			t.Fatal(err)
		}
		frames = append(frames, slices.Clone(payload[1:]))
	}
	return frames
}

// A QuickTime samr sound track decodes through the pure-Go AMR-NB
// decoder, producing 160 samples per frame with sound.
func TestAMRMOVSoundDecodes(t *testing.T) {
	frames := amrFrames(t, 3)
	durations := []uint32{160, 160, 160}
	clip := demuxtest.MOVTracks(demuxtest.Track{
		Handler: "soun", Entry: amrSampleEntry(), Timescale: 8000, Durations: durations, Packets: frames,
	})
	src := openSoundAt(t, writeSound(t, "amr.mov", clip, nil))
	a, ok := decoding(src).(Audible)
	if !ok {
		t.Fatal("an AMR-NB MOV is not Audible")
	}
	if f := a.AudioFormat(); f.Rate != amrnb.SampleRate || len(f.Layout) != 1 {
		t.Errorf("audio format %+v, want 8 kHz mono", f)
	}
	pcm := readPCM(t, a, 0)
	if len(pcm) != 3*amrnb.FrameSamples {
		t.Fatalf("%d samples, want %d", len(pcm), 3*amrnb.FrameSamples)
	}
	loud := false
	for _, v := range pcm {
		if v > 500 || v < -500 {
			loud = true
			break
		}
	}
	if !loud {
		t.Error("AMR-NB decoded only silence")
	}
}

// An AMR-NB MOV paired with video plays both.
func TestAMRMOVWithVideoIsAudible(t *testing.T) {
	frames := amrFrames(t, 1)
	video := demuxtest.VideoTrack(demuxtest.Video{Codec: "apcn", Width: 48, Height: 32, Frames: [][]byte{{0}}, Duration: 1, Timescale: 25})
	audio := demuxtest.Track{Handler: "soun", Entry: amrSampleEntry(), Timescale: 8000, Durations: []uint32{160}, Packets: frames}
	src := openSoundAt(t, writeSound(t, "clip.mov", demuxtest.MOVTracks(video, audio), nil))
	if _, ok := decoding(src).(Audible); !ok {
		t.Fatal("the clip is not Audible")
	}
}

// Empty, truncated or oversized samr samples fail with errAMRInvalid and
// no decoder panics.
func TestMalformedAMRSamplesFail(t *testing.T) {
	good := amrFrames(t, 1)[0]
	for name, packet := range map[string][]byte{
		"empty":     {},
		"truncated": good[:len(good)/3],
		"oversized": bytes.Repeat([]byte{0x3c}, maxAMRSampleBytes+1),
	} {
		d, err := newAMRDecoder()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.Decode(nil, packet); err == nil {
			t.Errorf("%s: decoded without error", name)
		}
	}
	// A malformed sample fails when read, without panicking or escaping
	// the packet bound.
	audio := demuxtest.Track{Handler: "soun", Entry: amrSampleEntry(), Timescale: 8000, Durations: []uint32{160}, Packets: [][]byte{bytes.Repeat([]byte{0x3c}, maxAMRSampleBytes+1)}}
	src := openSoundAt(t, writeSound(t, "bad.mov", demuxtest.MOVTracks(audio), nil))
	r, err := decoding(src).(Audible).OpenAudio(0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(r); !errors.Is(err, errAMRInvalid) {
		t.Errorf("an oversized samr sample: %v, want errAMRInvalid", err)
	}
	_ = r.Close()
}
