package nal

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

const (
	// LengthSize is the length the decoder configuration records say
	// comes before each NAL unit.
	LengthSize = 4
	// MaxParameterSet is the longest parameter set a record can hold.
	MaxParameterSet = math.MaxUint16

	maxRecordSPS = 31
	maxRecordPPS = 255

	hevcHeaderSize = 2
	// hevcPTLSize is a profile_tier_level's general part.
	hevcPTLSize = 12
)

// AVCRecord is the AVCDecoderConfigurationRecord (ISO/IEC 14496-15,
// 5.3.3.1) of a stream with the active parameters s and the parameter sets
// sps and pps, nil ones left out, as are those past the counts it can hold.
func AVCRecord(s *H264SPS, sps, pps [][]byte) ([]byte, error) {
	b := []byte{1, s.ProfileIdc, s.Constraints, s.LevelIdc, 0xfc | (LengthSize - 1)}
	b, err := appendSets(b, 0xe0, maxRecordSPS, sps)
	if err != nil {
		return nil, fmt.Errorf("H.264 SPS: %w", err)
	}
	if b, err = appendSets(b, 0, maxRecordPPS, pps); err != nil {
		return nil, fmt.Errorf("H.264 PPS: %w", err)
	}
	if H264HighProfile(s.ProfileIdc) {
		b = appendFormat(b, s.ChromaFormatIdc, s.BitDepthLumaMinus8, s.BitDepthChromaMinus8)
		b = append(b, 0)
	}
	return b, nil
}

// HEVCRecord is the HEVCDecoderConfigurationRecord (ISO/IEC 14496-15,
// 8.3.3.1) of a stream whose active SPS is the NAL unit active, which reads
// as s, and the parameter sets vps, sps and pps, as AVCRecord takes them.
func HEVCRecord(s *HEVCSPS, active []byte, vps, sps, pps [][]byte) ([]byte, error) {
	if len(active) < hevcHeaderSize {
		return nil, errors.New("H.265 SPS ends inside its header")
	}
	rbsp := Unescape(nil, active[hevcHeaderSize:])
	if len(rbsp) < 1+hevcPTLSize {
		return nil, errors.New("H.265 SPS ends inside its profile, tier and level")
	}
	b := append([]byte{1}, rbsp[1:1+hevcPTLSize]...)
	b = append(b, 0xf0, 0, 0xfc)
	b = appendFormat(b, s.ChromaFormatIdc, s.BitDepthLumaMinus8, s.BitDepthChromaMinus8)
	nested := byte(0)
	if s.TemporalIDNesting {
		nested = 1
	}
	arrays := [...]struct {
		unit byte
		sets [][]byte
	}{{HEVCNALVPS, vps}, {HEVCNALSPS, sps}, {HEVCNALPPS, pps}}
	b = append(b, 0, 0, (s.MaxSubLayersMinus1+1)<<3|nested<<2|(LengthSize-1), byte(len(arrays)))
	for _, a := range arrays {
		b = append(b, 0x80|a.unit, 0)
		var err error
		if b, err = appendSets(b, 0, maxRecordPPS, a.sets); err != nil {
			return nil, fmt.Errorf("H.265 parameter set of type %d: %w", a.unit, err)
		}
	}
	return b, nil
}

func appendFormat(b []byte, chroma, luma, depthChroma uint8) []byte {
	return append(b, 0xfc|chroma, 0xf8|luma, 0xf8|depthChroma)
}

// appendSets appends how many sets there are, at most limit, in a byte with
// the bits reserved, and each behind its 16-bit length.
func appendSets(b []byte, reserved, limit byte, sets [][]byte) ([]byte, error) {
	at, count := len(b), byte(0)
	b = append(b, 0)
	for _, set := range sets {
		if set == nil || count == limit {
			continue
		}
		if len(set) > MaxParameterSet {
			return nil, fmt.Errorf("%d bytes, past the %d of its length field", len(set), MaxParameterSet)
		}
		count++
		b = binary.BigEndian.AppendUint16(b, uint16(len(set))) //nolint:gosec // checked above
		b = append(b, set...)
	}
	b[at] = reserved | count
	return b, nil
}
