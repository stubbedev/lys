package media

import (
	"errors"
	"image"
	"io"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/pulse/native"
)

// flashClips are the fixtures' second of red and green under the mono tone,
// in the codecs of Flash:
//
//	ffmpeg … -c:v flashsv -g 10 -c:a nellymoser screen-nellymoser.flv
//	ffmpeg … -c:v flashsv2 -g 10 -c:a libspeex screen2-speex.flv
var flashClips = []struct {
	name string
	rate int
	// slack is as fixtures' onsetSlack is: Flash Video states no delay of
	// the encoder's, and a frame of Nellymoser is 12 ms.
	slack time.Duration
}{
	{"screen-nellymoser.flv", 22050, 12 * time.Millisecond},
	{"screen2-speex.flv", 16000, 12 * time.Millisecond},
}

func TestFlashClipsPlayInTime(t *testing.T) {
	for _, c := range flashClips {
		t.Run(c.name, func(t *testing.T) {
			src := openFixture(t, c.name)
			info := src.Info()
			if info.Width != 192 || info.Height != 144 || info.SoundError != nil {
				t.Fatalf("info %+v", info)
			}
			a, ok := decoding(src).(Audible)
			if !ok {
				t.Fatal("the clip is silent")
			}
			if f := a.AudioFormat(); f.Rate != c.rate || len(f.Layout) != 1 || f.Layout[0] != native.ChannelMono {
				t.Errorf("audio format %+v, want %d Hz mono", f, c.rate)
			}
			frames, dst := framesOf(t, src), image.NewRGBA(image.Rect(0, 0, info.Width, info.Height))
			// play checks the colours from the next frame on, and tells the
			// first frame's time and when it turns green.
			play := func() (first, green time.Duration, n int) {
				first, green = -1, -1
				for ; ; n++ {
					pts, err := frames.ReadFrame(dst)
					if errors.Is(err, io.EOF) {
						return first, green, n
					}
					if err != nil {
						t.Fatal(err)
					}
					if first < 0 {
						first = pts
					}
					p := dst.RGBAAt(96, 72)
					switch {
					case p.G > 100 && p.R < 20:
						if green < 0 {
							green = pts
						}
					case p.R < 200 || p.G > 20 || green >= 0:
						t.Fatalf("the frame at %v is %v", pts, p)
					}
				}
			}
			_, green, n := play()
			if n != 25 || !within(green, fixtureOnset, 45*time.Millisecond) {
				t.Errorf("%d frames, green from %v", n, green)
			}
			if got := onset(readPCM(t, a, 0), a.AudioFormat()); !within(got, fixtureOnset, c.slack) {
				t.Errorf("the tone sounds at %v", got)
			}
			if got := onset(readPCM(t, a, 750*time.Millisecond), a.AudioFormat()); got < 0 || got > 5*time.Millisecond {
				t.Errorf("from 750 ms the tone sounds %v in, want at once", got)
			}
			for _, target := range []time.Duration{900 * time.Millisecond, 450 * time.Millisecond, 0} {
				if err := decoding(src).(Seeker).Seek(target); err != nil {
					t.Fatal(err)
				}
				if first, _, _ := play(); first > max(target, 10*time.Millisecond) || first < target-410*time.Millisecond {
					t.Errorf("seeking to %v lands at %v, want the keyframe before", target, first)
				}
			}
		})
	}
}
