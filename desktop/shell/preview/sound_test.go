package preview

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/media/alac/alactest"
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"

	"github.com/stubbedev/lys/desktop/i18n"
	shelllocales "github.com/stubbedev/lys/desktop/i18n/locales/shell"
)

// A file of sound alone that fails as it plays shows its icon saying
// the sound cannot be played, and a video that fails so says the video
// cannot be played.
func TestAFileOfSoundThatFailsAsItPlaysSaysItIsASound(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	tone, err := os.ReadFile(filepath.Join("..", "..", "..", "ui", "media", "testdata", "tone.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		data []byte
		say  string
	}{
		{"tone.mp3", tone, "preview-failed-unplayable"},
		{"clip.y4m", y4mClip(64, 32, 2), "preview-failed-unsupported"},
	} {
		showIn(t, h, v, c.name, c.data)
		stream := v.Stream()
		if stream == nil {
			t.Fatalf("%s shows as %v without a stream", c.name, v.Renderer())
		}
		stream.Fail(errors.New("the decoder gave up"))
		h.until("the failed "+c.name, func() bool { return v.Renderer() == Failed })
		if want := i18n.T(c.say); v.message.Text() != want {
			t.Errorf("%s failing as it plays says %q, want %q", c.name, v.message.Text(), want)
		}
	}
}

// Every catalogue says a sound that cannot be played in words of its
// own, apart from those of a video that cannot be played.
func TestEveryLanguageSaysASoundCannotBePlayed(t *testing.T) {
	assets := i18n.NewAssets(shelllocales.FS)
	english, err := i18n.Select(assets, []i18n.LangID{i18n.Fallback})
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range i18n.Shipped() {
		l, err := i18n.Select(assets, []i18n.LangID{lang})
		if err != nil {
			t.Fatal(err)
		}
		sound, video := l.Get("preview-failed-unplayable"), l.Get("preview-failed-unsupported")
		if !l.Has("preview-failed-unplayable") || sound == video {
			t.Errorf("%v says a sound cannot be played as %q, a video as %q", lang, sound, video)
		}
		if !lang.Equal(i18n.Fallback) && sound == english.Get("preview-failed-unplayable") {
			t.Errorf("%v says a sound cannot be played in English: %q", lang, sound)
		}
	}
}

// An Apple Lossless file plays, its title, artist and album under its
// player.
func TestAnALACFilePlays(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	s := alactest.Stream{FrameLength: 4096, BitDepth: 16, Channels: 1, SampleRate: demuxtest.ToneRate}
	samples := make([]int32, demuxtest.ToneRate)
	for i, x := range demuxtest.Tone() {
		samples[i] = int32(x * 32767)
	}
	p := demuxtest.Packets{Cookie: alactest.Cookie(s), Rate: s.SampleRate, Channels: 1, FramesPerPacket: s.FrameLength, Frames: len(samples), Tags: demux.Tags{Title: "Tone", Artist: "Generator"}}
	for at := 0; at < len(samples); at += s.FrameLength {
		packet, err := alactest.Encode(s, alactest.Coding{Order: 4, Coefs: []int16{1200, -300, 80, -10}, DenShift: 9, PBFactor: 4}, samples[at:min(at+s.FrameLength, len(samples))])
		if err != nil {
			t.Fatal(err)
		}
		p.Packets = append(p.Packets, packet)
	}
	showIn(t, h, v, "tone.caf", demuxtest.ALACCAF(p))
	if v.Renderer() != Video || v.Stream() == nil || v.message.Text() != "Tone\nGenerator" {
		t.Errorf("an ALAC file shows as %v saying %q", v.Renderer(), v.message.Text())
	}
	v.Close()
}
