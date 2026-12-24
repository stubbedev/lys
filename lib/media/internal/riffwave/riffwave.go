// Package riffwave is how the fmt chunk of a WAV file says what its samples
// are when the format tag alone cannot: WAVE_FORMAT_EXTENSIBLE.
package riffwave

// Extensible is the format tag of a chunk that names its format by a GUID.
const Extensible = 0xfffe

// SubFormatTail is that GUID past its first two bytes, which hold the format
// tag the samples have.
const SubFormatTail = "\x00\x00\x00\x00\x10\x00\x80\x00\x00\xaa\x00\x38\x9b\x71"
