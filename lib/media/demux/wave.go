package demux

import (
	"encoding/binary"
	"fmt"

	"github.com/stubbedev/lys/lib/media/internal/riffwave"
)

// waveExtraAt is where the size of the codec's own bytes in a
// WAVEFORMATEX lies, the bytes after it.
const waveExtraAt = 16

// The WAVE format tags of compressed sound.
const (
	waveFormatVoice9    = 0x000a
	waveFormatVoice10   = 0x000b
	waveFormatMP2       = 0x0050
	waveFormatWMA1      = 0x0160
	waveFormatWMA2      = 0x0161
	waveFormatWMAPro    = 0x0162
	waveFormatLossless  = 0x0163
	waveFormatRawAAC    = 0x00ff
	waveFormatMPEGHEAAC = 0x1610
	waveFormatAC3       = 0x2000
)

// waveTrack is the sound track a WAVEFORMATEX describes, whose packets are
// whole frames: those of ASF and of Matroska's ACM tracks.
func waveTrack(b []byte) (Track, error) {
	w, err := parseWaveFormat(b)
	if err != nil {
		return Track{}, err
	}
	if err := checkPCMLayout(w.rate, w.channels); err != nil {
		return Track{}, err
	}
	config, err := waveExtra(b)
	if err != nil {
		return Track{}, err
	}
	t := Track{Kind: Audio, SampleRate: w.rate, Channels: w.channels, Speakers: w.speakers, Config: config, CodecName: fmt.Sprintf("WAVE format 0x%04x", w.tag)}
	if sample := w.sample(); sample.Valid() {
		t.Codec, t.Sample, t.Config = PCM, sample, nil
		return t, nil
	}
	if w.describeWMA(&t) {
		return t, nil
	}
	name := &t.CodecName
	switch w.tag {
	case waveFormatMP2:
		t.Codec = MP2
	case aviMP3:
		t.Codec = MP3
	case waveFormatAC3:
		t.Codec = AC3
	case waveFormatRawAAC:
		t.Codec = AAC
		err = t.configureAAC(config)
	case waveFormatMPEGHEAAC:
		// HEAACWAVEINFO: the payload's type and the rest of its 12
		// bytes, then the AudioSpecificConfig.
		const raw, info = 0, 12
		if len(config) <= info || binary.LittleEndian.Uint16(config) != raw {
			*name = "AAC in a stream of its own framing"
			return t, nil
		}
		t.Codec, t.Config = AAC, config[info:]
		err = t.configureAAC(t.Config)
	case riffwave.Extensible:
		*name = "WAVE format of a GUID"
	}
	return t, err
}

// waveExtra is what follows a WAVEFORMATEX, the bytes its last field counts.
func waveExtra(b []byte) ([]byte, error) {
	if len(b) <= waveExtraAt {
		return nil, nil
	}
	extra := littleFields{fields{b: b[waveExtraAt:]}}
	config := extra.take(int(extra.u16()))
	if extra.short {
		return nil, fmt.Errorf("a WAVEFORMATEX of %d bytes, cut short: %w", len(b), ErrMalformed)
	}
	return config, nil
}

// describeWMA sets the codec of t when the format is of Windows Media Audio,
// and reports whether it is.
func (w waveFormat) describeWMA(t *Track) bool {
	switch w.tag {
	case waveFormatWMA1:
		t.Codec = WMA1
	case waveFormatWMA2:
		t.Codec = WMA2
	case waveFormatWMAPro:
		t.Codec = WMAPro
	case waveFormatLossless:
		t.Codec = WMALossless
	case waveFormatVoice9, waveFormatVoice10:
		t.Codec = WMAVoice
	default:
		return false
	}
	t.CodecName = t.Codec.String()
	t.Wave = WaveFraming{ByteRate: w.byteRate, BlockAlign: w.blockAlign, BitsPerSample: w.bits}
	return true
}
