// Package proresframe is the header a ProRes frame has in MOV and MP4, its
// size and then ID, which Matroska stores the frame without.
package proresframe

// ID follows the frame's size, which is a big-endian uint32 that counts the
// header too. HeaderSize is the size of both.
const (
	ID         = "icpf"
	HeaderSize = 8
)
