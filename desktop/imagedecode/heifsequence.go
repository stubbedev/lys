package imagedecode

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"time"

	"github.com/gen2brain/h265/heic"

	"github.com/stubbedev/lys/lib/bmff"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/parallel"
	"github.com/stubbedev/lys/lib/render"
)

// heifSequence is what a HEIF image sequence's picture track says
// before any frame of it is decoded: how many frames it holds, their
// coded size, and the tracks decoding them runs a decoder over, its
// own and an alpha track's.
type heifSequence struct {
	frames, width, height, tracks uint64
}

// heifFrameBytes is what decoding a HEIF sequence holds a pixel of each
// frame: the coded planes at up to 16 bits a sample in 4:4:4, an alpha
// plane at up to 16 bits, the frame decoded at 16 bits a channel, and
// the RGBA copy DecodeAnimation keeps of it.
const heifFrameBytes = 6 + 2 + 8 + 4

// heifSequenceWorkBytes is what decoding a HEIF sequence holds a pixel
// for each track besides its frames: the decoder's reference pictures
// and the picture converting.
const heifSequenceWorkBytes = 64

// errNoSequence is a HEIF file whose movie holds no picture track of
// HEVC samples.
var errNoSequence = errors.New("no HEVC picture track")

// heifAnimationBytes probes a HEIF file's movie for its image sequence:
// its frames, each held as heifFrameBytes say, and each of its tracks'
// decoder. A sequence of more frames than the decoder decodes is no
// animation: it shows as its first frame.
func heifAnimationBytes(br io.Reader) (uint64, error) {
	data, err := io.ReadAll(br)
	if err != nil {
		return 0, err
	}
	s, err := probeHEIFSequence(data)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", render.ErrNotAnimation, err)
	}
	if s.frames < 2 || s.frames > heic.DefaultMaxFrames {
		return 0, render.ErrNotAnimation
	}
	px := intconv.MulSat(s.width, s.height)
	return intconv.AddSat(intconv.MulSat(intconv.MulSat(s.frames, px), heifFrameBytes), intconv.MulSat(intconv.MulSat(px, heifSequenceWorkBytes), s.tracks)), nil
}

// probeHEIFSequence reads a HEIF file's moov box: the first picture
// track (handler pict) of hvc1 or hev1 samples, its frames from its
// stsz box and its coded size from its sample entry, and whether an
// auxiliary video track (handler auxv) beside it decodes too.
func probeHEIFSequence(data []byte) (heifSequence, error) {
	top, err := bmff.Boxes(data)
	if err != nil && len(top) == 0 {
		return heifSequence{}, err
	}
	moov, ok := bmff.Child(top, "moov")
	if !ok {
		return heifSequence{}, errNoSequence
	}
	traks, err := bmff.Boxes(moov.Body)
	if err != nil {
		return heifSequence{}, err
	}
	var s heifSequence
	for _, trak := range traks {
		if trak.Type != "trak" {
			continue
		}
		handler, stbl, err := trackTables(trak.Body)
		if err != nil {
			return heifSequence{}, err
		}
		switch {
		case handler == "auxv":
			s.tracks++
		case handler == "pict" && s.frames == 0:
			if s.frames, s.width, s.height, err = pictureTrack(stbl); err != nil {
				return heifSequence{}, err
			}
			s.tracks++
		}
	}
	if s.frames == 0 {
		return heifSequence{}, errNoSequence
	}
	return s, nil
}

// trackTables are a trak box's handler type (from mdia's hdlr) and the
// boxes of its sample table (mdia, minf, stbl).
func trackTables(trak []byte) (string, []bmff.Box, error) {
	mdia, err := child(trak, "mdia")
	if err != nil {
		return "", nil, err
	}
	hdlr, err := child(mdia, "hdlr")
	if err != nil {
		return "", nil, err
	}
	if len(hdlr) < 12 {
		return "", nil, fmt.Errorf("an hdlr box of %d bytes", len(hdlr))
	}
	minf, err := child(mdia, "minf")
	if err != nil {
		return "", nil, err
	}
	stbl, err := child(minf, "stbl")
	if err != nil {
		return "", nil, err
	}
	boxes, err := bmff.Boxes(stbl)
	return string(hdlr[8:12]), boxes, err
}

// pictureTrack is a picture track's frame count (stsz's sample count)
// and the coded size its first sample entry, an hvc1 or hev1 visual
// sample entry, records.
func pictureTrack(stbl []bmff.Box) (frames, width, height uint64, err error) {
	stsz, ok := bmff.Child(stbl, "stsz")
	if !ok || len(stsz.Body) < 12 {
		return 0, 0, 0, errors.New("no stsz box")
	}
	stsd, ok := bmff.Child(stbl, "stsd")
	if !ok || len(stsd.Body) < 8 {
		return 0, 0, 0, errors.New("no stsd box")
	}
	entries, err := bmff.Boxes(stsd.Body[8:])
	if err != nil || len(entries) == 0 {
		return 0, 0, 0, fmt.Errorf("the stsd box's sample entries: %w", errors.Join(err, errNoSequence))
	}
	e := entries[0]
	if e.Type != "hvc1" && e.Type != "hev1" || len(e.Body) < 28 {
		return 0, 0, 0, fmt.Errorf("%w: a %q sample entry", errNoSequence, e.Type)
	}
	frames = uint64(binary.BigEndian.Uint32(stsz.Body[8:]))
	return frames, uint64(binary.BigEndian.Uint16(e.Body[24:])), uint64(binary.BigEndian.Uint16(e.Body[26:])), nil
}

// child is the body of the first box of typ in b.
func child(b []byte, typ string) ([]byte, error) {
	boxes, err := bmff.Boxes(b)
	if err != nil {
		return nil, err
	}
	box, ok := bmff.Child(boxes, typ)
	if !ok {
		return nil, fmt.Errorf("no %s box", typ)
	}
	return box.Body, nil
}

// decodeHEIFAnimation decodes a HEIF file's image sequence to a
// *render.Animation of its frames, turned as its container says, and a
// HEIF file of one picture to that picture.
func decodeHEIFAnimation(data []byte) (image.Image, error) {
	h, err := heic.DecodeAll(bytes.NewReader(data), heic.Options{AutoRotate: true, Threads: parallel.Background()})
	if err != nil {
		return nil, fmt.Errorf("imagedecode: a HEIF sequence: %w", err)
	}
	if len(h.Image) == 1 {
		return h.Image[0], nil
	}
	frames := make([]render.AnimFrame, len(h.Image))
	for i, img := range h.Image {
		delay := time.Duration(h.Delay[i] * float64(time.Second))
		frames[i] = render.AnimFrame{Image: render.NewStillImage(asRGBA(img)), Delay: max(delay, animationMinDelay)}
	}
	return render.NewAnimation(frames, heifPlays(h.LoopCount))
}

// heifPlays is how many times a HEIF sequence plays, 0 for ever, from
// its loop count as image/gif counts it: 0 for ever, -1 once, n for n
// repeats after the first play.
func heifPlays(loopCount int) int {
	switch {
	case loopCount == 0:
		return 0
	case loopCount < 0:
		return 1
	}
	return loopCount + 1
}
