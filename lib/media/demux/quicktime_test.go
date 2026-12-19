package demux_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/lpcm"
)

func avcC(config []byte) []byte {
	return qtBox("avcC", config)
}

func qtBox(typ string, payload []byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(8+len(payload)))
	return append(append(b, typ...), payload...)
}

func qtU32(v ...uint32) []byte {
	var b []byte
	for _, x := range v {
		b = binary.BigEndian.AppendUint32(b, x)
	}
	return b
}

func h264MOV(extensions []byte) []byte {
	return demuxtest.MOV(demuxtest.Video{Codec: "avc1", Width: 32, Height: 16, Frames: [][]byte{{0, 0, 0, 1, 0x65}}, Duration: 1, Timescale: 50, Extensions: extensions})
}

// A sample entry whose child atoms end in the four zero bytes QuickTime
// writes after them, as macOS screen recordings do, opens with its
// decoder configuration.
func TestSampleEntryEndsInQuickTimeTerminator(t *testing.T) {
	config := []byte{1, 0x4d, 0, 0x34, 0xff, 0xe0, 0}
	f := open(t, h264MOV(append(avcC(config), 0, 0, 0, 0)), "screen recording.mov")
	tr := f.Tracks()
	if len(tr) != 1 || tr[0].Codec != demux.H264 || !bytes.Equal(tr[0].Config, config) {
		t.Fatalf("tracks %+v, want H.264 configured by %x", tr, config)
	}
}

// Bytes after a sample entry's child atoms that are not exactly
// QuickTime's four zero bytes leave the file malformed.
func TestSampleEntryTrailerOtherThanTerminatorIsMalformed(t *testing.T) {
	config := []byte{1, 0x4d, 0, 0x34, 0xff, 0xe0, 0}
	for name, trailer := range map[string][]byte{
		"four non-zero bytes": {1, 2, 3, 4},
		"five zero bytes":     {0, 0, 0, 0, 0},
		"three zero bytes":    {0, 0, 0},
	} {
		b := h264MOV(append(avcC(config), trailer...))
		if _, err := demux.Open(bytes.NewReader(b), int64(len(b)), name); !errors.Is(err, demux.ErrMalformed) {
			t.Errorf("%s: %v, want ErrMalformed", name, err)
		}
	}
}

// QuickTime's uncompressed and companded sound sample entries map to
// PCM, their endianness and layout from the entry, wave/enda and a
// version 2 sound description's flags.
func TestReadsQuickTimeSoundSampleEntries(t *testing.T) {
	type c struct {
		name     string
		entry    string
		version  int
		flags    uint32
		little   bool
		coding   lpcm.Format
		channels int
		rate     int
	}
	rate := demuxtest.ToneRate
	cases := []c{
		{"sowt", "sowt", 0, 0, false, lpcm.S16LE, 1, rate},
		{"twos", "twos", 0, 0, false, lpcm.S16BE, 1, rate},
		{"raw", "raw ", 0, 0, false, lpcm.U8, 1, rate},
		{"in24 big endian", "in24", 0, 0, false, lpcm.S24BE, 1, rate},
		{"in24 little endian", "in24", 1, 0, true, lpcm.S24LE, 1, rate},
		{"in32 big endian", "in32", 0, 0, false, lpcm.S32BE, 1, rate},
		{"in32 little endian", "in32", 1, 0, true, lpcm.S32LE, 1, rate},
		{"fl32 big endian", "fl32", 1, 0, false, lpcm.F32BE, 1, rate},
		{"fl32 little endian", "fl32", 1, 0, true, lpcm.F32LE, 1, rate},
		{"fl64 big endian", "fl64", 1, 0, false, lpcm.F64BE, 1, rate},
		{"fl64 little endian", "fl64", 1, 0, true, lpcm.F64LE, 1, rate},
		{"ulaw", "ulaw", 0, 0, false, lpcm.ULaw, 1, rate},
		{"alaw", "alaw", 0, 0, false, lpcm.ALaw, 1, rate},
		{"lpcm signed little endian", "lpcm", 2, 4, false, lpcm.S16LE, 2, 48000},
		{"lpcm signed big endian", "lpcm", 2, 4 | 2, false, lpcm.S16BE, 1, rate},
		{"lpcm signed packed 24", "lpcm", 2, 4 | 8, false, lpcm.S24LE, 1, rate},
		{"lpcm float little endian", "lpcm", 2, 1, false, lpcm.F32LE, 1, rate},
		{"lpcm float big endian", "lpcm", 2, 1 | 2, false, lpcm.F32BE, 1, rate},
		{"lpcm float64 little endian", "lpcm", 2, 1, false, lpcm.F64LE, 1, rate},
		{"lpcm unsigned 8", "lpcm", 2, 0, false, lpcm.U8, 1, rate},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			const frames = 64
			samples := make([]float64, frames*tc.channels)
			tone := demuxtest.Tone()
			for i := range samples {
				samples[i] = tone[i%len(tone)]
			}
			data := demuxtest.MOVAudio(demuxtest.Audio{
				Entry: tc.entry, Coding: tc.coding, Rate: tc.rate, Channels: tc.channels, Samples: samples,
				Version: tc.version, Flags: tc.flags, LittleEndian: tc.little,
			})
			f := open(t, data, tc.name+".mov")
			tr := f.Tracks()
			wantDur := time.Duration(frames) * time.Second / time.Duration(tc.rate)
			if len(tr) != 1 || tr[0].Kind != demux.Audio || tr[0].Codec != demux.PCM || tr[0].CodecName != tc.entry || tr[0].Sample != tc.coding || tr[0].SampleRate != tc.rate || tr[0].Channels != tc.channels || tr[0].Duration != wantDur {
				t.Fatalf("tracks %+v, want PCM %v at %d Hz with %d channels", tr, tc.coding, tc.rate, tc.channels)
			}
			got := packets(t, f)
			if len(got) != 1 {
				t.Fatalf("got %d packets, want one", len(got))
			}
			if !bytes.Equal(got[0].Data, demuxtest.Encode(tc.coding, samples)) || got[0].PTS != 0 || got[0].Duration != wantDur || !got[0].Key {
				t.Errorf("first packet at %v lasting %v, want one packet of the encoded frames at 0", got[0].PTS, got[0].Duration)
			}
		})
	}
}

// A PCM track's one-frame samples come out as whole packets of frames.
func TestQuickTimePCMCoalescesFrames(t *testing.T) {
	samples := demuxtest.Tone()
	data := demuxtest.MOVAudio(demuxtest.Audio{Entry: "sowt", Coding: lpcm.S16LE, Rate: demuxtest.ToneRate, Channels: 1, Samples: samples})
	f := open(t, data, "tone.mov")
	got := packets(t, f)
	if len(got) != 2 || len(got[0].Data) != 2*4096 || len(got[1].Data) != 2*(len(samples)-4096) {
		t.Fatalf("got %d packets of %d and %d bytes, want 4096 frames then the rest", len(got), len(got[0].Data), len(got[len(got)-1].Data))
	}
	if got[1].PTS != time.Duration(4096)*time.Second/demuxtest.ToneRate || !bytes.Equal(append(append([]byte{}, got[0].Data...), got[1].Data...), demuxtest.Encode(lpcm.S16LE, samples)) {
		t.Errorf("second packet at %v, packets do not hold the samples in order", got[1].PTS)
	}
}

// A QuickTime IMA ADPCM sound track is a PCM track coded ima4, whose
// packets each last 64 frames and hold 34 bytes a channel.
func TestReadsQuickTimeIMA4(t *testing.T) {
	const frames = 64 * 3
	tone := make([]float64, frames*2)
	source := demuxtest.Tone()
	for i := range frames {
		tone[2*i] = source[i]
		tone[2*i+1] = -source[i]
	}
	for _, c := range []struct {
		channels int
		samples  []float64
	}{
		{1, tone[:frames]},
		{2, tone},
	} {
		data := demuxtest.MOVAudio(demuxtest.Audio{Entry: "ima4", Rate: demuxtest.ToneRate, Channels: c.channels, Samples: c.samples})
		f := open(t, data, "tone.mov")
		tr := f.Tracks()
		wantDur := time.Duration(frames) * time.Second / demuxtest.ToneRate
		if len(tr) != 1 || tr[0].Kind != demux.Audio || tr[0].Codec != demux.PCM || tr[0].CodecName != "ima4" || tr[0].Sample != lpcm.IMA4 || tr[0].SampleRate != demuxtest.ToneRate || tr[0].Channels != c.channels || tr[0].Duration != wantDur {
			t.Fatalf("%d channels: tracks %+v, want PCM ima4 lasting %v", c.channels, tr, wantDur)
		}
		got := packets(t, f)
		if len(got) != 3 {
			t.Fatalf("%d channels: %d packets, want 3", c.channels, len(got))
		}
		for i, p := range got {
			wantPTS := time.Duration(i*64) * time.Second / demuxtest.ToneRate
			wantPacketDur := 64 * time.Second / demuxtest.ToneRate
			if len(p.Data) != 34*c.channels || !p.Key || p.PTS != wantPTS || p.Duration != wantPacketDur {
				t.Errorf("%d channels: packet %d of %d bytes at %v lasting %v (key %v), want %d bytes at %v lasting %v", c.channels, i, len(p.Data), p.PTS, p.Duration, p.Key, 34*c.channels, wantPTS, wantPacketDur)
			}
		}
	}
}

// QuickTime's AC-3, E-AC-3 and AMR-NB sample entries name their codecs;
// the demuxer leaves decoding to media and Unsupported still names the
// sample entry.
func TestReadsQuickTimeCompressedSoundEntries(t *testing.T) {
	for _, c := range []struct {
		entry string
		codec demux.Codec
	}{
		{"ac-3", demux.AC3},
		{"ec-3", demux.EAC3},
		{"samr", demux.AMR},
	} {
		data := demuxtest.MOVAudio(demuxtest.Audio{Entry: c.entry, Coding: lpcm.S16BE, Rate: demuxtest.ToneRate, Channels: 1, Samples: demuxtest.Tone()[:16]})
		f := open(t, data, c.entry+".mov")
		tr := f.Tracks()
		if len(tr) != 1 || tr[0].Kind != demux.Audio || tr[0].Codec != c.codec || tr[0].CodecName != c.entry || tr[0].Sample.Valid() {
			t.Errorf("%s: tracks %+v, want %v sound codec", c.entry, tr, c.codec)
		}
		var unsupported *demux.UnsupportedCodecError
		if err := f.Unsupported(0); !errors.As(err, &unsupported) || !strings.Contains(unsupported.Codec, c.entry) {
			t.Errorf("%s: Unsupported is %v, want a name holding %s", c.entry, err, c.entry)
		}
	}
}

// QuickTime's MPEG-4 Part 2 and H.263 sample entries name their codecs;
// their esds carries MPEG-4 Part 2's VOL configuration.
func TestReadsQuickTimeMPEG4AndH263Video(t *testing.T) {
	// esds: ES_Descriptor tag 3, length 12; ES_ID, flags; DecoderConfig
	// tag 4, length 13, OTI 0x20 and buffer fields; DecoderSpecificInfo
	// tag 5, length len(vol).
	esds := func(oti byte, cfg []byte) []byte {
		es := []byte{0, 1, 0, 4, byte(15 + len(cfg)), oti, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 5, byte(len(cfg))}
		b := append([]byte{0, 0, 0, 0, 3, byte(len(es) + len(cfg))}, es...)
		return append(b, cfg...)
	}
	vol := []byte{0, 0, 1, 0x20, 0x11}
	data := demuxtest.MOV(demuxtest.Video{Codec: "mp4v", Width: 32, Height: 16, Frames: [][]byte{{0}}, Duration: 1, Timescale: 25, Extensions: qtBox("esds", esds(0x20, vol))})
	f := open(t, data, "mpeg4.mov")
	tr := f.Tracks()
	if len(tr) != 1 || tr[0].Codec != demux.MPEG4 || tr[0].CodecName != "mp4v" || !bytes.Equal(tr[0].Config, vol) {
		t.Errorf("mp4v: tracks %+v, want MPEG-4 Part 2 configured by %x", tr, vol)
	}
	for _, entry := range []string{"h263", "s263"} {
		data := demuxtest.MOV(demuxtest.Video{Codec: entry, Width: 32, Height: 16, Frames: [][]byte{{0}}, Duration: 1, Timescale: 25})
		tr := open(t, data, entry+".mov").Tracks()
		if len(tr) != 1 || tr[0].Codec != demux.H263 || tr[0].CodecName != entry {
			t.Errorf("%s: tracks %+v, want H.263", entry, tr)
		}
	}
}

// QuickTime's DV25, DVCPRO, DVCPRO50 and DVCPRO HD sample entries are
// DV, each sample a packet.
func TestReadsQuickTimeDV(t *testing.T) {
	for _, entry := range []string{"dvc ", "dvcp", "dvpn", "dvpp", "dv5n", "dv5p", "dvh2", "dvh3", "dvh5", "dvh6", "dvhp", "dvhq"} {
		frames := [][]byte{{1, 2, 3}, {4, 5, 6}}
		data := demuxtest.MOV(demuxtest.Video{Codec: entry, Width: 720, Height: 480, Frames: frames, Duration: 1, Timescale: 25})
		f := open(t, data, entry+".mov")
		tr := f.Tracks()
		if len(tr) != 1 || tr[0].Kind != demux.Video || tr[0].Codec != demux.DV || tr[0].CodecName != entry {
			t.Errorf("%s: tracks %+v, want DV", entry, tr)
		}
		if got := packets(t, f); len(got) != len(frames) || !bytes.Equal(got[1].Data, frames[1]) {
			t.Errorf("%s: packets %+v, want the frames", entry, got)
		}
	}
}

// QuickTime's Cinepak and Sorenson Video sample entries have no decoder
// and stay unknown, their failure naming the entry.
func TestUnsupportedQuickTimeVideoCodecsStayUnknown(t *testing.T) {
	for _, entry := range []string{"cvid", "SVQ1", "SVQ3"} {
		data := demuxtest.MOV(demuxtest.Video{Codec: entry, Width: 32, Height: 16, Frames: [][]byte{{0}}, Duration: 1, Timescale: 25})
		f := open(t, data, entry+".mov")
		tr := f.Tracks()
		if len(tr) != 1 || tr[0].Kind != demux.Video || tr[0].Codec != demux.Unknown || tr[0].CodecName != entry {
			t.Errorf("%s: tracks %+v, want an unknown video codec", entry, tr)
		}
		var unsupported *demux.UnsupportedCodecError
		if err := f.Unsupported(0); !errors.As(err, &unsupported) || unsupported.Codec != entry {
			t.Errorf("%s: Unsupported is %v, want %s", entry, err, entry)
		}
	}
}

// QuickTime's PNG, Animation and uncompressed video sample entries map
// to their codecs, with the sample entry's depth.
func TestReadsQuickTimePNGRLEAndUncompressedVideo(t *testing.T) {
	for _, c := range []struct {
		entry string
		codec demux.Codec
		depth int
	}{
		{"png ", demux.PNG, 0},
		{"rle ", demux.RLE, 32},
		{"raw ", demux.Raw, 24},
		{"raw ", demux.Raw, 32},
		{"2vuy", demux.Raw, 24},
		{"yuv2", demux.Raw, 24},
		{"v210", demux.Raw, 24},
	} {
		frames := [][]byte{{1, 2, 3}, {4, 5, 6}}
		data := demuxtest.MOV(demuxtest.Video{Codec: c.entry, Width: 32, Height: 16, Depth: c.depth, Frames: frames, Duration: 1, Timescale: 25})
		f := open(t, data, c.entry+".mov")
		tr := f.Tracks()
		if len(tr) != 1 || tr[0].Kind != demux.Video || tr[0].Codec != c.codec || tr[0].CodecName != c.entry || tr[0].Depth != c.depth || tr[0].Width != 32 || tr[0].Height != 16 {
			t.Errorf("%s depth %d: tracks %+v", c.entry, c.depth, tr)
		}
		got := packets(t, f)
		if len(got) != len(frames) {
			t.Fatalf("%s depth %d: %d packets, want %d", c.entry, c.depth, len(got), len(frames))
		}
		for i, p := range got {
			if !bytes.Equal(p.Data, frames[i]) || !p.Key {
				t.Errorf("%s depth %d: packet %d is %x, want %x", c.entry, c.depth, i, p.Data, frames[i])
			}
		}
	}
}

// Dolby Vision HEVC sample entries decode as their H.265 base layer.
func TestDolbyVisionHEVCPlaysItsBaseLayer(t *testing.T) {
	config := []byte{1, 2, 3}
	for _, entry := range []string{"dvh1", "dvhe"} {
		data := demuxtest.MOV(demuxtest.Video{Codec: entry, Width: 32, Height: 16, Frames: [][]byte{{0}}, Duration: 1, Timescale: 25, Extensions: qtBox("hvcC", config)})
		tr := open(t, data, entry+".mov").Tracks()
		if len(tr) != 1 || tr[0].Codec != demux.H265 || tr[0].CodecName != entry || !bytes.Equal(tr[0].Config, config) {
			t.Errorf("%s: tracks %+v, want H.265 configured by %x", entry, tr, config)
		}
	}
}

// pasp and clap give a video track's display aspect, nclc and nclx its
// colour, and the track header's matrix its rotation.
func TestQuickTimeAspectColorAndRotation(t *testing.T) {
	video := func(exts []byte, matrix [9]uint32) demux.Track {
		return open(t, demuxtest.MOV(demuxtest.Video{Codec: "apcn", Width: 64, Height: 32, Frames: [][]byte{{0}}, Duration: 1, Timescale: 25, Matrix: matrix, Extensions: exts}), "clip.mov").Tracks()[0]
	}
	plain := video(nil, [9]uint32{})
	if plain.Rotation != 0 || plain.AspectX != 0 || plain.AspectY != 0 || plain.ColorPrimaries != 0 || plain.FullRange {
		t.Errorf("plain track %+v names a rotation, aspect or colour", plain)
	}
	pasp := video(qtBox("pasp", qtU32(2, 1)), [9]uint32{})
	if pasp.AspectX != 4 || pasp.AspectY != 1 {
		t.Errorf("pasp 2:1 on 64x32 gives aspect %d:%d, want 4:1", pasp.AspectX, pasp.AspectY)
	}
	clap := video(qtBox("clap", qtU32(1920, 1, 1080, 1, 0, 1, 0, 1)), [9]uint32{})
	if clap.AspectX != 16 || clap.AspectY != 9 {
		t.Errorf("clap 1920x1080 gives aspect %d:%d, want 16:9", clap.AspectX, clap.AspectY)
	}
	both := video(append(qtBox("clap", qtU32(100, 1, 100, 1, 0, 1, 0, 1)), qtBox("pasp", qtU32(2, 1))...), [9]uint32{})
	if both.AspectX != 2 || both.AspectY != 1 {
		t.Errorf("clap 100x100 with pasp 2:1 gives aspect %d:%d, want 2:1", both.AspectX, both.AspectY)
	}
	nclx := append([]byte("nclx"), binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(nil, 9), 16), 9)...)
	nclx = append(nclx, 0x80)
	col := video(qtBox("colr", nclx), [9]uint32{})
	if col.ColorPrimaries != 9 || col.TransferCharacteristics != 16 || col.MatrixCoefficients != 9 || !col.FullRange {
		t.Errorf("nclx track colour %+v", col)
	}
	nclc := video(qtBox("colr", append([]byte("nclc"), binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(nil, 1), 1), 1)...)), [9]uint32{})
	if nclc.ColorPrimaries != 1 || nclc.FullRange {
		t.Errorf("nclc track colour %+v", nclc)
	}
	for deg, m := range map[int][9]uint32{
		0:   {0x10000, 0, 0, 0, 0x10000, 0, 0, 0, 0x40000000},
		90:  {0, 0x10000, 0, 0xffff0000, 0, 0, 0, 0, 0x40000000},
		180: {0xffff0000, 0, 0, 0, 0xffff0000, 0, 0, 0, 0x40000000},
		270: {0, 0xffff0000, 0, 0x10000, 0, 0, 0, 0, 0x40000000},
	} {
		if got := video(nil, m).Rotation; got != deg {
			t.Errorf("matrix %v gives rotation %d, want %d", m, got, deg)
		}
	}
}

// A short pasp, clap or colr box, or an edit list of an unknown
// version, leaves the file malformed.
func TestMalformedQuickTimeAspectColorAndEditListAreMalformed(t *testing.T) {
	for name, ext := range map[string][]byte{
		"pasp":       qtBox("pasp", qtU32(1)),
		"clap":       qtBox("clap", qtU32(1, 1, 1, 1)),
		"colr":       qtBox("colr", []byte("nclx\x00\x01")),
		"short colr": qtBox("colr", nil),
	} {
		data := demuxtest.MOV(demuxtest.Video{Codec: "apcn", Width: 32, Height: 16, Frames: [][]byte{{0}}, Duration: 1, Timescale: 25, Extensions: ext})
		if _, err := demux.Open(bytes.NewReader(data), int64(len(data)), name); !errors.Is(err, demux.ErrMalformed) {
			t.Errorf("%s: %v, want ErrMalformed", name, err)
		}
	}
	edit := demuxtest.MOV(demuxtest.Video{Codec: "apcn", Width: 32, Height: 16, Frames: [][]byte{{0}}, Duration: 1, Timescale: 25, Edits: []demuxtest.Edit{{Duration: 25, MediaTime: 0}}})
	at := bytes.Index(edit, []byte("elst"))
	if at < 0 {
		t.Fatal("the built MOV has no elst box")
	}
	edit[at+4] = 2
	if _, err := demux.Open(bytes.NewReader(edit), int64(len(edit)), "bad-edit.mov"); !errors.Is(err, demux.ErrMalformed) {
		t.Errorf("an elst version 2: %v, want ErrMalformed", err)
	}
}

// Timecode and chapter tracks are not the video track.
func TestTimecodeAndChapterTracksAreNotVideo(t *testing.T) {
	video := demuxtest.VideoTrack(demuxtest.Video{Codec: "apcn", Width: 32, Height: 16, Frames: [][]byte{{0}}, Duration: 1, Timescale: 25})
	tmcd := demuxtest.Track{Handler: "tmcd", Entry: qtBox("tmcd", nil), Timescale: 1, Durations: []uint32{1}, Packets: [][]byte{{0}}, Flags: 3}
	chapter := demuxtest.Track{Handler: "text", Entry: qtBox("text", nil), Timescale: 1, Durations: []uint32{1}, Packets: [][]byte{{0}}, Flags: 3}
	f := open(t, demuxtest.MOVTracks(tmcd, chapter, video), "clip.mov")
	tr := f.Tracks()
	if len(tr) != 3 || tr[0].Kind == demux.Video || tr[1].Kind == demux.Video || tr[2].Kind != demux.Video {
		t.Fatalf("tracks %+v, want timecode and chapter tracks not video", tr)
	}
	if vi := slices.IndexFunc(tr, func(t demux.Track) bool { return t.Kind == demux.Video }); vi != 2 || tr[vi].CodecName != "apcn" {
		t.Errorf("video track is %d %+v, want track 2 apcn", vi, tr[vi])
	}
}

// Disabled video and sound tracks are left out, so the enabled ones play.
func TestQuickTimePlaysEnabledTracks(t *testing.T) {
	disabledVideo := demuxtest.VideoTrack(demuxtest.Video{Codec: "apcx", Width: 32, Height: 16, Frames: [][]byte{{0}}, Duration: 1, Timescale: 25})
	disabledVideo.Flags = 2
	enabledVideo := demuxtest.VideoTrack(demuxtest.Video{Codec: "apcn", Width: 32, Height: 16, Frames: [][]byte{{0}}, Duration: 1, Timescale: 25})
	enabledVideo.Flags = 3
	disabledAudio := demuxtest.AudioTrack(demuxtest.Audio{Entry: "twos", Coding: lpcm.S16BE, Rate: demuxtest.ToneRate, Channels: 1, Samples: demuxtest.Tone()[:16]})
	disabledAudio.Flags = 2
	enabledAudio := demuxtest.AudioTrack(demuxtest.Audio{Entry: "sowt", Coding: lpcm.S16LE, Rate: demuxtest.ToneRate, Channels: 1, Samples: demuxtest.Tone()[:16]})
	enabledAudio.Flags = 3
	tr := open(t, demuxtest.MOVTracks(disabledVideo, enabledVideo, disabledAudio, enabledAudio), "clip.mov").Tracks()
	if len(tr) != 2 || tr[0].Kind != demux.Video || tr[0].CodecName != "apcn" || tr[1].Kind != demux.Audio || tr[1].CodecName != "sowt" {
		t.Errorf("tracks %+v, want the enabled apcn video and sowt sound", tr)
	}
}

// An edit list's empty and media-time entries offset and trim a track's
// start.
func TestQuickTimeEditListTrimsAndOffsetsStart(t *testing.T) {
	v := demuxtest.Video{Codec: "apcn", Width: 32, Height: 16, Frames: [][]byte{{0}, {1}, {2}}, Duration: 1000, Timescale: 1000}
	offset := v
	offset.Edits = []demuxtest.Edit{{Duration: 500_000, MediaTime: -1}, {Duration: 3_000_000, MediaTime: 0}}
	f := open(t, demuxtest.MOV(offset), "offset.mov")
	if tr := f.Tracks()[0]; tr.CodecDelay != 0 {
		t.Errorf("offset track delay %v, want 0", tr.CodecDelay)
	}
	got := packets(t, f)
	if len(got) != 3 || got[0].PTS != 500*time.Millisecond || got[1].PTS != 1500*time.Millisecond || got[2].PTS != 2500*time.Millisecond {
		t.Errorf("offset packets at %v, %v, %v, want 0.5s, 1.5s, 2.5s", got[0].PTS, got[1].PTS, got[2].PTS)
	}
	trim := v
	trim.Edits = []demuxtest.Edit{{Duration: 2_000_000, MediaTime: 1000}}
	f = open(t, demuxtest.MOV(trim), "trim.mov")
	if tr := f.Tracks()[0]; tr.CodecDelay != time.Second {
		t.Errorf("trim track delay %v, want 1s", tr.CodecDelay)
	}
	got = packets(t, f)
	if len(got) != 3 || got[0].PTS != -time.Second || got[1].PTS != 0 || got[2].PTS != time.Second {
		t.Errorf("trim packets at %v, %v, %v, want -1s, 0, 1s", got[0].PTS, got[1].PTS, got[2].PTS)
	}
}

// A multi-segment edit list drops media between segments and past the
// last edit's end, mapping each segment's media time onto the
// presentation timeline across the gaps.
func TestQuickTimeEditListMultiSegmentAndEndTrim(t *testing.T) {
	v := demuxtest.Video{Codec: "apcn", Width: 32, Height: 16, Frames: [][]byte{{0}, {1}, {2}, {3}, {4}, {5}}, Duration: 1000, Timescale: 1000}
	v.Edits = []demuxtest.Edit{
		{Duration: 1_000_000, MediaTime: 0},    // 0..1s at 0s
		{Duration: 1_000_000, MediaTime: -1},   // 1s..2s empty
		{Duration: 2_000_000, MediaTime: 2000}, // 2s..4s at 2s..3s
		{Duration: 1_000_000, MediaTime: -1},   // trailing 1s empty
	}
	f := open(t, demuxtest.MOV(v), "segments.mov")
	if tr := f.Tracks()[0]; tr.Duration != 5*time.Second {
		t.Errorf("duration %v, want 5s", tr.Duration)
	}
	got := packets(t, f)
	if len(got) != 3 {
		t.Fatalf("%d packets, want 3 (media 0, 2 and 3)", len(got))
	}
	for i, want := range []struct {
		data []byte
		pts  time.Duration
	}{{[]byte{0}, 0}, {[]byte{2}, 2 * time.Second}, {[]byte{3}, 3 * time.Second}} {
		if !bytes.Equal(got[i].Data, want.data) || got[i].PTS != want.pts {
			t.Errorf("packet %d is %v at %v, want %v at %v", i, got[i].Data, got[i].PTS, want.data, want.pts)
		}
	}
}

// An edit list of only empty edits presents no media.
func TestQuickTimeEditListAllEmptyDropsSamples(t *testing.T) {
	v := demuxtest.Video{Codec: "apcn", Width: 32, Height: 16, Frames: [][]byte{{0}, {1}}, Duration: 1000, Timescale: 1000}
	v.Edits = []demuxtest.Edit{{Duration: 1_000_000, MediaTime: -1}, {Duration: 1_000_000, MediaTime: -1}}
	f := open(t, demuxtest.MOV(v), "empty.mov")
	if got := packets(t, f); len(got) != 0 {
		t.Errorf("%d packets, want none", len(got))
	}
}

// An edit list entry with a negative media time other than -1, a
// truncated table or an entry count past the box is malformed.
func TestMalformedEditListEntriesAreMalformed(t *testing.T) {
	v := demuxtest.Video{Codec: "apcn", Width: 32, Height: 16, Frames: [][]byte{{0}}, Duration: 1000, Timescale: 1000}
	for name, edits := range map[string][]demuxtest.Edit{
		"media time -2":  {{Duration: 1_000_000, MediaTime: -2}},
		"media time min": {{Duration: 1_000_000, MediaTime: -1 << 31}},
	} {
		data := demuxtest.MOV(func() demuxtest.Video { x := v; x.Edits = edits; return x }())
		if _, err := demux.Open(bytes.NewReader(data), int64(len(data)), name); !errors.Is(err, demux.ErrMalformed) {
			t.Errorf("%s: %v, want ErrMalformed", name, err)
		}
	}
	data := demuxtest.MOV(func() demuxtest.Video {
		x := v
		x.Edits = []demuxtest.Edit{{Duration: 1_000_000, MediaTime: 0}, {Duration: 1_000_000, MediaTime: 1000}}
		return x
	}())
	at := bytes.Index(data, []byte("elst"))
	if at < 0 {
		t.Fatal("the built MOV has no elst box")
	}
	// The entry count follows the version and flags.
	truncated := bytes.Clone(data)
	binary.BigEndian.PutUint32(truncated[at+8:], 3)
	if _, err := demux.Open(bytes.NewReader(truncated), int64(len(truncated)), "edit count"); !errors.Is(err, demux.ErrMalformed) {
		t.Errorf("an elst claiming 3 entries in 2: %v, want ErrMalformed", err)
	}
}

// A sound sample entry of an unknown layout version or shorter than
// its version's fixed fields is malformed.
func TestMalformedSoundSampleEntriesAreMalformed(t *testing.T) {
	entry := func(version uint16, size int) []byte {
		payload := make([]byte, size)
		if size >= 10 {
			binary.BigEndian.PutUint16(payload[8:], version)
		}
		if size >= 20 {
			binary.BigEndian.PutUint16(payload[16:], 1)  // channels
			binary.BigEndian.PutUint16(payload[18:], 16) // bits
		}
		if size >= 28 {
			binary.BigEndian.PutUint32(payload[24:], 8000<<16)
		}
		b := binary.BigEndian.AppendUint32(nil, uint32(8+len(payload)))
		b = append(b, "sowt"...)
		return append(b, payload...)
	}
	for name, e := range map[string][]byte{
		"version 3":  entry(3, 28),
		"short v1":   entry(1, 28),
		"short v2":   entry(2, 28),
		"short base": entry(0, 20),
	} {
		data := demuxtest.MOVTracks(demuxtest.Track{
			Handler: "soun", Entry: e, Timescale: 8000,
			Durations: []uint32{1}, Packets: [][]byte{{0, 0}},
		})
		if _, err := demux.Open(bytes.NewReader(data), int64(len(data)), name); !errors.Is(err, demux.ErrMalformed) {
			t.Errorf("%s: %v, want ErrMalformed", name, err)
		}
	}
}
