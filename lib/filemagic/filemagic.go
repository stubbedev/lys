// Package filemagic is what the files of a format begin with, for whoever
// tells the format from the bytes and for whoever writes it.
package filemagic

// The formats of pictures: PNG, which APNG shares, the marker a JPEG
// starts its image with, and what both versions of GIF begin with.
const (
	PNG  = "\x89PNG\r\n\x1a\n"
	JPEG = "\xff\xd8"
	GIF  = "GIF8"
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
