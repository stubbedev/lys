package media

import (
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg"
	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg/wma"
	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg/wmalossless"
	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg/wmavoice"
)

// wmaSeekPreRoll is how far before a seek target Windows Media Audio
// decodes from: Lossless waits for a frame that predicts from none before
// it, up to half a second, and Voice converges in as long.
const wmaSeekPreRoll = time.Second

// wmaVoiceDelay is the samples a Voice packet's output starts before its
// time, a superframe.
const wmaVoiceDelay = 480

func wmaSound(t demux.Track) ffmpeg.Sound {
	return ffmpeg.Sound{
		SampleRate: t.SampleRate, Channels: t.Channels,
		ByteRate: t.Wave.ByteRate, BlockAlign: t.Wave.BlockAlign, BitsPerSample: t.Wave.BitsPerSample,
		Extra: t.Config,
	}
}

func wmaOpener(version wma.Version) soundOpener {
	return func(t demux.Track) (soundCodec, error) {
		d, err := wma.NewDecoder(version, wmaSound(t))
		if err != nil {
			return soundCodec{}, err
		}
		return wmaCodec(d, demux.Speakers(d.Speakers()), d.Channels(), d.SampleRate())
	}
}

func openWMALossless(t demux.Track) (soundCodec, error) {
	d, err := wmalossless.NewDecoder(wmaSound(t))
	if err != nil {
		return soundCodec{}, err
	}
	return wmaCodec(lateLossless{d}, demux.Speakers(d.ChannelMask()), d.Channels(), d.SampleRate())
}

func openWMAVoice(t demux.Track) (soundCodec, error) {
	d, err := wmavoice.NewDecoder(wmaSound(t))
	if err != nil {
		return soundCodec{}, err
	}
	return wmaCodec(&lateVoice{Decoder: d}, 0, d.Channels(), d.SampleRate())
}

func wmaCodec(d audioCodec, speakers demux.Speakers, channels, rate int) (soundCodec, error) {
	layout, err := speakerLayout(speakers, channels)
	return soundCodec{
		codec:     d,
		format:    AudioFormat{Rate: rate, Layout: layout},
		preRoll:   wmaSeekPreRoll,
		resilient: true,
	}, err
}

// lateLossless is a decoder that gives a packet's sound with the packet
// after it.
type lateLossless struct{ *wmalossless.Decoder }

func (lateLossless) begins(pts, length time.Duration) time.Duration { return pts - length }

// lateVoice is a decoder whose packets each give the superframe the packet
// before began, but for the first.
type lateVoice struct {
	*wmavoice.Decoder
	running bool
}

func (v *lateVoice) begins(pts, _ time.Duration) time.Duration {
	if !v.running {
		v.running = true
		return pts
	}
	return pts - samplesAt(wmaVoiceDelay, v.SampleRate())
}

func (v *lateVoice) Reset() {
	v.Decoder.Reset()
	v.running = false
}
