package mpeg4

import "fmt"

// SparkFourCC is the codec tag of Sorenson Spark, the H.263 variant of
// Flash Video, which NewDecoder decodes under it.
const SparkFourCC = "FLV1"

// The picture types of a Spark picture header.
const (
	sparkIntra = iota
	sparkInter
	sparkDisposable
	sparkReserved
)

// The picture sizes a Spark picture header names, the first two coding
// the size after it in 8 or 16 bits a side.
const (
	sparkCustom8 = iota
	sparkCustom16
	sparkCIF
	sparkQCIF
	sparkSQCIF
	sparkQVGA
	sparkQQVGA
	sparkReservedSize
)

var sparkSizes = [...][2]int{
	sparkCIF: {352, 288}, sparkQCIF: {176, 144}, sparkSQCIF: {128, 96}, sparkQVGA: {320, 240}, sparkQQVGA: {160, 120},
}

// sparkState is what decoding Spark keeps from one packet to the next, so
// that a packet allocates nothing.
type sparkState struct {
	vol  *vol
	vop  vop
	br   bitReader
	pics [1]*Picture
}

func sparkVOL(w, h int) *vol {
	return &vol{
		verID: 1, parW: 1, parH: 1, chromaFormat: 1, lowDelay: true, timeRes: 30000,
		width: w, height: h, obmcDisable: true, resyncDisable: true, quantPrecision: 5, shortHeader: true, spark: true,
	}
}

// SparkSize is the picture size the Spark packet names.
func SparkSize(packet []byte) (width, height int, err error) {
	var br bitReader
	br.init(packet)
	_, _, width, height, err = readSparkSize(&br)

	return width, height, err
}

// readSparkSize reads a picture header up to its picture type.
func readSparkSize(br *bitReader) (version, temporal, w, h int, err error) {
	if br.read(17) != 1 {
		return 0, 0, 0, 0, fmt.Errorf("%w: no Spark picture start code", ErrInvalid)
	}
	if version = int(br.read(5)); version > 1 {
		return 0, 0, 0, 0, fmt.Errorf("%w: Spark version %d", ErrUnsupported, version)
	}
	temporal = int(br.read(8))
	switch size := br.read(3); size {
	case sparkCustom8:
		w, h = int(br.read(8)), int(br.read(8))
	case sparkCustom16:
		w, h = int(br.read(16)), int(br.read(16))
	case sparkReservedSize:
		return 0, 0, 0, 0, fmt.Errorf("%w: the reserved Spark picture size", ErrInvalid)
	default:
		w, h = sparkSizes[size][0], sparkSizes[size][1]
	}
	switch {
	case br.overrun() || w == 0 || h == 0:
		return 0, 0, 0, 0, fmt.Errorf("%w: a Spark picture header of %dx%d in %d bytes", ErrInvalid, w, h, len(br.data))
	case w > MaxWidth || h > MaxHeight || w*h > MaxPixels:
		return 0, 0, 0, 0, fmt.Errorf("%w: a Spark picture of %dx%d", ErrUnsupported, w, h)
	}

	return version, temporal, w, h, nil
}

// parseSparkHeader reads the picture header of a Spark packet (SWF File
// Format Specification version 19, Sorenson H.263 Bitstream Format) into p.
func parseSparkHeader(br *bitReader, p *vop) (w, h int, err error) {
	version, temporal, w, h, err := readSparkSize(br)
	if err != nil {
		return 0, 0, err
	}
	*p = vop{timeInc: temporal, coded: true, fcodeFwd: 1, coef: coefShort}
	if version == 1 {
		p.coef = coefSpark
	}
	switch br.read(2) {
	case sparkIntra:
	case sparkInter:
		p.codingType = vopP
	case sparkDisposable:
		p.codingType, p.disposable = vopP, true
	case sparkReserved:
		return 0, 0, fmt.Errorf("%w: the reserved Spark picture type", ErrInvalid)
	}
	// The deblocking flag is advice for after the decoding.
	br.skip(1)
	if p.quant = int(br.read(5)); p.quant == 0 {
		return 0, 0, fmt.Errorf("%w: a Spark quantizer of 0", ErrInvalid)
	}
	for br.bit() {
		br.skip(8)
	}
	if br.overrun() {
		return 0, 0, fmt.Errorf("%w: a Spark picture header past the end of %d bytes", ErrInvalid, len(br.data))
	}

	return w, h, nil
}

// decodeSpark decodes the one picture of a Spark packet.
func (d *Decoder) decodeSpark(data []byte) ([]*Picture, error) {
	s := &d.spark
	s.br.init(data)
	w, h, err := parseSparkHeader(&s.br, &s.vop)
	if err != nil {
		return nil, err
	}
	if s.vol == nil || s.vol.width != w || s.vol.height != h {
		s.vol = sparkVOL(w, h)
	}
	d.hs.vol = s.vol
	d.advanceShort(s.vop.timeInc)

	return d.decodeVOP(&s.vop, &s.br, d.short*1001, s.pics[:0])
}

// readSparkACEvent reads a coefficient whose escape code is followed by a
// format bit and a level of 7 or 11 bits, as Spark's version 1 codes it.
func readSparkACEvent(br *bitReader) (last bool, run, level int, err error) {
	if br.peek(7) != 0b0000011 {
		last, run, level, ok := readTcoef(br, 1)
		if !ok {
			return false, 0, 0, ErrInvalid
		}
		return last, run, level, nil
	}
	br.skip(7)
	bits := 7
	if br.bit() {
		bits = 11
	}
	last = br.bit()
	run = int(br.read(6))
	level = int(int32(br.read(bits)<<(32-bits)) >> (32 - bits))
	if level == 0 || level == -1<<(bits-1) {
		return false, 0, 0, ErrInvalid
	}

	return last, run, level, nil
}
