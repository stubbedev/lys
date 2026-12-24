// Package filemagic is what the files of a format begin with, for whoever
// tells the format from the bytes and for whoever writes it.
package filemagic

// The formats of pictures: PNG, which APNG shares, and the marker a JPEG
// starts its image with.
const (
	PNG  = "\x89PNG\r\n\x1a\n"
	JPEG = "\xff\xd8"
)

// FontCollection is the tag of a TrueType or OpenType collection, which a
// WOFF2 file that packs one has as its flavor.
const FontCollection = "ttcf"
