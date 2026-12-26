package demux_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/internal/matroska"
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/prores"
	"github.com/stubbedev/lys/lib/media/prores/prorestest"
)

// proresFrames are three distinct ProRes frames of 64x32.
func proresFrames(t *testing.T) [][]byte {
	t.Helper()
	var frames [][]byte
	for i := range 3 {
		p := prorestest.Picture{Width: 64, Height: 32, Chroma: prores.Chroma422, Y: make([]uint16, 64*32), Cb: make([]uint16, 32*32), Cr: make([]uint16, 32*32)}
		for j := range p.Y {
			p.Y[j] = uint16(64 + (j*(i+1))%800)
		}
		for j := range p.Cb {
			p.Cb[j], p.Cr[j] = 512, uint16(400+i*50)
		}
		frame, _, err := prorestest.Encode(p, prorestest.Options{QScale: 2, SliceLog2: 2})
		if err != nil {
			t.Fatal(err)
		}
		frames = append(frames, frame)
	}
	return frames
}

// A MOV file of ProRes of every profile is a ProRes video track of the
// frame size its sample entry gives, named by the entry's type, whose
// frames are all keyframes at their times; a sample entry of another
// type is a codec unknown.
func TestReadsProRes(t *testing.T) {
	frames := proresFrames(t)
	for _, tag := range []string{"apco", "apcs", "apcn", "apch", "ap4h", "ap4x"} {
		f := open(t, demuxtest.MOV(demuxtest.Video{Codec: tag, Width: 64, Height: 32, Frames: frames, Duration: 1001, Timescale: 24000}), tag)
		tr := f.Tracks()
		if len(tr) != 1 || tr[0].Kind != demux.Video || tr[0].Codec != demux.ProRes || tr[0].CodecName != tag || tr[0].Width != 64 || tr[0].Height != 32 {
			t.Fatalf("%s: tracks %+v", tag, tr)
		}
		at := func(i int) time.Duration { return time.Duration(i*1001) * time.Second / 24000 }
		if tr[0].Duration != at(3) {
			t.Errorf("%s: duration %v, want %v", tag, tr[0].Duration, at(3))
		}
		for i, p := range packets(t, f) {
			if !bytes.Equal(p.Data, frames[i]) || !p.Key || p.PTS != at(i) {
				t.Errorf("%s: packet %d of %d bytes at %v (key %v)", tag, i, len(p.Data), p.PTS, p.Key)
			}
		}
		if err := f.Seek(at(2) + time.Millisecond); err != nil {
			t.Fatal(err)
		}
		if p, err := f.ReadPacket(); err != nil || p.PTS != at(2) {
			t.Errorf("%s: a seek into the third frame landed at %v: %v", tag, p.PTS, err)
		}
	}
	other := open(t, demuxtest.MOV(demuxtest.Video{Codec: "apcx", Width: 64, Height: 32, Frames: frames, Duration: 1, Timescale: 25}), "apcx").Tracks()[0]
	if other.Codec != demux.Unknown || other.CodecName != "apcx" {
		t.Errorf("an apcx sample entry: track %+v", other)
	}
}

// A Matroska file of ProRes, its frames stored without their header as
// the codec mapping says or with it as old muxers left it, is a ProRes
// track whose config is the FourCC of its profile and whose packets are
// the frames as MOV holds them.
func TestReadsProResInMatroska(t *testing.T) {
	frames := proresFrames(t)
	for _, keep := range []bool{false, true} {
		v := demuxtest.Video{Codec: "apcn", Width: 64, Height: 32, Frames: frames, Duration: 1, Timescale: 25}
		f := open(t, demuxtest.ProResMKV(v, keep), "clip.mkv")
		tr := f.Tracks()
		if len(tr) != 1 || tr[0].Kind != demux.Video || tr[0].Codec != demux.ProRes || tr[0].CodecName != matroska.CodecProRes || string(tr[0].Config) != "apcn" || tr[0].Width != 64 || tr[0].Height != 32 {
			t.Fatalf("header kept %v: tracks %+v", keep, tr)
		}
		got := packets(t, f)
		if len(got) != len(frames) {
			t.Fatalf("header kept %v: %d packets, want %d", keep, len(got), len(frames))
		}
		for i, p := range got {
			if !bytes.Equal(p.Data, frames[i]) || !p.Key || p.PTS != time.Duration(i)*40*time.Millisecond {
				t.Errorf("header kept %v: packet %d of %d bytes at %v, want the %d-byte frame at %v", keep, i, len(p.Data), p.PTS, len(frames[i]), time.Duration(i)*40*time.Millisecond)
			}
		}
	}
}
