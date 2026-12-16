package preview

import (
	"encoding/binary"
	"os"
	"testing"

	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
)

// mpeg4Entry is a visual sample entry of w x h with an esds carrying
// config for OTI oti.
func mpeg4Entry(codec string, w, h int, oti byte, config []byte) []byte {
	entry := make([]byte, 6)
	entry = binary.BigEndian.AppendUint16(entry, 1)
	entry = append(entry, make([]byte, 16)...)
	entry = binary.BigEndian.AppendUint16(entry, uint16(w))
	entry = binary.BigEndian.AppendUint16(entry, uint16(h))
	entry = binary.BigEndian.AppendUint32(entry, 0x00480000)
	entry = binary.BigEndian.AppendUint32(entry, 0x00480000)
	entry = append(entry, 0, 0, 0, 0, 0, 1)
	entry = append(entry, make([]byte, 32)...)
	entry = binary.BigEndian.AppendUint16(entry, 24)
	entry = append(entry, 0xff, 0xff)
	if config != nil {
		es := []byte{0, 1, 0, 4, byte(15 + len(config)), oti, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 5, byte(len(config))}
		es = append(es, config...)
		esds := append([]byte{0, 0, 0, 0, 3, byte(len(es))}, es...)
		b := binary.BigEndian.AppendUint32(nil, uint32(8+len(esds)))
		b = append(b, "esds"...)
		b = append(b, esds...)
		entry = append(entry, b...)
	}
	b := binary.BigEndian.AppendUint32(nil, uint32(8+len(entry)))
	b = append(b, codec...)
	return append(b, entry...)
}

// mpeg4MOV is a MOV of MPEG-4 Part 2 packets from an .m4v stream: its
// header prefix becomes the esds config and each VOP a sample.
func mpeg4MOV(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("../../../ui/media/testdata/sp_qcif.m4v")
	if err != nil {
		t.Fatal(err)
	}
	var starts []int
	for i := 0; i+3 < len(data); i++ {
		if data[i] == 0 && data[i+1] == 0 && data[i+2] == 1 && data[i+3] == 0xb6 {
			starts = append(starts, i)
		}
	}
	if len(starts) == 0 {
		t.Fatal("no VOP in fixture")
	}
	var packets [][]byte
	for i, at := range starts {
		end := len(data)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		packets = append(packets, data[at:end])
	}
	durations := make([]uint32, len(packets))
	for i := range durations {
		durations[i] = 1
	}
	return demuxtest.MOVTracks(demuxtest.Track{
		Handler: "vide", Entry: mpeg4Entry("mp4v", 176, 144, 0x20, data[:starts[0]]),
		Timescale: 25, Durations: durations, Packets: packets,
	})
}

// An MPEG-4 Part 2 or H.263 MOV plays in Quick Look as a CPU video,
// and a damaged MPEG-4 MOV fails naming the codec instead of a blank.
func TestQuickTimeMPEG4AndH263Play(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	showIn(t, h, v, "mpeg4.mov", mpeg4MOV(t))
	if v.Renderer() != Video || v.Stream() == nil || v.Stream().DecodesOnGPU() {
		t.Errorf("MPEG-4 Part 2 shows as %v with stream %v", v.Renderer(), v.Stream())
	}
	v.Close()

	h263, err := os.ReadFile("../../../ui/media/testdata/sh_sqcif.h263")
	if err != nil {
		t.Fatal(err)
	}
	clip := demuxtest.MOVTracks(demuxtest.Track{
		Handler: "vide", Entry: mpeg4Entry("h263", 128, 96, 0, nil),
		Timescale: 25, Durations: []uint32{1}, Packets: [][]byte{h263},
	})
	showIn(t, h, v, "h263.mov", clip)
	if v.Renderer() != Video || v.Stream() == nil || v.Stream().DecodesOnGPU() {
		t.Errorf("H.263 shows as %v with stream %v", v.Renderer(), v.Stream())
	}
	v.Close()

	bad := demuxtest.MOVTracks(demuxtest.Track{
		Handler: "vide", Entry: mpeg4Entry("mp4v", 176, 144, 0x20, []byte{0xff}),
		Timescale: 25, Durations: []uint32{1}, Packets: [][]byte{{0}},
	})
	showIn(t, h, v, "bad.mov", bad)
	if v.Renderer() != Failed {
		t.Errorf("a damaged MPEG-4 clip shows as %v", v.Renderer())
	}
	v.Close()
}
