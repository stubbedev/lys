package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"io"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/yuv"
)

// mpeg4SampleEntry is a QuickTime visual sample entry of w x h with an
// optional esds carrying config for OTI oti.
func mpeg4SampleEntry(codec string, w, h int, oti byte, config []byte) []byte {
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
	if config != nil || oti != 0 {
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

// vopFrames splits an MPEG-4 Part 2 elementary stream into its header
// prefix and one VOP frame per start code.
func vopFrames(data []byte) (config []byte, frames [][]byte) {
	var starts []int
	for i := 0; i+3 < len(data); i++ {
		if data[i] == 0 && data[i+1] == 0 && data[i+2] == 1 && data[i+3] == 0xb6 {
			starts = append(starts, i)
		}
	}
	if len(starts) == 0 {
		return nil, nil
	}
	config = data[:starts[0]]
	for i, at := range starts {
		end := len(data)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		frames = append(frames, data[at:end])
	}
	return config, frames
}

func readMOVBytes(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// An MPEG-4 Part 2 MOV decodes on the CPU as a seekable FrameSource:
// all frames in display order with their times.
func TestMPEG4Part2MOVPlaysOnTheCPU(t *testing.T) {
	config, frames := vopFrames(readMOVBytes(t, "sp_qcif.m4v"))
	if len(frames) != 15 {
		t.Fatalf("%d VOPs, want 15", len(frames))
	}
	entry := mpeg4SampleEntry("mp4v", 176, 144, 0x20, config)
	durations := make([]uint32, len(frames))
	keys := make([]bool, len(frames))
	for i := range durations {
		durations[i] = 1
		keys[i] = i == 0 || i == 12
	}
	clip := demuxtest.MOVTracks(demuxtest.Track{
		Handler: "vide", Entry: entry, Timescale: 25, Durations: durations, Packets: frames, Keyframes: keys,
	})
	src := openSoundAt(t, writeSound(t, "mpeg4.mov", clip, nil))
	if _, ok := decoding(src).(TextureSource); ok {
		t.Fatal("MPEG-4 Part 2 decodes on the GPU")
	}
	fs := framesOf(t, src)
	dst := image.NewRGBA(image.Rect(0, 0, 176, 144))
	for i := range frames {
		pts, err := fs.ReadFrame(dst)
		if err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
		if pts != time.Duration(i)*time.Second/25 {
			t.Errorf("frame %d at %v, want %v", i, pts, time.Duration(i)*time.Second/25)
		}
		nonZero := false
		for _, v := range dst.Pix {
			if v != 0 && v != 255 {
				nonZero = true
				break
			}
		}
		if !nonZero {
			t.Errorf("frame %d is blank", i)
		}
	}
	if _, err := fs.ReadFrame(dst); !errors.Is(err, io.EOF) {
		t.Errorf("past the last frame: %v, want io.EOF", err)
	}
	if err := decoding(src).(Seeker).Seek(13 * time.Second / 25); err != nil {
		t.Fatal(err)
	}
	if pts, err := fs.ReadFrame(dst); err != nil || pts != 12*time.Second/25 {
		t.Errorf("after seek frame at %v: %v", pts, err)
	}
}

// An H.263 MOV (h263 or s263 sample entry) decodes on the CPU as a
// seekable FrameSource in display order.
func TestH263MOVPlaysOnTheCPU(t *testing.T) {
	data := readMOVBytes(t, "sh_sqcif.h263")
	start := bytes.Index(data, []byte{0, 0, 0x80})
	if start < 0 {
		t.Fatal("no H.263 picture start code")
	}
	frames := [][]byte{data}
	for _, entryType := range []string{"h263", "s263"} {
		entry := mpeg4SampleEntry(entryType, 128, 96, 0, nil)
		clip := demuxtest.MOVTracks(demuxtest.Track{
			Handler: "vide", Entry: entry, Timescale: 25,
			Durations: []uint32{1}, Packets: frames,
		})
		src := openSoundAt(t, writeSound(t, entryType+".mov", clip, nil))
		if _, ok := decoding(src).(TextureSource); ok {
			t.Fatalf("%s decodes on the GPU", entryType)
		}
		fs := framesOf(t, src)
		dst := image.NewRGBA(image.Rect(0, 0, 128, 96))
		if _, err := fs.ReadFrame(dst); err != nil {
			t.Errorf("%s: first frame: %v", entryType, err)
		}
	}
}

// A damaged MPEG-4 or H.263 packet fails as ErrInvalidFrame, and a
// track past the decoder's size bound fails to open as unsupported.
func TestMalformedMPEG4AndH263Fail(t *testing.T) {
	config, frames := vopFrames(readMOVBytes(t, "sp_qcif.m4v"))
	bad := [][]byte{bytes.Repeat([]byte{0x00, 0x00, 0x01, 0xb6, 0xff}, 8)}
	entry := mpeg4SampleEntry("mp4v", 176, 144, 0x20, config)
	clip := demuxtest.MOVTracks(demuxtest.Track{
		Handler: "vide", Entry: entry, Timescale: 25,
		Durations: []uint32{1}, Packets: bad,
	})
	src := openSoundAt(t, writeSound(t, "bad.mov", clip, nil))
	dst := image.NewRGBA(image.Rect(0, 0, 176, 144))
	if _, err := framesOf(t, src).ReadFrame(dst); !errors.Is(err, ErrInvalidFrame) {
		t.Errorf("a damaged MPEG-4 packet: %v, want ErrInvalidFrame", err)
	}
	// Truncated valid VOP.
	truncated := [][]byte{frames[0][:len(frames[0])/4]}
	clip = demuxtest.MOVTracks(demuxtest.Track{
		Handler: "vide", Entry: entry, Timescale: 25,
		Durations: []uint32{1}, Packets: truncated,
	})
	src = openSoundAt(t, writeSound(t, "cut.mov", clip, nil))
	if _, err := framesOf(t, src).ReadFrame(dst); !errors.Is(err, ErrInvalidFrame) {
		t.Errorf("a truncated MPEG-4 frame: %v, want ErrInvalidFrame", err)
	}
	hugeEntry := mpeg4SampleEntry("mp4v", 9000, 8, 0x20, config)
	huge := demuxtest.MOVTracks(demuxtest.Track{
		Handler: "vide", Entry: hugeEntry, Timescale: 25,
		Durations: []uint32{1}, Packets: frames[:1],
	})
	if src, err := OpenFile(writeSound(t, "huge.mov", huge, nil)); !errors.Is(err, errors.ErrUnsupported) {
		if err == nil {
			_ = src.Close()
		}
		t.Errorf("a 9000x8 MPEG-4 track: %v, want ErrUnsupported", err)
	}
}

// DivX packs a B picture into the chunk of the P picture before it in a
// packed bitstream, and keeps the count with a chunk of a picture not coded:
// each picture still takes a chunk's time.
func TestAPackedBitstreamKeepsItsTimes(t *testing.T) {
	f, track, _ := openPictures(t, "mpeg4-mp3.avi")
	var chunks [][]byte
	for {
		p, err := f.ReadPacket()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		chunks = append(chunks, bytes.Clone(p.Data))
	}
	vop := func(b []byte) int { return bytes.Index(b, []byte{0, 0, 1, 0xb6}) }
	predicted := func(b []byte) byte { return b[vop(b)+4] >> 6 }
	const p, b = 1, 2
	packed := [][]byte{slices.Concat(chunks[0][:vop(chunks[0])], []byte("\x00\x00\x01\xb2DivX503b1393p"), chunks[0][vop(chunks[0]):])}
	for i := 1; i < len(chunks); i++ {
		if predicted(chunks[i]) != p || i+1 == len(chunks) || predicted(chunks[i+1]) != b {
			packed = append(packed, chunks[i])
			continue
		}
		packed = append(packed, slices.Concat(chunks[i], chunks[i+1]))
		for i++; i+1 < len(chunks) && predicted(chunks[i+1]) == b; i++ {
			packed = append(packed, chunks[i+1])
		}
		packed = append(packed, []byte{0, 0, 1, 0xb6, 0x50, 0x5f})
	}
	if len(packed) != len(chunks) {
		t.Fatalf("%d chunks packed into %d", len(chunks), len(packed))
	}
	track.Config = nil
	dec, err := newMPEG4Decoder(track)
	if err != nil {
		t.Fatal(err)
	}
	var times []time.Duration
	take := func(pictures []*yuv.Picture) {
		for _, picture := range pictures {
			times = append(times, picture.PTS)
		}
	}
	for i, chunk := range packed {
		pictures, err := dec.Decode(chunk, time.Duration(i)*40*time.Millisecond)
		if err != nil {
			t.Fatalf("chunk %d: %v", i, err)
		}
		take(pictures)
	}
	take(dec.Flush())
	if len(times) != len(chunks) {
		t.Fatalf("%d pictures of %d", len(times), len(chunks))
	}
	for i, at := range times {
		if want := time.Duration(i) * 40 * time.Millisecond; at != want {
			t.Errorf("picture %d at %v, want %v", i, at, want)
		}
	}
}
