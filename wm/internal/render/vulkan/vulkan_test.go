package vulkan_test

import (
	"errors"
	"image"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/drm"
	lgpu "github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/wm/internal/gpu"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/render/rendertest"
	"github.com/stubbedev/lys/wm/internal/render/soft"
	"github.com/stubbedev/lys/wm/internal/render/vulkan"
	"github.com/stubbedev/lys/wm/internal/testenv"
)

var _ render.Renderer = (*vulkan.Renderer)(nil)

func target(t testing.TB, r *vulkan.Renderer, size image.Point) render.ReadTarget {
	t.Helper()
	tg, err := r.NewTarget(size)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tg.Destroy(); err != nil {
			t.Error(err)
		}
	})
	return tg
}

func TestScreenShadersMatchTheSoftwareRenderer(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.ScreenShaders(t, r, target(t, r, rendertest.Size), rendertest.ExampleShaders(t)...)
}

func TestParityWithTheSoftwareRenderer(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.Parity(t, r, target(t, r, rendertest.Size))
}

func TestEdgesOverNothingHoldTheSoftwareRenderersBytes(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.EdgesOverNothing(t, r, target(t, r, rendertest.Size))
}

func TestGPUWaitsCountTheDevicesWaitsAndNothingElse(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.GPUWaitsCountOnlyWaits(t, r, target(t, r, rendertest.Size))
}

func TestOpaqueOpsDrawWithoutBlendingAndTranslucentOnesWithIt(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.OpaqueRunsWithoutBlending(t, r, target(t, r, image.Pt(64, 64)), func() uint64 { return vulkan.OpaqueRuns(r) })
}

func TestEveryTextureFormatDrawsItsColour(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.EveryFormat(t, r, target(t, r, image.Pt(1, 1)))
}

func TestReadKeepsTheStridePadding(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.ReadKeepsTheStridePadding(t, r, target(t, r, image.Pt(5, 3)))
}

func TestReadRowsWritesOnlyThoseRows(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.ReadRowsWritesOnlyThoseRows(t, r, target(t, r, image.Pt(5, 3)))
}

func TestMisuseFailsPrecisely(t *testing.T) {
	r := testenv.Vulkan(t)
	other := testenv.Vulkan(t)
	if _, err := r.Begin(soft.NewBuffer(4, 4), nil); err == nil || !strings.Contains(err.Error(), "cannot render into *soft.Buffer") {
		t.Fatalf("a soft target: %v", err)
	}
	if _, err := r.NewTexture(render.ARGB8888, image.Pt(4, 4), 8, make([]byte, 64)); err == nil {
		t.Fatal("a stride shorter than a row was accepted")
	}
	tg := target(t, r, image.Pt(8, 8))
	if _, err := r.Begin(target(t, other, image.Pt(8, 8)), nil); err == nil || !strings.Contains(err.Error(), "another renderer") {
		t.Fatalf("another renderer's target: %v", err)
	}
	p, err := r.Begin(tg, render.Region{image.Rect(0, 0, 8, 8)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Begin(tg, nil); err == nil {
		t.Fatal("a second Begin was accepted")
	}
	p.DrawTexture(rendertest.Load(t, other).ARGB, render.FRect{W: 7, H: 5}.Source(), image.Rect(0, 0, 7, 5), render.Normal, 1, render.Mask{})
	if err := p.End(); err == nil || !strings.Contains(err.Error(), "another renderer") {
		t.Fatalf("a foreign texture: %v", err)
	}
	for name, draw := range map[string]func(render.Pass){
		"source outside texture": func(p render.Pass) {
			p.DrawTexture(rendertest.Load(t, r).ARGB, render.FRect{W: 8, H: 5}.Source(), image.Rect(0, 0, 8, 5), render.Normal, 1, render.Mask{})
		},
		"alpha above one": func(p render.Pass) {
			p.DrawTexture(rendertest.Load(t, r).ARGB, render.FRect{W: 7, H: 5}.Source(), image.Rect(0, 0, 7, 5), render.Normal, 2, render.Mask{})
		},
	} {
		p, err := r.Begin(tg, nil)
		if err != nil {
			t.Fatal(err)
		}
		draw(p)
		if err := p.End(); err == nil {
			t.Errorf("%s: End succeeded", name)
		}
	}
}

func TestUploadsAcrossBands(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.UploadsAcrossBands(t, r, target(t, r, rendertest.UploadTargetSize()))
}

func TestSurvivesAFaultingUpload(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.SurvivesAFaultingUpload(t, r, target(t, r, image.Pt(1, 1)))
}

func TestStreamedUpdatesStayInOrder(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.StreamedUpdatesStayInOrder(t, r, target(t, r, image.Pt(1, 1)))
}

func TestOverlappingDamageBlendsOnce(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.OverlappingDamageBlendsOnce(t, r, target(t, r, rendertest.DamageSize))
}

func TestScaledDrawsKeepFlatColor(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.ScaledDrawsKeepFlatColor(t, r, target(t, r, rendertest.ScaledSize))
}

func TestADrawSamplesNothingOutsideItsContent(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.ContentBoundsTheSample(t, r, target(t, r, rendertest.ContentTargetSize))
}

func TestMaskEdgesMatchTheSoftwareRendererAcrossA4KOutput(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.MaskEdgesAcrossA4KOutput(t, r, target(t, r, rendertest.FourKStrip))
}

func TestAnAsyncReadSeesTheFrameItWasStartedAfter(t *testing.T) {
	rendertest.AsyncReadSeesItsFrame(t, testenv.Vulkan(t))
}

func readAsyncNow(t *testing.T, tg render.AsyncReadTarget, changed render.Region) []byte {
	t.Helper()
	pending, err := tg.ReadAsync(changed)
	if err != nil {
		t.Fatal(err)
	}
	if err := pending.Wait(); err != nil {
		t.Fatal(err)
	}
	pix, stride, err := pending.Map()
	if err != nil {
		t.Fatal(err)
	}
	size := tg.Size()
	got := make([]byte, size.Y*rendertest.MarkedStride)
	for y := range size.Y {
		copy(got[y*rendertest.MarkedStride:], pix[y*stride:y*stride+size.X*4])
	}
	if err := pending.Release(); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestAnAsyncReadDownloadsOnlyWhatChangedSinceTheTargetsLast(t *testing.T) {
	r := testenv.Vulkan(t)
	tg, err := r.NewAsyncTarget(image.Pt(5, 3))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tg.Destroy() })
	corner := render.Region{image.Rect(0, 0, 2, 1)}
	rendertest.PaintMarked(t, r, tg)
	before := r.Counts().DownloadedBytes
	readAsyncNow(t, tg, corner)
	if got := r.Counts().DownloadedBytes - before; got != 5*3*4 {
		t.Fatalf("a target's first read downloaded %d bytes, want all 60 though only a corner changed", got)
	}
	rendertest.Paint(t, r, tg, corner, func(p render.Pass) {
		p.FillRect(corner[0], render.Color(0xffffffff), render.Mask{})
	})
	before = r.Counts().DownloadedBytes
	got := readAsyncNow(t, tg, corner)
	if n := r.Counts().DownloadedBytes - before; n != 2*1*4 {
		t.Fatalf("a read after a 2x1 change downloaded %d bytes, want 8", n)
	}
	for _, c := range []struct {
		at   image.Point
		want [4]byte
	}{{image.Pt(0, 0), [4]byte{0xff, 0xff, 0xff, 0xff}}, {image.Pt(1, 0), [4]byte{0xff, 0xff, 0xff, 0xff}}, {image.Pt(4, 2), [4]byte{0, 0xff, 0, 0xff}}, {image.Pt(3, 1), [4]byte{0xff, 0, 0, 0xff}}} {
		if px := [4]byte(got[c.at.Y*rendertest.MarkedStride+c.at.X*4:]); px != c.want {
			t.Errorf("%v: %v, want %v", c.at, px, c.want)
		}
	}
}

func readOnce(t *testing.T, r *vulkan.Renderer, size image.Point) {
	t.Helper()
	tg, err := r.NewAsyncTarget(size)
	if err != nil {
		t.Fatal(err)
	}
	rendertest.Paint(t, r, tg, render.Region{image.Rectangle{Max: size}}, func(p render.Pass) {
		p.FillRect(image.Rectangle{Max: size}, render.Color(0xff0000ff), render.Mask{})
	})
	pending, err := tg.ReadAsync(render.Region{image.Rectangle{Max: size}})
	if err != nil {
		t.Fatal(err)
	}
	if err := pending.Wait(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := pending.Map(); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(pending.Release(), tg.Destroy()); err != nil {
		t.Fatal(err)
	}
}

func TestOneShotAsyncReadsOfOneSizeAllocateOneReadback(t *testing.T) {
	r := testenv.Vulkan(t)
	size := image.Pt(64, 48)
	before := r.Counts()
	for range 10 {
		readOnce(t, r, size)
	}
	if got := r.Counts().Readbacks - before.Readbacks; got != 1 {
		t.Fatalf("ten one-shot reads of a %v target allocated %d readbacks, want 1", size, got)
	}
	if got := r.Counts().Targets - before.Targets; got != 1 {
		t.Fatalf("ten one-shot reads of a %v target allocated %d targets, want 1", size, got)
	}
	readOnce(t, r, image.Pt(32, 48))
	if got := r.Counts().Readbacks - before.Readbacks; got != 2 {
		t.Fatalf("a read of another size brought the readbacks allocated to %d, want 2", got)
	}
	r.TrimTargets()
	readOnce(t, r, size)
	if got := r.Counts().Readbacks - before.Readbacks; got != 3 {
		t.Fatalf("a read after the pools were trimmed brought the readbacks allocated to %d, want 3", got)
	}
}

func TestTrimDeviceHandsBackALargeUploadsStaging(t *testing.T) {
	r := testenv.Vulkan(t)
	size := image.Pt(1024, 1024)
	tex, err := r.NewBlankTexture(render.ARGB8888, size)
	if err != nil {
		t.Fatal(err)
	}
	pix := make([]byte, size.X*size.Y*4)
	upload := func() {
		t.Helper()
		if err := tex.Update(image.Rectangle{Max: size}, size.X*4, pix); err != nil {
			t.Fatal(err)
		}
	}
	before := r.Device().MemoryBytes()
	upload()
	if held := r.Device().MemoryBytes() - before; held < len(pix) {
		t.Fatalf("a %d-byte upload staged in %d bytes", len(pix), held)
	}
	if err := r.TrimDevice(); err != nil {
		t.Fatal(err)
	}
	if held := r.Device().MemoryBytes() - before; held > 0 {
		t.Errorf("after a trim the device still holds %d bytes of staging", held)
	}
	upload()
	r.LoseDevice()
	if err := r.TrimDevice(); err != nil {
		t.Errorf("a trim of a lost device: %v, want nothing before it recovers", err)
	}
}

func TestASteadyPassDoesNotAllocate(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector allocates on its own")
	}
	r := testenv.Vulkan(t)
	tex := rendertest.Load(t, r)
	tg := target(t, r, rendertest.Size)
	damage := render.Region{image.Rect(0, 0, 32, 32)}
	whole := render.FRect{W: float64(rendertest.TexSize.X), H: float64(rendertest.TexSize.Y)}
	var failed error
	draw := func() {
		p, err := r.Begin(tg, damage)
		if err != nil {
			failed = err
			return
		}
		p.FillRect(image.Rect(0, 0, 32, 32), render.Color(0xff000000), render.Mask{})
		p.DrawTexture(tex.ARGB, whole.Source(), image.Rectangle{Max: rendertest.TexSize}, render.Normal, 1, render.Mask{})
		p.DrawTexture(tex.XRGB, whole.Source(), image.Rectangle{Max: rendertest.TexSize}.Add(image.Pt(8, 8)), render.Normal, 1, render.Mask{})
		if err := p.End(); err != nil && failed == nil {
			failed = err
		}
	}
	draw()
	n := testbuild.AllocsPerRun(50, draw)
	if failed != nil {
		t.Fatal(failed)
	}
	if n != 0 {
		t.Fatalf("a steady pass allocated %v times", n)
	}
}

func TestChromaSitingReachesTheDevice(t *testing.T) {
	for _, c := range []struct {
		in   gpu.Siting
		want lgpu.Siting
	}{{gpu.SitingUnspecified, lgpu.SitingDefault}, {gpu.SitedAt0, lgpu.SitedAt0}, {gpu.SitedAtHalf, lgpu.SitedAtHalf}, {gpu.SitedAt1, lgpu.SitingDefault}} {
		got := vulkan.YCbCrOf(gpu.YUVEncoding{Chroma: gpu.ChromaSiting{Horizontal: c.in, Vertical: c.in}})
		if got.Chroma.X != c.want || got.Chroma.Y != c.want {
			t.Errorf("siting %v: %+v, want %v on both axes", c.in, got.Chroma, c.want)
		}
	}
}

func hardware(t testing.TB) (*vulkan.Renderer, string) {
	t.Helper()
	nodes, err := filepath.Glob(drm.RenderNodeGlob)
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range nodes {
		r, err := vulkan.OpenRenderNode(node)
		if err != nil {
			continue
		}
		t.Cleanup(func() {
			if err := r.Close(); err != nil {
				t.Error(err)
			}
		})
		t.Logf("Vulkan device: %s on %s", r.Device().Name(), node)
		return r, node
	}
	t.Skip("no Vulkan driver drives a render node here; unset VK_DRIVER_FILES on a GPU machine to run this")
	return nil, ""
}

func TestParityOnHardware(t *testing.T) {
	r, _ := hardware(t)
	rendertest.Parity(t, r, target(t, r, rendertest.Size))
}

func TestEdgesOverNothingHoldTheSoftwareRenderersBytesOnHardware(t *testing.T) {
	r, _ := hardware(t)
	rendertest.EdgesOverNothing(t, r, target(t, r, rendertest.Size))
}

func TestDMABUFTexturesOnHardware(t *testing.T) {
	r, node := hardware(t)
	rendertest.DMABUFTextures(t, r, node)
}

func TestExternalYUVTexturesOnHardware(t *testing.T) {
	r, node := hardware(t)
	rendertest.ExternalYUV(t, r, node)
}

func TestYUVThroughAColorTransformOnHardware(t *testing.T) {
	r, node := hardware(t)
	rendertest.YUVThroughAColorTransform(t, r, node)
}

func TestYUVHintsSelectTheConversionOnHardware(t *testing.T) {
	r, node := hardware(t)
	rendertest.YUVHintsSelectTheConversion(t, r, node)
}

func TestFrameFencesReportWhenTheGPUFinishedOnHardware(t *testing.T) {
	r, _ := hardware(t)
	rendertest.FrameFencesReportTheGPUFinishing(t, r)
}

func TestARenderNodeNamesTheMainDeviceOnHardware(t *testing.T) {
	r, node := hardware(t)
	got, ok, err := r.RenderNode()
	if err != nil {
		t.Fatal(err)
	}
	if !ok || got != node {
		t.Fatalf("a renderer opened on %s names %s", node, got)
	}
}

func TestARendererOnTheCPUNamesTheCardItRendersForThroughALoss(t *testing.T) {
	card := unix.Mkdev(226, 7)
	r := testenv.VulkanCPU(t, card)
	check := func(when string) {
		t.Helper()
		if !render.SoftwareDevice(r.DeviceName()) {
			t.Errorf("%s: OpenCPU renders on %s", when, r.DeviceName())
		}
		if got, ok := r.MainDevice(); !ok || got != card {
			t.Errorf("%s: the main device is %d (%t), want the card %d", when, got, ok, card)
		}
		if node, ok, err := r.RenderNode(); ok || err != nil {
			t.Errorf("%s: the renderer names the render node %q (%v), but the card's node belongs to no device it renders with", when, node, err)
		}
	}
	check("on the first device")
	r.LoseDevice()
	if err := r.Recover(); err != nil {
		t.Fatal(err)
	}
	check("after a device loss")
}

func TestARendererOnTheCPUNeedsACard(t *testing.T) {
	if r, err := vulkan.OpenCPU(0); !errors.Is(err, vulkan.ErrNoCard) {
		if err == nil {
			_ = r.Close()
		}
		t.Fatalf("OpenCPU without a card gives %v, want ErrNoCard", err)
	}
}

func TestColorParityWithTheSoftwareRenderer(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.ColorParity(t, r, target(t, r, rendertest.Size))
}

func TestEachCopyOfPixelsCountsOneUpload(t *testing.T) {
	rendertest.UploadsCount(t, testenv.Vulkan(t))
}

func TestTargetsCountAndAFrameOfPassesIsOneSubmit(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.TargetsAndSubmitsCount(t, r, target(t, r, rendertest.Size), 1)
}

func TestAKawaseLevelOverwritesItsTargetWithoutAClear(t *testing.T) {
	rendertest.KawaseOverwrites(t, testenv.Vulkan(t))
}

func TestALostDeviceIsReplacedAndEveryObjectRemade(t *testing.T) {
	rendertest.SurvivesALostDevice(t, testenv.Vulkan(t))
}

func TestAlphaCuts(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.AlphaCuts(t, r, target(t, r, rendertest.CutTargetSize()))
}

func TestAlphaCutsOfARoomyTextureMatchTheExactOne(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.RoomyAlphaCuts(t, r, target(t, r, rendertest.RoomyCutTargetSize()))
}

func TestAlphaCutOverDMABUFOnHardware(t *testing.T) {
	r, node := hardware(t)
	rendertest.AlphaCutOverDMABUF(t, r, node, target(t, r, rendertest.CutTargetSize()))
}

func TestEveryCompileLeavesRealtimeFirst(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.CompilesLeaveRealtimeOncePerDrawState(t, r, target(t, r, image.Pt(4, 4)), target(t, r, image.Pt(8, 8)))
}

func paintUntilComplete(t *testing.T, r *vulkan.Renderer, paint func() error) (compiles uint64) {
	t.Helper()
	deadline := time.Now().Add(testenv.HangLimit)
	for {
		before := r.Counts().Incomplete
		n, err := rendertest.CompilesOnAPinnedThread(paint)
		if err != nil {
			t.Fatal(err)
		}
		compiles += n
		if r.Counts().Incomplete == before {
			return compiles
		}
		if time.Now().After(deadline) {
			t.Fatalf("frames still skipped draws after %v", testenv.HangLimit)
		}
		time.Sleep(time.Millisecond)
	}
}

func awaitWorker(t *testing.T, r *vulkan.Renderer) {
	t.Helper()
	deadline := time.Now().Add(testenv.HangLimit)
	for {
		built, err := r.Device().Prepared()
		if err != nil {
			t.Fatal(err)
		}
		if built {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the pipelines were not built within %v", testenv.HangLimit)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestOffThreadFramesNeverCompileOnTheirThreadAndWarmOnesBuildNothing(t *testing.T) {
	r := testenv.Vulkan(t)
	early := target(t, r, image.Pt(4, 4))
	if err := r.BuildOffThread(); err != nil {
		t.Fatal(err)
	}
	late := target(t, r, image.Pt(8, 8))
	e := rendertest.EveryEffect(t, r)
	for _, tt := range []render.Target{early, late} {
		if n := paintUntilComplete(t, r, rendertest.PaintEffects(r, tt, e)); n != 0 {
			t.Errorf("frames into a %v target left realtime %d times", tt.Size(), n)
		}
	}
	awaitWorker(t, r)
	warm := r.Counts()
	n, err := rendertest.CompilesOnAPinnedThread(rendertest.PaintEffects(r, early, e))
	if err != nil {
		t.Fatal(err)
	}
	got := r.Counts()
	if n != 0 || got.Programs != warm.Programs || got.Incomplete != warm.Incomplete || got.ColdDraws != warm.ColdDraws {
		t.Errorf("a warm frame left realtime %d times, built %d pipelines, skipped draws in %d passes and drew %d cold draws", n, got.Programs-warm.Programs, got.Incomplete-warm.Incomplete, got.ColdDraws-warm.ColdDraws)
	}
}

func TestAFrameThatSkippedADrawDrawsItOnceItsPipelineIsBuilt(t *testing.T) {
	r := testenv.Vulkan(t)
	if err := r.BuildOffThread(); err != nil {
		t.Fatal(err)
	}
	red := render.Color(0xffff0000)
	check := func(when string) {
		t.Helper()
		tt := target(t, r, image.Pt(2, 2))
		if n := paintUntilComplete(t, r, func() error {
			p, err := r.Begin(tt, render.Region{{Max: tt.Size()}})
			if err != nil {
				return err
			}
			p.Clear(render.Color(0))
			p.FillRect(image.Rect(0, 0, 2, 2), red, render.Mask{})
			return p.End()
		}); n != 0 {
			t.Errorf("%s: left realtime %d times", when, n)
		}
		pix := make([]byte, 2*2*4)
		if err := tt.Read(pix, 2*4); err != nil {
			t.Fatal(err)
		}
		if got := render.ARGB8888.Decode(pix); got != red {
			t.Errorf("%s: the completed frame drew %v, want %v", when, got, red)
		}
	}
	check("on the first device")
	r.LoseDevice()
	if err := r.Recover(); err != nil {
		t.Fatal(err)
	}
	check("after a device loss")
}

func TestOnceItsPipelinesAreBuiltTheFirstFrameIntoANewTargetIsComplete(t *testing.T) {
	r := testenv.Vulkan(t)
	if err := r.BuildOffThread(); err != nil {
		t.Fatal(err)
	}
	awaitWorker(t, r)
	before := r.Counts()
	if before.Programs == 0 {
		t.Error("the pipelines built off the thread were not counted")
	}
	e := rendertest.EveryEffect(t, r)
	n, err := rendertest.CompilesOnAPinnedThread(rendertest.PaintEffects(r, target(t, r, image.Pt(4, 4)), e))
	if err != nil {
		t.Fatal(err)
	}
	got := r.Counts()
	if n != 0 || got.Incomplete != before.Incomplete || got.Programs != before.Programs {
		t.Errorf("the first frame into a new target left realtime %d times, skipped draws in %d passes and built %d pipelines", n, got.Incomplete-before.Incomplete, got.Programs-before.Programs)
	}
}

func TestACarriedSlideEqualsTheSlideDrawnWhole(t *testing.T) {
	r := testenv.Vulkan(t)
	t.Run("offscreen", func(t *testing.T) {
		rendertest.Carries(t, r, func() render.ReadTarget { return target(t, r, rendertest.CarrySize) })
	})
	if !r.Device().Exports() {
		return
	}
	modifiers, err := r.ExportModifiers(sharedFormat)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("exported", func(t *testing.T) {
		rendertest.Carries(t, r, func() render.ReadTarget {
			tg, shared, err := r.NewExportedTarget(rendertest.CarrySize, sharedFormat, modifiers)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := errors.Join(tg.Destroy(), shared.Close()); err != nil {
					t.Error(err)
				}
			})
			return tg
		})
	})
}

func TestDestroyedTargetsAreReused(t *testing.T) {
	rendertest.DestroyedTargetsAreReused(t, testenv.Vulkan(t))
}

func stagedCopyPerPixel(r *vulkan.Renderer) uint64 {
	if r.Device().ImportsHostMemory() {
		return 0
	}
	return 4
}

func TestStagedUploadsCopyNothingWhereTheDeviceImportsThem(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.StagedUploads(t, r, target(t, r, rendertest.UploadTargetSize()), stagedCopyPerPixel(r))
}

func TestStagedUploadsSurviveALostDevice(t *testing.T) {
	r := testenv.Vulkan(t)
	rendertest.StagedUploadsSurviveALostDevice(t, r, target(t, r, rendertest.UploadTargetSize()))
}

func TestA4KStagedCommitCopiesNoBytesOnTheLoop(t *testing.T) {
	r := testenv.Vulkan(t)
	if !r.Device().ImportsHostMemory() {
		t.Skipf("%s does not import host memory", r.DeviceName())
	}
	size := image.Pt(3840, 2160)
	tex, err := r.NewBlankTexture(render.ARGB8888, size)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tex.Destroy() }()
	s, err := r.Stage(size.X * size.Y * 4)
	if err != nil {
		t.Fatal(err)
	}
	before := r.Counts().CopiedBytes
	if err := tex.UpdateStaged(image.Rectangle{Max: size}, s, 0, size.X*4); err != nil {
		t.Fatal(err)
	}
	if got := r.Counts().CopiedBytes - before; got != 0 {
		t.Fatalf("a 4K staged upload copied %d bytes on the loop", got)
	}
	direct := make([]byte, size.X*size.Y*4)
	if err := tex.Update(image.Rectangle{Max: size}, size.X*4, direct); err != nil {
		t.Fatal(err)
	}
	if got, want := r.Counts().CopiedBytes-before, uint64(len(direct)); got != want {
		t.Fatalf("a 4K direct upload copied %d bytes on the loop, want %d", got, want)
	}
	if err := s.Release(); err != nil {
		t.Fatal(err)
	}
}

func TestAStagingIsNotReusedWhileTheGPUReadsIt(t *testing.T) {
	r := testenv.Vulkan(t)
	if !r.Device().ImportsHostMemory() {
		t.Skipf("%s does not import host memory", r.DeviceName())
	}
	size := image.Pt(64, 64)
	tex, err := r.NewBlankTexture(render.ARGB8888, size)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tex.Destroy() }()
	n := size.X * size.Y * 4
	read, err := r.Stage(n)
	if err != nil {
		t.Fatal(err)
	}
	if err := tex.UpdateStaged(image.Rectangle{Max: size}, read, 0, size.X*4); err != nil {
		t.Fatal(err)
	}
	if err := read.Release(); err != nil {
		t.Fatal(err)
	}
	busy, err := r.Stage(n)
	if err != nil {
		t.Fatal(err)
	}
	if &busy.Bytes()[0] == &read.Bytes()[0] {
		t.Fatal("a staging the GPU has yet to copy from was handed out again")
	}
	if err := r.Finish(); err != nil {
		t.Fatal(err)
	}
	again, err := r.Stage(n)
	if err != nil {
		t.Fatal(err)
	}
	if &again.Bytes()[0] != &read.Bytes()[0] {
		t.Fatal("a staging the GPU finished with was not reused")
	}
	if err := errors.Join(busy.Release(), again.Release()); err != nil {
		t.Fatal(err)
	}
}
