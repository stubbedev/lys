package media

import (
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/third_party/nellymoser"
	"github.com/stubbedev/lys/lib/media/third_party/speex"
)

// speexSeekPreRoll is how far before a seek target Speex decodes from. Its
// filters converge in a fifth of that, but a steady tone, which each frame
// predicts from the one before, regains its loudness slowly.
const speexSeekPreRoll = time.Second

func openNellymoser(t demux.Track) (soundCodec, error) {
	layout, err := waveLayout(t.Channels)
	return soundCodec{
		codec:   nellymoser.NewDecoder(),
		format:  AudioFormat{Rate: t.SampleRate, Layout: layout},
		priming: samplesAt(nellymoser.Delay, t.SampleRate),
		preRoll: samplesAt(nellymoser.BlockSamples, t.SampleRate),
	}, err
}

func openSpeex(t demux.Track) (soundCodec, error) {
	d := speex.NewFlashDecoder()
	if t.Config != nil {
		var err error
		if d, err = speex.NewDecoder(t.Config); err != nil {
			return soundCodec{}, err
		}
	}
	layout, err := waveLayout(d.Channels())
	return soundCodec{
		codec:     d,
		format:    AudioFormat{Rate: d.SampleRate(), Layout: layout},
		priming:   samplesAt(d.Delay(), d.SampleRate()),
		preRoll:   speexSeekPreRoll,
		resilient: true,
	}, err
}
