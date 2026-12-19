package gpu

import (
	"errors"
	"image"
	"image/color"
	"os/exec"
	"slices"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/internal/va"
	"github.com/stubbedev/lys/lib/third_party/vk"
)

// nv12Of is c in BT.709 limited range, as the conversion writes it.
func nv12Of(c color.RGBA) (y, u, v byte) {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	l := 0.2126*r + 0.7152*g + 0.0722*b
	round := func(f float64) byte { return byte(min(max(f+0.5, 0), 255)) }
	return round(16 + 219*l), round(128 + 224*(b-l)/1.8556), round(128 + 224*(r-l)/1.5748)
}

// readPlanes copies back the planes the encoder's last conversion
// wrote, tight.
func readPlanes(t *testing.T, e *Encoder) []byte {
	t.Helper()
	d, size := e.d, nv12Bytes(e.coded)
	staging, err := d.newReadBuffer(size, vk.BufferUsageTransferDstBit, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer staging.close()
	err = d.submit(func(cb vk.CommandBuffer) {
		region := vk.BufferCopy{Size: vk.DeviceSize(size)}
		d.cmds.CmdCopyBuffer(cb, e.planes.buf, staging.buf, 1, &region)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := staging.invalidate(); err != nil {
		t.Fatal(err)
	}
	return slices.Clone(staging.mapped[:size])
}

// planesDiffer reports whether an NV12 picture strays from y, u and v
// by more than one, and at which byte first.
func planesDiffer(pix []byte, w, h int, y, u, v byte) (int, bool) {
	near := func(a, b byte) bool { return a+1 >= b && b+1 >= a }
	for i, p := range pix {
		want := y
		if i >= w*h {
			want = [2]byte{u, v}[(i-w*h)%2]
		}
		if !near(p, want) {
			return i, true
		}
	}
	return 0, false
}

// The surface the VA-API driver encodes from holds what the conversion
// wrote: the planes, read back through Vulkan and through the
// driver (vaGetImage), holds the frame's colour in NV12, and a
// patterned frame reads back from the driver byte for byte as Vulkan
// wrote it, which a solid one cannot show of a tiling. It logs how
// the driver lays out its own surfaces, the layout to import in where
// it reads ours wrong.
func TestVASurfaceHoldsTheConversion(t *testing.T) {
	d := exportingDevice(t)
	for _, codec := range vaEncodedCodecs(t, d) {
		t.Run(codec.String(), func(t *testing.T) {
			cfg := EncoderConfig{Codec: codec, Width: 320, Height: 240, FrameRate: 30, KeyInterval: 30, QP: 20}
			c := vaClip(t, d, cfg)
			vb := c.enc.backend.(*vaBackend)
			if desc, err := vb.dpy.ExportSurface(vb.recon[0]); err != nil {
				t.Logf("the driver exports no surface: %v", err)
			} else {
				for _, o := range desc.Objects[:desc.NumObjects] {
					_ = syscall.Close(int(o.Fd))
				}
				l := desc.Layers[0]
				ours := vb.slots[0].picture.buf
				t.Logf("the driver's %dx%d surface: modifier %#x, size %d, fourcc %#x, pitches %v, offsets %v; ours: modifier %s, planes %+v",
					desc.Width, desc.Height, desc.Objects[0].DrmFormatModifier, desc.Objects[0].Size, l.DrmFormat, l.Pitch[:l.NumPlanes], l.Offset[:l.NumPlanes], ours.Modifier, ours.Planes)
			}
			col := color.RGBA{200, 50, 100, 255}
			c.buf.fill(t, solid(cfg.Width, cfg.Height, col))
			if err := c.enc.convert(c.buf, image.Point{}, 0); err != nil {
				t.Fatal(err)
			}
			if err := d.Finish(); err != nil {
				t.Fatalf("wait for the conversion: %v", err)
			}
			y, u, v := nv12Of(col)
			w, h := vb.coded[0], vb.coded[1]
			if i, bad := planesDiffer(readPlanes(t, c.enc), w, h, y, u, v); bad {
				t.Fatalf("the buffer read back through Vulkan strays at byte %d of %dx%d NV12 from Y %d U %d V %d: the conversion is wrong", i, w, h, y, u, v)
			}
			pix, err := vb.dpy.ReadNV12(vb.slots[0].surface, w, h)
			if err != nil {
				t.Fatal(err)
			}
			if i, bad := planesDiffer(pix, w, h, y, u, v); bad {
				t.Errorf("the driver reads byte %d of the imported %dx%d NV12 as %d, want Y %d U %d V %d: it does not see what Vulkan wrote", i, w, h, pix[i], y, u, v)
			}
			c.buf.fill(t, encodeFrame(cfg.Width, cfg.Height, 7))
			if err := c.enc.convert(c.buf, image.Point{}, 0); err != nil {
				t.Fatal(err)
			}
			if err := d.Finish(); err != nil {
				t.Fatalf("wait for the conversion: %v", err)
			}
			written := readPlanes(t, c.enc)
			if pix, err = vb.dpy.ReadNV12(vb.slots[0].surface, w, h); err != nil {
				t.Fatal(err)
			}
			wrong, first := 0, -1
			for i := range written {
				if pix[i] != written[i] {
					wrong++
					if first < 0 {
						first = i
					}
				}
			}
			if wrong > 0 {
				t.Errorf("the driver reads %d of %d bytes of a patterned %dx%d NV12 picture otherwise than Vulkan wrote them, the first at (%d, %d) of plane %d: it lays the import out otherwise",
					wrong, len(written), w, h, first%w, first/w%h, first/(w*h))
			}
		})
	}
}

// An NV12 picture exports in every layout the device offers it for the
// encoder in as two planes of one dmabuf, luma rows at least the width
// apart, then chroma past them, or not at all where the driver lays
// the planes over each other.
func TestNV12PicturesExport(t *testing.T) {
	d := exportingDevice(t)
	mods, err := d.modifiers(fourcc.NV12, encodeUse)
	if err != nil {
		t.Fatal(err)
	}
	if len(mods) == 0 {
		t.Skipf("%s exports no NV12 pictures", d.Name())
	}
	for _, mod := range mods {
		e, err := d.export(330, 240, fourcc.NV12, []fourcc.Modifier{mod}, encodeUse)
		if errors.Is(err, errPlanesOverlap) {
			t.Logf("modifier %s: %v", mod, err)
			continue
		}
		if err != nil {
			t.Fatalf("modifier %s: %v", mod, err)
		}
		b := e.buf
		e.close(d)
		if len(b.Planes) != 2 || b.Modifier != mod {
			t.Fatalf("modifier %s: a %s picture of %d planes", mod, b.Modifier, len(b.Planes))
		}
		if b.Planes[0].Stride < 330 || b.Planes[1].Stride < 330 || b.Planes[1].Offset < b.Planes[0].Stride*240 {
			t.Errorf("modifier %s: planes %+v do not hold 330x240 NV12", mod, b.Planes)
		}
		t.Logf("modifier %s: planes %+v", mod, b.Planes)
	}
}

// The VA-API backend's parameters code a clip that decodes close to the
// source when the driver encodes from surfaces it made itself, filled
// through vaPutImage with what the conversion wrote: everything the
// backend does but the zero-copy import, which this sets apart.
func TestVAEncodesFromItsOwnSurfaces(t *testing.T) {
	d := exportingDevice(t)
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg to decode with")
	}
	for _, codec := range vaEncodedCodecs(t, d) {
		t.Run(codec.String(), func(t *testing.T) {
			cfg := EncoderConfig{Codec: codec, Width: 640, Height: 360, FrameRate: 30, KeyInterval: 15, QP: 20}
			c := vaClip(t, d, cfg)
			vb := c.enc.backend.(*vaBackend)
			w, h := vb.coded[0], vb.coded[1]
			own, err := vb.dpy.CreateSurfaces(va.RTFormatYUV420, w, h, encodeSlots)
			if err != nil {
				t.Fatal(err)
			}
			var imported [encodeSlots]uint32
			for i := range vb.slots {
				imported[i], vb.slots[i].surface = vb.slots[i].surface, own[i]
			}
			t.Cleanup(func() {
				for i := range vb.slots {
					vb.slots[i].surface = imported[i]
				}
				vb.dpy.DestroySurfaces(own)
			})
			src := make([]*image.RGBA, 40)
			var idrs uint16
			for i := range src {
				src[i] = encodeFrame(cfg.Width, cfg.Height, i)
				c.buf.fill(t, src[i])
				slot, sinceIDR := i%encodeSlots, i%cfg.KeyInterval
				if err := c.enc.convert(c.buf, image.Point{}, slot); err != nil {
					t.Fatal(err)
				}
				if err := d.Finish(); err != nil {
					t.Fatalf("wait for the conversion: %v", err)
				}
				if err := vb.dpy.WriteNV12(own[slot], w, h, readPlanes(t, c.enc)); err != nil {
					t.Fatal(err)
				}
				if err := vb.encode(slot, i, sinceIDR, idrs); err != nil {
					t.Fatalf("frame %d: %v", i, err)
				}
				if sinceIDR == 0 {
					idrs++
				}
				data, err := vb.collect(slot)
				if err != nil {
					t.Fatalf("frame %d: %v", i, err)
				}
				c.pkts = append(c.pkts, Packet{Data: data, PTS: time.Duration(i) * time.Second / 30, Key: sinceIDR == 0})
				c.frames++
			}
			checkDecodes(t, ffmpeg, c, src)
		})
	}
}

func vaClip(t *testing.T, d *Device, cfg EncoderConfig) *clip {
	t.Helper()
	return openClip(t, d, cfg, func(cfg EncoderConfig) (*Encoder, error) { return newEncoderOn(d, cfg, newVABackend) })
}

func vaEncodedCodecs(t *testing.T, d *Device) []Codec {
	t.Helper()
	codecs := d.vaCodecs()
	if len(codecs) == 0 {
		t.Skipf("%s's VA-API driver encodes nothing: %v", d.Name(), d.vaWhy(H264))
	}
	return codecs
}

func TestVAEncodeLeavesItsSourceFreeToRefill(t *testing.T) {
	d := exportingDevice(t)
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg to decode with")
	}
	for _, codec := range vaEncodedCodecs(t, d) {
		t.Run(codec.String(), func(t *testing.T) {
			cfg := EncoderConfig{Codec: codec, Width: 640, Height: 360, FrameRate: 30, KeyInterval: 15, QP: 20}
			c := vaClip(t, d, cfg)
			cpu := newCPUBuffer(t, d, cfg.Width, cfg.Height)
			c.buf = cpu.buf
			poison := solid(cfg.Width, cfg.Height, color.RGBA{255, 0, 255, 255})
			src := make([]*image.RGBA, 40)
			for i := range src {
				src[i] = encodeFrame(cfg.Width, cfg.Height, i)
				cpu.write(t, src[i])
				out, err := c.enc.Encode(c.buf, time.Duration(i)*time.Second/30)
				if err != nil {
					t.Fatalf("frame %d: %v", i, err)
				}
				if n := len(d.inflight); n != 0 {
					t.Fatalf("frame %d: %d submissions of the device in flight when Encode returned, want its conversion finished", i, n)
				}
				cpu.put(poison)
				c.pkts = append(c.pkts, out...)
				c.frames++
			}
			checkDecodes(t, ffmpeg, c, src)
		})
	}
}

func TestVAWaitForAnUnfinishedPictureEndsAtTheLimit(t *testing.T) {
	d := exportingDevice(t)
	for _, codec := range vaEncodedCodecs(t, d) {
		t.Run(codec.String(), func(t *testing.T) {
			cfg := EncoderConfig{Codec: codec, Width: 3840, Height: 2160, FrameRate: 30, KeyInterval: 30, QP: 0}
			c := vaClip(t, d, cfg)
			c.buf.fill(t, encodeFrame(cfg.Width, cfg.Height, 0))
			if _, err := c.enc.Encode(c.buf, 0); err != nil {
				t.Fatal(err)
			}
			limit, bound := d.waitLimit, time.Millisecond
			d.waitLimit = bound
			start := time.Now()
			_, err := c.enc.Flush()
			took := time.Since(start)
			d.waitLimit = limit
			if !errors.Is(err, va.ErrTimeout) {
				t.Fatalf("a %v wait for a %dx%d picture the driver had just been handed: %v, want va.ErrTimeout", bound, cfg.Width, cfg.Height, err)
			}
			if took < bound || took > bound+50*time.Millisecond {
				t.Errorf("the %v wait took %v", bound, took)
			}
			vb := c.enc.backend.(*vaBackend)
			if err := vb.dpy.SyncSurface(vb.slots[0].surface, limit); err != nil {
				t.Errorf("the picture the wait gave up on does not finish within %v: %v", limit, err)
			}
		})
	}
}

// A clip asked for at a QP finer than the driver quantises at (iHD's
// H.265 below 10) decodes as close to the source as any: the stream
// states the QP the driver coded at, not the one asked for, which
// dequantises every residual at the wrong scale.
func TestVAEncodesAtLowQP(t *testing.T) {
	d := exportingDevice(t)
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg to decode with")
	}
	for _, codec := range vaEncodedCodecs(t, d) {
		for _, qp := range []int{0, 4, 8} {
			t.Run(codec.String()+"/QP"+strconv.Itoa(qp), func(t *testing.T) {
				testDecodes(t, ffmpeg, vaClip(t, d, EncoderConfig{Codec: codec, Width: 640, Height: 360, FrameRate: 30, KeyInterval: 15, QP: qp}))
			})
		}
	}
}

// Close waits for the picture the driver is still encoding: right
// after Encode hands it a 4K frame, Close returns once the driver has
// finished it, and with a millisecond to wait Close reports ErrTimeout
// at the limit and leaves the display open with the surface the driver
// encodes from, which the driver then finishes.
func TestVACloseWaitsForThePictureInFlight(t *testing.T) {
	d := exportingDevice(t)
	for _, codec := range vaEncodedCodecs(t, d) {
		t.Run(codec.String(), func(t *testing.T) {
			cfg := EncoderConfig{Codec: codec, Width: 3840, Height: 2160, FrameRate: 30, KeyInterval: 30, QP: 0}
			buf := newExportBuffer(t, d, cfg.Width, cfg.Height)
			buf.fill(t, encodeFrame(cfg.Width, cfg.Height, 0))
			encoding := func() *Encoder {
				t.Helper()
				e, err := newEncoderOn(d, cfg, newVABackend)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := e.Encode(buf, 0); err != nil {
					t.Fatal(err)
				}
				return e
			}
			if err := encoding().Close(); err != nil {
				t.Errorf("Close right after Encode of a %dx%d frame: %v", cfg.Width, cfg.Height, err)
			}
			e := encoding()
			vb := e.backend.(*vaBackend)
			limit, bound := d.waitLimit, time.Millisecond
			d.waitLimit = bound
			start := time.Now()
			err := e.Close()
			took := time.Since(start)
			d.waitLimit = limit
			if !errors.Is(err, ErrTimeout) {
				t.Fatalf("a %v Close of a %dx%d picture the driver had just been handed: %v, want ErrTimeout", bound, cfg.Width, cfg.Height, err)
			}
			t.Cleanup(vb.dpy.Close)
			if took < bound || took > bound+50*time.Millisecond {
				t.Errorf("the %v wait took %v", bound, took)
			}
			if err := vb.dpy.SyncSurface(vb.slots[0].surface, limit); err != nil {
				t.Errorf("the picture the Close gave up on does not finish within %v on the display it left open: %v", limit, err)
			}
		})
	}
}

// radeonsiSliceQPBase is the initial QP radeonsi's VCN firmware writes
// every slice_qp_delta against, whatever picture parameter set it is
// handed.
const radeonsiSliceQPBase = 26

// At every QP a VA encoder codes a slice at, the picture parameter set
// it hands the driver states the initial QP that a driver writing its
// own slice_qp_delta against 26 (radeonsi) codes against, so the slice
// decodes at the QP asked for, and the picture and slice parameters
// name the same QP.
func TestVASliceQPDecodesAsAsked(t *testing.T) {
	t.Parallel()
	cfg := EncoderConfig{Width: 640, Height: 360, FrameRate: 30, KeyInterval: 15}
	for _, codec := range []Codec{H264, H265} {
		for qp := range 52 {
			cfg.Codec, cfg.QP = codec, qp
			var initQP, picInitQP, sliceDelta int
			//exhaustive:enforce
			switch codec {
			case H264:
				c, err := newH264VA(cfg, [2]int{640, 368}, vaProfile{stdProfile: vk.StdVideoH264ProfileIdcHigh}, qp, 0)
				if err != nil {
					t.Fatal(err)
				}
				var read h264Codec
				if err := read.adopt(c.parameterSets()); err != nil {
					t.Fatal(err)
				}
				c.params(1, 0, 0, 1, 0)
				initQP, picInitQP, sliceDelta = read.header.InitQP, int(c.pic.PicInitQp), int(c.slice.SliceQpDelta)
			case H265:
				c, err := newHEVCVA(cfg, [2]int{640, 368}, vaHEVCBlocks(va.AttribNotSupported), vaProfile{}, true, qp, 0)
				if err != nil {
					t.Fatal(err)
				}
				var read h265Codec
				if err := read.adopt(c.parameterSets()); err != nil {
					t.Fatal(err)
				}
				c.params(1, 0, 0, 1, 0)
				initQP, picInitQP, sliceDelta = read.header.InitQP, int(c.pic.PicInitQp), int(c.slice.SliceQpDelta)
			}
			if got := initQP + qp - radeonsiSliceQPBase; got != qp {
				t.Errorf("%s at QP %d: the PPS states initial QP %d, so a slice_qp_delta against %d decodes at QP %d", codec, qp, initQP, radeonsiSliceQPBase, got)
			}
			if picInitQP != initQP || picInitQP+sliceDelta != qp {
				t.Errorf("%s at QP %d: picture parameters say initial QP %d and the slice a delta of %d from it, the PPS %d", codec, qp, picInitQP, sliceDelta, initQP)
			}
		}
	}
}

// The coded size is the frame's in whole units of the codec's block and
// of the alignment the driver codes pictures in, which radeonsi's VCN
// pads H.265 to (16 rows), and at least the driver's smallest picture.
func TestVACodedSizeKeepsTheDriversAlignment(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name       string
		w, h, unit int
		lim        va.SurfaceLimits
		want       [2]int
	}{
		{"8x8 blocks, no alignment", 640, 360, 8, va.SurfaceLimits{Align: [2]int{1, 1}}, [2]int{640, 360}},
		{"8x8 blocks, 64x16 alignment", 640, 360, 8, va.SurfaceLimits{Align: [2]int{64, 16}}, [2]int{640, 368}},
		{"macroblocks finer than the alignment", 1366, 768, 16, va.SurfaceLimits{Align: [2]int{32, 1}}, [2]int{1376, 768}},
		{"odd size", 333, 201, 8, va.SurfaceLimits{Align: [2]int{1, 1}}, [2]int{336, 208}},
		{"under the smallest picture", 100, 50, 8, va.SurfaceLimits{Min: [2]int{128, 128}, Align: [2]int{16, 16}}, [2]int{128, 128}},
	} {
		if got := vaCodedSize(EncoderConfig{Width: c.w, Height: c.h}, c.unit, c.lim); got != c.want {
			t.Errorf("%s: %dx%d codes at %v, want %v", c.name, c.w, c.h, got, c.want)
		}
	}
}

// The transform tree reaches from the coding tree down to the smallest
// transform, as deep as a driver allows where it states a bound; a
// driver that leaves both bounds 0 (radeonsi, whose VCN codes the full
// tree) states none.
func TestVAHEVCBlocksTransformDepth(t *testing.T) {
	t.Parallel()
	sizes := va.HEVCBlockLog2MaxCodingTreeBlockSizeMinus3.Put(3) | va.HEVCBlockLog2MaxLumaTransformBlockSizeMinus2.Put(3)
	for _, c := range []struct {
		name         string
		inter, intra uint32
		want         int
	}{
		{"no bound stated", 0, 0, 4},
		{"bounded at 2 and 3", 2, 3, 2},
		{"bounded at 3", 3, 3, 3},
	} {
		attr := sizes | va.HEVCBlockMaxMaxTransformHierarchyDepthInter.Put(c.inter) | va.HEVCBlockMaxMaxTransformHierarchyDepthIntra.Put(c.intra)
		b := vaHEVCBlocks(attr)
		if b.ctb != 6 || b.minTB != 2 || b.depth != c.want {
			t.Errorf("%s: blocks %+v, want a 64x64 coding tree, 4x4 transforms and a tree %d deep", c.name, b, c.want)
		}
	}
}
