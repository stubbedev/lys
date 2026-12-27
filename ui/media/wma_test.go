package media

import (
	"encoding/binary"
	"errors"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg/wma"
)

const ffmpegPorts = "../../lib/media/third_party/ffmpeg/"

// framesFrom is the sound of a source from at, in samples a channel.
func framesFrom(t *testing.T, src Audible, at time.Duration) []int16 {
	t.Helper()
	r, err := src.OpenAudio(at)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("from %v: %v", at, err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	pcm := make([]int16, len(b)/2)
	for i := range pcm {
		pcm[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
	}
	return pcm
}

func audible(t *testing.T, path string) Audible {
	t.Helper()
	src, err := OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := src.Close(); err != nil {
			t.Error(err)
		}
	})
	sound, ok := decoding(src).(Audible)
	if !ok {
		t.Fatalf("%s has no sound: %v", path, src.Info().SoundError)
	}
	return sound
}

// soundPackets are the packets of a file's sound track.
func soundPackets(t *testing.T, path string) (demux.Track, [][]byte, []time.Duration) {
	t.Helper()
	f, err := demux.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}()
	tracks := f.Tracks()
	track := tracks[slices.IndexFunc(tracks, func(tr demux.Track) bool { return tr.Kind == demux.Audio })]
	if err := f.Select(track.Index); err != nil {
		t.Fatal(err)
	}
	var packets [][]byte
	var times []time.Duration
	for {
		p, err := f.ReadPacket()
		if errors.Is(err, io.EOF) {
			return track, packets, times
		}
		if err != nil {
			t.Fatal(err)
		}
		packets, times = append(packets, slices.Clone(p.Data)), append(times, p.PTS)
	}
}

// soundASF is an ASF file of the packets of track under its WAVE format tag.
func soundASF(t *testing.T, tag uint16, track demux.Track, packets [][]byte, times []time.Duration) string {
	t.Helper()
	stream := demuxtest.ASFStream{
		Number: 1, Wave: tag, Rate: track.SampleRate, Channels: track.Channels,
		ByteRate: track.Wave.ByteRate, BlockAlign: track.Wave.BlockAlign, Extra: track.Config,
	}
	objects := make([]demuxtest.ASFObject, len(packets))
	for i, p := range packets {
		objects[i] = demuxtest.ASFObject{Stream: 1, Time: times[i], Key: true, Data: p}
	}
	return writeSound(t, "sound.wma", demuxtest.ASF([]demuxtest.ASFStream{stream}, objects, demuxtest.ASFOptions{PacketSize: 500}), nil)
}

const (
	waveWMA2     = 0x0161
	waveLossless = 0x0163
	waveVoice    = 0x000a
)

// The sound from a time is as long as what is left of the sound there, though
// Lossless and Voice give a packet's late; for Lossless it is that sound.
// The packets are timed as Microsoft's encoder does: by the sound they
// begin, which the decoder gives with the packet after.
func TestLateWMASeeksToItsTime(t *testing.T) {
	for _, c := range []struct {
		file  string
		tag   uint16
		exact bool
	}{
		{"wmalossless/testdata/plain.asf", waveLossless, true},
		{"wmalossless/testdata/surround.asf", waveLossless, true},
		{"wmalossless/testdata/deep.asf", waveLossless, true},
		{"wmavoice/testdata/plain.asf", waveVoice, false},
	} {
		t.Run(c.file, func(t *testing.T) {
			track, packets, _ := soundPackets(t, ffmpegPorts+c.file)
			codec, err := soundOpenerOf(track.Codec)(track)
			if err != nil {
				t.Fatal(err)
			}
			times, frames := make([]time.Duration, len(packets)), 0
			for i, p := range packets {
				pcm, err := codec.codec.Decode(nil, p)
				if err != nil {
					t.Fatal(err)
				}
				before := frames
				frames += len(pcm) / len(codec.format.Layout)
				switch {
				case c.tag == waveLossless:
					times[i] = samplesAt(frames, codec.format.Rate)
				case i > 0:
					times[i] = samplesAt(before+wmaVoiceDelay, codec.format.Rate)
				}
			}
			src := audible(t, soundASF(t, c.tag, track, packets, times))
			whole := framesFrom(t, src, 0)
			channels := len(codec.format.Layout)
			at := samplesAt(len(whole)/channels/2, codec.format.Rate)
			tail := framesFrom(t, src, at)
			// ASF times are whole milliseconds.
			slack := 2 * codec.format.Rate / 1000 * channels
			if short := len(whole)/2 - len(tail); len(tail) == 0 || short < -slack || short > slack {
				t.Fatalf("%d samples from %v of %d", len(tail), at, len(whole))
			}
			if c.exact && !slices.Equal(tail, whole[len(whole)-len(tail):]) {
				t.Errorf("the sound from %v is not the sound there", at)
			}
		})
	}
}

// wmaPackets is an ASF file of the sound of a clip of WMA 2 with each packet
// what damage returns.
func wmaPackets(t *testing.T, damage func(i int, packet []byte) []byte) (path string, count int) {
	t.Helper()
	track, packets, times := soundPackets(t, fixture(t, "wmv2-wma2.wmv"))
	for i, p := range packets {
		packets[i] = damage(i, p)
	}
	return soundASF(t, waveWMA2, track, packets, times), len(packets)
}

// A packet that does not decode is silence, and the sound after it is where
// it was.
func TestADamagedWMAPacketIsSilence(t *testing.T) {
	whole, count := wmaPackets(t, func(_ int, p []byte) []byte { return p })
	damaged, _ := wmaPackets(t, func(i int, p []byte) []byte {
		if i == count/2 || i == count/2+1 {
			return p[:len(p)/2]
		}
		return p
	})
	want, got := framesFrom(t, audible(t, whole), 0), framesFrom(t, audible(t, damaged), 0)
	if diff := len(want) - len(got); diff < -64 || diff > 64 {
		t.Fatalf("%d samples, want about %d", len(got), len(want))
	}
	quarter := len(want) / 4
	if !slices.Equal(got[:quarter], want[:quarter]) {
		t.Error("the sound before the damage differs")
	}
	if !slices.Contains(got, 0) || slices.Equal(got, want) {
		t.Error("the damage is not heard")
	}
}

func TestWMAOfDamagedPacketsAloneFails(t *testing.T) {
	path, _ := wmaPackets(t, func(_ int, p []byte) []byte { return p[:1] })
	r, err := audible(t, path).OpenAudio(0)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(r)
	if len(b) != 0 || !errors.Is(err, wma.ErrInvalid) {
		t.Errorf("%d bytes of sound: %v, want the packets' error", len(b), err)
	}
}
