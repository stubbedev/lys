package gpu

import (
	"testing"

	"github.com/stubbedev/lys/lib/internal/nal"
)

// A codec's header takes the picture parameter set the device wrote,
// where the driver overrode what it was given, and keeps its sequence
// fields.
func TestEncoderHeaderAdoptsTheDevicesPPS(t *testing.T) {
	t.Parallel()
	hevcAsked := nal.HEVC{LevelIdc: 123, Width: 640, Height: 368, ConfBottom: 4, Log2MaxPocLsb: 8, Log2MinCb: 3, Log2Ctb: 5, Log2MinTb: 2, Log2MaxTb: 5, TransformDepth: 3, InitQP: 26}
	hevcWritten := hevcAsked
	hevcWritten.CuQPDelta, hevcWritten.InitQP = true, 30
	h265 := &h265Codec{header: hevcAsked}
	if err := h265.adopt([][]byte{hevcWritten.VPS(), hevcWritten.SPS(), hevcWritten.PPS()}); err != nil {
		t.Fatal(err)
	}
	if h265.header != hevcWritten {
		t.Errorf("H.265 header %+v after adopting the device's sets, want %+v", h265.header, hevcWritten)
	}

	avcAsked := nal.H264{ProfileIdc: 100, LevelIdc: 41, WidthMbs: 40, HeightMbs: 23, Log2MaxFrameNum: 4, MaxNumRefFrames: 1, InitQP: 26}
	avcWritten := avcAsked
	avcWritten.CABAC, avcWritten.Transform8x8, avcWritten.InitQP = true, true, 22
	h264 := &h264Codec{header: avcAsked}
	if err := h264.adopt([][]byte{avcWritten.SPS(), avcWritten.PPS()}); err != nil {
		t.Fatal(err)
	}
	if h264.header != avcWritten {
		t.Errorf("H.264 header %+v after adopting the device's sets, want %+v", h264.header, avcWritten)
	}
}

// Parameter sets out of order, cut short or unreadable are an error
// that names them, and leave the header as it was.
func TestEncoderHeaderRefusesMalformedSets(t *testing.T) {
	t.Parallel()
	hevc := nal.HEVC{LevelIdc: 123, Width: 640, Height: 368, ConfBottom: 4, Log2MaxPocLsb: 8, Log2MinCb: 3, Log2Ctb: 5, Log2MinTb: 2, Log2MaxTb: 5, TransformDepth: 3, InitQP: 26}
	vps, sps, pps := hevc.VPS(), hevc.SPS(), hevc.PPS()
	for name, sets := range map[string][][]byte{
		"swapped":   {vps, pps, sps},
		"headless":  {vps, sps[:2], pps},
		"truncated": {vps, sps[:6], pps},
	} {
		c := &h265Codec{header: nal.HEVC{InitQP: 40}}
		if err := c.adopt(sets); err == nil {
			t.Errorf("H.265 %s: adopted", name)
		}
		if c.header != (nal.HEVC{InitQP: 40}) {
			t.Errorf("H.265 %s: header became %+v", name, c.header)
		}
	}
	avc := nal.H264{ProfileIdc: 100, LevelIdc: 41, WidthMbs: 40, HeightMbs: 23, Log2MaxFrameNum: 4, MaxNumRefFrames: 1, InitQP: 26}
	c := &h264Codec{header: nal.H264{InitQP: 40}}
	if err := c.adopt([][]byte{avc.PPS(), avc.SPS()}); err == nil || c.header != (nal.H264{InitQP: 40}) {
		t.Errorf("H.264 sets out of order: adopted (%v), header %+v", err, c.header)
	}
}
