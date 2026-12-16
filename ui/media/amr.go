package media

import (
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/media/amrnb"
)

// maxAMRSampleBytes bounds one AMR-NB sample entry packet before the
// codec allocates its PCM: 256 frames is far past QuickTime's few
// frames per sample.
const maxAMRSampleBytes = 256 * 33

// errAMRInvalid is a malformed or oversized QuickTime samr sample.
var errAMRInvalid = errors.New("media: invalid AMR-NB sample")

// amrDecoder decodes QuickTime samr samples, each one or more AMR-NB
// frames in the 3GPP storage layout (a ToC octet and the frame bits,
// without RFC 4867's CMR octet), to 8 kHz mono PCM.
type amrDecoder struct {
	d   *amrnb.Decoder
	buf []byte
}

func newAMRDecoder() (*amrDecoder, error) {
	d := amrnb.NewDecoder(amrnb.DecoderConfig{OctetAligned: true})
	return &amrDecoder{d: d}, nil
}

// Decode appends the sample's PCM, 160 samples per 20 ms frame, to dst.
func (a *amrDecoder) Decode(dst []int16, packet []byte) ([]int16, error) {
	if len(packet) == 0 || len(packet) > maxAMRSampleBytes {
		return dst, fmt.Errorf("%d bytes: %w", len(packet), errAMRInvalid)
	}
	// QuickTime samples omit the RFC 4867 CMR octet; give the decoder a
	// no-mode-request one, octet-aligned.
	a.buf = append(a.buf[:0], 0xf0)
	a.buf = append(a.buf, packet...)
	out, err := a.d.Decode(a.buf)
	if err != nil {
		return dst, fmt.Errorf("amrnb: %w", err)
	}
	return append(dst, out...), nil
}

func (a *amrDecoder) Reset() { a.d.Reset() }
