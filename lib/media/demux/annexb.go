package demux

import (
	"bytes"
	"encoding/binary"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/internal/nal"
	"github.com/stubbedev/lys/lib/media/internal/msb"
)

const (
	startCodeSize = 3
	// nalLengthSize is the length before each NAL unit of a packet.
	nalLengthSize = 4
	// sliceHeaderBytes is how much of a slice is read for its header.
	sliceHeaderBytes = 256
)

// nextStartCode is where the first start code of b from from on is,
// negative for none.
func nextStartCode(b []byte, from int) int {
	i := bytes.Index(b[from:], []byte{0, 0, 1})
	if i < 0 {
		return -1
	}
	return from + i
}

// startUnits calls fn with the bytes after each start code of b, up to
// the next, and where the start code is, until fn returns false.
func startUnits(b []byte, fn func(at int, unit []byte) bool) {
	for at := nextStartCode(b, 0); at >= 0; {
		next, end := nextStartCode(b, at+startCodeSize), len(b)
		if next >= 0 {
			end = next
		}
		if !fn(at, b[at+startCodeSize:end]) {
			return
		}
		at = next
	}
}

// unitRole is what a unit behind a start code is to the access units.
type unitRole uint8

const (
	// unitInside belongs to the access unit it is in.
	unitInside unitRole = iota
	// unitHeader starts an access unit once the one it is in has a
	// picture, or half of one.
	unitHeader
	// unitPicture starts a picture, and an access unit unless only
	// headers come before it.
	unitPicture
	// unitSecond starts the second field of the picture.
	unitSecond
)

// pictureSyntax reads one video codec's units.
type pictureSyntax interface {
	// role is what unit is, the bytes after its start code. Parameters
	// are kept as they come.
	role(unit []byte) unitRole
	// add takes unit into the access unit being framed.
	add(unit []byte, role unitRole)
	// finish fills in what the units added say, and starts over.
	finish(u *accessUnit)
	// half reports whether the picture added is a field that a second
	// may complete.
	half() bool
	describe(t *Track) bool
	render(dst, unit []byte) []byte
	reset()
}

// startCodes frames a video stream whose units start codes set apart.
type startCodes struct {
	pictureSyntax
	// begin is where the access unit starts, at where the unit read next
	// does, both negative before the first, and scan where the search
	// for the start code after it goes on.
	begin, at, scan int
	// picture is where the picture starts, negative before one.
	picture int
	// split is where the headers that follow a first field start, second
	// where the second field does, negative without.
	split, second int
	// unit is the access unit last cut.
	unit accessUnit
}

func newStartCodes(s pictureSyntax) *startCodes {
	f := &startCodes{pictureSyntax: s}
	f.reset()
	return f
}

func (s *startCodes) reset() {
	s.begin, s.at, s.scan, s.picture, s.split, s.second = -1, -1, 0, -1, -1, -1
	s.pictureSyntax.reset()
}

// drop passes over the bytes before the access unit begun, n where none
// is.
func (s *startCodes) drop(n int) (accessUnit, bool) {
	if s.begin >= 0 {
		n = s.begin
	} else if s.at >= 0 {
		n = s.at
	}
	n = max(n, 0)
	shift := func(at *int) {
		if *at >= 0 {
			*at -= n
		}
	}
	shift(&s.begin)
	shift(&s.at)
	shift(&s.picture)
	shift(&s.split)
	shift(&s.second)
	s.scan = max(s.scan-n, 0)
	return accessUnit{start: n}, false
}

// cut ends the access unit at end, where the next unit is.
func (s *startCodes) cut(end int) accessUnit {
	s.unit = accessUnit{start: s.begin, end: end, stamp: s.picture, second: max(s.second, 0)}
	s.finish(&s.unit)
	s.begin, s.at, s.scan, s.picture, s.split, s.second = -1, 0, startCodeSize, -1, -1, -1
	return s.unit
}

func (s *startCodes) frame(b []byte, last bool) (accessUnit, bool) {
	for {
		if s.at < 0 {
			if s.at = nextStartCode(b, s.scan); s.at < 0 {
				s.scan = max(len(b)-startCodeSize+1, 0)
				if last {
					s.reset()
					return accessUnit{start: len(b)}, false
				}
				return s.drop(s.scan)
			}
			s.scan = s.at + startCodeSize
		}
		next := nextStartCode(b, min(s.scan, len(b)))
		end := next
		if next < 0 {
			if !last {
				s.scan = max(len(b)-startCodeSize+1, s.at+startCodeSize)
				return s.drop(0)
			}
			end = len(b)
		}
		unit := b[min(s.at+startCodeSize, len(b)):end]
		switch role := s.role(unit); {
		case s.picture >= 0 && role == unitHeader && s.half():
			if s.split < 0 {
				s.split = s.at
			}
		case s.picture >= 0 && (role == unitHeader || role == unitPicture):
			if s.split >= 0 {
				return s.cut(s.split), true
			}
			return s.cut(s.at), true
		default:
			if role == unitSecond {
				s.split, s.second = -1, s.at
			}
			if s.begin < 0 && role != unitInside {
				s.begin = s.at
			}
			if role == unitPicture {
				s.picture = s.at
			}
			if s.begin >= 0 {
				s.add(unit, role)
			}
		}
		s.at = next
		if next < 0 {
			if s.picture < 0 {
				s.reset()
				return accessUnit{start: len(b)}, false
			}
			u := s.cut(len(b))
			s.reset()
			return u, true
		}
		s.scan = next + startCodeSize
	}
}

// reducedAspect is x:y in reduced form, 0:0 if either is zero.
func reducedAspect(x, y uint64) (int, int) {
	if x == 0 || y == 0 {
		return 0, 0
	}
	g := gcd(x, y)
	return int(x / g), int(y / g) //nolint:gosec // of sizes and ratios of 16 bits
}

// pixelAspects are the sample aspect ratios of aspect_ratio_idc (ITU-T
// H.273, 8.6).
var pixelAspects = [17][2]uint16{
	1: {1, 1}, 2: {12, 11}, 3: {10, 11}, 4: {16, 11}, 5: {40, 33}, 6: {24, 11}, 7: {20, 11}, 8: {32, 11},
	9: {80, 33}, 10: {18, 11}, 11: {15, 11}, 12: {64, 33}, 13: {160, 99}, 14: {4, 3}, 15: {3, 2}, 16: {2, 1},
}

// pixelAspectExtended is the aspect_ratio_idc that announces a ratio of
// its own.
const pixelAspectExtended = 255

// setPixelAspect sets a track's display aspect from its size and the
// shape of its samples.
func (t *Track) setPixelAspect(idc uint8, sarW, sarH uint16) {
	if int(idc) < len(pixelAspects) {
		sarW, sarH = pixelAspects[idc][0], pixelAspects[idc][1]
	} else if idc != pixelAspectExtended {
		return
	}
	t.AspectX, t.AspectY = reducedAspect(uint64(t.Width)*uint64(sarW), uint64(t.Height)*uint64(sarH)) //nolint:gosec // sizes are positive
}

// maxFrameTime is the longest a picture is believed to present by its
// stream's nominal rate, minFrameTime the shortest.
const (
	maxFrameTime = time.Second
	minFrameTime = time.Second / 480
)

// frameTime is num ticks of a clock at rate Hz as a picture's duration,
// zero where it is none.
func frameTime(num, rate uint64) time.Duration {
	if rate == 0 || num > 1<<32 {
		return 0
	}
	d := ticksToTime(int64(num), rate)
	if d < minFrameTime || d > maxFrameTime {
		return 0
	}
	return d
}

// appendNALs appends the NAL units of an Annex B access unit, each
// behind its length, without those skip names.
func appendNALs(dst, unit []byte, skip func(unit []byte) bool) []byte {
	startUnits(unit, func(_ int, n []byte) bool {
		n = bytes.TrimRight(n, "\x00")
		if len(n) > 0 && !skip(n) {
			dst = binary.BigEndian.AppendUint32(dst, uint32(len(n))) //nolint:gosec // maxAccessUnit bounds it
			dst = append(dst, n...)
		}
		return true
	})
	return dst
}

// appendParameterSet appends a parameter set with its 16-bit length, as
// avcC and hvcC hold them.
func appendParameterSet(dst, unit []byte) []byte {
	dst = binary.BigEndian.AppendUint16(dst, uint16(len(unit))) //nolint:gosec // maxParameterSet bounds it
	return append(dst, unit...)
}

const (
	// maxParameterSet is the longest an avcC or hvcC record can hold.
	maxParameterSet = 1<<16 - 1

	h264NALPartitionA  = 2
	h264NALSEI         = 6
	h264NALEndOfSeq    = 10
	h264NALEndOfStream = 11
	h264NALFiller      = 12
	h264NALPrefix      = 14
	h264NALReserved    = 18
	h264MaxSPS         = 31
	h264MaxPPS         = 255

	seiRecoveryPoint = 6
)

// h264Syntax is H.264 in the byte stream format (ITU-T H.264, Annex B).
type h264Syntax struct {
	sps    [32]*nal.H264SPS
	pps    [256]*nal.H264PPS
	spsRaw [32][]byte
	ppsRaw [256][]byte
	// read is the picture parameter set last parsed.
	read nal.H264PPS
	rbsp []byte

	// slice is the header of the slice role read last, last that of the
	// picture's last slice, each with its NAL unit's first byte; known
	// is false where the parameter sets it names have not come.
	slice, last         nal.H264SliceHeader
	sliceByte, lastByte byte
	sliceKnown, known   bool
	key, second         bool
	// active is the SPS of the last keyframe.
	active *nal.H264SPS
}

func (h *h264Syntax) reset() { h.key, h.second, h.known = false, false, false }

func (h *h264Syntax) role(unit []byte) unitRole {
	unit = bytes.TrimRight(unit, "\x00")
	if len(unit) < 2 {
		return unitInside
	}
	switch t := nal.H264Type(unit); t {
	case nal.H264NALSPS, nal.H264NALPPS:
		h.parameters(unit)
		return unitHeader
	case nal.H264NALSlice, h264NALPartitionA, nal.H264NALIDR:
		return h.sliceRole(unit)
	case h264NALSEI, nal.H264NALAUD:
		return unitHeader
	default:
		if t >= h264NALPrefix && t <= h264NALReserved {
			return unitHeader
		}
	}
	return unitInside
}

// parameters keeps an SPS or PPS that reads.
func (h *h264Syntax) parameters(unit []byte) {
	if len(unit) > maxParameterSet {
		return
	}
	if nal.H264Type(unit) == nal.H264NALSPS {
		for i, raw := range h.spsRaw {
			if bytes.Equal(raw, unit) && h.sps[i] != nil {
				return
			}
		}
		h.rbsp = nal.Unescape(h.rbsp[:0], unit[1:])
		s := &nal.H264SPS{}
		if s.Parse(h.rbsp) == nil {
			h.sps[s.ID], h.spsRaw[s.ID] = s, bytes.Clone(unit)
		}
		return
	}
	h.rbsp = nal.Unescape(h.rbsp[:0], unit[1:])
	p := &h.read
	if p.Parse(h.rbsp, &h.sps) != nil {
		return
	}
	if h.pps[p.ID] == nil {
		h.pps[p.ID] = &nal.H264PPS{}
	}
	*h.pps[p.ID] = *p
	h.ppsRaw[p.ID] = append(h.ppsRaw[p.ID][:0], unit...)
}

// sliceRole tells a slice that starts a picture from one that goes on
// with it (7.4.1.2.4), and the second field of a frame.
func (h *h264Syntax) sliceRole(unit []byte) unitRole {
	h.rbsp = nal.Unescape(h.rbsp[:0], unit[1:min(len(unit), 1+sliceHeaderBytes)])
	h.sliceByte = unit[0]
	h.sliceKnown = h.slice.Parse(h.rbsp, unit[0], &h.pps, &h.sps) == nil
	if !h.sliceKnown || !h.known {
		if (h.sliceKnown || h.slice.ParseType(h.rbsp) == nil) && h.slice.FirstMbInSlice == 0 {
			return unitPicture
		}
		return unitInside
	}
	a, b := &h.last, &h.slice
	idrA, idrB := h.lastByte&0x1f == nal.H264NALIDR, h.sliceByte&0x1f == nal.H264NALIDR
	refA, refB := h.lastByte>>5&3 != 0, h.sliceByte>>5&3 != 0
	if !h.second && a.FieldPic && b.FieldPic && a.BottomField != b.BottomField && a.FrameNum == b.FrameNum && refA == refB && !idrB {
		return unitSecond
	}
	if a.FrameNum != b.FrameNum || a.PPSID != b.PPSID || a.FieldPic != b.FieldPic || a.BottomField != b.BottomField ||
		refA != refB || idrA != idrB || idrA && a.IDRPicID != b.IDRPicID ||
		a.PicOrderCntLsb != b.PicOrderCntLsb || a.DeltaPicOrderCntBottom != b.DeltaPicOrderCntBottom || a.DeltaPicOrderCnt != b.DeltaPicOrderCnt {
		return unitPicture
	}
	return unitInside
}

func (h *h264Syntax) add(unit []byte, role unitRole) {
	unit = bytes.TrimRight(unit, "\x00")
	if len(unit) < 2 {
		return
	}
	switch t := nal.H264Type(unit); t {
	case h264NALSEI:
		h.rbsp = nal.Unescape(h.rbsp[:0], unit[1:])
		h.key = h.key || seiHolds(h.rbsp, seiRecoveryPoint)
	case nal.H264NALSlice, h264NALPartitionA, nal.H264NALIDR:
		if role == unitPicture || role == unitSecond {
			h.last, h.lastByte, h.known = h.slice, h.sliceByte, h.sliceKnown
			h.second = role == unitSecond
		}
		h.key = h.key || t == nal.H264NALIDR
	}
}

// seiHolds reports whether an SEI message (7.3.2.3) of rbsp is of the
// payload type.
func seiHolds(rbsp []byte, payload int) bool {
	for len(rbsp) > 2 {
		var v [2]int
		for i := range v {
			for len(rbsp) > 0 && rbsp[0] == 0xff {
				v[i], rbsp = v[i]+0xff, rbsp[1:]
			}
			if len(rbsp) == 0 {
				return false
			}
			v[i], rbsp = v[i]+int(rbsp[0]), rbsp[1:]
		}
		if v[1] > len(rbsp) {
			return false
		}
		if v[0] == payload {
			return true
		}
		rbsp = rbsp[v[1]:]
	}
	return false
}

func (h *h264Syntax) half() bool { return h.known && h.last.FieldPic && !h.second }

func (h *h264Syntax) finish(u *accessUnit) {
	u.stamp = u.start
	u.key = h.key && h.known
	if h.known {
		s := h.sps[h.pps[h.last.PPSID].SPSID]
		if u.key {
			h.active = s
		}
		if v := &s.VUI; v.TimingInfoPresent {
			u.duration = frameTime(2*uint64(v.NumUnitsInTick), uint64(v.TimeScale))
		}
		if s.PicOrderCntType == 0 {
			u.order = pictureOrder{
				position: int(h.last.PicOrderCntLsb), span: 2, modulo: 1 << s.Log2MaxPicOrderCntLsb,
				restart: h.lastByte&0x1f == nal.H264NALIDR, disposable: h.lastByte&0x60 == 0,
			}
			if h.second {
				u.order.position &^= 1
			}
		}
	}
	h.reset()
}

func (h *h264Syntax) describe(t *Track) bool {
	s := h.active
	if s == nil {
		return false
	}
	t.Kind, t.Codec = Video, H264
	x0, y0, x1, y1 := s.CropRect()
	t.Width, t.Height = x1-x0, y1-y0
	if v := &s.VUI; s.VUIPresent {
		t.setPixelAspect(v.AspectRatioIdc, v.SarWidth, v.SarHeight)
		t.ColorPrimaries, t.TransferCharacteristics, t.MatrixCoefficients = uint16(v.ColourPrimaries), uint16(v.TransferCharacteristics), uint16(v.MatrixCoefficients)
		t.FullRange = v.FullRange
	}
	t.Config = h.avcC()
	return true
}

// avcC is the AVCDecoderConfigurationRecord (ISO/IEC 14496-15, 5.3.3.1)
// of the parameter sets that came.
func (h *h264Syntax) avcC() []byte {
	s := h.active
	b := []byte{1, s.ProfileIdc, s.Constraints, s.LevelIdc, 0xfc | (nalLengthSize - 1), 0xe0}
	for _, raw := range h.spsRaw {
		if raw != nil && b[5]&0x1f < h264MaxSPS {
			b[5]++
			b = appendParameterSet(b, raw)
		}
	}
	count := len(b)
	b = append(b, 0)
	for _, raw := range h.ppsRaw {
		if raw != nil && b[count] < h264MaxPPS {
			b[count]++
			b = appendParameterSet(b, raw)
		}
	}
	if nal.H264HighProfile(s.ProfileIdc) {
		b = append(b, 0xfc|s.ChromaFormatIdc, 0xf8|s.BitDepthLumaMinus8, 0xf8|s.BitDepthChromaMinus8, 0)
	}
	return b
}

// render leaves out the delimiters and filler MP4 files have none of.
func (h *h264Syntax) render(dst, unit []byte) []byte {
	return appendNALs(dst, unit, func(n []byte) bool {
		t := nal.H264Type(n)
		return t == nal.H264NALAUD || t == h264NALEndOfSeq || t == h264NALEndOfStream || t == h264NALFiller
	})
}

const (
	hevcHeaderSize      = 2
	hevcNALVCLMax       = 31
	hevcNALEndOfSeq     = 36
	hevcNALEndOfStream  = 37
	hevcNALFiller       = 38
	hevcNALSEIPrefix    = 39
	hevcNALReservedA    = 41
	hevcNALReservedB    = 44
	hevcNALUnspecifiedA = 48
	hevcNALUnspecifiedB = 55
	// hevcPTLSize is a profile_tier_level's general part.
	hevcPTLSize = 12
)

// hevcSyntax is H.265 in the byte stream format (ITU-T H.265, Annex B).
type hevcSyntax struct {
	vps    [16]*nal.HEVCVPS
	sps    [16]*nal.HEVCSPS
	pps    [64]*nal.HEVCPPS
	vpsRaw [16][]byte
	spsRaw [16][]byte
	ppsRaw [64][]byte
	// read is the picture parameter set last parsed.
	read nal.HEVCPPS
	rbsp []byte

	slice     nal.HEVCSliceHeader
	sliceType uint8
	known     bool
	key       bool
	// disposable is set for a picture order counts do not wrap around:
	// any but a reference picture of the lowest layer (8.3.1).
	disposable bool
	active     *nal.HEVCSPS
}

func (h *hevcSyntax) reset() { h.key, h.known = false, false }

func (h *hevcSyntax) half() bool { return false }

func (h *hevcSyntax) role(unit []byte) unitRole {
	unit = bytes.TrimRight(unit, "\x00")
	if len(unit) < hevcHeaderSize+1 || unit[0]&1 != 0 || unit[1]>>3 != 0 {
		return unitInside
	}
	switch t := nal.HEVCType(unit); {
	case t <= hevcNALVCLMax:
		if unit[hevcHeaderSize]&0x80 != 0 {
			return unitPicture
		}
	case t >= nal.HEVCNALVPS && t <= nal.HEVCNALPPS:
		h.parameters(unit)
		return unitHeader
	case t == nal.HEVCNALAUD, t == hevcNALSEIPrefix, t >= hevcNALReservedA && t <= hevcNALReservedB, t >= hevcNALUnspecifiedA && t <= hevcNALUnspecifiedB:
		return unitHeader
	}
	return unitInside
}

// parameters keeps a parameter set that reads.
func (h *hevcSyntax) parameters(unit []byte) {
	if len(unit) > maxParameterSet {
		return
	}
	h.rbsp = nal.Unescape(h.rbsp[:0], unit[hevcHeaderSize:])
	switch nal.HEVCType(unit) {
	case nal.HEVCNALVPS:
		if slices.ContainsFunc(h.vpsRaw[:], func(raw []byte) bool { return bytes.Equal(raw, unit) }) {
			return
		}
		v := &nal.HEVCVPS{}
		if v.Parse(h.rbsp) == nil {
			h.vps[v.ID], h.vpsRaw[v.ID] = v, bytes.Clone(unit)
		}
	case nal.HEVCNALSPS:
		for i, raw := range h.spsRaw {
			if h.sps[i] != nil && bytes.Equal(raw, unit) {
				return
			}
		}
		s := &nal.HEVCSPS{}
		if s.Parse(h.rbsp) == nil {
			h.sps[s.ID], h.spsRaw[s.ID] = s, bytes.Clone(unit)
		}
	default:
		p := &h.read
		if p.Parse(h.rbsp, &h.sps) != nil {
			return
		}
		if h.pps[p.ID] == nil {
			h.pps[p.ID] = &nal.HEVCPPS{}
		}
		*h.pps[p.ID] = *p
		h.ppsRaw[p.ID] = append(h.ppsRaw[p.ID][:0], unit...)
	}
}

func (h *hevcSyntax) add(unit []byte, role unitRole) {
	if role != unitPicture {
		return
	}
	h.sliceType = nal.HEVCType(unit)
	h.rbsp = nal.Unescape(h.rbsp[:0], unit[hevcHeaderSize:min(len(unit), hevcHeaderSize+sliceHeaderBytes)])
	h.known = h.slice.Parse(h.rbsp, h.sliceType, &h.pps, &h.sps) == nil
	h.key = h.sliceType >= nal.HEVCNALBLAWLP && h.sliceType <= nal.HEVCNALIRAPMax
	h.disposable = nal.HEVCTemporalID(unit) != 0 || h.sliceType < nal.HEVCNALBLAWLP && h.sliceType&1 == 0 ||
		h.sliceType >= nal.HEVCNALRADLN && h.sliceType <= nal.HEVCNALRASLR
}

func (h *hevcSyntax) finish(u *accessUnit) {
	u.stamp = u.start
	u.key = h.key && h.known
	if h.known {
		s := h.sps[h.pps[h.slice.PPSID].SPSID]
		if u.key {
			h.active = s
		}
		if v := &s.VUI; v.TimingInfoPresent {
			u.duration = frameTime(uint64(v.NumUnitsInTick), uint64(v.TimeScale))
		} else if v := h.vps[s.VPSID]; v != nil && v.TimingInfoPresent {
			u.duration = frameTime(uint64(v.NumUnitsInTick), uint64(v.TimeScale))
		}
		u.order = pictureOrder{
			position: int(h.slice.PicOrderCntLsb), span: 1, modulo: 1 << s.Log2MaxPocLsb,
			restart: u.key && h.sliceType != nal.HEVCNALCRA, disposable: h.disposable,
		}
	}
	h.reset()
}

func (h *hevcSyntax) describe(t *Track) bool {
	s := h.active
	if s == nil {
		return false
	}
	t.Kind, t.Codec = Video, H265
	x0, y0, x1, y1 := s.CropRect()
	t.Width, t.Height = x1-x0, y1-y0
	if v := &s.VUI; s.VUIPresent {
		t.setPixelAspect(v.AspectRatioIdc, v.SarWidth, v.SarHeight)
		t.ColorPrimaries, t.TransferCharacteristics, t.MatrixCoefficients = uint16(v.ColourPrimaries), uint16(v.TransferCharacteristics), uint16(v.MatrixCoeffs)
		t.FullRange = v.FullRange
	}
	t.Config = h.hvcC()
	return true
}

// hvcC is the HEVCDecoderConfigurationRecord (ISO/IEC 14496-15,
// 8.3.3.1) of the parameter sets that came.
func (h *hevcSyntax) hvcC() []byte {
	s := h.active
	h.rbsp = nal.Unescape(h.rbsp[:0], h.spsRaw[s.ID][hevcHeaderSize:])
	b := append([]byte{1}, h.rbsp[1:1+hevcPTLSize]...)
	nested := byte(0)
	if s.TemporalIDNesting {
		nested = 1
	}
	b = append(b, 0xf0, 0, 0xfc, 0xfc|s.ChromaFormatIdc, 0xf8|s.BitDepthLumaMinus8, 0xf8|s.BitDepthChromaMinus8, 0, 0,
		(s.MaxSubLayersMinus1+1)<<3|nested<<2|(nalLengthSize-1), 0)
	arrays := len(b) - 1
	for i, sets := range [3][][]byte{h.vpsRaw[:], h.spsRaw[:], h.ppsRaw[:]} {
		count := len(b) + 2
		b = append(b, 0x80|(nal.HEVCNALVPS+byte(i)), 0, 0)
		for _, raw := range sets {
			if raw != nil {
				b[count]++
				b = appendParameterSet(b, raw)
			}
		}
		b[arrays]++
	}
	return b
}

func (h *hevcSyntax) render(dst, unit []byte) []byte {
	return appendNALs(dst, unit, func(n []byte) bool {
		t := nal.HEVCType(n)
		return t == nal.HEVCNALAUD || t == hevcNALEndOfSeq || t == hevcNALEndOfStream || t == hevcNALFiller
	})
}

// The start codes of MPEG-1 and MPEG-2 video (ISO/IEC 13818-2, Table
// 6-1), and the extensions read.
const (
	mpeg2Picture   = 0x00
	mpeg2UserData  = 0xb2
	mpeg2Sequence  = 0xb3
	mpeg2Extension = 0xb5
	mpeg2GOP       = 0xb8

	mpeg2SequenceExtension = 1
	mpeg2DisplayExtension  = 2
	mpeg2CodingExtension   = 8

	mpeg2TopField    = 1
	mpeg2BottomField = 2
	mpeg2Frame       = 3

	mpeg2IntraPicture = 1
	// mpeg2References is what the temporal references wrap at.
	mpeg2References = 1024
)

var (
	// mpeg2Rates are the frame rates of frame_rate_code.
	mpeg2Rates = [9][2]uint64{1: {24000, 1001}, 2: {24, 1}, 3: {25, 1}, 4: {30000, 1001}, 5: {30, 1}, 6: {50, 1}, 7: {60000, 1001}, 8: {60, 1}}
	// mpeg2Aspects are the display aspects of aspect_ratio_information.
	mpeg2Aspects = [5][2]int{2: {4, 3}, 3: {16, 9}, 4: {221, 100}}
	// mpeg1PelAspects are MPEG-1's (ISO/IEC 11172-2, 2.4.3.2): the height
	// of a sample by its width, in ten thousandths.
	mpeg1PelAspects = [15]uint64{1: 10000, 2: 6735, 3: 7031, 4: 7615, 5: 8055, 6: 8437, 7: 8935, 8: 9157, 9: 9815, 10: 10255, 11: 10695, 12: 10950, 13: 11575, 14: 12015}
)

// mpeg2SequenceHeader is what a sequence header and its extensions say.
type mpeg2SequenceHeader struct {
	width, height int
	aspect        int
	rateCode      int
	rateN, rateD  uint64
	mpeg2         bool
	progressive   bool
	// primaries, transfer and matrix are the display extension's codes.
	primaries, transfer, matrix uint16
}

// parseMPEG2Sequence reads a sequence header (6.2.2.1), b from its start
// code's last byte.
func parseMPEG2Sequence(b []byte) (s mpeg2SequenceHeader, ok bool) {
	if len(b) < 8 || b[0] != mpeg2Sequence {
		return s, false
	}
	s = mpeg2SequenceHeader{
		width: int(b[1])<<4 | int(b[2]>>4), height: int(b[2]&15)<<8 | int(b[3]),
		aspect: int(b[4] >> 4), rateCode: int(b[4] & 15), rateN: 1, rateD: 1,
	}
	return s, s.width > 0 && s.height > 0 && s.aspect > 0 && s.aspect < len(mpeg1PelAspects) &&
		s.rateCode > 0 && s.rateCode < len(mpeg2Rates) && b[7]&0x20 != 0
}

// mpeg2Syntax is MPEG-1 and MPEG-2 video.
type mpeg2Syntax struct {
	sequence, active  mpeg2SequenceHeader
	known             bool
	header            bool
	kind, reference   int
	newReference      int
	structure         int
	second, group     bool
	topFirst, repeats bool
}

func (m *mpeg2Syntax) reset() {
	m.header, m.kind, m.reference, m.structure = false, 0, 0, mpeg2Frame
	m.second, m.group, m.topFirst, m.repeats = false, false, false, false
}

func (m *mpeg2Syntax) half() bool { return false }

func (m *mpeg2Syntax) role(unit []byte) unitRole {
	if len(unit) == 0 {
		return unitInside
	}
	switch unit[0] {
	case mpeg2Sequence, mpeg2GOP:
		return unitHeader
	case mpeg2Picture:
		if len(unit) < 3 {
			return unitInside
		}
		m.newReference = int(unit[1])<<2 | int(unit[2]>>6)
		if m.kind != 0 && m.structure != mpeg2Frame && !m.second && m.newReference == m.reference {
			return unitSecond
		}
		return unitPicture
	}
	return unitInside
}

func (m *mpeg2Syntax) add(unit []byte, role unitRole) {
	switch {
	case role == unitSecond:
		m.second = true
	case role == unitPicture:
		m.reference, m.kind = m.newReference, int(unit[2]>>3&7)
	case len(unit) == 0:
	case unit[0] == mpeg2Sequence:
		if s, ok := parseMPEG2Sequence(unit); ok {
			m.sequence, m.known, m.header = s, true, true
		}
	case unit[0] == mpeg2GOP:
		m.group = true
	case unit[0] == mpeg2Extension:
		m.extension(unit[1:])
	}
}

func (m *mpeg2Syntax) extension(b []byte) {
	if len(b) == 0 {
		return
	}
	s := &m.sequence
	switch id := b[0] >> 4; {
	case id == mpeg2SequenceExtension && len(b) >= 6 && m.known && m.kind == 0:
		s.mpeg2 = true
		s.progressive = b[1]&8 != 0
		s.width |= int(b[1]&1)<<13 | int(b[2]>>7)<<12
		s.height |= int(b[2]>>5&3) << 12
		s.rateN, s.rateD = uint64(b[5]>>5&3)+1, uint64(b[5]&31)+1
	case id == mpeg2DisplayExtension && len(b) >= 5 && m.known && m.kind == 0:
		if b[0]&1 != 0 {
			s.primaries, s.transfer, s.matrix = uint16(b[1]), uint16(b[2]), uint16(b[3])
		}
	case id == mpeg2CodingExtension && len(b) >= 5 && m.kind != 0 && !m.second:
		m.structure = int(b[2] & 3)
		m.topFirst, m.repeats = b[3]&0x80 != 0, b[3]&2 != 0
	}
}

func (m *mpeg2Syntax) finish(u *accessUnit) {
	u.key = m.known && m.header && m.kind == mpeg2IntraPicture
	if u.key {
		m.active = m.sequence
	}
	if m.known {
		s := &m.sequence
		rate := mpeg2Rates[s.rateCode]
		fields := uint64(2)
		switch {
		case m.structure != mpeg2Frame:
		case s.progressive && m.repeats && m.topFirst:
			fields = 6
		case s.progressive && m.repeats:
			fields = 4
		case m.repeats:
			fields = 3
		}
		u.duration = frameTime(fields*rate[1]*s.rateD, 2*rate[0]*s.rateN)
	}
	u.order = pictureOrder{position: m.reference, span: 1, modulo: mpeg2References, restart: m.group}
	m.reset()
}

func (m *mpeg2Syntax) describe(t *Track) bool {
	s := &m.active
	if s.width == 0 {
		return false
	}
	t.Kind, t.Codec, t.CodecName = Video, MPEG2, "MPEG-1 video"
	t.Width, t.Height = s.width, s.height
	w, h := uint64(s.width), uint64(s.height) //nolint:gosec // sizes of 14 bits
	switch {
	case !s.mpeg2:
		t.AspectX, t.AspectY = reducedAspect(w*10000, h*mpeg1PelAspects[s.aspect])
	case s.aspect == 1:
		t.AspectX, t.AspectY = reducedAspect(w, h)
	case s.aspect < len(mpeg2Aspects):
		t.AspectX, t.AspectY = mpeg2Aspects[s.aspect][0], mpeg2Aspects[s.aspect][1]
	}
	if s.mpeg2 {
		t.CodecName = "MPEG-2 video"
	}
	t.ColorPrimaries, t.TransferCharacteristics, t.MatrixCoefficients = s.primaries, s.transfer, s.matrix
	return true
}

func (m *mpeg2Syntax) render(dst, unit []byte) []byte { return append(dst, unit...) }

// The start codes of MPEG-4 Part 2 (ISO/IEC 14496-2, Table 6-3).
const (
	mpeg4ObjectMax = 0x1f
	mpeg4LayerMin  = 0x20
	mpeg4LayerMax  = 0x2f
	mpeg4Sequence  = 0xb0
	mpeg4UserData  = 0xb2
	mpeg4GOV       = 0xb3
	mpeg4Visual    = 0xb5
	mpeg4VOP       = 0xb6

	mpeg4PixelAspectExtended = 15
)

// mpeg4Syntax is MPEG-4 Part 2 Visual.
type mpeg4Syntax struct {
	// config gathers the headers up to the first picture, whose layer
	// said the rest.
	config, active []byte
	width, height  int
	sarW, sarH     uint16
	sarIdc         uint8
	duration       time.Duration
	intra, layer   bool
	picture        bool
}

func (m *mpeg4Syntax) reset() {
	m.config = m.config[:0]
	m.intra, m.layer, m.picture = false, false, false
}

func (m *mpeg4Syntax) half() bool { return false }

func (m *mpeg4Syntax) role(unit []byte) unitRole {
	if len(unit) < 2 && (len(unit) == 0 || unit[0] > mpeg4ObjectMax) {
		return unitInside
	}
	switch c := unit[0]; {
	case c == mpeg4VOP:
		return unitPicture
	case c <= mpeg4LayerMax, c == mpeg4Sequence, c == mpeg4Visual, c == mpeg4GOV:
		return unitHeader
	}
	return unitInside
}

func (m *mpeg4Syntax) add(unit []byte, role unitRole) {
	if len(unit) == 0 {
		return
	}
	switch c := unit[0]; {
	case role == unitPicture:
		m.intra, m.picture = unit[1]>>6 == 0, true
		return
	case c >= mpeg4LayerMin && c <= mpeg4LayerMax:
		m.layer = m.parseLayer(unit[1:]) || m.layer
	case c == mpeg4GOV || c == mpeg4UserData && m.picture:
		return
	}
	if !m.picture {
		m.config = append(append(m.config, 0, 0, 1), unit...)
	}
}

// parseLayer reads a video object layer's header (6.2.3) up to its size.
func (m *mpeg4Syntax) parseLayer(b []byte) bool {
	var r msb.Reader
	r.Reset(b)
	r.Skip(1 + 8)
	version := 1
	if r.Flag() {
		version = r.Int(4)
		r.Skip(3)
	}
	sarIdc, sarW, sarH := r.Int(4), 0, 0
	if sarIdc == mpeg4PixelAspectExtended {
		sarIdc, sarW, sarH = pixelAspectExtended, r.Int(8), r.Int(8)
	}
	if r.Flag() {
		r.Skip(2 + 1)
		if r.Flag() {
			// The bit rate, buffer size and occupancy, with their markers.
			r.Skip(79)
		}
	}
	shape := r.Int(2)
	if shape == 3 && version != 1 {
		r.Skip(4)
	}
	r.Skip(1)
	resolution := r.Int(16)
	r.Skip(1)
	increment := 0
	if r.Flag() {
		n := uint(1)
		for 1<<n < resolution {
			n++
		}
		increment = r.Int(n)
	}
	if shape != 0 || resolution == 0 {
		return false
	}
	r.Skip(1)
	width := r.Int(13)
	r.Skip(1)
	height := r.Int(13)
	if r.Overrun() || width == 0 || height == 0 {
		return false
	}
	m.width, m.height = width, height
	m.sarIdc, m.sarW, m.sarH = uint8(sarIdc), uint16(sarW), uint16(sarH)
	m.duration = frameTime(uint64(increment), uint64(resolution)) //nolint:gosec // of 16 bits
	return true
}

func (m *mpeg4Syntax) finish(u *accessUnit) {
	u.stamp = u.start
	u.key = m.intra && m.width > 0
	u.duration = m.duration
	if m.layer && m.intra {
		m.active = append(m.active[:0], m.config...)
	}
	m.reset()
}

func (m *mpeg4Syntax) describe(t *Track) bool {
	if m.active == nil {
		return false
	}
	t.Kind, t.Codec, t.Config = Video, MPEG4, bytes.Clone(m.active)
	t.Width, t.Height = m.width, m.height
	// The codes of pixel aspects are the first of H.273's.
	if m.sarIdc <= 5 || m.sarIdc == pixelAspectExtended {
		t.setPixelAspect(m.sarIdc, m.sarW, m.sarH)
	}
	return true
}

func (m *mpeg4Syntax) render(dst, unit []byte) []byte { return append(dst, unit...) }

// The start codes of VC-1's advanced profile (SMPTE 421M, Annex E).
const (
	vc1Frame    = 0x0d
	vc1Entry    = 0x0e
	vc1Sequence = 0x0f
	// vc1Advanced is the profile code of the only one with start codes.
	vc1Advanced = 3
	vc1Name     = "WVC1"
)

// vc1Syntax is VC-1 of the advanced profile.
type vc1Syntax struct {
	sequence, entry []byte
	rbsp            []byte
	width, height   int
	sarIdc          uint8
	sarW, sarH      uint16
	color           [3]uint16
	duration        time.Duration
	key, ready      bool
}

func (v *vc1Syntax) reset() { v.key = false }

func (v *vc1Syntax) half() bool { return false }

func (v *vc1Syntax) role(unit []byte) unitRole {
	if len(unit) < 2 {
		return unitInside
	}
	switch unit[0] {
	case vc1Sequence, vc1Entry:
		return unitHeader
	case vc1Frame:
		return unitPicture
	}
	return unitInside
}

func (v *vc1Syntax) add(unit []byte, _ unitRole) {
	if len(unit) == 0 {
		return
	}
	switch unit[0] {
	case vc1Sequence:
		if v.parseSequence(unit) {
			v.sequence = append(append(v.sequence[:0], 0, 0, 1), unit...)
		}
	case vc1Entry:
		v.entry, v.key = append(append(v.entry[:0], 0, 0, 1), unit...), len(v.sequence) > 0
	}
}

// parseSequence reads an advanced profile sequence header (6.1).
func (v *vc1Syntax) parseSequence(unit []byte) bool {
	v.rbsp = nal.Unescape(v.rbsp[:0], unit[1:])
	var r msb.Reader
	r.Reset(v.rbsp)
	if r.Int(2) != vc1Advanced {
		return false
	}
	// The level, chroma format, post-processing hints and its flag.
	r.Skip(3 + 2 + 3 + 5 + 1)
	width, height := 2*(r.Int(12)+1), 2*(r.Int(12)+1)
	// Pulldown, interlacing, frame counters, interpolation, a reserved
	// bit and segmented frames.
	r.Skip(6)
	var sarIdc uint8
	var sarW, sarH uint16
	var color [3]uint16
	var duration time.Duration
	if r.Flag() {
		r.Skip(14 + 14)
		if r.Flag() {
			if sarIdc = uint8(r.Read(4)); sarIdc == 15 { //nolint:gosec // of 4 bits
				sarIdc, sarW, sarH = pixelAspectExtended, uint16(r.Read(8)+1), uint16(r.Read(8)+1) //nolint:gosec // of 8 bits
			}
		}
		if r.Flag() {
			if r.Flag() {
				duration = frameTime(32, r.Read(16)+1)
			} else {
				rate, by := [8]uint64{0, 24, 25, 30, 50, 60, 48, 72}[r.Read(8)&7], r.Read(4)
				switch by {
				case 1:
					duration = frameTime(1000, rate*1000)
				case 2:
					duration = frameTime(1001, rate*1000)
				}
			}
		}
		if r.Flag() {
			for i := range color {
				color[i] = uint16(r.Read(8)) //nolint:gosec // of 8 bits
			}
		}
	}
	if r.Overrun() {
		return false
	}
	v.width, v.height, v.sarIdc, v.sarW, v.sarH, v.color, v.duration = width, height, sarIdc, sarW, sarH, color, duration
	return true
}

func (v *vc1Syntax) finish(u *accessUnit) {
	u.stamp, u.key, u.duration = u.start, v.key, v.duration
	v.ready = v.ready || v.key
	v.reset()
}

func (v *vc1Syntax) describe(t *Track) bool {
	if !v.ready {
		return false
	}
	t.Kind, t.Codec, t.CodecName = Video, VC1, vc1Name
	t.Config = append(bytes.Clone(v.sequence), v.entry...)
	t.Width, t.Height = v.width, v.height
	t.setPixelAspect(v.sarIdc, v.sarW, v.sarH)
	t.ColorPrimaries, t.TransferCharacteristics, t.MatrixCoefficients = v.color[0], v.color[1], v.color[2]
	return true
}

func (v *vc1Syntax) render(dst, unit []byte) []byte { return append(dst, unit...) }

// sniffVideo is the framer of the video stream b is of, nil while
// nothing in it tells: MPEG-1 and MPEG-2 by a sequence header, MPEG-4 by
// its sequence or a layer right behind its object, H.264 and H.265 by an
// SPS that reads.
func sniffVideo(b []byte) framer {
	var found framer
	var rbsp []byte
	object := false
	startUnits(b, func(at int, unit []byte) bool {
		whole := at+startCodeSize+len(unit) < len(b)
		if len(unit) == 0 {
			return true
		}
		_, sequence := parseMPEG2Sequence(unit)
		n := bytes.TrimRight(unit, "\x00")
		switch c := unit[0]; {
		case sequence:
			found = newStartCodes(&mpeg2Syntax{})
		case c == mpeg4Sequence && len(unit) == 2, object && c >= mpeg4LayerMin && c <= mpeg4LayerMax && whole:
			found = newStartCodes(&mpeg4Syntax{})
		case whole && len(n) > 4 && n[0]&0x9f == nal.H264NALSPS && nal.H264RefIdc(n) != 0:
			rbsp = nal.Unescape(rbsp[:0], n[1:])
			if h264Profile(rbsp[0]) && rbsp[1]&3 == 0 && new(nal.H264SPS).Parse(rbsp) == nil {
				found = newStartCodes(&h264Syntax{})
			}
		case whole && len(n) > hevcHeaderSize+hevcPTLSize && n[0] == nal.HEVCNALSPS<<1 && n[1] == 1:
			rbsp = nal.Unescape(rbsp[:0], n[hevcHeaderSize:])
			if new(nal.HEVCSPS).Parse(rbsp) == nil {
				found = newStartCodes(&hevcSyntax{})
			}
		}
		object = unit[0] <= mpeg4ObjectMax && len(unit) == 1
		return found == nil
	})
	return found
}

// h264Profile reports whether idc is a profile of H.264's (Annex A).
func h264Profile(idc byte) bool {
	const baseline, main, extended = 66, 77, 88
	return idc == baseline || idc == main || idc == extended || nal.H264HighProfile(idc)
}
