// Package obu is dav1d 1.5.3's src/getbits.c and the header parsing of
// src/obu.c: sequence and frame headers, read into the types of
// include/dav1d/headers.h.
package obu

import (
	"errors"
	"fmt"
	"math"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

// Error is a constant error of the header parser.
type Error string

func (e Error) Error() string { return string(e) }

// ErrOverrun is a header that reads past the end of its OBU.
const ErrOverrun = Error("overrun in OBU bit buffer")

// CheckTrailingBits is dav1d's check_trailing_bits.
func CheckTrailingBits(gb *GetBits, strict bool) error {
	trailingOneBit := gb.Bit()
	if gb.Error {
		return ErrOverrun
	}
	if !strict {
		return nil
	}
	if !trailingOneBit || gb.state != 0 {
		return errors.New("trailing bits are not a one followed by zeros")
	}
	rest := gb.data[gb.pos:]
	for _, b := range rest {
		if b != 0 {
			return errors.New("non-zero bytes after the trailing bits")
		}
	}
	return nil
}

// ParseSequenceHeader is dav1d's parse_seq_hdr.
func ParseSequenceHeader(hdr *SequenceHeader, gb *GetBits, strict bool) error {
	*hdr = SequenceHeader{}
	hdr.Profile = uint8(gb.Bits(3))
	if hdr.Profile > 2 {
		return fmt.Errorf("profile %d is reserved", hdr.Profile)
	}
	hdr.StillPicture = gb.Bit()
	hdr.ReducedStillPictureHeader = gb.Bit()
	if hdr.ReducedStillPictureHeader && !hdr.StillPicture {
		return errors.New("reduced still picture header on a sequence that is not a still picture")
	}
	if hdr.ReducedStillPictureHeader {
		hdr.NumOperatingPoints = 1
		hdr.OperatingPoints[0].MajorLevel = uint8(gb.Bits(3))
		hdr.OperatingPoints[0].MinorLevel = uint8(gb.Bits(2))
		hdr.OperatingPoints[0].InitialDisplayDelay = 10
	} else {
		hdr.TimingInfoPresent = gb.Bit()
		if hdr.TimingInfoPresent {
			hdr.NumUnitsInTick = gb.Bits(32)
			hdr.TimeScale = gb.Bits(32)
			if strict && (hdr.NumUnitsInTick == 0 || hdr.TimeScale == 0) {
				return errors.New("timing info with a zero tick or time scale")
			}
			hdr.EqualPictureInterval = gb.Bit()
			if hdr.EqualPictureInterval {
				n := gb.Vlc()
				if n == math.MaxUint32 {
					return errors.New("num_ticks_per_picture out of range")
				}
				hdr.NumTicksPerPicture = n + 1
			}
			hdr.DecoderModelInfoPresent = gb.Bit()
			if hdr.DecoderModelInfoPresent {
				hdr.EncoderDecoderBufferDelayLength = int(gb.Bits(5)) + 1
				hdr.NumUnitsInDecodingTick = gb.Bits(32)
				if strict && hdr.NumUnitsInDecodingTick == 0 {
					return errors.New("decoder model with a zero decoding tick")
				}
				hdr.BufferRemovalDelayLength = int(gb.Bits(5)) + 1
				hdr.FramePresentationDelayLength = int(gb.Bits(5)) + 1
			}
		}
		hdr.DisplayModelInfoPresent = gb.Bit()
		hdr.NumOperatingPoints = int(gb.Bits(5)) + 1
		for i := range hdr.NumOperatingPoints {
			op := &hdr.OperatingPoints[i]
			op.Idc = uint16(gb.Bits(12))
			if op.Idc != 0 && (op.Idc&0xff == 0 || op.Idc&0xf00 == 0) {
				return fmt.Errorf("operating point %d: idc %#x selects no temporal or no spatial layer", i, op.Idc)
			}
			op.MajorLevel = 2 + uint8(gb.Bits(3))
			op.MinorLevel = uint8(gb.Bits(2))
			if op.MajorLevel > 3 {
				op.Tier = uint8(gb.Bits(1))
			}
			if hdr.DecoderModelInfoPresent {
				op.DecoderModelParamPresent = gb.Bit()
				if op.DecoderModelParamPresent {
					opi := &hdr.OperatingParameterInfo[i]
					opi.DecoderBufferDelay = gb.Bits(hdr.EncoderDecoderBufferDelayLength)
					opi.EncoderBufferDelay = gb.Bits(hdr.EncoderDecoderBufferDelayLength)
					opi.LowDelayMode = gb.Bit()
				}
			}
			if hdr.DisplayModelInfoPresent {
				op.DisplayModelParamPresent = gb.Bit()
			}
			if op.DisplayModelParamPresent {
				op.InitialDisplayDelay = uint8(gb.Bits(4)) + 1
			} else {
				op.InitialDisplayDelay = 10
			}
		}
	}
	hdr.WidthNBits = int(gb.Bits(4)) + 1
	hdr.HeightNBits = int(gb.Bits(4)) + 1
	hdr.MaxWidth = int(gb.Bits(hdr.WidthNBits)) + 1
	hdr.MaxHeight = int(gb.Bits(hdr.HeightNBits)) + 1
	if !hdr.ReducedStillPictureHeader {
		hdr.FrameIDNumbersPresent = gb.Bit()
		if hdr.FrameIDNumbersPresent {
			hdr.DeltaFrameIDNBits = int(gb.Bits(4)) + 2
			hdr.FrameIDNBits = int(gb.Bits(3)) + hdr.DeltaFrameIDNBits + 1
		}
	}
	hdr.SB128 = gb.Bit()
	hdr.FilterIntra = gb.Bit()
	hdr.IntraEdgeFilter = gb.Bit()
	if hdr.ReducedStillPictureHeader {
		hdr.ScreenContentTools = levels.Adaptive
		hdr.ForceIntegerMv = levels.Adaptive
	} else {
		hdr.InterIntra = gb.Bit()
		hdr.MaskedCompound = gb.Bit()
		hdr.WarpedMotion = gb.Bit()
		hdr.DualFilter = gb.Bit()
		hdr.OrderHint = gb.Bit()
		if hdr.OrderHint {
			hdr.JntComp = gb.Bit()
			hdr.RefFrameMvs = gb.Bit()
		}
		hdr.ScreenContentTools = adaptiveBoolean(gb)
		if hdr.ScreenContentTools != levels.Off {
			hdr.ForceIntegerMv = adaptiveBoolean(gb)
		} else {
			hdr.ForceIntegerMv = levels.Adaptive
		}
		if hdr.OrderHint {
			hdr.OrderHintNBits = int(gb.Bits(3)) + 1
		}
	}
	hdr.SuperRes = gb.Bit()
	hdr.Cdef = gb.Bit()
	hdr.Restoration = gb.Bit()

	hdr.Hbd = uint8(gb.Bits(1))
	if hdr.Profile == 2 && hdr.Hbd != 0 {
		hdr.Hbd += uint8(gb.Bits(1))
	}
	if hdr.Profile != 1 {
		hdr.Monochrome = gb.Bit()
	}
	hdr.ColorDescriptionPresent = gb.Bit()
	if hdr.ColorDescriptionPresent {
		hdr.Pri = levels.ColorPrimaries(gb.Bits(8))
		hdr.Trc = levels.TransferCharacteristics(gb.Bits(8))
		hdr.Mtrx = levels.MatrixCoefficients(gb.Bits(8))
	} else {
		hdr.Pri = levels.ColorPriUnknown
		hdr.Trc = levels.TrcUnknown
		hdr.Mtrx = levels.MCUnknown
	}
	switch {
	case hdr.Monochrome:
		hdr.ColorRange = gb.Bit()
		hdr.Layout = levels.PixelLayoutI400
		hdr.SsHor, hdr.SsVer = 1, 1
		hdr.Chr = levels.ChrUnknown
	case hdr.Pri == levels.ColorPriBT709 && hdr.Trc == levels.TrcSRGB && hdr.Mtrx == levels.MCIdentity:
		hdr.Layout = levels.PixelLayoutI444
		hdr.ColorRange = true
		if hdr.Profile != 1 && !(hdr.Profile == 2 && hdr.Hbd == 2) {
			return fmt.Errorf("sRGB 4:4:4 in profile %d at %d bits", hdr.Profile, hdr.BitDepth())
		}
	default:
		hdr.ColorRange = gb.Bit()
		switch hdr.Profile {
		case 0:
			hdr.Layout = levels.PixelLayoutI420
			hdr.SsHor, hdr.SsVer = 1, 1
		case 1:
			hdr.Layout = levels.PixelLayoutI444
		case 2:
			if hdr.Hbd == 2 {
				hdr.SsHor = int(gb.Bits(1))
				if hdr.SsHor != 0 {
					hdr.SsVer = int(gb.Bits(1))
				}
			} else {
				hdr.SsHor = 1
			}
			switch {
			case hdr.SsHor == 0:
				hdr.Layout = levels.PixelLayoutI444
			case hdr.SsVer != 0:
				hdr.Layout = levels.PixelLayoutI420
			default:
				hdr.Layout = levels.PixelLayoutI422
			}
		}
		if hdr.SsHor&hdr.SsVer != 0 {
			hdr.Chr = levels.ChromaSamplePosition(gb.Bits(2))
		} else {
			hdr.Chr = levels.ChrUnknown
		}
	}
	if strict && hdr.Mtrx == levels.MCIdentity && hdr.Layout != levels.PixelLayoutI444 {
		return errors.New("identity matrix coefficients on subsampled chroma")
	}
	if !hdr.Monochrome {
		hdr.SeparateUVDeltaQ = gb.Bit()
	}
	hdr.FilmGrainPresent = gb.Bit()
	return CheckTrailingBits(gb, strict)
}

func adaptiveBoolean(gb *GetBits) levels.AdaptiveBoolean {
	if gb.Bit() {
		return levels.Adaptive
	}
	return levels.AdaptiveBoolean(gb.Bits(1))
}

// PocDiff is dav1d's get_poc_diff: poc0 - poc1 in order hint arithmetic.
func PocDiff(orderHintNBits, poc0, poc1 int) int {
	if orderHintNBits == 0 {
		return 0
	}
	mask := 1 << (orderHintNBits - 1)
	diff := poc0 - poc1
	return diff&(mask-1) - diff&mask
}

func superResWidth(hdr *FrameHeader, seq *SequenceHeader, gb *GetBits) {
	hdr.SuperRes.Enabled = seq.SuperRes && gb.Bit()
	if hdr.SuperRes.Enabled {
		d := 9 + int(gb.Bits(3))
		hdr.SuperRes.WidthScaleDenominator = d
		hdr.Width[0] = max((hdr.Width[1]*8+d>>1)/d, min(16, hdr.Width[1]))
	} else {
		hdr.SuperRes.WidthScaleDenominator = 8
		hdr.Width[0] = hdr.Width[1]
	}
}

func readFrameSize(hdr *FrameHeader, seq *SequenceHeader, refs *[levels.NumRefFrames]*FrameHeader, gb *GetBits, useRef bool) error {
	if useRef {
		for i := range levels.RefsPerFrame {
			if !gb.Bit() {
				continue
			}
			ref := refs[hdr.Refidx[i]]
			if ref == nil {
				return fmt.Errorf("frame size from reference %d, which slot %d does not hold", i, hdr.Refidx[i])
			}
			hdr.Width[1] = ref.Width[1]
			hdr.Height = ref.Height
			hdr.RenderWidth = ref.RenderWidth
			hdr.RenderHeight = ref.RenderHeight
			superResWidth(hdr, seq, gb)
			return nil
		}
	}
	if hdr.FrameSizeOverride {
		hdr.Width[1] = int(gb.Bits(seq.WidthNBits)) + 1
		hdr.Height = int(gb.Bits(seq.HeightNBits)) + 1
	} else {
		hdr.Width[1] = seq.MaxWidth
		hdr.Height = seq.MaxHeight
	}
	superResWidth(hdr, seq, gb)
	hdr.HaveRenderSize = gb.Bit()
	if hdr.HaveRenderSize {
		hdr.RenderWidth = int(gb.Bits(16)) + 1
		hdr.RenderHeight = int(gb.Bits(16)) + 1
	} else {
		hdr.RenderWidth = hdr.Width[1]
		hdr.RenderHeight = hdr.Height
	}
	return nil
}

func tileLog2(sz, tgt int) int {
	k := 0
	for sz<<k < tgt {
		k++
	}
	return k
}

var defaultModeRefDeltas = levels.LoopfilterModeRefDeltas{
	RefDelta: [levels.TotalRefsPerFrame]int8{1, 0, 0, 0, -1, 0, -1, -1},
}

// ParseFrameHeader is dav1d's parse_frame_hdr. hdr comes zeroed but for
// TemporalID and SpatialID; refs are the frame headers the reference slots
// hold, nil for an empty slot.
func ParseFrameHeader(hdr *FrameHeader, seq *SequenceHeader, refs *[levels.NumRefFrames]*FrameHeader, gb *GetBits, strict bool) error {
	if !seq.ReducedStillPictureHeader {
		hdr.ShowExistingFrame = gb.Bit()
	}
	if hdr.ShowExistingFrame {
		hdr.ExistingFrameIdx = int(gb.Bits(3))
		if seq.DecoderModelInfoPresent && !seq.EqualPictureInterval {
			hdr.FramePresentationDelay = gb.Bits(seq.FramePresentationDelayLength)
		}
		if seq.FrameIDNumbersPresent {
			hdr.FrameID = gb.Bits(seq.FrameIDNBits)
			ref := refs[hdr.ExistingFrameIdx]
			if ref == nil || ref.FrameID != hdr.FrameID {
				return fmt.Errorf("shown existing frame %d does not have frame id %d", hdr.ExistingFrameIdx, hdr.FrameID)
			}
		}
		return nil
	}
	if seq.ReducedStillPictureHeader {
		hdr.FrameType = levels.FrameTypeKey
		hdr.ShowFrame = true
	} else {
		hdr.FrameType = levels.FrameType(gb.Bits(2))
		hdr.ShowFrame = gb.Bit()
	}
	if hdr.ShowFrame {
		if seq.DecoderModelInfoPresent && !seq.EqualPictureInterval {
			hdr.FramePresentationDelay = gb.Bits(seq.FramePresentationDelayLength)
		}
		hdr.ShowableFrame = hdr.FrameType != levels.FrameTypeKey
	} else {
		hdr.ShowableFrame = gb.Bit()
	}
	hdr.ErrorResilientMode = (hdr.FrameType == levels.FrameTypeKey && hdr.ShowFrame) ||
		hdr.FrameType == levels.FrameTypeSwitch || seq.ReducedStillPictureHeader || gb.Bit()
	hdr.DisableCdfUpdate = gb.Bit()
	if seq.ScreenContentTools == levels.Adaptive {
		hdr.AllowScreenContentTools = gb.Bit()
	} else {
		hdr.AllowScreenContentTools = seq.ScreenContentTools == levels.On
	}
	if hdr.AllowScreenContentTools {
		if seq.ForceIntegerMv == levels.Adaptive {
			hdr.ForceIntegerMv = gb.Bit()
		} else {
			hdr.ForceIntegerMv = seq.ForceIntegerMv == levels.On
		}
	}
	if hdr.FrameType.IsKeyOrIntra() {
		hdr.ForceIntegerMv = true
	}
	if seq.FrameIDNumbersPresent {
		hdr.FrameID = gb.Bits(seq.FrameIDNBits)
	}
	if !seq.ReducedStillPictureHeader {
		hdr.FrameSizeOverride = hdr.FrameType == levels.FrameTypeSwitch || gb.Bit()
	}
	if seq.OrderHint {
		hdr.FrameOffset = int(gb.Bits(seq.OrderHintNBits))
	}
	if !hdr.ErrorResilientMode && hdr.FrameType.IsInterOrSwitch() {
		hdr.PrimaryRefFrame = int(gb.Bits(3))
	} else {
		hdr.PrimaryRefFrame = levels.PrimaryRefNone
	}
	if seq.DecoderModelInfoPresent {
		hdr.BufferRemovalTimePresent = gb.Bit()
		if hdr.BufferRemovalTimePresent {
			for i := range seq.NumOperatingPoints {
				seqop := &seq.OperatingPoints[i]
				if !seqop.DecoderModelParamPresent {
					continue
				}
				inTemporal := (seqop.Idc>>hdr.TemporalID)&1 != 0
				inSpatial := (seqop.Idc>>(hdr.SpatialID+8))&1 != 0
				if seqop.Idc == 0 || (inTemporal && inSpatial) {
					hdr.BufferRemovalTime[i] = gb.Bits(seq.BufferRemovalDelayLength)
				}
			}
		}
	}

	if hdr.FrameType.IsKeyOrIntra() {
		if hdr.FrameType == levels.FrameTypeKey && hdr.ShowFrame {
			hdr.RefreshFrameFlags = 0xff
		} else {
			hdr.RefreshFrameFlags = uint8(gb.Bits(8))
		}
		if hdr.RefreshFrameFlags != 0xff && hdr.ErrorResilientMode && seq.OrderHint {
			for range 8 {
				gb.Bits(seq.OrderHintNBits)
			}
		}
		if strict && hdr.FrameType == levels.FrameTypeIntra && hdr.RefreshFrameFlags == 0xff {
			return errors.New("intra-only frame refreshes every reference slot")
		}
		if err := readFrameSize(hdr, seq, refs, gb, false); err != nil {
			return err
		}
		if hdr.AllowScreenContentTools && !hdr.SuperRes.Enabled {
			hdr.AllowIntrabc = gb.Bit()
		}
	} else {
		if hdr.FrameType == levels.FrameTypeSwitch {
			hdr.RefreshFrameFlags = 0xff
		} else {
			hdr.RefreshFrameFlags = uint8(gb.Bits(8))
		}
		if hdr.ErrorResilientMode && seq.OrderHint {
			for range 8 {
				gb.Bits(seq.OrderHintNBits)
			}
		}
		if seq.OrderHint {
			hdr.FrameRefShortSignaling = gb.Bit()
			if hdr.FrameRefShortSignaling {
				if err := shortSignaling(hdr, seq, refs, gb); err != nil {
					return err
				}
			}
		}
		for i := range levels.RefsPerFrame {
			if !hdr.FrameRefShortSignaling {
				hdr.Refidx[i] = int8(gb.Bits(3))
			}
			if seq.FrameIDNumbersPresent {
				delta := gb.Bits(seq.DeltaFrameIDNBits) + 1
				refFrameID := (hdr.FrameID + 1<<seq.FrameIDNBits - delta) & (1<<seq.FrameIDNBits - 1)
				ref := refs[hdr.Refidx[i]]
				if ref == nil || ref.FrameID != refFrameID {
					return fmt.Errorf("reference %d: slot %d does not hold frame id %d", i, hdr.Refidx[i], refFrameID)
				}
			}
		}
		useRef := !hdr.ErrorResilientMode && hdr.FrameSizeOverride
		if err := readFrameSize(hdr, seq, refs, gb, useRef); err != nil {
			return err
		}
		if !hdr.ForceIntegerMv {
			hdr.Hp = gb.Bit()
		}
		if gb.Bit() {
			hdr.SubpelFilterMode = levels.FilterSwitchable
		} else {
			hdr.SubpelFilterMode = levels.FilterMode(gb.Bits(2))
		}
		hdr.SwitchableMotionMode = gb.Bit()
		if !hdr.ErrorResilientMode && seq.RefFrameMvs && seq.OrderHint && hdr.FrameType.IsInterOrSwitch() {
			hdr.UseRefFrameMvs = gb.Bit()
		}
	}

	if !seq.ReducedStillPictureHeader && !hdr.DisableCdfUpdate {
		hdr.RefreshContext = !gb.Bit()
	}

	if err := parseTiling(hdr, seq, gb); err != nil {
		return err
	}
	parseQuant(hdr, seq, gb)
	if err := parseSegmentation(hdr, refs, gb); err != nil {
		return err
	}

	if hdr.Quant.Yac != 0 {
		hdr.DeltaQ.Present = gb.Bit()
		if hdr.DeltaQ.Present {
			hdr.DeltaQ.ResLog2 = int(gb.Bits(2))
			if !hdr.AllowIntrabc {
				hdr.DeltaLf.Present = gb.Bit()
				if hdr.DeltaLf.Present {
					hdr.DeltaLf.ResLog2 = int(gb.Bits(2))
					hdr.DeltaLf.Multi = gb.Bit()
				}
			}
		}
	}

	q := &hdr.Quant
	deltaLossless := q.YdcDelta == 0 && q.UdcDelta == 0 && q.UacDelta == 0 && q.VdcDelta == 0 && q.VacDelta == 0
	hdr.AllLossless = true
	for i := range levels.MaxSegments {
		qidx := q.Yac
		if hdr.Segmentation.Enabled {
			qidx = min(max(q.Yac+int(hdr.Segmentation.SegData.D[i].DeltaQ), 0), 255)
		}
		hdr.Segmentation.Qidx[i] = uint8(qidx)
		hdr.Segmentation.Lossless[i] = qidx == 0 && deltaLossless
		hdr.AllLossless = hdr.AllLossless && hdr.Segmentation.Lossless[i]
	}

	if err := parseLoopfilter(hdr, seq, refs, gb); err != nil {
		return err
	}

	if !hdr.AllLossless && seq.Cdef && !hdr.AllowIntrabc {
		hdr.Cdef.Damping = int(gb.Bits(2)) + 3
		hdr.Cdef.NBits = int(gb.Bits(2))
		for i := range 1 << hdr.Cdef.NBits {
			hdr.Cdef.YStrength[i] = uint8(gb.Bits(6))
			if !seq.Monochrome {
				hdr.Cdef.UVStrength[i] = uint8(gb.Bits(6))
			}
		}
	}

	if (!hdr.AllLossless || hdr.SuperRes.Enabled) && seq.Restoration && !hdr.AllowIntrabc {
		parseRestoration(hdr, seq, gb)
	}

	if !hdr.AllLossless {
		if gb.Bit() {
			hdr.TxfmMode = levels.TxSwitchable
		} else {
			hdr.TxfmMode = levels.TxLargest
		}
	}
	if hdr.FrameType.IsInterOrSwitch() {
		hdr.SwitchableCompRefs = gb.Bit()
	}
	if hdr.SwitchableCompRefs && hdr.FrameType.IsInterOrSwitch() && seq.OrderHint {
		if err := skipModeRefs(hdr, seq, refs); err != nil {
			return err
		}
	}
	if hdr.SkipModeAllowed {
		hdr.SkipModeEnabled = gb.Bit()
	}
	if !hdr.ErrorResilientMode && hdr.FrameType.IsInterOrSwitch() && seq.WarpedMotion {
		hdr.WarpMotion = gb.Bit()
	}
	hdr.ReducedTxtpSet = gb.Bit()

	if err := parseGmv(hdr, refs, gb); err != nil {
		return err
	}
	if seq.FilmGrainPresent && (hdr.ShowFrame || hdr.ShowableFrame) {
		if err := parseFilmGrain(hdr, seq, refs, gb); err != nil {
			return err
		}
	}
	return nil
}

func shortSignaling(hdr *FrameHeader, seq *SequenceHeader, refs *[levels.NumRefFrames]*FrameHeader, gb *GetBits) error {
	hdr.Refidx[0] = int8(gb.Bits(3))
	hdr.Refidx[1], hdr.Refidx[2] = -1, -1
	hdr.Refidx[3] = int8(gb.Bits(3))

	var frameOffset [8]int
	earliestRef := -1
	earliestOffset := math.MaxInt
	for i := range 8 {
		if refs[i] == nil {
			return fmt.Errorf("short reference signaling with reference slot %d empty", i)
		}
		diff := PocDiff(seq.OrderHintNBits, refs[i].FrameOffset, hdr.FrameOffset)
		frameOffset[i] = diff
		if diff < earliestOffset {
			earliestOffset = diff
			earliestRef = i
		}
	}
	const used = math.MinInt32
	frameOffset[hdr.Refidx[0]] = used
	frameOffset[hdr.Refidx[3]] = used

	refidx := -1
	latestOffset := 0
	for i := range 8 {
		if hint := frameOffset[i]; hint >= latestOffset {
			latestOffset = hint
			refidx = i
		}
	}
	if refidx >= 0 {
		frameOffset[refidx] = used
	}
	hdr.Refidx[6] = int8(refidx)

	for i := 4; i < 6; i++ {
		earliest := uint32(0xff)
		refidx = -1
		for j := range 8 {
			if hint := uint32(int32(frameOffset[j])); hint < earliest {
				earliest = hint
				refidx = j
			}
		}
		if refidx >= 0 {
			frameOffset[refidx] = used
		}
		hdr.Refidx[i] = int8(refidx)
	}

	for i := 1; i < 7; i++ {
		refidx = int(hdr.Refidx[i])
		if refidx >= 0 {
			continue
		}
		latest := ^uint32(0xff)
		for j := range 8 {
			if hint := uint32(int32(frameOffset[j])); hint >= latest {
				latest = hint
				refidx = j
			}
		}
		if refidx >= 0 {
			frameOffset[refidx] = used
			hdr.Refidx[i] = int8(refidx)
		} else {
			hdr.Refidx[i] = int8(earliestRef)
		}
	}
	return nil
}

func parseTiling(hdr *FrameHeader, seq *SequenceHeader, gb *GetBits) error {
	t := &hdr.Tiling
	t.Uniform = gb.Bit()
	sb128 := 0
	if seq.SB128 {
		sb128 = 1
	}
	sbszMin1 := 64<<sb128 - 1
	sbszLog2 := 6 + sb128
	sbw := (hdr.Width[0] + sbszMin1) >> sbszLog2
	sbh := (hdr.Height + sbszMin1) >> sbszLog2
	maxTileWidthSB := 4096 >> sbszLog2
	maxTileAreaSB := 4096 * 2304 >> (2 * sbszLog2)
	t.MinLog2Cols = tileLog2(maxTileWidthSB, sbw)
	t.MaxLog2Cols = tileLog2(1, min(sbw, levels.MaxTileCols))
	t.MaxLog2Rows = tileLog2(1, min(sbh, levels.MaxTileRows))
	minLog2Tiles := max(tileLog2(maxTileAreaSB, sbw*sbh), t.MinLog2Cols)
	if t.Uniform {
		for t.Log2Cols = t.MinLog2Cols; t.Log2Cols < t.MaxLog2Cols && gb.Bit(); t.Log2Cols++ {
		}
		tileW := 1 + (sbw-1)>>t.Log2Cols
		t.Cols = 0
		for sbx := 0; sbx < sbw; sbx += tileW {
			t.ColStartSB[t.Cols] = uint16(sbx)
			t.Cols++
		}
		t.MinLog2Rows = max(minLog2Tiles-t.Log2Cols, 0)
		for t.Log2Rows = t.MinLog2Rows; t.Log2Rows < t.MaxLog2Rows && gb.Bit(); t.Log2Rows++ {
		}
		tileH := 1 + (sbh-1)>>t.Log2Rows
		t.Rows = 0
		for sby := 0; sby < sbh; sby += tileH {
			t.RowStartSB[t.Rows] = uint16(sby)
			t.Rows++
		}
	} else {
		t.Cols = 0
		widestTile := 0
		maxArea := sbw * sbh
		for sbx := 0; sbx < sbw && t.Cols < levels.MaxTileCols; t.Cols++ {
			tileWidthSB := min(sbw-sbx, maxTileWidthSB)
			tileW := 1
			if tileWidthSB > 1 {
				tileW = 1 + int(gb.Uniform(uint32(tileWidthSB)))
			}
			t.ColStartSB[t.Cols] = uint16(sbx)
			sbx += tileW
			widestTile = max(widestTile, tileW)
		}
		t.Log2Cols = tileLog2(1, t.Cols)
		if minLog2Tiles != 0 {
			maxArea >>= minLog2Tiles + 1
		}
		maxTileHeightSB := max(maxArea/widestTile, 1)
		t.Rows = 0
		for sby := 0; sby < sbh && t.Rows < levels.MaxTileRows; t.Rows++ {
			tileHeightSB := min(sbh-sby, maxTileHeightSB)
			tileH := 1
			if tileHeightSB > 1 {
				tileH = 1 + int(gb.Uniform(uint32(tileHeightSB)))
			}
			t.RowStartSB[t.Rows] = uint16(sby)
			sby += tileH
		}
		t.Log2Rows = tileLog2(1, t.Rows)
	}
	t.ColStartSB[t.Cols] = uint16(sbw)
	t.RowStartSB[t.Rows] = uint16(sbh)
	if t.Log2Cols != 0 || t.Log2Rows != 0 {
		t.Update = int(gb.Bits(t.Log2Cols + t.Log2Rows))
		if t.Update >= t.Cols*t.Rows {
			return fmt.Errorf("context update tile %d of %d tiles", t.Update, t.Cols*t.Rows)
		}
		t.NBytes = int(gb.Bits(2)) + 1
	}
	return nil
}

func deltaQ(gb *GetBits) int {
	if gb.Bit() {
		return int(gb.SBits(7))
	}
	return 0
}

func parseQuant(hdr *FrameHeader, seq *SequenceHeader, gb *GetBits) {
	q := &hdr.Quant
	q.Yac = int(gb.Bits(8))
	q.YdcDelta = deltaQ(gb)
	if !seq.Monochrome {
		diffUVDelta := seq.SeparateUVDeltaQ && gb.Bit()
		q.UdcDelta = deltaQ(gb)
		q.UacDelta = deltaQ(gb)
		if diffUVDelta {
			q.VdcDelta = deltaQ(gb)
			q.VacDelta = deltaQ(gb)
		} else {
			q.VdcDelta = q.UdcDelta
			q.VacDelta = q.UacDelta
		}
	}
	q.Qm = gb.Bit()
	if q.Qm {
		q.QmY = int(gb.Bits(4))
		q.QmU = int(gb.Bits(4))
		if seq.SeparateUVDeltaQ {
			q.QmV = int(gb.Bits(4))
		} else {
			q.QmV = q.QmU
		}
	}
}

func primaryRef(hdr *FrameHeader, refs *[levels.NumRefFrames]*FrameHeader, what string) (*FrameHeader, error) {
	slot := hdr.Refidx[hdr.PrimaryRefFrame]
	ref := refs[slot]
	if ref == nil {
		return nil, fmt.Errorf("%s from primary reference slot %d, which is empty", what, slot)
	}
	return ref, nil
}

func parseSegmentation(hdr *FrameHeader, refs *[levels.NumRefFrames]*FrameHeader, gb *GetBits) error {
	s := &hdr.Segmentation
	s.Enabled = gb.Bit()
	if !s.Enabled {
		for i := range levels.MaxSegments {
			s.SegData.D[i].Ref = -1
		}
		return nil
	}
	if hdr.PrimaryRefFrame == levels.PrimaryRefNone {
		s.UpdateMap = true
		s.UpdateData = true
	} else {
		s.UpdateMap = gb.Bit()
		if s.UpdateMap {
			s.Temporal = gb.Bit()
		}
		s.UpdateData = gb.Bit()
	}
	if !s.UpdateData {
		ref, err := primaryRef(hdr, refs, "segmentation data")
		if err != nil {
			return err
		}
		s.SegData = ref.Segmentation.SegData
		return nil
	}
	sd := &s.SegData
	sd.LastActiveSegID = -1
	for i := range levels.MaxSegments {
		seg := &sd.D[i]
		if gb.Bit() {
			seg.DeltaQ = int16(gb.SBits(9))
			sd.LastActiveSegID = int8(i)
		}
		if gb.Bit() {
			seg.DeltaLfYV = int8(gb.SBits(7))
			sd.LastActiveSegID = int8(i)
		}
		if gb.Bit() {
			seg.DeltaLfYH = int8(gb.SBits(7))
			sd.LastActiveSegID = int8(i)
		}
		if gb.Bit() {
			seg.DeltaLfU = int8(gb.SBits(7))
			sd.LastActiveSegID = int8(i)
		}
		if gb.Bit() {
			seg.DeltaLfV = int8(gb.SBits(7))
			sd.LastActiveSegID = int8(i)
		}
		if gb.Bit() {
			seg.Ref = int8(gb.Bits(3))
			sd.LastActiveSegID = int8(i)
			sd.Preskip = true
		} else {
			seg.Ref = -1
		}
		seg.Skip = gb.Bit()
		if seg.Skip {
			sd.LastActiveSegID = int8(i)
			sd.Preskip = true
		}
		seg.Globalmv = gb.Bit()
		if seg.Globalmv {
			sd.LastActiveSegID = int8(i)
			sd.Preskip = true
		}
	}
	return nil
}

func parseLoopfilter(hdr *FrameHeader, seq *SequenceHeader, refs *[levels.NumRefFrames]*FrameHeader, gb *GetBits) error {
	lf := &hdr.Loopfilter
	if hdr.AllLossless || hdr.AllowIntrabc {
		lf.ModeRefDeltaEnabled = true
		lf.ModeRefDeltaUpdate = true
		lf.ModeRefDeltas = defaultModeRefDeltas
		return nil
	}
	lf.LevelY[0] = uint8(gb.Bits(6))
	lf.LevelY[1] = uint8(gb.Bits(6))
	if !seq.Monochrome && (lf.LevelY[0] != 0 || lf.LevelY[1] != 0) {
		lf.LevelU = uint8(gb.Bits(6))
		lf.LevelV = uint8(gb.Bits(6))
	}
	lf.Sharpness = uint8(gb.Bits(3))
	if hdr.PrimaryRefFrame == levels.PrimaryRefNone {
		lf.ModeRefDeltas = defaultModeRefDeltas
	} else {
		ref, err := primaryRef(hdr, refs, "loop filter deltas")
		if err != nil {
			return err
		}
		lf.ModeRefDeltas = ref.Loopfilter.ModeRefDeltas
	}
	lf.ModeRefDeltaEnabled = gb.Bit()
	if lf.ModeRefDeltaEnabled {
		lf.ModeRefDeltaUpdate = gb.Bit()
		if lf.ModeRefDeltaUpdate {
			for i := range 8 {
				if gb.Bit() {
					lf.ModeRefDeltas.RefDelta[i] = int8(gb.SBits(7))
				}
			}
			for i := range 2 {
				if gb.Bit() {
					lf.ModeRefDeltas.ModeDelta[i] = int8(gb.SBits(7))
				}
			}
		}
	}
	return nil
}

func parseRestoration(hdr *FrameHeader, seq *SequenceHeader, gb *GetBits) {
	r := &hdr.Restoration
	r.Type[0] = levels.RestorationType(gb.Bits(2))
	if !seq.Monochrome {
		r.Type[1] = levels.RestorationType(gb.Bits(2))
		r.Type[2] = levels.RestorationType(gb.Bits(2))
	}
	if r.Type[0] == levels.RestorationNone && r.Type[1] == levels.RestorationNone && r.Type[2] == levels.RestorationNone {
		r.UnitSize[0] = 8
		return
	}
	r.UnitSize[0] = 6
	if seq.SB128 {
		r.UnitSize[0]++
	}
	if gb.Bit() {
		r.UnitSize[0]++
		if !seq.SB128 {
			r.UnitSize[0] += int(gb.Bits(1))
		}
	}
	r.UnitSize[1] = r.UnitSize[0]
	if (r.Type[1] != levels.RestorationNone || r.Type[2] != levels.RestorationNone) && seq.SsHor == 1 && seq.SsVer == 1 {
		r.UnitSize[1] -= int(gb.Bits(1))
	}
}

func skipModeRefs(hdr *FrameHeader, seq *SequenceHeader, refs *[levels.NumRefFrames]*FrameHeader) error {
	nb := seq.OrderHintNBits
	poc := hdr.FrameOffset
	offBefore, offAfter := -1, -1
	offBeforeIdx, offAfterIdx := 0, 0
	for i := range levels.RefsPerFrame {
		ref := refs[hdr.Refidx[i]]
		if ref == nil {
			return fmt.Errorf("skip mode: reference %d's slot %d is empty", i, hdr.Refidx[i])
		}
		refpoc := ref.FrameOffset
		diff := PocDiff(nb, refpoc, poc)
		if diff > 0 {
			if offAfter < 0 || PocDiff(nb, offAfter, refpoc) > 0 {
				offAfter = refpoc
				offAfterIdx = i
			}
		} else if diff < 0 && (offBefore < 0 || PocDiff(nb, refpoc, offBefore) > 0) {
			offBefore = refpoc
			offBeforeIdx = i
		}
	}
	switch {
	case offBefore|offAfter >= 0:
		hdr.SkipModeRefs[0] = int8(min(offBeforeIdx, offAfterIdx))
		hdr.SkipModeRefs[1] = int8(max(offBeforeIdx, offAfterIdx))
		hdr.SkipModeAllowed = true
	case offBefore >= 0:
		offBefore2 := -1
		offBefore2Idx := 0
		for i := range levels.RefsPerFrame {
			refpoc := refs[hdr.Refidx[i]].FrameOffset
			if PocDiff(nb, refpoc, offBefore) < 0 {
				if offBefore2 < 0 || PocDiff(nb, refpoc, offBefore2) > 0 {
					offBefore2 = refpoc
					offBefore2Idx = i
				}
			}
		}
		if offBefore2 >= 0 {
			hdr.SkipModeRefs[0] = int8(min(offBeforeIdx, offBefore2Idx))
			hdr.SkipModeRefs[1] = int8(max(offBeforeIdx, offBefore2Idx))
			hdr.SkipModeAllowed = true
		}
	}
	return nil
}

func parseGmv(hdr *FrameHeader, refs *[levels.NumRefFrames]*FrameHeader, gb *GetBits) error {
	for i := range levels.RefsPerFrame {
		hdr.Gmv[i] = levels.DefaultWMParams
	}
	if !hdr.FrameType.IsInterOrSwitch() {
		return nil
	}
	for i := range levels.RefsPerFrame {
		g := &hdr.Gmv[i]
		switch {
		case !gb.Bit():
			g.Type = levels.WMTypeIdentity
		case gb.Bit():
			g.Type = levels.WMTypeRotZoom
		case gb.Bit():
			g.Type = levels.WMTypeTranslation
		default:
			g.Type = levels.WMTypeAffine
		}
		if g.Type == levels.WMTypeIdentity {
			continue
		}
		refGmv := &levels.DefaultWMParams
		if hdr.PrimaryRefFrame != levels.PrimaryRefNone {
			ref, err := primaryRef(hdr, refs, "global motion")
			if err != nil {
				return err
			}
			refGmv = &ref.Gmv[i]
		}
		mat := &g.Matrix
		refMat := &refGmv.Matrix
		var nbits, shift uint
		if g.Type >= levels.WMTypeRotZoom {
			mat[2] = 1<<16 + 2*int32(gb.Subexp(int((refMat[2]-1<<16)>>1), 12))
			mat[3] = 2 * int32(gb.Subexp(int(refMat[3]>>1), 12))
			nbits, shift = 12, 10
		} else {
			hp := uint(0)
			if !hdr.Hp {
				hp = 1
			}
			nbits, shift = 9-hp, 13+hp
		}
		if g.Type == levels.WMTypeAffine {
			mat[4] = 2 * int32(gb.Subexp(int(refMat[4]>>1), 12))
			mat[5] = 1<<16 + 2*int32(gb.Subexp(int((refMat[5]-1<<16)>>1), 12))
		} else {
			mat[4] = -mat[3]
			mat[5] = mat[2]
		}
		mat[0] = int32(gb.Subexp(int(refMat[0]>>shift), nbits)) * (1 << shift)
		mat[1] = int32(gb.Subexp(int(refMat[1]>>shift), nbits)) * (1 << shift)
	}
	return nil
}

func parseFilmGrain(hdr *FrameHeader, seq *SequenceHeader, refs *[levels.NumRefFrames]*FrameHeader, gb *GetBits) error {
	fg := &hdr.FilmGrain
	fg.Present = gb.Bit()
	if !fg.Present {
		return nil
	}
	seed := gb.Bits(16)
	fg.Update = hdr.FrameType != levels.FrameTypeInter || gb.Bit()
	if !fg.Update {
		refidx := int8(gb.Bits(3))
		found := false
		for _, r := range hdr.Refidx {
			if r == refidx {
				found = true
				break
			}
		}
		if !found || refs[refidx] == nil {
			return fmt.Errorf("film grain from slot %d, which is no reference of the frame", refidx)
		}
		fg.Data = refs[refidx].FilmGrain.Data
		fg.Data.Seed = seed
		return nil
	}
	d := &fg.Data
	d.Seed = seed
	d.NumYPoints = int(gb.Bits(4))
	if d.NumYPoints > 14 {
		return fmt.Errorf("film grain: %d luma points", d.NumYPoints)
	}
	for i := range d.NumYPoints {
		d.YPoints[i][0] = uint8(gb.Bits(8))
		if i != 0 && d.YPoints[i-1][0] >= d.YPoints[i][0] {
			return errors.New("film grain: luma points out of order")
		}
		d.YPoints[i][1] = uint8(gb.Bits(8))
	}
	if !seq.Monochrome {
		d.ChromaScalingFromLuma = gb.Bit()
	}
	if seq.Monochrome || d.ChromaScalingFromLuma || (seq.SsVer == 1 && seq.SsHor == 1 && d.NumYPoints == 0) {
		d.NumUVPoints = [2]int{}
	} else {
		for pl := range 2 {
			d.NumUVPoints[pl] = int(gb.Bits(4))
			if d.NumUVPoints[pl] > 10 {
				return fmt.Errorf("film grain: %d points for chroma plane %d", d.NumUVPoints[pl], pl+1)
			}
			for i := range d.NumUVPoints[pl] {
				d.UVPoints[pl][i][0] = uint8(gb.Bits(8))
				if i != 0 && d.UVPoints[pl][i-1][0] >= d.UVPoints[pl][i][0] {
					return fmt.Errorf("film grain: chroma plane %d points out of order", pl+1)
				}
				d.UVPoints[pl][i][1] = uint8(gb.Bits(8))
			}
		}
	}
	if seq.SsHor == 1 && seq.SsVer == 1 && (d.NumUVPoints[0] != 0) != (d.NumUVPoints[1] != 0) {
		return errors.New("film grain: one 4:2:0 chroma plane scaled and the other not")
	}
	d.ScalingShift = int(gb.Bits(2)) + 8
	d.ArCoeffLag = int(gb.Bits(2))
	numYPos := 2 * d.ArCoeffLag * (d.ArCoeffLag + 1)
	if d.NumYPoints != 0 {
		for i := range numYPos {
			d.ArCoeffsY[i] = int8(int(gb.Bits(8)) - 128)
		}
	}
	for pl := range 2 {
		if d.NumUVPoints[pl] == 0 && !d.ChromaScalingFromLuma {
			continue
		}
		numUVPos := numYPos
		if d.NumYPoints != 0 {
			numUVPos++
		}
		for i := range numUVPos {
			d.ArCoeffsUV[pl][i] = int8(int(gb.Bits(8)) - 128)
		}
		if d.NumYPoints == 0 {
			d.ArCoeffsUV[pl][numUVPos] = 0
		}
	}
	d.ArCoeffShift = uint64(gb.Bits(2)) + 6
	d.GrainScaleShift = int(gb.Bits(2))
	for pl := range 2 {
		if d.NumUVPoints[pl] != 0 {
			d.UVMult[pl] = int(gb.Bits(8)) - 128
			d.UVLumaMult[pl] = int(gb.Bits(8)) - 128
			d.UVOffset[pl] = int(gb.Bits(9)) - 256
		}
	}
	d.OverlapFlag = gb.Bit()
	d.ClipToRestrictedRange = gb.Bit()
	return nil
}
