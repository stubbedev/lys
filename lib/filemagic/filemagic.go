// Package filemagic is what the files of a format begin with, for whoever
// tells the format from the bytes and for whoever writes it.
package filemagic

import (
	"bytes"
	"encoding/binary"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/mediatype"
)

// The formats of pictures: PNG, which APNG shares, the marker a JPEG
// starts its image with, what both versions of GIF begin with, and BMP.
const (
	PNG  = "\x89PNG\r\n\x1a\n"
	JPEG = "\xff\xd8"
	GIF  = "GIF8"
	BMP  = "BM"
)

// RIFF is the tag of a RIFF file, which its size follows in four bytes, and
// WebP the form that follows those where the file is a WebP picture.
const (
	RIFF = "RIFF"
	WebP = "WEBP"
)

// FontCollection is the tag of a TrueType or OpenType collection, which a
// WOFF2 file that packs one has as its flavor.
const FontCollection = "ttcf"

// svgHead is how far into an SVG document its root element begins, past the
// XML declaration, a comment and a doctype.
const svgHead = 512

// SVG reports whether data is an SVG document: markup whose head has the
// element of one.
func SVG(data []byte) bool {
	head := bytes.TrimPrefix(data[:min(len(data), svgHead)], []byte("\ufeff"))
	return bytes.HasPrefix(bytes.TrimSpace(head), []byte("<")) && bytes.Contains(head, []byte("<svg"))
}

// PictureHead is the most bytes Picture reads of a picture.
const PictureHead = bmpInfoSize + 4

// bmpInfoSize is where a BMP says how long the header after its file header
// is, and bmpInfoSizes the lengths there are.
const bmpInfoSize = 14

var bmpInfoSizes = []uint32{12, 40, 52, 56, 64, 108, 124}

// Picture is the type of the picture data begins, of those that documents
// and messages carry: PNG, JPEG, GIF, WebP and BMP. BM alone begins words
// too, so a BMP is one whose next header has a length of theirs.
func Picture(data []byte) (string, bool) {
	head := string(data[:min(len(data), PictureHead)])
	const form = len(RIFF) + 4
	switch {
	case strings.HasPrefix(head, PNG):
		return mediatype.PNG, true
	case strings.HasPrefix(head, JPEG):
		return mediatype.JPEG, true
	case strings.HasPrefix(head, GIF):
		return mediatype.GIF, true
	case strings.HasPrefix(head, RIFF) && len(head) > form && strings.HasPrefix(head[form:], WebP):
		return mediatype.WebP, true
	case strings.HasPrefix(head, BMP) && len(head) == PictureHead && slices.Contains(bmpInfoSizes, binary.LittleEndian.Uint32([]byte(head[bmpInfoSize:]))):
		return mediatype.BMP, true
	}
	return "", false
}
