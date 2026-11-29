// Package avif reads AVIF pictures (AV1 Image File Format 1.1): still
// images and image sequences in the HEIF container, AV1-coded and
// decoded by lib/third_party/dav1d, converted to RGB as libavif
// converts them.
//
// The container is ISO/IEC 14496-12 and HEIF (ISO/IEC 23008-12): the
// primary item of the meta box, an av01 item or a grid of them, with
// its alpha auxiliary item, its colour (colr nclx and ICC), its
// transformative properties (clap, irot, imir, applied in MIAF's
// order), its operating point (a1op) and layer selection (lsel, a1lx),
// and its thumbnails (thmb). An image sequence is a track of av01
// samples with an alpha auxiliary track, repeated as its edit list
// says. A file whose major brand is avis shows its sequence, one whose
// major brand is avif its primary item, and any other the sequence when
// it has tracks, as libavif chooses.
//
// Parsing is strict: every box must fit its parent, every count must
// fit the bytes that hold it, and a file is refused when it declares
// more than 2^17 items or 2^20 samples, or a picture past 32768 pixels
// a side or 2^28 in all (libavif's limits). Errors wrap ErrMalformed or
// ErrUnsupported.
//
// Unlike libavif by default, an item may lack a pixi property (one
// present must agree with av1C); and a decoded image whose size differs
// from its ispe, which libavif scales, is refused.
package avif

import "fmt"

// Info is what a file's container says of the picture it shows, before
// any of it decodes.
type Info struct {
	// Width and Height are the picture's size as it shows, after its
	// clean aperture and rotation.
	Width, Height int
	// Depth is the bits a sample is coded in: 8, 10 or 12.
	Depth int
	// Alpha reports an alpha plane.
	Alpha bool
	// Frames is how many pictures it shows: those of its sequence, or
	// 1 for a still image.
	Frames int
	// Streams is how many AV1 streams decoding it runs a decoder over:
	// its item's, its grid's tiles' and its alpha's, or its tracks'.
	Streams int
	// ICC is the colour profile it names, nil without one.
	ICC []byte
}

// Probe parses an AVIF file's container and says what it shows.
func Probe(data []byte) (Info, error) {
	f, err := parseFile(data)
	if err != nil {
		return Info{}, err
	}
	if f.fromTracks() {
		s, err := f.sequence()
		if err != nil {
			return Info{}, fmt.Errorf("avif: %w", err)
		}
		w, h := s.show.size(s.width, s.height)
		streams := 1
		if s.alpha != nil {
			streams++
		}
		return Info{Width: w, Height: h, Depth: s.cfg.depth(), Alpha: s.alpha != nil, Frames: len(s.color), Streams: streams, ICC: s.colour.icc}, nil
	}
	p, err := f.primaryPicture()
	if err != nil {
		return Info{}, fmt.Errorf("avif: %w", err)
	}
	w, h := p.show.size(p.color.width, p.color.height)
	streams := len(p.color.tiles)
	if p.alpha != nil {
		streams += len(p.alpha.tiles)
	}
	return Info{Width: w, Height: h, Depth: p.color.cfg.depth(), Alpha: p.alpha != nil, Frames: 1, Streams: streams, ICC: p.colour.icc}, nil
}
