package demux_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/lpcm"
)

// soundBuilder builds a file of one container.
type soundBuilder struct {
	format demux.Format
	build  func(demuxtest.Sound) ([]byte, error)
	codes  []lpcm.Format
}

var soundBuilders = []soundBuilder{
	{demux.WAV, demuxtest.WAV, []lpcm.Format{lpcm.U8, lpcm.S16LE, lpcm.S24LE, lpcm.S32LE, lpcm.F32LE, lpcm.F64LE, lpcm.ULaw, lpcm.ALaw}},
	{demux.AIFF, demuxtest.AIFF, []lpcm.Format{lpcm.S8, lpcm.S16BE, lpcm.S24BE, lpcm.S32BE, lpcm.S16LE, lpcm.U8, lpcm.F32BE, lpcm.F64BE, lpcm.ULaw, lpcm.ALaw}},
	{demux.CAF, demuxtest.CAF, []lpcm.Format{lpcm.S8, lpcm.S16BE, lpcm.S16LE, lpcm.S24BE, lpcm.S24LE, lpcm.S32BE, lpcm.S32LE, lpcm.F32BE, lpcm.F32LE, lpcm.F64BE, lpcm.F64LE, lpcm.ULaw, lpcm.ALaw}},
}

var testTags = demux.Tags{Title: "Tone in A", Artist: "Signal Generator", Album: "Test Tones"}

func build(t testing.TB, b soundBuilder, s demuxtest.Sound) []byte {
	t.Helper()
	data, err := b.build(s)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func open(t testing.TB, data []byte, name string) *demux.File {
	t.Helper()
	f, err := demux.Open(bytes.NewReader(data), int64(len(data)), name)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func packets(t *testing.T, f *demux.File) []demux.Packet {
	t.Helper()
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

// A WAV, AIFF or CAF file of any coding the container holds is one PCM
// track of that coding, the file's rate and channels, lasting its
// frames, whose packets tile it with the file's samples as they lie.
func TestReadsUncompressedSound(t *testing.T) {
	tone := demuxtest.Tone()
	for _, b := range soundBuilders {
		for _, coding := range b.codes {
			t.Run(fmt.Sprintf("%v/%v", b.format, coding), func(t *testing.T) {
				f := open(t, build(t, b, demuxtest.Sound{Coding: coding, Rate: demuxtest.ToneRate, Channels: 1, Samples: tone}), "tone")
				if f.Format() != b.format {
					t.Errorf("format %v, want %v", f.Format(), b.format)
				}
				tr := f.Tracks()
				if len(tr) != 1 || tr[0].Kind != demux.Audio || tr[0].Codec != demux.PCM || tr[0].Sample != coding || tr[0].SampleRate != demuxtest.ToneRate || tr[0].Channels != 1 {
					t.Fatalf("tracks %+v", tr)
				}
				if f.Duration() != time.Second || tr[0].Duration != time.Second {
					t.Errorf("duration %v, track %v, want a second", f.Duration(), tr[0].Duration)
				}
				all := packets(t, f)
				var data []byte
				end := time.Duration(0)
				for i, p := range all {
					if p.PTS != end || !p.Key {
						t.Errorf("packet %d at %v (key %v), want a keyframe at %v", i, p.PTS, p.Key, end)
					}
					end = p.PTS + p.Duration
					data = append(data, p.Data...)
				}
				if want := demuxtest.Encode(coding, tone); end != time.Second || !bytes.Equal(data, want) || len(all) != 2 {
					t.Errorf("%d packets of %d bytes ending at %v, want 2 of the %d coded samples ending at a second", len(all), len(data), end, len(want))
				}
			})
		}
	}
}

// Packets of a stereo file hold whole frames.
func TestStereoPacketsHoldWholeFrames(t *testing.T) {
	samples := make([]float64, 2*5000)
	for i := range samples {
		samples[i] = float64(i%2) - 0.5
	}
	for _, b := range soundBuilders {
		f := open(t, build(t, b, demuxtest.Sound{Coding: lpcm.S24LE, Rate: 48000, Channels: 2, Samples: samples}), "stereo")
		all := packets(t, f)
		if len(all) != 2 || len(all[0].Data) != 4096*6 || len(all[1].Data) != (5000-4096)*6 || f.Tracks()[0].Channels != 2 {
			t.Errorf("%v: %d packets of %d and %d bytes", b.format, len(all), len(all[0].Data), len(all[len(all)-1].Data))
		}
		if want := 5000 * time.Second / 48000; f.Duration() != want {
			t.Errorf("%v: duration %v, want %v", b.format, f.Duration(), want)
		}
	}
}

// A seek lands on the frame it targets, every frame being a keyframe,
// and one past the end on the last frame.
func TestUncompressedSoundSeeksToTheFrame(t *testing.T) {
	tone := demuxtest.Tone()
	coded := demuxtest.Encode(lpcm.S16LE, tone)
	for _, b := range soundBuilders {
		f := open(t, build(t, b, demuxtest.Sound{Coding: lpcm.S16LE, Rate: demuxtest.ToneRate, Channels: 1, Samples: tone}), "tone")
		for _, c := range []struct {
			target, at time.Duration
			frame      int
		}{
			{550 * time.Millisecond, 550 * time.Millisecond, 4400},
			{0, 0, 0},
			{550*time.Millisecond + 100*time.Microsecond, 550 * time.Millisecond, 4400},
			{2 * time.Second, 7999 * time.Second / demuxtest.ToneRate, 7999},
		} {
			at, err := f.Seek(c.target)
			if err != nil {
				t.Fatal(err)
			}
			p, err := f.ReadPacket()
			if err != nil {
				t.Fatal(err)
			}
			if at != c.at || p.PTS != c.at || !bytes.Equal(p.Data[:2], coded[2*c.frame:2*c.frame+2]) {
				t.Errorf("%v: seek to %v landed at %v, its packet at %v, want frame %d at %v", b.format, c.target, at, p.PTS, c.frame, c.at)
			}
		}
	}
}

// Each container's own tags, and an ID3 chunk in a WAV or AIFF file,
// name the sound; a file naming none has empty tags.
func TestUncompressedSoundTags(t *testing.T) {
	tone := demuxtest.Tone()[:100]
	aiffTags := demux.Tags{Title: testTags.Title, Artist: testTags.Artist}
	for _, c := range []struct {
		b    soundBuilder
		id3  bool
		want demux.Tags
	}{
		{soundBuilders[0], false, testTags},
		{soundBuilders[0], true, testTags},
		{soundBuilders[1], false, aiffTags},
		{soundBuilders[1], true, testTags},
		{soundBuilders[2], false, testTags},
	} {
		data := build(t, c.b, demuxtest.Sound{Coding: lpcm.ULaw, Rate: 8000, Channels: 1, Samples: tone, Tags: testTags, ID3: c.id3})
		if got := open(t, data, "tagged").Tags(); got != c.want {
			t.Errorf("%v (ID3 %v): tags %+v, want %+v", c.b.format, c.id3, got, c.want)
		}
		plain := build(t, c.b, demuxtest.Sound{Coding: lpcm.ULaw, Rate: 8000, Channels: 1, Samples: tone})
		if got := open(t, plain, "plain").Tags(); got != (demux.Tags{}) {
			t.Errorf("%v: an untagged file names %+v", c.b.format, got)
		}
	}
}

// A file whose coding no decoder reads opens as a track of that coding
// unknown, named as the container names it, whose packets fail as
// unsupported.
func TestAnUnknownCodingIsNamedNotRead(t *testing.T) {
	tone := demuxtest.Tone()[:64]
	wav := build(t, soundBuilders[0], demuxtest.Sound{Coding: lpcm.S16LE, Rate: 8000, Channels: 1, Samples: tone})
	binary.LittleEndian.PutUint16(wav[20:], 0x0002)
	caf := build(t, soundBuilders[2], demuxtest.Sound{Coding: lpcm.S16BE, Rate: 8000, Channels: 1, Samples: tone})
	copy(caf[8+12+8:], "alac")
	aifc := build(t, soundBuilders[1], demuxtest.Sound{Coding: lpcm.ULaw, Rate: 8000, Channels: 1, Samples: tone})
	at := bytes.Index(aifc, []byte("ulaw"))
	copy(aifc[at:], "ima4")
	for _, c := range []struct {
		data []byte
		name string
	}{{wav, "WAVE format 0x0002"}, {caf, "alac"}, {aifc, "ima4"}} {
		f := open(t, c.data, c.name)
		tr := f.Tracks()
		if len(tr) != 1 || tr[0].Codec != demux.Unknown || tr[0].CodecName != c.name || tr[0].Sample != 0 {
			t.Errorf("%s: tracks %+v", c.name, tr)
		}
		if _, err := f.ReadPacket(); !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("%s: a packet: %v, want ErrUnsupported", c.name, err)
		}
	}
}

// A WAV file whose writer could not seek back to size its data chunk
// plays to the file's end.
func TestAWAVDataChunkOfUnknownSizeRunsToTheEnd(t *testing.T) {
	tone := demuxtest.Tone()
	wav := build(t, soundBuilders[0], demuxtest.Sound{Coding: lpcm.S16LE, Rate: demuxtest.ToneRate, Channels: 1, Samples: tone})
	head, _, _ := bytes.Cut(wav, []byte("data"))
	binary.LittleEndian.PutUint32(wav[len(head)+4:], 0xffffffff)
	if f := open(t, wav, "streamed"); f.Duration() != time.Second {
		t.Errorf("duration %v, want a second", f.Duration())
	}
}

// A file cut short, or missing or misordering the chunks that describe
// its sound, fails to open with ErrMalformed.
func TestBrokenUncompressedSoundFails(t *testing.T) {
	tone := demuxtest.Tone()
	wav := build(t, soundBuilders[0], demuxtest.Sound{Coding: lpcm.S16LE, Rate: demuxtest.ToneRate, Channels: 1, Samples: tone})
	aiff := build(t, soundBuilders[1], demuxtest.Sound{Coding: lpcm.S16BE, Rate: demuxtest.ToneRate, Channels: 1, Samples: tone})
	caf := build(t, soundBuilders[2], demuxtest.Sound{Coding: lpcm.S16BE, Rate: demuxtest.ToneRate, Channels: 1, Samples: tone})
	patched := func(b []byte, at int, v []byte) []byte {
		b = bytes.Clone(b)
		copy(b[at:], v)
		return b
	}
	wavFmt := bytes.Index(wav, []byte("fmt "))
	aiffComm := bytes.Index(aiff, []byte("COMM"))
	cafDesc := bytes.Index(caf, []byte("desc"))
	for name, b := range map[string][]byte{
		"a WAV file cut in its data":            wav[:len(wav)-100],
		"a WAV file of its header alone":        wav[:16],
		"a WAV file without its fmt chunk":      patched(wav, wavFmt, []byte("junk")),
		"a WAV file at 0 Hz":                    patched(wav, wavFmt+12, []byte{0, 0, 0, 0}),
		"a WAV file of no channels":             patched(wav, wavFmt+10, []byte{0, 0}),
		"a WAV file cut in its fmt chunk":       wav[:wavFmt+12],
		"an AIFF file cut in its sound":         aiff[:len(aiff)-100],
		"an AIFF file without its COMM chunk":   patched(aiff, aiffComm, []byte("junk")),
		"an AIFF file of more frames than held": patched(aiff, aiffComm+10, []byte{0, 0, 0x7f, 0}),
		"an AIFF file of 0 bits a sample":       patched(aiff, aiffComm+14, []byte{0, 0}),
		"an AIFF file at a negative rate":       patched(aiff, aiffComm+16, []byte{0xc0}),
		"a CAF file cut in its data":            caf[:len(caf)-100],
		"a CAF file of version 2":               patched(caf, 4, []byte{0, 2}),
		"a CAF file not starting with desc":     patched(caf, cafDesc, []byte("junk")),
		"a CAF file at an infinite rate":        patched(caf, cafDesc+12, []byte{0x7f, 0xf0, 0, 0, 0, 0, 0, 0}),
		"a CAF file without its data chunk":     caf[:bytes.Index(caf, []byte("data"))],
	} {
		if _, err := demux.Open(bytes.NewReader(b), int64(len(b)), name); !errors.Is(err, demux.ErrMalformed) {
			t.Errorf("%s: %v, want ErrMalformed", name, err)
		}
	}
}

func FuzzOpenUncompressedSound(f *testing.F) {
	tone := demuxtest.Tone()[:300]
	for _, b := range soundBuilders {
		for _, id3 := range []bool{false, true} {
			data, err := b.build(demuxtest.Sound{Coding: b.codes[1], Rate: 8000, Channels: 2, Samples: tone, Tags: testTags, ID3: id3})
			if err != nil {
				f.Fatal(err)
			}
			f.Add(data)
			f.Add(data[:len(data)*2/3])
		}
	}
	rf64, err := demuxtest.WAV(demuxtest.Sound{Coding: lpcm.S16LE, Rate: 8000, Channels: 2, Samples: tone, Tags: testTags, RF64: true})
	if err != nil {
		f.Fatal(err)
	}
	f.Add(rf64)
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
		if _, err := file.Seek(10 * time.Millisecond); err != nil {
			return
		}
		_, _ = file.ReadPacket()
	})
}

// An RF64 or BW64 file reads as the RIFF file of the same sound: its
// data chunk sized by the ds64 chunk, its header saying 0xffffffff, and
// a chunk the ds64 table lists sized by the table.
func TestAnRF64FileReadsAsWAV(t *testing.T) {
	tone := demuxtest.Tone()
	s := demuxtest.Sound{Coding: lpcm.S16LE, Rate: demuxtest.ToneRate, Channels: 1, Samples: tone, Tags: testTags, RF64: true}
	rf64 := build(t, soundBuilders[0], s)
	bw64 := bytes.Clone(rf64)
	copy(bw64, "BW64")
	coded := demuxtest.Encode(lpcm.S16LE, tone)
	for name, data := range map[string][]byte{"RF64": rf64, "BW64": bw64} {
		f := open(t, data, name)
		if f.Format() != demux.WAV || f.Duration() != time.Second || f.Tags() != testTags {
			t.Errorf("%s: format %v lasting %v naming %+v", name, f.Format(), f.Duration(), f.Tags())
		}
		var got []byte
		for _, p := range packets(t, f) {
			got = append(got, p.Data...)
		}
		if !bytes.Equal(got, coded) {
			t.Errorf("%s: %d bytes of samples, want the %d coded", name, len(got), len(coded))
		}
	}

	listed := withDS64Table(t, rf64, "LIST")
	if f := open(t, listed, "listed"); f.Tags() != testTags || f.Duration() != time.Second {
		t.Errorf("a LIST chunk the ds64 table sizes names %+v, lasting %v", f.Tags(), f.Duration())
	}
}

// withDS64Table is rf64 with its ds64 chunk listing the size of chunk id
// in its table, the chunk's header saying 0xffffffff.
func withDS64Table(t *testing.T, rf64 []byte, id string) []byte {
	t.Helper()
	at := bytes.Index(rf64, []byte("ds64"))
	size := int(binary.LittleEndian.Uint32(rf64[at+4:]))
	body := bytes.Clone(rf64[at+8 : at+8+size])
	rest := bytes.Clone(rf64[at+8+size:])
	c := bytes.Index(rest, []byte(id))
	entry := append([]byte(id), binary.LittleEndian.AppendUint64(nil, uint64(binary.LittleEndian.Uint32(rest[c+4:])))...)
	binary.LittleEndian.PutUint32(rest[c+4:], 0xffffffff)
	binary.LittleEndian.PutUint32(body[24:], 1)
	body = append(body, entry...)
	out := append(bytes.Clone(rf64[:at+4]), binary.LittleEndian.AppendUint32(nil, uint32(len(body)))...)
	return append(append(out, body...), rest...)
}

// An RF64 file whose first chunk is not ds64, whose ds64 chunk is cut
// short, lists more table entries than it holds, or sizes the data past
// the file's end, fails with ErrMalformed; the chunk the ds64 table does
// not list keeps its header's size, and runs past the end.
func TestABrokenRF64FileFails(t *testing.T) {
	rf64 := build(t, soundBuilders[0], demuxtest.Sound{Coding: lpcm.S16LE, Rate: demuxtest.ToneRate, Channels: 1, Samples: demuxtest.Tone(), Tags: testTags, RF64: true})
	ds64 := bytes.Index(rf64, []byte("ds64"))
	patched := func(at int, v []byte) []byte {
		b := bytes.Clone(rf64)
		copy(b[at:], v)
		return b
	}
	unlisted := bytes.Clone(rf64)
	head, _, _ := bytes.Cut(unlisted, []byte("LIST"))
	binary.LittleEndian.PutUint32(unlisted[len(head)+4:], 0xffffffff)
	for name, b := range map[string][]byte{
		"no ds64 chunk":                patched(ds64, []byte("junk")),
		"a ds64 chunk of 16 bytes":     patched(ds64+4, []byte{16, 0, 0, 0}),
		"a ds64 table past its chunk":  patched(ds64+8+24, []byte{1, 0, 0, 0}),
		"data sized past the end":      patched(ds64+8+8, []byte{0, 0, 0, 0, 1}),
		"data sized past 2⁶³ bytes":    patched(ds64+8+8, []byte{0, 0, 0, 0, 0, 0, 0, 0x80}),
		"a LIST chunk the table omits": unlisted,
		"a header alone":               rf64[:ds64+4],
	} {
		if _, err := demux.Open(bytes.NewReader(b), int64(len(b)), name); !errors.Is(err, demux.ErrMalformed) {
			t.Errorf("%s: %v, want ErrMalformed", name, err)
		}
	}
}

// A WAV file whose WAVE_FORMAT_EXTENSIBLE header places its channels
// gives its track those speakers; a plain WAV file, and an AIFF or CAF
// file, none.
func TestAWAVFileNamesTheSpeakersOfItsChannelMask(t *testing.T) {
	const mask demux.Speakers = 0x60f
	samples := make([]float64, 6*100)
	s := demuxtest.Sound{Coding: lpcm.S24LE, Rate: 48000, Channels: 6, Samples: samples, Speakers: mask}
	if tr := open(t, build(t, soundBuilders[0], s), "5.1").Tracks()[0]; tr.Speakers != mask || tr.Codec != demux.PCM || tr.Sample != lpcm.S24LE || tr.Channels != 6 {
		t.Errorf("an extensible WAV file placing its channels by %#x: track %+v", mask, tr)
	}
	s.Speakers = 0
	for _, b := range soundBuilders {
		if tr := open(t, build(t, b, s), "plain").Tracks()[0]; tr.Speakers != 0 {
			t.Errorf("%v: a file naming no speakers places its channels by %#x", b.format, tr.Speakers)
		}
	}
}
