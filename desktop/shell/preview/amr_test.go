package preview

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/third_party/amrnb"
)

// amrSoundTrack is one AMR-NB frame in a QuickTime samr sample entry.
func amrSoundTrack(t *testing.T) demuxtest.Track {
	t.Helper()
	enc, err := amrnb.NewEncoder(amrnb.EncoderConfig{Mode: amrnb.Mode1220, OctetAligned: true})
	if err != nil {
		t.Fatal(err)
	}
	pcm := make([]int16, amrnb.FrameSamples)
	for i := range pcm {
		pcm[i] = int16(8000 * math.Sin(2*math.Pi*440*float64(i)/amrnb.SampleRate))
	}
	payload, err := enc.Encode(pcm)
	if err != nil {
		t.Fatal(err)
	}
	entry := make([]byte, 6)
	entry = binary.BigEndian.AppendUint16(entry, 1)
	entry = append(entry, make([]byte, 8)...)
	entry = binary.BigEndian.AppendUint16(entry, 1)
	entry = binary.BigEndian.AppendUint16(entry, 16)
	entry = append(entry, make([]byte, 4)...)
	entry = binary.BigEndian.AppendUint32(entry, 8000<<16)
	entryBox := binary.BigEndian.AppendUint32(nil, uint32(8+len(entry)))
	entryBox = append(entryBox, "samr"...)
	entryBox = append(entryBox, entry...)
	return demuxtest.Track{
		Handler: "soun", Entry: entryBox, Timescale: 8000,
		Durations: []uint32{160}, Packets: [][]byte{payload[1:]},
	}
}

// A QuickTime MOV whose sound is AMR-NB plays with sound in Quick Look:
// alone, and beside a video.
func TestQuickTimeAMRMOVPlaysWithSound(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	sound := amrSoundTrack(t)
	showIn(t, h, v, "tone.mov", demuxtest.MOVTracks(sound))
	if v.Renderer() != Video || v.Stream() == nil || !v.Stream().HasAudio() {
		t.Errorf("AMR-NB sound alone shows as %v with stream %v", v.Renderer(), v.Stream())
	}
	v.Close()
	showIn(t, h, v, "clip.mov", demuxtest.MOVTracks(
		demuxtest.VideoTrack(demuxtest.Video{Codec: "raw ", Width: 2, Height: 2, Depth: 24, Frames: [][]byte{make([]byte, 12)}, Duration: 1, Timescale: 25}),
		sound,
	))
	if v.Renderer() != Video || v.Stream() == nil || !v.Stream().HasAudio() {
		t.Errorf("AMR-NB with video shows as %v with stream %v", v.Renderer(), v.Stream())
	}
	v.Close()
}
