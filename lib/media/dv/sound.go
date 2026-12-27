package dv

import (
	"encoding/binary"
	"fmt"
)

// The audio blocks of a DIF sequence and the fields of the AAUX source
// pack (BT.1618-1 § 1.6 and 1.7, IEC 61834-4 for the 12-bit coding).
const (
	audioBlocks     = 9
	audioPackAt     = 3
	audioDataAt     = 8
	packAudioSource = 0x50
	audioSizeByte   = 1
	audioSizeMask   = 0x3f
	audioModeByte   = 2
	audioModeMask   = 0x0f
	audioModeNone   = 0x0f
	audioRateByte   = 4
	audioRateShift  = 3
	audioCodeMask   = 0x07

	halves = 2
	// SoundChannels is the channels of a Sound.
	SoundChannels = 2
	sampleBytes   = 2

	errorSample16 = -1 << 15
	errorSample12 = -1 << 11
)

// SoundCoding is how a frame's sound is quantized.
type SoundCoding uint8

// The codings: 16-bit linear, of which a DIF channel carries a pair of
// audio channels, and 12-bit nonlinear, of which it carries two.
const (
	Linear16 SoundCoding = iota
	Nonlinear12
)

// bytes is what the coding packs one sample of its block into: one
// channel's, or both of a pair's.
func (c SoundCoding) bytes() int {
	if c == Nonlinear12 {
		return 3
	}
	return sampleBytes
}

// soundRate is a sampling rate, with the fewest samples a frame of 60 and
// of 50 fields a second holds, to which the source pack adds.
type soundRate struct {
	rate    int
	min60Hz int
	min50Hz int
}

var soundRates = [...]soundRate{{48000, 1580, 1896}, {44100, 1452, 1742}, {32000, 1053, 1264}}

// SoundPair names a stereo pair of a DIF frame: the DIF channel that
// carries it, and in the 12-bit coding which of the channel's two.
type SoundPair struct{ Channel, Half int }

// Sound is a stereo pair of one DIF frame's sound.
type Sound struct {
	Pair   SoundPair
	Coding SoundCoding
	Rate   int
	// Samples is how many the frame holds of each channel, which varies
	// from frame to frame.
	Samples int
	// sequences are the pair's DIF channel, silent the halves of them
	// that say they carry none.
	sequences []byte
	silent    [halves]bool
}

// AppendSounds appends to sounds the stereo pairs of the DIF frame data,
// which they refer to, and returns the extended slice. A DIF channel
// whose source pack is missing, or gives a coding or a count of samples
// the format has not, carries none, and nor does one video frame of a
// 720-line DIF frame, whose sound is of both.
func AppendSounds(sounds []Sound, data []byte) ([]Sound, error) {
	s, err := systemOf(data)
	if err != nil {
		return sounds, fmt.Errorf("dv: sound of a frame of %d bytes: %w", len(data), err)
	}
	spec := systems[s]
	sequences := spec.sequences
	channelBytes := sequences * difSequenceBytes
	if len(data)%channelBytes != 0 || len(data) > hdChannels*channelBytes {
		return sounds, fmt.Errorf("dv: sound: %w", invalid("%d bytes, not whole channels of %d", len(data), channelBytes))
	}
	if len(data) < spec.videoFrames*spec.channels[0]*channelBytes {
		return sounds, nil
	}
	half := channelBytes / halves
	for c := range len(data) / channelBytes {
		channel := data[c*channelBytes : (c+1)*channelBytes]
		first, ok := soundOf(channel[:half], sequences)
		second, ok2 := soundOf(channel[half:], sequences)
		switch {
		case ok && first.Coding == Linear16:
			first.silent[1] = !ok2 || second.silent[0]
			if first.silent[0] && first.silent[1] {
				continue
			}
			first.Pair, first.sequences = SoundPair{Channel: c}, channel
			sounds = append(sounds, first)
		case ok && !first.silent[0]:
			first.Pair, first.sequences = SoundPair{Channel: c}, channel[:half]
			sounds = append(sounds, first)
		}
		if ok2 && second.Coding == Nonlinear12 && !second.silent[0] && (!ok || first.Coding == Nonlinear12) {
			second.Pair, second.sequences = SoundPair{Channel: c, Half: 1}, channel[half:]
			sounds = append(sounds, second)
		}
	}
	return sounds, nil
}

// soundOf reads the source pack of half a DIF channel of the sequences
// given, its first silent flag that half's.
func soundOf(half []byte, sequences int) (Sound, bool) {
	pack, ok := audioSourcePack(half)
	if !ok {
		return Sound{}, false
	}
	rate, coding := pack[audioRateByte]>>audioRateShift&audioCodeMask, SoundCoding(pack[audioRateByte]&audioCodeMask)
	if int(rate) >= len(soundRates) || coding > Nonlinear12 {
		return Sound{}, false
	}
	r := soundRates[rate]
	samples := r.min60Hz
	if sequences == sequences50Hz {
		samples = r.min50Hz
	}
	samples += int(pack[audioSizeByte] & audioSizeMask)
	capacity := sequences / halves * audioBlocks * ((difBlockBytes - audioDataAt) / coding.bytes())
	if samples > capacity {
		return Sound{}, false
	}
	s := Sound{Coding: coding, Rate: r.rate, Samples: samples}
	s.silent[0] = pack[audioModeByte]&audioModeMask == audioModeNone
	return s, true
}

func audioSourcePack(sequences []byte) ([]byte, bool) {
	for ; len(sequences) > 0; sequences = sequences[difSequenceBytes:] {
		for a := range audioBlocks {
			pack := audioBlock(sequences, a)[audioPackAt:audioDataAt]
			if pack[0] == packAudioSource {
				return pack, true
			}
		}
	}
	return nil, false
}

// audioBlock is audio block a of a DIF sequence.
func audioBlock(sequence []byte, a int) []byte {
	at := (leadingBlocks + a*(audioRun+1)) * difBlockBytes
	return sequence[at : at+difBlockBytes]
}

// AppendPCM appends the pair's samples to dst as interleaved signed
// 16-bit little-endian PCM, those the recording flags as errors silent.
func (s *Sound) AppendPCM(dst []byte) []byte {
	if s.Coding == Nonlinear12 {
		order := newAudioOrder(s.sequences, s.Coding)
		for n := range s.Samples {
			b := order.sample(n)
			dst = appendSample(dst, expand12(int16(b[0])<<4|int16(b[2]>>4)))
			dst = appendSample(dst, expand12(int16(b[1])<<4|int16(b[2]&0x0f)))
		}
		return dst
	}
	half := len(s.sequences) / halves
	orders := [halves]audioOrder{newAudioOrder(s.sequences[:half], s.Coding), newAudioOrder(s.sequences[half:], s.Coding)}
	for n := range s.Samples {
		for h := range orders {
			v := int16(binary.BigEndian.Uint16(orders[h].sample(n))) //nolint:gosec // two's complement
			if v == errorSample16 || s.silent[h] {
				v = 0
			}
			dst = appendSample(dst, v)
		}
	}
	return dst
}

func appendSample(dst []byte, v int16) []byte {
	return binary.LittleEndian.AppendUint16(dst, uint16(v)) //nolint:gosec // two's complement
}

// audioOrder finds an audio block's samples where its half of a DIF
// channel shuffles them to (BT.1618-1 § 1.6.2).
type audioOrder struct {
	sequences []byte
	tracks    int
	bytes     int
}

func newAudioOrder(sequences []byte, coding SoundCoding) audioOrder {
	return audioOrder{sequences: sequences, tracks: len(sequences) / difSequenceBytes, bytes: coding.bytes()}
}

func (o *audioOrder) sample(n int) []byte {
	const spread = 3
	round := o.tracks * audioBlocks
	track := (n/spread + 2*(n%spread)) % o.tracks
	block := spread*(n%spread) + n%round/(round/spread)
	at := audioDataAt + o.bytes*(n/round)
	return audioBlock(o.sequences[track*difSequenceBytes:], block)[at : at+o.bytes]
}

// expand12 is the 16-bit sample a 12-bit nonlinear one, in the low bits
// of v, stands for: the codes come in segments of 256, the lowest two of
// each sign linear and each of the others twice as coarse as the one
// before it. An error code is silence.
func expand12(v int16) int16 {
	const segment = 256
	v = v << 4 >> 4
	if v == errorSample12 {
		return 0
	}
	negative := v < 0
	if negative {
		v = ^v
	}
	if coarser := v/segment - 1; coarser > 0 {
		v = (v - segment*coarser) << coarser
	}
	if negative {
		return ^v
	}
	return v
}
