package mux

import (
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/internal/nal"
)

func parseAVCSPS(unit []byte) (*nal.H264SPS, error) {
	if len(unit) < 4 || nal.H264Type(unit) != nal.H264NALSPS {
		return nil, errors.New("mux: H.264 SPS is not an SPS NAL unit")
	}
	s := &nal.H264SPS{}
	if err := s.Parse(nal.Unescape(nil, unit[1:])); err != nil {
		return nil, fmt.Errorf("mux: %w", err)
	}
	return s, nil
}

func parseHEVCSPS(unit []byte) (*nal.HEVCSPS, error) {
	if len(unit) < 3 || nal.HEVCType(unit) != nal.HEVCNALSPS {
		return nil, errors.New("mux: H.265 SPS is not an SPS NAL unit")
	}
	s := &nal.HEVCSPS{}
	if err := s.Parse(nal.Unescape(nil, unit[2:])); err != nil {
		return nil, fmt.Errorf("mux: %w", err)
	}
	return s, nil
}
