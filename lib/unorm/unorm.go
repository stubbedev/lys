// Package unorm multiplies 8-bit unsigned normalized values, 0 to 255
// standing for 0 to 1, the one rule premultiplying a channel by its
// alpha and scaling a pixel by its coverage both follow.
package unorm

// Mul is a·b/255 rounded to nearest. It never ties: 255 is odd.
func Mul(a, b uint8) uint8 {
	return uint8((uint32(a)*uint32(b) + 127) / 255) //nolint:gosec // (255·255+127)/255 is 255
}
