// Package decode is the core of dav1d 1.5.3: the OBU loop and reference
// management of obu.c, lib.c and picture.c, the block syntax of decode.c,
// reconstruction (recon_tmpl.c), motion vector prediction (refmvs.c), the
// deblocking masks (lf_mask.c) and the drivers of the in-loop filters and
// film grain (*_apply_tmpl.c), decoding one frame at a time on the calling
// goroutine. All state lives in a Decoder.
package decode

import (
	"errors"
	"fmt"
	"math/bits"
	"sync"

	"github.com/stubbedev/lys/lib/parallel"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/cdf"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/obu"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/warpmv"
)

// Settings mirror the Dav1dSettings a caller chooses. FrameSizeLimit is
// the largest frame area, in pixels, the decoder takes; 0 is
// DefaultFrameSizeLimit. Threads is the most goroutines a frame decodes
// on, the caller's included, 0 for parallel.Background; with 1 everything runs on the calling goroutine.
type Settings struct {
	OperatingPoint int
	AllLayers      bool
	FrameSizeLimit int
	Threads        int
}

// DefaultFrameSizeLimit is libavif's default image size limit.
const DefaultFrameSizeLimit = 16384 * 16384

// refPicture is a reference slot's picture of either pixel type.
type refPicture interface {
	header() *obu.FrameHeader
	release()
	share() refPicture
}

func (p *picture[P]) header() *obu.FrameHeader { return p.frameHdr }
func (p *picture[P]) release()                 { p.unref() }
func (p *picture[P]) share() refPicture        { return p.ref() }

type refSlot struct {
	p        refPicture
	frameHdr *obu.FrameHeader
	segmap   *refBuf[uint8]
	refmvs   *refBuf[refmvsTemporalBlock]
	refpoc   [7]uint8
}

func (s *refSlot) clear() {
	if s.p != nil {
		s.p.release()
		s.p = nil
	}
	s.frameHdr = nil
	s.segmap.unref()
	s.segmap = nil
	s.refmvs.unref()
	s.refmvs = nil
}

type outPicture struct {
	p           refPicture
	newTemporal bool
}

func (o *outPicture) clear() {
	if o.p != nil {
		o.p.release()
	}
	*o = outPicture{}
}

type typedState[P levels.Pixel] struct {
	fc    frameContext[P]
	t     taskContext[P]
	tiles []*taskContext[P]
	dsp   dspContext[P]
	pics  picturePool[P]
}

// Decoder is dav1d's Dav1dContext for single-threaded decoding.
type Decoder struct {
	settings          Settings
	operatingPointIdc uint32
	maxSpatialID      int
	seqHdr            *obu.SequenceHeader
	frameHdr          *obu.FrameHeader
	tiles             []tileGroup
	nTiles            int
	refs              [levels.NumRefFrames]refSlot
	cdf               [levels.NumRefFrames]*refBuf[cdf.Context]
	cdfPool           bufPool[cdf.Context]
	segmapPool        bufPool[uint8]
	mvsPool           bufPool[refmvsTemporalBlock]
	out, cache        outPicture
	newTemporalUnit   bool
	in                []byte
	s8                *typedState[uint8]
	s16               *typedState[uint16]
	outPool           *OutputPool
}

// New returns a decoder with the given settings.
func New(s Settings) *Decoder {
	return &Decoder{settings: s, outPool: &OutputPool{}}
}

func stateOf[P levels.Pixel](d *Decoder) *typedState[P] {
	var zero P
	switch any(zero).(type) {
	case uint8:
		if d.s8 == nil {
			d.s8 = &typedState[uint8]{}
			d.s8.fc.lf.lastSharpness = -1
			d.s8.dsp.init()
		}
		return any(d.s8).(*typedState[P])
	default:
		if d.s16 == nil {
			d.s16 = &typedState[uint16]{}
			d.s16.fc.lf.lastSharpness = -1
			d.s16.dsp.init()
		}
		return any(d.s16).(*typedState[P])
	}
}

// Error is a constant error of the decoder.
type Error string

func (e Error) Error() string { return string(e) }

// ErrInvalidData wraps every error caused by the bitstream.
const ErrInvalidData = Error("invalid AV1 bitstream")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidData}, args...)...)
}

// SendData is dav1d_send_data: it queues data, a sequence of OBUs, and
// decodes it until a picture is ready or the data is consumed.
func (d *Decoder) SendData(data []byte) error {
	if len(d.in) != 0 {
		return errors.New("previous data not consumed")
	}
	d.in = data
	return d.genPicture()
}

// GetPicture is dav1d_get_picture: the next picture the queued data
// outputs, or nil when there is none.
func (d *Decoder) GetPicture() (*Output, error) {
	if err := d.genPicture(); err != nil {
		return nil, err
	}
	if !d.outputPictureReady(true) {
		return nil, nil
	}
	return d.outputImage()
}

func (d *Decoder) genPicture() error {
	if d.outputPictureReady(false) {
		return nil
	}
	for len(d.in) > 0 {
		n, err := d.parseObus(d.in)
		if err != nil {
			d.in = nil
			return err
		}
		d.in = d.in[n:]
		if d.outputPictureReady(false) {
			break
		}
	}
	return nil
}

func (d *Decoder) outputPictureReady(drain bool) bool {
	if !d.settings.AllLayers && d.maxSpatialID != 0 {
		switch {
		case d.out.p != nil && d.cache.p != nil:
			if d.maxSpatialID == d.cache.p.header().SpatialID || d.out.newTemporal {
				return true
			}
			d.cache.clear()
			d.cache, d.out = d.out, outPicture{}
			return false
		case d.cache.p != nil && drain:
			return true
		case d.out.p != nil:
			d.cache, d.out = d.out, outPicture{}
			return false
		}
	}
	return d.out.p != nil
}

func (d *Decoder) outputImage() (*Output, error) {
	in := &d.out
	if !d.settings.AllLayers && d.maxSpatialID != 0 {
		in = &d.cache
	}
	var o *Output
	switch p := in.p.(type) {
	case *picture[uint8]:
		o = emit(d, p)
	case *picture[uint16]:
		o = emit(d, p)
	}
	in.clear()
	if !d.settings.AllLayers && d.maxSpatialID != 0 && d.out.p != nil {
		d.cache, d.out = d.out, outPicture{}
	}
	return o, nil
}

// Close drops every reference the decoder holds.
func (d *Decoder) Close() {
	for i := range d.refs {
		d.refs[i].clear()
		d.cdf[i].unref()
		d.cdf[i] = nil
	}
	d.out.clear()
	d.cache.clear()
	d.in = nil
}

func (d *Decoder) parseTileHdr(gb *obu.GetBits) tileGroup {
	nTiles := d.frameHdr.Tiling.Cols * d.frameHdr.Tiling.Rows
	if nTiles > 1 && gb.Bit() {
		n := d.frameHdr.Tiling.Log2Cols + d.frameHdr.Tiling.Log2Rows
		return tileGroup{start: int(gb.Bits(n)), end: int(gb.Bits(n))}
	}
	return tileGroup{start: 0, end: nTiles - 1}
}

func (d *Decoder) refHeaders() *[levels.NumRefFrames]*obu.FrameHeader {
	var h [levels.NumRefFrames]*obu.FrameHeader
	for i := range d.refs {
		h[i] = d.refs[i].frameHdr
	}
	return &h
}

// parseObus is dav1d_parse_obus: it handles the first OBU of data and
// returns its length.
func (d *Decoder) parseObus(data []byte) (int, error) {
	var gb obu.GetBits
	gb.Init(data)
	gb.Bit()
	typ := levels.ObuType(gb.Bits(4))
	hasExtension := gb.Bit()
	hasLengthField := gb.Bit()
	gb.Bit()
	temporalID, spatialID := 0, 0
	if hasExtension {
		temporalID = int(gb.Bits(3))
		spatialID = int(gb.Bits(2))
		gb.Bits(3)
	}
	if hasLengthField {
		n := gb.Uleb128()
		if gb.Error {
			return 0, invalid("OBU header overruns the data")
		}
		if int64(n) > int64(len(data)-gb.BytePos()) {
			return 0, invalid("OBU of %d bytes in %d bytes of data", n, len(data)-gb.BytePos())
		}
		gb.SetEnd(int(n))
	}
	if gb.Error {
		return 0, invalid("OBU header overruns the data")
	}
	obuEnd := gb.Len()

	if typ != levels.ObuSeqHdr && typ != levels.ObuTD && hasExtension && d.operatingPointIdc != 0 {
		inTemporal := (d.operatingPointIdc>>temporalID)&1 != 0
		inSpatial := (d.operatingPointIdc>>(spatialID+8))&1 != 0
		if !inTemporal || !inSpatial {
			return obuEnd, nil
		}
	}

	switch typ {
	case levels.ObuSeqHdr:
		seq := &obu.SequenceHeader{}
		if err := obu.ParseSequenceHeader(seq, &gb, false); err != nil {
			return 0, fmt.Errorf("%w: sequence header: %w", ErrInvalidData, err)
		}
		if gb.BytePos() > obuEnd {
			return 0, invalid("sequence header overruns its OBU")
		}
		if d.settings.OperatingPoint >= seq.NumOperatingPoints {
			return 0, fmt.Errorf("operating point %d out of the sequence's %d", d.settings.OperatingPoint, seq.NumOperatingPoints)
		}
		d.operatingPointIdc = uint32(seq.OperatingPoints[d.settings.OperatingPoint].Idc)
		spatialMask := d.operatingPointIdc >> 8
		d.maxSpatialID = 0
		if spatialMask != 0 {
			d.maxSpatialID = bits.Len32(spatialMask) - 1
		}
		if d.seqHdr == nil {
			d.frameHdr = nil
		} else if !seq.SameSequence(d.seqHdr) {
			d.frameHdr = nil
			for i := range d.refs {
				d.refs[i].clear()
				d.cdf[i].unref()
				d.cdf[i] = nil
			}
		}
		d.seqHdr = seq
	case levels.ObuRedundantFrameHdr, levels.ObuFrame, levels.ObuFrameHdr:
		if typ == levels.ObuRedundantFrameHdr && d.frameHdr != nil {
			break
		}
		if d.seqHdr == nil {
			return 0, invalid("frame header before any sequence header")
		}
		hdr := &obu.FrameHeader{TemporalID: temporalID, SpatialID: spatialID}
		if err := obu.ParseFrameHeader(hdr, d.seqHdr, d.refHeaders(), &gb, false); err != nil {
			d.frameHdr = nil
			return 0, fmt.Errorf("%w: frame header: %w", ErrInvalidData, err)
		}
		d.frameHdr = hdr
		d.tiles = d.tiles[:0]
		d.nTiles = 0
		if typ != levels.ObuFrame {
			if err := obu.CheckTrailingBits(&gb, false); err != nil {
				d.frameHdr = nil
				return 0, fmt.Errorf("%w: frame header: %w", ErrInvalidData, err)
			}
		}
		limit := int64(d.settings.FrameSizeLimit)
		if limit <= 0 {
			limit = DefaultFrameSizeLimit
		}
		if int64(hdr.Width[1])*int64(hdr.Height) > limit {
			d.frameHdr = nil
			return 0, fmt.Errorf("frame size %dx%d exceeds the limit of %d pixels", hdr.Width[1], hdr.Height, limit)
		}
		if typ != levels.ObuFrame {
			break
		}
		if hdr.ShowExistingFrame {
			d.frameHdr = nil
			return 0, invalid("frame OBU shows an existing frame")
		}
		gb.ByteAlign()
		if err := d.tileGroup(&gb, data); err != nil {
			return 0, err
		}
	case levels.ObuTileGrp:
		if d.frameHdr == nil {
			return 0, invalid("tile group without a frame header")
		}
		if err := d.tileGroup(&gb, data); err != nil {
			return 0, err
		}
	case levels.ObuTD:
		d.newTemporalUnit = true
	}

	if d.seqHdr != nil && d.frameHdr != nil {
		hdr := d.frameHdr
		switch {
		case hdr.ShowExistingFrame:
			if err := d.showExisting(hdr); err != nil {
				return 0, err
			}
			d.frameHdr = nil
		case d.nTiles == hdr.Tiling.Cols*hdr.Tiling.Rows:
			if len(d.tiles) == 0 {
				return 0, invalid("frame without tile data")
			}
			var err error
			if d.seqHdr.Hbd == 0 {
				err = submitFrame[uint8](d)
			} else {
				err = submitFrame[uint16](d)
			}
			d.frameHdr = nil
			d.nTiles = 0
			d.tiles = d.tiles[:0]
			if err != nil {
				return 0, err
			}
		}
	}
	return obuEnd, nil
}

func (d *Decoder) tileGroup(gb *obu.GetBits, data []byte) error {
	tg := d.parseTileHdr(gb)
	gb.ByteAlign()
	if gb.Error {
		return invalid("tile group header overruns its OBU")
	}
	tg.data = data[gb.BytePos():gb.Len()]
	if tg.start > tg.end || tg.start != d.nTiles {
		d.tiles = d.tiles[:0]
		d.nTiles = 0
		return invalid("tile group of tiles %d to %d after %d tiles", tg.start, tg.end, d.nTiles)
	}
	if tg.end >= d.frameHdr.Tiling.Cols*d.frameHdr.Tiling.Rows {
		return invalid("tile group ends at tile %d of %d", tg.end, d.frameHdr.Tiling.Cols*d.frameHdr.Tiling.Rows)
	}
	d.nTiles += 1 + tg.end - tg.start
	d.tiles = append(d.tiles, tg)
	return nil
}

func (d *Decoder) showExisting(hdr *obu.FrameHeader) error {
	slot := &d.refs[hdr.ExistingFrameIdx]
	if slot.frameHdr == nil || slot.p == nil {
		return invalid("shown existing frame %d is empty", hdr.ExistingFrameIdx)
	}
	d.out.clear()
	d.out = outPicture{p: slot.p.share(), newTemporal: d.newTemporalUnit}
	d.newTemporalUnit = false
	if slot.frameHdr.FrameType == levels.FrameTypeKey {
		r := hdr.ExistingFrameIdx
		for i := range d.refs {
			if i == r {
				continue
			}
			d.refs[i].clear()
			d.refs[i].p = slot.p.share()
			d.refs[i].frameHdr = slot.frameHdr
			d.cdf[i].unref()
			d.cdf[i] = d.cdf[r].ref()
			d.refs[i].segmap = slot.segmap.ref()
		}
	}
	return nil
}

func scaleFac(refSz, thisSz int) int { return ((refSz << 14) + (thisSz >> 1)) / thisSz }

func getUpscaleX0(inW, outW, step int) int {
	err := outW*step - (inW << 14)
	x0 := (-((outW-inW)<<13)+(outW>>1))/outW + 128 - err/2
	return x0 & 0x3fff
}

// submitFrame is dav1d_submit_frame followed by dav1d_decode_frame.
func submitFrame[P levels.Pixel](d *Decoder) error {
	st := stateOf[P](d)
	f := &st.fc
	hdr := d.frameHdr
	seq := d.seqHdr
	f.seqHdr, f.frameHdr = seq, hdr
	f.dsp = &st.dsp
	f.threads = d.settings.Threads
	if f.threads <= 0 {
		f.threads = parallel.Background()
	}
	bpc := seq.BitDepth()

	var refCodedWidth [7]int
	if hdr.FrameType.IsInterOrSwitch() {
		if hdr.PrimaryRefFrame != levels.PrimaryRefNone {
			if d.refs[hdr.Refidx[hdr.PrimaryRefFrame]].p == nil {
				return invalid("primary reference slot %d holds no picture", hdr.Refidx[hdr.PrimaryRefFrame])
			}
		}
		for i := range 7 {
			slot := &d.refs[hdr.Refidx[i]]
			var rp *picture[P]
			if slot.p != nil {
				rp, _ = slot.p.(*picture[P])
			}
			if rp == nil {
				f.releaseRefs(i)
				return invalid("reference %d: slot %d holds no picture of %d bits", i, hdr.Refidx[i], bpc)
			}
			if hdr.Width[0]*2 < rp.w || hdr.Height*2 < rp.h || hdr.Width[0] > rp.w*16 || hdr.Height > rp.h*16 ||
				seq.Layout != rp.layout || bpc != rp.bpc {
				f.releaseRefs(i)
				return invalid("reference %d of %dx%d cannot predict a %dx%d frame", i, rp.w, rp.h, hdr.Width[0], hdr.Height)
			}
			f.refp[i] = rp.ref()
			refCodedWidth[i] = rp.frameHdr.Width[0]
			if hdr.Width[0] != rp.w || hdr.Height != rp.h {
				f.svc[i][0].scale = scaleFac(rp.w, hdr.Width[0])
				f.svc[i][1].scale = scaleFac(rp.h, hdr.Height)
				f.svc[i][0].step = (f.svc[i][0].scale + 8) >> 4
				f.svc[i][1].step = (f.svc[i][1].scale + 8) >> 4
			} else {
				f.svc[i][0].scale, f.svc[i][1].scale = 0, 0
			}
			f.gmvWarpAllowed[i] = hdr.Gmv[i].Type > levels.WMTypeTranslation && !hdr.ForceIntegerMv &&
				!warpmv.GetShearParams(&hdr.Gmv[i]) && f.svc[i][0].scale == 0
		}
	}
	defer f.releaseRefs(7)

	var inCdf cdf.Context
	if hdr.PrimaryRefFrame == levels.PrimaryRefNone {
		inCdf.InitDefault(hdr.Quant.Yac)
	} else {
		c := d.cdf[hdr.Refidx[hdr.PrimaryRefFrame]]
		if c == nil {
			return invalid("primary reference slot %d holds no CDFs", hdr.Refidx[hdr.PrimaryRefFrame])
		}
		inCdf = c.data[0]
	}
	f.inCdf = &inCdf
	var outCdf *refBuf[cdf.Context]
	if hdr.RefreshContext {
		outCdf = d.cdfPool.get(1, false)
		f.outCdf = &outCdf.data[0]
	}
	f.tiles = d.tiles

	srCur := st.pics.alloc(hdr.Width[1], hdr.Height, seq, hdr)
	f.srCur = srCur
	if hdr.Width[0] != hdr.Width[1] {
		f.cur = st.pics.alloc(hdr.Width[0], hdr.Height, seq, hdr)
		f.resizeStep[0] = scaleFac(f.cur.w, srCur.w)
		ssHor := b2i(f.cur.layout != levels.PixelLayoutI444)
		inCw := (f.cur.w + ssHor) >> ssHor
		outCw := (srCur.w + ssHor) >> ssHor
		f.resizeStep[1] = scaleFac(inCw, outCw)
		f.resizeStart[0] = getUpscaleX0(f.cur.w, srCur.w, f.resizeStep[0])
		f.resizeStart[1] = getUpscaleX0(inCw, outCw, f.resizeStep[1])
	} else {
		f.cur = srCur.ref()
	}
	defer func() {
		f.cur.unref()
		f.cur = nil
		f.srCur = nil
	}()

	sb128 := b2i(seq.SB128)
	f.w4 = (hdr.Width[0] + 3) >> 2
	f.h4 = (hdr.Height + 3) >> 2
	f.bw = ((hdr.Width[0] + 7) >> 3) << 1
	f.bh = ((hdr.Height + 7) >> 3) << 1
	f.sb128w = (f.bw + 31) >> 5
	f.sb128h = (f.bh + 31) >> 5
	f.sbShift = 4 + sb128
	f.sbStep = 16 << sb128
	f.sbh = (f.bh + f.sbStep - 1) >> f.sbShift
	f.b4Stride = (f.bw + 31) &^ 31
	f.bitdepthMax = 1<<bpc - 1

	var mvs *refBuf[refmvsTemporalBlock]
	f.mvs = nil
	if hdr.FrameType.IsInterOrSwitch() || hdr.AllowIntrabc {
		mvs = d.mvsPool.get(f.sb128h*16*(f.b4Stride>>1), false)
		f.mvs = mvs
		if !hdr.AllowIntrabc {
			for i := range 7 {
				f.refpoc[i] = uint8(f.refp[i].frameHdr.FrameOffset)
			}
		} else {
			f.refpoc = [7]uint8{}
		}
		for i := range 7 {
			f.refMvs[i] = nil
		}
		if hdr.UseRefFrameMvs {
			for i := range 7 {
				slot := &d.refs[hdr.Refidx[i]]
				refW := ((refCodedWidth[i] + 7) >> 3) << 1
				refH := ((f.refp[i].h + 7) >> 3) << 1
				if slot.refmvs != nil && refW == f.bw && refH == f.bh {
					f.refMvs[i] = slot.refmvs.data
				}
				f.refrefpoc[i] = slot.refpoc
			}
		}
	} else {
		for i := range 7 {
			f.refMvs[i] = nil
		}
	}

	var curSegmap *refBuf[uint8]
	f.curSegmap, f.prevSegmap = nil, nil
	if hdr.Segmentation.Enabled {
		var prev *refBuf[uint8]
		if hdr.Segmentation.Temporal || !hdr.Segmentation.UpdateMap {
			priRef := hdr.PrimaryRefFrame
			refW := ((refCodedWidth[priRef] + 7) >> 3) << 1
			refH := ((f.refp[priRef].h + 7) >> 3) << 1
			if refW == f.bw && refH == f.bh {
				prev = d.refs[hdr.Refidx[priRef]].segmap
				if prev != nil {
					f.prevSegmap = prev.data
				}
			}
		}
		n := f.b4Stride * 32 * f.sb128h
		switch {
		case hdr.Segmentation.UpdateMap:
			curSegmap = d.segmapPool.get(n, false)
		case prev != nil:
			curSegmap = prev.ref()
		default:
			curSegmap = d.segmapPool.get(n, true)
		}
		f.curSegmap = curSegmap.data
	}

	for i := range levels.NumRefFrames {
		if hdr.RefreshFrameFlags&(1<<i) == 0 {
			continue
		}
		slot := &d.refs[i]
		slot.clear()
		slot.p = srCur.ref()
		slot.frameHdr = hdr
		d.cdf[i].unref()
		if hdr.RefreshContext {
			d.cdf[i] = outCdf.ref()
		} else {
			c := d.cdfPool.get(1, false)
			c.data[0] = inCdf
			d.cdf[i] = c
		}
		slot.segmap = curSegmap.ref()
		if !hdr.AllowIntrabc {
			slot.refmvs = mvs.ref()
		}
		slot.refpoc = f.refpoc
	}
	if hdr.ShowFrame {
		d.out.clear()
		d.out = outPicture{p: srCur.ref(), newTemporal: d.newTemporalUnit}
		d.newTemporalUnit = false
	}

	err := decodeFrame(st)
	srCur.unref()
	curSegmap.unref()
	mvs.unref()
	outCdf.unref()
	if err != nil {
		if hdr.ShowFrame {
			d.out.clear()
		}
		for i := range levels.NumRefFrames {
			if hdr.RefreshFrameFlags&(1<<i) != 0 {
				d.refs[i].clear()
				d.cdf[i].unref()
				d.cdf[i] = nil
			}
		}
		return err
	}
	return nil
}

func (f *frameContext[P]) releaseRefs(n int) {
	for i := range n {
		if f.refp[i] != nil {
			f.refp[i].unref()
			f.refp[i] = nil
		}
	}
}

// decodeFrame is dav1d_decode_frame.
func decodeFrame[P levels.Pixel](st *typedState[P]) error {
	f := &st.fc
	t := &st.t
	f.frameInit()
	if err := f.frameInitCdf(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidData, err)
	}
	t.f = f
	n := 0
	if f.threads > 2 {
		n = min(f.threads-1, f.frameHdr.Tiling.Cols) - 1
	}
	for len(st.tiles) < n {
		st.tiles = append(st.tiles, &taskContext[P]{})
	}
	f.tileTasks = st.tiles[:n]
	for _, wt := range f.tileTasks {
		wt.f = f
	}
	if err := t.decodeFrameMain(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidData, err)
	}
	hdr := f.frameHdr
	if hdr.RefreshContext {
		cdf.Update(f.outCdf, &f.ts[hdr.Tiling.Update].cdf, hdr.FrameType.IsKeyOrIntra())
	}
	return nil
}

// Output is a decoded picture as the public package hands it out: planes
// of uint16 samples at every bit depth, in a buffer of its own.
type Output struct {
	Planes    [3][]uint16
	Stride    [3]int
	Width     int
	Height    int
	BitDepth  int
	Layout    levels.PixelLayout
	SeqHdr    *obu.SequenceHeader
	SpatialID int
	buf       []uint16
	pool      *OutputPool
	once      sync.Once
}

// Release returns the output's buffer to its pool; later calls do nothing.
func (o *Output) Release() {
	o.once.Do(func() {
		o.pool.put(o.buf)
		o.buf = nil
		o.Planes = [3][]uint16{}
	})
}

// OutputPool recycles output buffers; Release may run on any goroutine.
type OutputPool struct {
	mu   sync.Mutex
	free [][]uint16
}

func (p *OutputPool) get(n int) []uint16 {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, b := range p.free {
		if cap(b) >= n {
			last := len(p.free) - 1
			p.free[i] = p.free[last]
			p.free = p.free[:last]
			return b[:n]
		}
	}
	return make([]uint16, n)
}

func (p *OutputPool) put(b []uint16) {
	if b == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.free) >= 4 {
		p.free = p.free[1:]
	}
	p.free = append(p.free, b)
}

func hasGrain(hdr *obu.FrameHeader) bool {
	d := &hdr.FilmGrain.Data
	return hdr.FilmGrain.Present && (d.NumYPoints != 0 || d.NumUVPoints[0] != 0 || d.NumUVPoints[1] != 0 ||
		(d.ClipToRestrictedRange && d.ChromaScalingFromLuma))
}

// emit is output_image: the picture, with film grain applied when it has
// some, copied into an Output.
func emit[P levels.Pixel](d *Decoder, p *picture[P]) *Output {
	src := p
	if hasGrain(p.frameHdr) {
		st := stateOf[P](d)
		g := st.pics.alloc(p.w, p.h, p.seqHdr, p.frameHdr)
		applyGrain(&st.dsp, g, p)
		defer g.unref()
		src = g
	}
	ssVer := b2i(src.layout == levels.PixelLayoutI420)
	ssHor := b2i(src.layout != levels.PixelLayoutI444)
	w, h := src.w, src.h
	cw, ch := (w+ssHor)>>ssHor, (h+ssVer)>>ssVer
	n := w * h
	if src.layout != levels.PixelLayoutI400 {
		n += 2 * cw * ch
	}
	buf := d.outPool.get(n)
	o := &Output{
		Width: w, Height: h, BitDepth: src.bpc, Layout: src.layout, SeqHdr: src.seqHdr,
		SpatialID: src.frameHdr.SpatialID, buf: buf, pool: d.outPool,
	}
	planeCopy(buf[:w*h], w, src.data[0], src.stride[0], w, h)
	o.Planes[0], o.Stride[0] = buf[:w*h], w
	if src.layout != levels.PixelLayoutI400 {
		for pl := 1; pl <= 2; pl++ {
			dst := buf[w*h+(pl-1)*cw*ch : w*h+pl*cw*ch]
			planeCopy(dst, cw, src.data[pl], src.stride[1], cw, ch)
			o.Planes[pl], o.Stride[pl] = dst, cw
		}
	}
	return o
}

func planeCopy[P levels.Pixel](dst []uint16, dstStride int, src []P, srcStride, w, h int) {
	for y := range h {
		s := src[y*srcStride : y*srcStride+w]
		d := dst[y*dstStride : y*dstStride+w]
		d = d[:len(s)]
		for len(s) >= 8 {
			d[0], d[1], d[2], d[3] = uint16(s[0]), uint16(s[1]), uint16(s[2]), uint16(s[3])
			d[4], d[5], d[6], d[7] = uint16(s[4]), uint16(s[5]), uint16(s[6]), uint16(s[7])
			s, d = s[8:], d[8:]
		}
		for x, v := range s {
			d[x] = uint16(v)
		}
	}
}
