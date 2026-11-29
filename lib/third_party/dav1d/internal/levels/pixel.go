package levels

// Pixel is a picture sample: uint8 for 8-bit pictures, uint16 for 10- and
// 12-bit ones. It is the type parameter of every DSP kernel, as dav1d's
// pixel is the parameter of its *_tmpl.c files.
type Pixel interface {
	uint8 | uint16
}
