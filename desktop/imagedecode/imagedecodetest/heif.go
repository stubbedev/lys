package imagedecodetest

import (
	"encoding/binary"
	"errors"
	"image"
	"testing"

	"github.com/gen2brain/h265/hevc"

	"github.com/stubbedev/lys/lib/intconv"
)

// HEIFFrame is one frame of a HEIF image sequence: a flat picture of
// one luma, and how many ticks of its sequence's timescale it shows.
type HEIFFrame struct {
	Luma  byte
	Ticks uint32
}

// HEIFSequence is a HEIF image sequence (brand msf1) of a w x h picture
// track of frames, each an intra-coded HEVC picture, at timescale ticks
// a second, with no edit list, so it plays for ever.
func HEIFSequence(t testing.TB, w, h int, timescale uint32, frames ...HEIFFrame) []byte {
	t.Helper()
	enc, err := hevc.NewEncoder(hevc.EncoderOptions{Width: w, Height: h, QP: 20})
	if err != nil {
		t.Fatal(err)
	}
	var config, mdat, stts []byte
	sizes := make([]byte, 0, 4*len(frames))
	for _, f := range frames {
		src := image.NewYCbCr(image.Rect(0, 0, w, h), image.YCbCrSubsampleRatio420)
		for i := range src.Y {
			src.Y[i] = f.Luma
		}
		for i := range src.Cb {
			src.Cb[i], src.Cr[i] = 128, 128
		}
		nals, err := enc.Encode(hevc.Frame{Y: src.Y, Cb: src.Cb, Cr: src.Cr, StrideY: src.YStride, StrideC: src.CStride})
		if err != nil {
			t.Fatal(err)
		}
		var sample []byte
		for _, nal := range nals {
			switch nal.Type {
			case hevc.NALVPS, hevc.NALSPS, hevc.NALPPS:
				continue
			}
			b := hevc.MarshalNAL(nal)
			sample = append(append(sample, be32(intconv.Must[uint32](len(b)))...), b...)
		}
		if config == nil {
			if config, err = hvcC(nals); err != nil {
				t.Fatal(err)
			}
		}
		mdat = append(mdat, sample...)
		sizes = append(sizes, be32(intconv.Must[uint32](len(sample)))...)
		stts = append(append(stts, be32(1)...), be32(f.Ticks)...)
	}
	count := intconv.Must[uint32](len(frames))
	entry := make([]byte, 78)
	entry[7] = 1
	binary.BigEndian.PutUint16(entry[24:], intconv.Must[uint16](w))
	binary.BigEndian.PutUint16(entry[26:], intconv.Must[uint16](h))
	entry[33] = 1
	entry[74], entry[75], entry[76], entry[77] = 0, 24, 0xff, 0xff
	entry = append(entry, bmffBox("hvcC", config)...)
	file := func(off uint32) []byte {
		stbl := bmffBox("stbl", cat(
			fullBox("stsd", append(be32(1), bmffBox("hvc1", entry)...)),
			fullBox("stts", append(be32(count), stts...)),
			fullBox("stsc", cat(be32(1), be32(1), be32(count), be32(1))),
			fullBox("stsz", cat(be32(0), be32(count), sizes)),
			fullBox("stco", cat(be32(1), be32(off)))))
		trak := bmffBox("trak", cat(
			fullBox("tkhd", cat(make([]byte, 8), be32(1), be32(0), be32(0))),
			bmffBox("mdia", cat(
				fullBox("mdhd", cat(make([]byte, 8), be32(timescale), be32(0))),
				fullBox("hdlr", append(be32(0), []byte("pict")...)),
				bmffBox("minf", stbl)))))
		return cat(bmffBox("ftyp", []byte("msf1\x00\x00\x00\x00msf1hevc")), bmffBox("moov", trak), bmffBox("mdat", mdat))
	}
	head := file(0)
	return file(intconv.Must[uint32](len(head) - len(mdat)))
}

// errNoParameterSets is a coded picture without the SPS hvcC is made
// of.
var errNoParameterSets = errors.New("imagedecodetest: no SPS to make an hvcC of")

// hvcC is the HEVC decoder configuration record of the parameter sets
// among nals.
func hvcC(nals []hevc.NALUnit) ([]byte, error) {
	var params []hevc.NALUnit
	var ptl, sps []byte
	for _, nal := range nals {
		switch nal.Type {
		case hevc.NALSPS:
			b, ok := hevc.ProfileTierLevel(nal.RBSP)
			if !ok {
				return nil, errNoParameterSets
			}
			ptl, sps = b, nal.RBSP
		case hevc.NALVPS, hevc.NALPPS:
		default:
			continue
		}
		params = append(params, nal)
	}
	chroma, depthY, depthC, ok := hevc.SPSFormat(sps)
	if !ok || ptl == nil {
		return nil, errNoParameterSets
	}
	out := append([]byte{1}, ptl...)
	out = append(out, 0xf0, 0, 0xfc, 0xfc|byte(chroma), 0xf8|byte(depthY-8), 0xf8|byte(depthC-8), 0, 0, 0x0f, intconv.Must[byte](len(params))) //nolint:gosec // a 2-bit chroma format and 3-bit depths
	for _, nal := range params {
		b := hevc.MarshalNAL(nal)
		out = append(out, 0x80|byte(nal.Type), 0, 1)
		out = binary.BigEndian.AppendUint16(out, intconv.Must[uint16](len(b)))
		out = append(out, b...)
	}
	return out, nil
}

func be32(v uint32) []byte { return binary.BigEndian.AppendUint32(nil, v) }

func cat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func bmffBox(typ string, body []byte) []byte {
	return append(append(be32(intconv.Must[uint32](8+len(body))), typ...), body...)
}

func fullBox(typ string, body []byte) []byte { return bmffBox(typ, append(make([]byte, 4), body...)) }
