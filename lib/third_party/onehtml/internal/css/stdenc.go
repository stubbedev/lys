package css

import (
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/encoding"
)

// StdEncodings is the Encodings of the whole Encoding Standard: every label
// of its table, with decoders from internal/encoding.
var StdEncodings Encodings = stdEncodings{}

type stdEncodings struct{}

// Lookup returns the lower-case name of the encoding a label names. The
// "replacement" encoding, which the standard makes of several unsafe labels,
// is reported as unknown so that the stylesheet falls back to the next source
// of an encoding, as a browser's CSS decoder does.
func (stdEncodings) Lookup(label string) (string, bool) {
	e, ok := encoding.ForLabel(label)
	if !ok {
		return "", false
	}
	n := ASCIILower(e.Name())
	if n == "replacement" {
		return "", false
	}
	return n, true
}

// Decode decodes b with the named encoding; malformed input becomes U+FFFD.
func (stdEncodings) Decode(name string, b []byte) string {
	e, ok := encoding.ForLabel(name)
	if !ok {
		return decodeUTF8(b)
	}
	text, _ := encoding.Decode(e, b)
	return string(text)
}
