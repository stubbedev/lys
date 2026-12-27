package demux

import (
	"fmt"

	"github.com/stubbedev/lys/lib/intconv"
)

// xiphHeaders is how many header packets lead a Vorbis or Theora stream.
const xiphHeaders = 3

// laceXiphHeaders joins the headers into the Config XiphHeaders splits.
func laceXiphHeaders(headers [xiphHeaders][]byte) []byte {
	cfg := []byte{xiphHeaders - 1}
	for _, h := range headers[:xiphHeaders-1] {
		n := len(h)
		for ; n >= 0xff; n -= 0xff {
			cfg = append(cfg, 0xff)
		}
		cfg = append(cfg, intconv.Must[byte](n))
	}
	for _, h := range headers {
		cfg = append(cfg, h...)
	}
	return cfg
}

// XiphHeaders splits a Vorbis or Theora track's Config, Xiph-laced as
// Matroska stores CodecPrivate, into its identification, comment and
// setup headers.
func XiphHeaders(config []byte) (id, comment, setup []byte, err error) {
	if len(config) == 0 || config[0] != xiphHeaders-1 {
		return nil, nil, nil, fmt.Errorf("demux: Xiph-laced headers: count byte of %d bytes, want 2 (three headers): %w", len(config), ErrMalformed)
	}
	p := 1
	var sizes [xiphHeaders - 1]int
	for i := range sizes {
		for {
			if p >= len(config) {
				return nil, nil, nil, fmt.Errorf("demux: Xiph-laced headers: sizes run past %d bytes: %w", len(config), ErrMalformed)
			}
			c := config[p]
			p++
			sizes[i] += int(c)
			if c != 0xff {
				break
			}
		}
	}
	rest := config[p:]
	if sizes[0]+sizes[1] > len(rest) {
		return nil, nil, nil, fmt.Errorf("demux: Xiph-laced headers of %d and %d bytes in %d: %w", sizes[0], sizes[1], len(rest), ErrMalformed)
	}
	return rest[:sizes[0]], rest[sizes[0] : sizes[0]+sizes[1]], rest[sizes[0]+sizes[1]:], nil
}
