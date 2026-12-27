package demux

import (
	"bytes"
	"errors"
	"hash/crc32"
	"io"
	"os"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/internal/nal"
)

var flvASFCases = []struct {
	name, file string
	pipe       bool
	args       []string
	// codecs are the video's and the sound's, names where a decoder
	// reads neither.
	codecs [2]Codec
	names  [2]string
}{
	{"FLV of Spark and MP3", "a.flv", false, []string{"-c:v", "flv", "-g", "12", "-c:a", "libmp3lame", "-ar", "22050"}, [2]Codec{H263, MP3}, [2]string{"FLV1", ".mp3"}},
	{"FLV of H.264 with B-frames and AAC", "b.flv", false, []string{"-c:v", "libx264", "-bf", "2", "-g", "12", "-c:a", "aac"}, [2]Codec{H264, AAC}, [2]string{"avc1", "mp4a"}},
	{"FLV with a keyframe index", "c.flv", false, []string{"-c:v", "libx264", "-bf", "2", "-g", "12", "-c:a", "aac", "-flvflags", "add_keyframe_index"}, [2]Codec{H264, AAC}, [2]string{"avc1", "mp4a"}},
	{"FLV through a pipe", "d.flv", true, []string{"-c:v", "libx264", "-bf", "2", "-g", "12", "-c:a", "aac", "-f", "flv"}, [2]Codec{H264, AAC}, [2]string{"avc1", "mp4a"}},
	{"FLV of HEVC and MP3", "e.flv", false, []string{"-c:v", "libx265", "-x265-params", "log-level=none:keyint=12", "-c:a", "libmp3lame"}, [2]Codec{H265, MP3}, [2]string{"hvc1", ".mp3"}},
	{"FLV of VP9 and FLAC", "f.flv", false, []string{"-c:v", "libvpx-vp9", "-deadline", "realtime", "-cpu-used", "8", "-g", "12", "-c:a", "flac"}, [2]Codec{VP9, FLAC}, [2]string{"vp09", "fLaC"}},
	{"FLV of AV1 and AC-3", "g.flv", false, []string{"-c:v", "libsvtav1", "-preset", "10", "-g", "12", "-c:a", "ac3"}, [2]Codec{AV1, AC3}, [2]string{"av01", "ac-3"}},
	{"FLV of PCM", "h.flv", false, []string{"-c:v", "flv", "-g", "12", "-c:a", "pcm_s16le"}, [2]Codec{H263, PCM}, [2]string{"FLV1", "PCM"}},
	{"FLV of screen video and Speex", "i.flv", false, []string{"-c:v", "flashsv", "-g", "12", "-c:a", "libspeex", "-ar", "16000"}, [2]Codec{ScreenVideo, Speex}, [2]string{"Flash Screen Video", "Speex"}},
	{"ASF of WMV 8 and WMA 2", "a.wmv", false, []string{"-c:v", "wmv2", "-g", "12", "-c:a", "wmav2"}, [2]Codec{MSMPEG4, WMA2}, [2]string{"WMV2", "Windows Media Audio 2"}},
	{"ASF of WMV 7 and WMA 1", "b.wmv", false, []string{"-c:v", "wmv1", "-g", "12", "-c:a", "wmav1"}, [2]Codec{MSMPEG4, WMA1}, [2]string{"WMV1", "Windows Media Audio 1"}},
	{"ASF through a pipe", "c.wmv", true, []string{"-c:v", "wmv2", "-g", "12", "-c:a", "wmav2", "-f", "asf"}, [2]Codec{MSMPEG4, WMA2}, [2]string{"WMV2", "Windows Media Audio 2"}},
	{"ASF of MPEG-4 version 3 and MP2", "d.asf", false, []string{"-c:v", "msmpeg4", "-g", "12", "-c:a", "mp2"}, [2]Codec{MSMPEG4, MP2}, [2]string{"MP43", "WAVE format 0x0050"}},
	{"ASF of MPEG-4 and MP3", "e.asf", false, []string{"-c:v", "mpeg4", "-g", "12", "-c:a", "libmp3lame"}, [2]Codec{MPEG4, MP3}, [2]string{"M4S2", "WAVE format 0x0055"}},
	{"ASF of Motion JPEG and PCM", "f.asf", false, []string{"-c:v", "mjpeg", "-c:a", "pcm_s16le"}, [2]Codec{MJPEG, PCM}, [2]string{"MJPG", "WAVE format 0x0001"}},
	{"ASF of AC-3", "g.asf", false, []string{"-c:v", "wmv1", "-g", "12", "-c:a", "ac3"}, [2]Codec{MSMPEG4, AC3}, [2]string{"WMV1", "WAVE format 0x2000"}},
	{"ASF of AAC", "h.asf", false, []string{"-c:v", "wmv1", "-g", "12", "-c:a", "aac"}, [2]Codec{MSMPEG4, AAC}, [2]string{"WMV1", "WAVE format 0x00ff"}},
}

func openFLVASFFile(t *testing.T, path string) *File {
	t.Helper()
	fd, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := fd.Close(); err != nil {
			t.Error(err)
		}
	})
	st, err := fd.Stat()
	if err != nil {
		t.Fatal(err)
	}
	f, err := Open(fd, st.Size(), path)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestFLVAndASFPacketsMatchFFprobe(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	for _, c := range flvASFCases {
		t.Run(c.name, func(t *testing.T) {
			path := ffmpegFile(t, dir, c.file, c.pipe, c.args...)
			want := ffprobePackets(t, path)
			f := openFLVASFFile(t, path)
			tr := f.Tracks()
			if len(tr) != 2 {
				t.Fatalf("tracks %+v", tr)
			}
			for _, track := range tr {
				kind := 0
				if track.Kind == Audio {
					kind = 1
				}
				if track.Codec != c.codecs[kind] || track.CodecName != c.names[kind] {
					t.Errorf("track %+v, want %v named %q", track, c.codecs[kind], c.names[kind])
				}
				if kind == 0 && (track.Width != 160 || track.Height != 120) || kind == 1 && (track.SampleRate == 0 || track.Channels != 1) {
					t.Errorf("track %+v", track)
				}
			}
			if d := f.Duration(); d < 1900*time.Millisecond || d > 2200*time.Millisecond {
				t.Errorf("the file lasts %v", d)
			}
			got := map[int][]probed{}
			for {
				p, err := f.ReadPacket()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				got[p.Track] = append(got[p.Track], probed{pts: p.PTS, size: len(p.Data), key: p.Key, crc: crc32.ChecksumIEEE(p.Data)})
			}
			for s := range tr {
				if len(got[s]) != len(want[s]) {
					t.Fatalf("track %d: %d packets, ffprobe %d", s, len(got[s]), len(want[s]))
				}
				for i, g := range got[s] {
					w := want[s][i]
					if d := g.pts - w.pts; d.Abs() > time.Millisecond || g.size != w.size || g.crc != w.crc || g.key != w.key {
						t.Errorf("track %d packet %d: %+v, ffprobe %+v", s, i, g, w)
					}
				}
			}
			checkTrackSeeks(t, f, got)
		})
	}
}

// checkTrackSeeks seeks all over f, whose packets are all: each lands on
// the video's last keyframe at or before the time, else its first, with the
// sound from that time less its pre-roll on.
func checkTrackSeeks(t *testing.T, f *File, all map[int][]probed) {
	t.Helper()
	video, sound := 0, 1
	if f.Tracks()[0].Kind == Audio {
		video, sound = 1, 0
	}
	for _, at := range []time.Duration{1300 * time.Millisecond, 480 * time.Millisecond, 0, 1960 * time.Millisecond, time.Hour, 479 * time.Millisecond, -time.Second} {
		var key probed
		for _, p := range all[video] {
			if p.key && (key.size == 0 || p.pts <= at) {
				key = p
			}
		}
		var first probed
		for _, p := range all[sound] {
			if p.pts >= key.pts-f.Tracks()[sound].SeekPreRoll {
				first = p
				break
			}
		}
		if err := f.Seek(at); err != nil {
			t.Fatal(err)
		}
		landed := map[int]probed{}
		for len(landed) < 2 {
			p, err := f.ReadPacket()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("after a seek to %v: %v", at, err)
			}
			if _, ok := landed[p.Track]; !ok {
				landed[p.Track] = probed{pts: p.PTS, size: len(p.Data), key: p.Key, crc: crc32.ChecksumIEEE(p.Data)}
			}
		}
		if landed[video] != key || landed[sound] != first {
			t.Errorf("a seek to %v: video at %+v and sound at %+v, want %+v and %+v", at, landed[video], landed[sound], key, first)
		}
	}
}

// slicesOf are the slices of an H.264 packet: a file with start codes
// repeats the parameter sets, and x264 notes its settings, which differ, in
// an SEI message.
func slicesOf(packet []byte) (out []byte) {
	s := vfwTrack{lengthSize: 4}
	s.units(packet, func(unit []byte) {
		if nal.H264Type(unit) <= nal.H264NALIDR {
			out = append(out, unit...)
		}
	})
	return out
}

// H.264 in ASF and AVI has start codes: its track is the one of an MP4
// file, and its packets the same slices with their lengths, at the same
// times.
func TestH264InASFAndAVIMatchesMP4(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	for _, c := range []struct {
		name string
		args []string
	}{
		{"B-frames", []string{"-bf", "2", "-g", "12"}},
		{"no B-frames", []string{"-bf", "0", "-g", "12"}},
		{"a pyramid", []string{"-bf", "3", "-g", "25", "-x264-params", "b-pyramid=normal"}},
		{"open GOPs", []string{"-bf", "3", "-g", "12", "-x264-params", "open-gop=1:b-pyramid=normal"}},
		{"one GOP", []string{"-bf", "2", "-g", "1000", "-x264-params", "ref=8"}},
		{"interlaced", []string{"-bf", "2", "-g", "12", "-flags", "+ildct+ilme", "-x264-params", "tff=1"}},
	} {
		args := append([]string{"-c:v", "libx264", "-an"}, c.args...)
		for _, ext := range []string{".asf", ".avi"} {
			t.Run(c.name+ext, func(t *testing.T) {
				got := openFLVASFFile(t, ffmpegFile(t, dir, "a"+ext, false, args...))
				want, err := OpenFile(ffmpegFile(t, dir, "a.mp4", false, args...))
				if err != nil {
					t.Fatal(err)
				}
				defer want.Close()
				a, b := got.Tracks()[0], want.Tracks()[0]
				if a.Codec != H264 || a.Width != b.Width || a.Height != b.Height || string(a.Config) != string(b.Config) {
					t.Errorf("track %+v, in MP4 %+v", a, b)
				}
				compare := func(what string) {
					t.Helper()
					for i := 0; ; i++ {
						g, errG := got.ReadPacket()
						w, errW := want.ReadPacket()
						if errors.Is(errG, io.EOF) && errors.Is(errW, io.EOF) {
							return
						}
						if errG != nil || errW != nil {
							t.Fatalf("%s: packet %d: %v and %v", what, i, errG, errW)
						}
						if d := g.PTS - w.PTS; ext == ".avi" && d.Abs() > time.Millisecond || g.Key != w.Key || !bytes.Equal(slicesOf(g.Data), slicesOf(w.Data)) {
							t.Errorf("%s: packet %d of %d bytes at %v, key %v; in MP4 %d at %v, %v", what, i, len(g.Data), g.PTS, g.Key, len(w.Data), w.PTS, w.Key)
						}
					}
				}
				compare("from the start")
				for _, at := range []time.Duration{0, 450 * time.Millisecond, 1130 * time.Millisecond, 1900 * time.Millisecond} {
					if err := errors.Join(got.Seek(at), want.Seek(at)); err != nil {
						t.Fatal(err)
					}
					if ext == ".avi" {
						compare("after a seek to " + at.String())
					}
				}
			})
		}
	}
}
