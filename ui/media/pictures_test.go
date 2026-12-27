package media

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"image"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/yuv"
)

// pictureClips are files of pictures at 25 fps under a tone, in each codec a
// pictureDecoder decodes, md5 the hash of the frames ffmpeg
// decodes them to, empty for the MPEG and H.263 codecs, whose standards leave
// the rounding of the transform to the decoder:
//
//	ffmpeg -i clip -map 0:v -pix_fmt yuv420p -f rawvideo - | md5sum
//
// All but the VC-1 one are made of
//
//	ffmpeg -f lavfi -i testsrc2=size=186x138:rate=25:duration=1.2 -f lavfi -i sine=frequency=440:duration=1.2
//
// and the arguments beside each.
var pictureClips = []struct {
	name   string
	codec  demux.Codec
	frames int
	md5    string
	// start is when the first picture presents, after the sound's in the
	// containers that keep its encoder's priming.
	start time.Duration
}{
	// -c:v mpeg1video -q:v 24 -bf 2 -g 15 -c:a mp2 -b:a 48k -ac 1
	{"mpeg1-mp2.mkv", demux.MPEG2, 30, "", 0},
	// -c:v mpeg2video -q:v 24 -bf 2 -g 15 -c:a mp2 -b:a 48k -ac 1
	{"mpeg2-mp2.avi", demux.MPEG2, 30, "", 0},
	{"mpeg2-mp2.mkv", demux.MPEG2, 30, "", 0},
	{"mpeg2-mp2.mp4", demux.MPEG2, 30, "", 0},
	{"mpeg2-mp2.ts", demux.MPEG2, 30, "", 10911 * time.Microsecond},
	// -c:v mpeg2video -q:v 24 -bf 2 -g 15 -c:a ac3 -b:a 64k -ac 1
	{"mpeg2-ac3.vob", demux.MPEG2, 30, "", 5800 * time.Microsecond},
	// -c:v mpeg4 -vtag DIVX -q:v 24 -bf 2 -g 15 -c:a libmp3lame -b:a 32k -ac 1
	{"mpeg4-mp3.avi", demux.MPEG4, 30, "", 0},
	{"mpeg4-mp3.mkv", demux.MPEG4, 30, "", 0},
	// -c:v msmpeg4 -vtag DIV3 -q:v 24 -g 15 -c:a wmav1 -b:a 32k -ac 1
	// -bsf:a setts=ts=TS+2048
	{"div3-wma1.avi", demux.MSMPEG4, 30, "e91d36167867eeb33f79afc08e65c36e", 0},
	// -c:v msmpeg4v2 -q:v 24 -g 15 -c:a wmav2 -b:a 32k -ac 1
	{"mp42-wma2.mkv", demux.MSMPEG4, 30, "95ffb7e424be306571281d403a17f0e5", 0},
	// -c:v wmv1 -q:v 24 -g 15 -c:a wmav1 -b:a 32k -ac 1
	{"wmv1-wma1.wmv", demux.MSMPEG4, 30, "5cc3a6754942a4fc1fbaa69e10d8d615", 46 * time.Millisecond},
	// -c:v wmv2 -q:v 24 -g 15 -c:a wmav2 -b:a 32k -ac 1
	{"wmv2-wma2.wmv", demux.MSMPEG4, 30, "261f3f9fe2b16769b00afa9c3da17096", 46 * time.Millisecond},
	// -c:v flv -q:v 24 -g 15 -c:a libmp3lame -ar 44100 -b:a 32k -ac 1
	{"spark-mp3.flv", demux.H263, 30, "", 25 * time.Millisecond},
	// -c:v libtheora -q:v 3 -g 15 -c:a libvorbis -q:a 0 -ac 1
	{"theora-vorbis.ogv", demux.Theora, 30, "93c3479188a6872a28dc13e8c5276e8d", 0},
	// theora-vorbis.ogv, -c copy -avoid_negative_ts disabled
	{"theora-vorbis.mkv", demux.Theora, 30, "93c3479188a6872a28dc13e8c5276e8d", 0},
	// lib/media/vc1/testdata/advanced.vc1 at 25 fps, -c:v copy -c:a libmp3lame
	// -b:a 32k -ac 1 with 0.48 s of the tone at 44100 Hz
	{"vc1-mp3.mkv", demux.VC1, 12, "43ac800f6c039972711fbaf63d81b8e8", 0},
	{"vc1-mp3.wmv", demux.VC1, 12, "43ac800f6c039972711fbaf63d81b8e8", 25 * time.Millisecond},
	// vc1-mp3.mkv, -c:v copy -bsf:v setts=pts=N*40:dts=N*40 -c:a pcm_s16le with
	// the tone at 8000 Hz
	{"vc1-pcm.avi", demux.VC1, 12, "43ac800f6c039972711fbaf63d81b8e8", 0},
	// -c:v libvpx -b:v 120k -auto-alt-ref 1 -lag-in-frames 12 -g 15 -c:a libvorbis -q:a 0 -ac 1
	{"vp8-vorbis.webm", demux.VP8, 30, "86195778cd5c02f4264fba1e37c0e2e6", 0},
	// A stream made up as lib/media/vp6's tests make theirs, of 192x144
	// cropped to 186x138: in AVI the last row first, with the tone in PCM,
	// and in Flash Video, -c:v copy -c:a nellymoser -ar 22050 -ac 1
	{"vp62-pcm.avi", demux.VP6, 30, "70b9a70113ecc5ea50ff7ee93e0cf289", 0},
	{"vp6f-nellymoser.flv", demux.VP6, 30, "948551decb9a27ee4331e14ca0d30fdb", 6 * time.Millisecond},
}

func openPictures(t *testing.T, name string) (*demux.File, demux.Track, pictureDecoder) {
	t.Helper()
	f, err := demux.OpenFile(fixture(t, name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	})
	vi := slices.IndexFunc(f.Tracks(), func(t demux.Track) bool { return t.Kind == demux.Video })
	if vi < 0 {
		t.Fatalf("%s has no video", name)
	}
	if err := f.Select(vi); err != nil {
		t.Fatal(err)
	}
	track := f.Tracks()[vi]
	codec, ok := pictureCodecOf(track.Codec)
	if !ok {
		t.Fatalf("no decoder for %v", track.Codec)
	}
	dec, err := codec.open(track)
	if err != nil {
		t.Fatal(err)
	}
	return f, track, dec
}

func TestPicturesDecodeAsFFmpegDecodesThem(t *testing.T) {
	for _, c := range pictureClips {
		t.Run(c.name, func(t *testing.T) {
			f, track, dec := openPictures(t, c.name)
			if track.Codec != c.codec {
				t.Fatalf("the video is %v, want %v", track.Codec, c.codec)
			}
			hash := md5.New()
			frames := 0
			count := func(pics []*yuv.Picture) {
				for _, p := range pics {
					if want := c.start + time.Duration(frames)*40*time.Millisecond; !within(p.PTS, want, time.Millisecond) {
						t.Errorf("picture %d at %v, want %v", frames, p.PTS, want)
					}
					frames++
					for y := range p.Height {
						hash.Write(p.Y[y*p.StrideY : y*p.StrideY+p.Width])
					}
					cw, ch := (p.Width+1<<p.ChromaX-1)>>p.ChromaX, (p.Height+1<<p.ChromaY-1)>>p.ChromaY
					for _, plane := range [][]byte{p.Cb, p.Cr} {
						for y := range ch {
							hash.Write(plane[y*p.StrideC : y*p.StrideC+cw])
						}
					}
				}
			}
			for {
				p, err := f.ReadPacket()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				pics, err := dec.Decode(p.Data, p.PTS)
				if err != nil {
					t.Fatalf("the packet at %v: %v", p.PTS, err)
				}
				count(pics)
			}
			count(dec.Flush())
			if got := hex.EncodeToString(hash.Sum(nil)); frames != c.frames || c.md5 != "" && got != c.md5 {
				t.Errorf("%d pictures hashing to %s, want %d to %s", frames, got, c.frames, c.md5)
			}
		})
	}
}

func TestADecodedClipPlaysSeeksAndEndsWithItsSound(t *testing.T) {
	for _, c := range pictureClips {
		t.Run(c.name, func(t *testing.T) {
			src := openFixture(t, c.name)
			if _, ok := decoding(src).(TextureSource); ok {
				t.Fatal("the video decodes on the GPU")
			}
			if a, ok := decoding(src).(Audible); !ok || !slices.ContainsFunc(readPCM(t, a, 0), func(v int16) bool { return v > 1000 }) {
				t.Errorf("the clip is silent, its sound failing with %v", src.Info().SoundError)
			}
			info := src.Info()
			dst := image.NewRGBA(image.Rect(0, 0, info.Width, info.Height))
			frames := framesOf(t, src)
			play := func(from time.Duration) int {
				n := 0
				for last := from - 1; ; n++ {
					pts, err := frames.ReadFrame(dst)
					if errors.Is(err, io.EOF) {
						return n
					}
					if err != nil {
						t.Fatal(err)
					}
					if pts <= last {
						t.Fatalf("a frame at %v after one at %v", pts, last)
					}
					last = pts
				}
			}
			if n := play(0); n != c.frames {
				t.Errorf("%d frames play, want %d", n, c.frames)
			}
			target := 1100 * time.Millisecond
			if err := decoding(src).(Seeker).Seek(target); err != nil {
				t.Fatal(err)
			}
			pts, err := frames.ReadFrame(dst)
			if err != nil || pts == 0 || pts > target {
				t.Errorf("seeking to %v lands at %v: %v, want a keyframe past the first", target, pts, err)
			}
			play(pts)
		})
	}
}

func TestADamagedPacketIsAnErrorAndNoPanic(t *testing.T) {
	for _, c := range pictureClips {
		t.Run(c.name, func(t *testing.T) {
			f, _, dec := openPictures(t, c.name)
			p, err := f.ReadPacket()
			if err != nil {
				t.Fatal(err)
			}
			for _, damaged := range [][]byte{p.Data[:1], make([]byte, 64)} {
				dec.Reset()
				if pics, err := dec.Decode(damaged, 0); err == nil {
					t.Errorf("a packet of %d damaged bytes decodes to %d pictures", len(damaged), len(pics))
				}
			}
			for cut := range len(p.Data) {
				if cut%97 == 0 {
					dec.Reset()
					_, _ = dec.Decode(p.Data[:cut], 0)
				}
			}
		})
	}
}

func TestAnUnnamedMatrixIsBT709InHighDefinitionMPEG2Alone(t *testing.T) {
	for _, c := range []struct {
		codec         demux.Codec
		width, height int
		named, want   uint16
	}{
		{demux.MPEG2, 720, 576, 0, 0},
		{demux.MPEG2, 1280, 720, 0, matrixBT709},
		{demux.MPEG2, 1920, 1080, matrixUnspecified, matrixBT709},
		{demux.MPEG2, 1920, 1080, 6, 6},
		{demux.VP8, 1920, 1080, 0, 0},
	} {
		codec, ok := pictureCodecOf(c.codec)
		if !ok {
			t.Fatalf("no decoder for %v", c.codec)
		}
		if got := codec.matrixOf(demux.Track{Width: c.width, Height: c.height, MatrixCoefficients: c.named}); got != c.want {
			t.Errorf("%v at %dx%d naming matrix %d converts by %d, want %d", c.codec, c.width, c.height, c.named, got, c.want)
		}
	}
}
