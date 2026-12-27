package demux

import (
	"errors"
	"hash/crc32"
	"io"
	"os"
	"testing"
	"time"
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
	{"FLV of screen video and Speex", "i.flv", false, []string{"-c:v", "flashsv", "-g", "12", "-c:a", "libspeex", "-ar", "16000"}, [2]Codec{}, [2]string{"Flash Screen Video", "Speex"}},
	{"ASF of WMV 8 and WMA 2", "a.wmv", false, []string{"-c:v", "wmv2", "-g", "12", "-c:a", "wmav2"}, [2]Codec{}, [2]string{"Windows Media Video 8", "Windows Media Audio 2"}},
	{"ASF of WMV 7 and WMA 1", "b.wmv", false, []string{"-c:v", "wmv1", "-g", "12", "-c:a", "wmav1"}, [2]Codec{}, [2]string{"Windows Media Video 7", "Windows Media Audio 1"}},
	{"ASF through a pipe", "c.wmv", true, []string{"-c:v", "wmv2", "-g", "12", "-c:a", "wmav2", "-f", "asf"}, [2]Codec{}, [2]string{"Windows Media Video 8", "Windows Media Audio 2"}},
	{"ASF of MPEG-4 version 3 and MP2", "d.asf", false, []string{"-c:v", "msmpeg4", "-g", "12", "-c:a", "mp2"}, [2]Codec{Unknown, MP2}, [2]string{"MPEG-4 version 3", "WAVE format 0x0050"}},
	{"ASF of MPEG-4 and MP3", "e.asf", false, []string{"-c:v", "mpeg4", "-g", "12", "-c:a", "libmp3lame"}, [2]Codec{MPEG4, MP3}, [2]string{"M4S2", "WAVE format 0x0055"}},
	{"ASF of Motion JPEG and PCM", "f.asf", false, []string{"-c:v", "mjpeg", "-c:a", "pcm_s16le"}, [2]Codec{MJPEG, PCM}, [2]string{"MJPG", "WAVE format 0x0001"}},
	{"ASF of AC-3", "g.asf", false, []string{"-c:v", "wmv1", "-g", "12", "-c:a", "ac3"}, [2]Codec{Unknown, AC3}, [2]string{"Windows Media Video 7", "WAVE format 0x2000"}},
	{"ASF of AAC", "h.asf", false, []string{"-c:v", "wmv1", "-g", "12", "-c:a", "aac"}, [2]Codec{Unknown, AAC}, [2]string{"Windows Media Video 7", "WAVE format 0x00ff"}},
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

// H.264 in ASF has start codes: its track is the one of an MP4 file, and
// its packets the same slices with their lengths.
func TestH264InASFMatchesMP4(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	args := []string{"-c:v", "libx264", "-bf", "2", "-g", "12", "-an"}
	asf := openFLVASFFile(t, ffmpegFile(t, dir, "a.asf", false, args...))
	mp4, err := OpenFile(ffmpegFile(t, dir, "a.mp4", false, args...))
	if err != nil {
		t.Fatal(err)
	}
	defer mp4.Close()
	got, want := asf.Tracks()[0], mp4.Tracks()[0]
	if got.Codec != H264 || got.Width != want.Width || got.Height != want.Height || string(got.Config) != string(want.Config) {
		t.Errorf("track %+v, in MP4 %+v", got, want)
	}
	for i := 0; ; i++ {
		a, errA := asf.ReadPacket()
		m, errM := mp4.ReadPacket()
		if errors.Is(errA, io.EOF) && errors.Is(errM, io.EOF) {
			break
		}
		if errA != nil || errM != nil {
			t.Fatalf("packet %d: %v and %v", i, errA, errM)
		}
		if a.Key != m.Key || len(a.Data) < len(m.Data) || string(a.Data[len(a.Data)-len(m.Data):]) != string(m.Data) {
			t.Errorf("packet %d of %d bytes, in MP4 %d", i, len(a.Data), len(m.Data))
		}
	}
}
