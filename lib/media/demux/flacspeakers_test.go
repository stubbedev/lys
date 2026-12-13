package demux

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/internal/matroska"
)

// flacMetadata is a run of FLAC metadata blocks: tone.flac's STREAMINFO
// and a VORBIS_COMMENT block of comments, the last.
func flacMetadata(t *testing.T, comments ...string) []byte {
	t.Helper()
	streamInfo := audioFixture(t, "tone.flac")[len(flacMagic) : len(flacMagic)+4+34]
	info := bytes.Clone(streamInfo)
	info[0] &^= 0x80
	body := vorbisComments(comments...)
	return slices.Concat(info, []byte{0x80 | 4, byte(len(body) >> 16), byte(len(body) >> 8), byte(len(body))}, body)
}

// A FLAC track's WAVEFORMATEXTENSIBLE_CHANNEL_MASK comment, in hex as
// libFLAC writes it or in decimal and its field name in any case, places
// its channels, the first of a repeated one counting, in native FLAC,
// Ogg, Matroska and MP4; a track without one places none.
func TestAFLACChannelMaskCommentPlacesTheChannels(t *testing.T) {
	const fcLFE Speakers = 0x0c
	tone := audioFixture(t, "tone.flac")
	for _, c := range []struct {
		comments []string
		want     Speakers
	}{
		{[]string{"WAVEFORMATEXTENSIBLE_CHANNEL_MASK=0x000C"}, fcLFE},
		{[]string{"title=Tone", "waveformatextensible_channel_mask=12", "WAVEFORMATEXTENSIBLE_CHANNEL_MASK=0x3"}, fcLFE},
		{[]string{"title=Tone"}, 0},
	} {
		native := withFLACBlock(tone, 4, vorbisComments(c.comments...))
		if got := openBytes(t, native, "native").Tracks()[0].Speakers; got != c.want {
			t.Errorf("native FLAC of %q: speakers %#x, want %#x", c.comments, got, c.want)
		}
		blocks := flacMetadata(t, c.comments...)
		o, s := &oggFile{}, &oggStream{}
		head := slices.Concat([]byte("\x7fFLAC\x01\x00\x00\x02"), []byte(flacMagic), blocks[:4+34])
		for _, p := range [][]byte{head, blocks[4+34:]} {
			if err := o.header(s, p); err != nil {
				t.Fatal(err)
			}
		}
		if s.info.Speakers != c.want {
			t.Errorf("Ogg FLAC of %q: speakers %#x, want %#x", c.comments, s.info.Speakers, c.want)
		}
		entry := slices.Concat(
			ebmlElement(matroska.TrackNumber, []byte{1}),
			ebmlElement(matroska.TrackType, []byte{matroska.TrackAudio}),
			ebmlElement(matroska.CodecID, []byte(matroska.CodecFLAC)),
			ebmlElement(matroska.CodecPrivate, slices.Concat([]byte(flacMagic), blocks)),
		)
		tr, err := (&mkvFile{}).parseTrackEntry(entry)
		if err != nil || tr.info.Speakers != c.want {
			t.Errorf("Matroska FLAC of %q: speakers %#x (%v), want %#x", c.comments, tr.info.Speakers, err, c.want)
		}
		mt := &mp4Track{info: Track{Kind: Audio}}
		if err := mt.parseSampleEntry(box{typ: "fLaC", payload: slices.Concat(make([]byte, audioEntryBytes), mp4Box("dfLa", make([]byte, 4), blocks))}); err != nil || mt.info.Speakers != c.want {
			t.Errorf("MP4 FLAC of %q: speakers %#x (%v), want %#x", c.comments, mt.info.Speakers, err, c.want)
		}
	}
}

// A channel mask comment that is no number fails the file with
// ErrMalformed.
func TestABrokenFLACChannelMaskFails(t *testing.T) {
	native := withFLACBlock(audioFixture(t, "tone.flac"), 4, vorbisComments("WAVEFORMATEXTENSIBLE_CHANNEL_MASK=front"))
	if _, err := Open(bytes.NewReader(native), int64(len(native)), "broken"); !errors.Is(err, ErrMalformed) {
		t.Errorf("native FLAC: %v, want ErrMalformed", err)
	}
	if _, err := flacBlockSpeakers(flacMetadata(t, "WAVEFORMATEXTENSIBLE_CHANNEL_MASK=0x1ffffffff")); !errors.Is(err, ErrMalformed) {
		t.Errorf("a mask past 32 bits: %v, want ErrMalformed", err)
	}
}
