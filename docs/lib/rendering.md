# Rendering and GPU

## render

`render` is a 2D canvas that needs neither Wayland nor a GPU. Use it as the fallback
when `gpu.Open` fails.

```go
package main

import (
	"image/png"
	"log"
	"os"

	"github.com/stubbedev/lys/lib/render"
)

func main() {
	const width, height = 320, 120
	stride := render.Stride(width)
	pixels := make([]byte, stride*height)
	cv := render.New(pixels, stride, width, height)
	cv.Clear(cv.Rect(), render.RGB(0x1f, 0x21, 0x36))

	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	face, err := render.LoadFont(data)
	if err != nil {
		log.Fatal(err)
	}
	face.DrawAligned(cv, "lys-lib", cv.Rect(), 32, render.RGB(0xff, 0xb4, 0x54), render.AlignCenter)

	out, err := os.Create("out.png")
	if err != nil {
		log.Fatal(err)
	}
	defer out.Close()
	if err := png.Encode(out, render.NRGBA(pixels, stride, width, height)); err != nil {
		log.Fatal(err)
	}
}
```

A `Canvas` paints into a caller-owned buffer: rows of `Stride(width)` bytes of
premultiplied ARGB8888 in `wl_shm` byte order. `RGB`, `RGBA` and `ParseHex` make a
`Color`.

| Area | API |
| --- | --- |
| Device scale | `NewScaled` takes a fractional `DeviceScale` |
| Shapes | `Canvas.FillRect`, `FillPath`, `Arc`, `Line`, `RoundedBorder`, `BoxShadow`; `Path`, `ParsePathData` |
| Paint | `Gradient`, the sixteen CSS `BlendMode`s, `Filters` |
| Layers | `Canvas.Layer`, `DrawLayer`, `Composite`, `CompositeProjective` |
| Clip and opacity | `PushClip`, `PushAlpha`, `PushBrightness` |
| Images | `LoadPNG`, `LoadJPEG`, `LoadSVG`, `IconFromImage` make an `Icon`; `DecodeImage` also returns an `Animation` for GIF and APNG |
| Animated icons | `LoadStatefulSVG` reads a GTK symbolic icon's states and transitions; an `IconPlayer` draws its frames |
| Text | `LoadFont` makes a `Typeface`; `NewChain` falls back across faces; `Variation` sets variable-font axes; `WrapText`, `EllipsizeText` |
| Damage | `Rect.Subtract`, `Rect.Union`, `UnionAll` |

- `LoadSVG` returns an error for an unsupported element.
- `LoadFont` reads tables in place: keep its bytes valid and unchanged while the
  typeface is in use.

### Recording

`NewRecorder` returns a canvas that records a `List` instead of painting, so one
drawing routine serves both renderers:

```go
cv := render.NewRecorder(320, 120, render.DeviceScale{Num: 1, Denom: 1})
draw(cv)
list := cv.Recording()
if dev != nil {
	return dev.Render(list, target)
}
list.Raster(render.New(pixels, render.Stride(320), 320, 120))
```

| Call | Does |
| --- | --- |
| `gpu.Device.Render` | Draws the list on the GPU |
| `List.Raster` | Rasterizes it onto a canvas, identical to painting directly |
| `List.Play` | Hands its calls to any `Player` |

A list references its inputs without copying them; play it within the frame that
recorded it.

### Parity with the CPU

A GPU frame matches the CPU's, except that each source-over blend at a pixel may differ
by one level per channel. `render.Blends` counts those blends for a `List`, and
`gputest.Compare` holds a frame to that bound in your tests.

## text

`text` has editing rules independent of any widget. Positions are rune indexes.

```go
line := []rune("open server.hostname.example")
start := text.WordStart(line, 12)
end := text.WordEnd(line, 12)
```

| Area | API |
| --- | --- |
| Words | `WordStart`, `WordEnd`, `WordRun`, `IsWordRune` |
| Grapheme clusters | `NextCluster`, `PrevCluster`, `ClusterRun`, `ClusterStarts`, `SnapCluster`, `SnapClusterForward` |
| Bidirectional text (UAX #9) | `BidiRuns`, `VisualOrder`, `VisualStep`, `VisualWordStep`, `RTL` |

A word is a run of letters, digits and underscores, or of other characters of one
class. This is not UAX #29 segmentation.

## gpu

`gpu` renders through Vulkan into memory shared by file descriptor, without copies.

```go
package main

import (
	"errors"
	"image/png"
	"log"
	"os"

	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xdg"
)

func main() {
	dev, err := gpu.Open(xdg.OS)
	if errors.Is(err, gpu.ErrNoVulkan) || errors.Is(err, gpu.ErrNoDevice) {
		log.Fatalf("no GPU here, so draw on the CPU with render.New: %v", err)
	}
	if err != nil {
		log.Fatal(err)
	}
	defer dev.Close()

	target, err := dev.NewOffscreen(320, 120)
	if err != nil {
		log.Fatal(err)
	}
	defer target.Close()

	cv := render.NewRecorder(320, 120, render.DeviceScale{Num: 1, Denom: 1})
	cv.Clear(cv.Rect(), render.RGB(0x1f, 0x21, 0x36))
	cv.FillRect(render.Rect{X: 40, Y: 40, W: 240, H: 40}, render.RGB(0xff, 0xb4, 0x54))
	if err := dev.Render(cv.Recording(), target); err != nil {
		log.Fatal(err)
	}

	img, err := target.ReadPixels()
	if err != nil {
		log.Fatal(err)
	}
	out, err := os.Create("out.png")
	if err != nil {
		log.Fatal(err)
	}
	defer out.Close()
	if err := png.Encode(out, img); err != nil {
		log.Fatal(err)
	}
}
```

- A `Device` and everything made from it belong to one goroutine.
- `Open` prefers a device that exports dmabufs. `OpenNode` opens the device behind a
  DRM node, and `OpenCPU` only a CPU device such as lavapipe.
- `Prepare` builds pipelines on a worker. A pass that meets an unbuilt pipeline skips
  that draw and reports `Incomplete`.

| Error | Meaning |
| --- | --- |
| `ErrNoVulkan` | No Vulkan loader |
| `ErrNoDevice` | No device that draws |
| `ErrNoDmabuf` | The device renders offscreen only; `Exports` reports it |
| `ErrNoSyncFile` | No `sync_file` semaphores; `SyncFiles` reports it |
| `ErrNoFrameTime` | No calibrated timestamps |
| `ErrNoVideoEncoder`, `ErrNoVideoDecoder` | See [video encoding](/lib/media#video-encoding) and [decoding](/lib/media#video-decoding) |
| `ErrBusy` | Too many frames in flight; retry later |
| `ErrTimeout` | The device did not finish within the wait limit |
| `ErrDeviceLost` | Close the device and open a new one, at most `LossLimit` times within `LossWindow` |
| `ErrDeviceClosed` | The device is closed |

Images:

| Type | Made by | Purpose |
| --- | --- | --- |
| `Target` | `NewTarget`, `NewOffscreen`, `NewOffscreenFloat`, `ImportTarget` | Rendered into: a window frame, a scanout buffer, offscreen pixels |
| `Texture` | `NewTexture`, `ImportTexture`, `ImportTextureYCbCr` | Sampled across frames; uploaded or imported from a dmabuf |
| `Buffer` | `NewBuffer` | A dmabuf others write, such as a screencast frame |
| `Linear` | `ImportLinear` | An imported linear dmabuf; `CopyToLinear` copies a target into it |

Drawing:

| Call | Does |
| --- | --- |
| `Render` | Draws a recorded `List` |
| `RenderExplicit` | The same, returning a `sync_file` instead of waiting |
| `Begin` | Opens a `Pass` clipped to damage |
| `Pass.End` | Ends the pass and reports its first failed call; nothing is submitted yet |
| `Publish` | Submits a target's passes and hands it to its consumer |
| `SyncFile` | Returns a `sync_file` for everything submitted so far, for a consumer that takes an explicit fence |
| `Flush`, `Finish` | Submit the ended passes; `Finish` also waits for the GPU |
| `LastFrameStats` | Primitives, draw calls, passes, uploads and shaded pixels of the last `Render` |

A `Pass` draws with `Clear`, `FillRect`, `FillGradient`, `DrawTexture`, `DrawFrame`,
`DrawGlass`, `DrawFragmentShader`, `FillGoo` and `Kawase`; `SetCut` and `SetColor`
change how. Reads and writes of a shared dmabuf wait for the fences its other users left
on it.

## drm, fourcc, edid

| Package | Purpose |
| --- | --- |
| `drm` | DRM ioctls: KMS resources, properties, dumb buffers, framebuffers, atomic commits (`Request`, `Commit`), vblank sequences, syncobjs and sync files |
| `fourcc` | Names of DRM pixel formats and modifiers |
| `edid` | Make, model and serial (`Parse`), colour and HDR data (`ParseHDR`), refresh range (`ParseVRR`), and the maker's name (`Vendor`) |

```go
info, err := edid.Parse(blob)
if err != nil {
	return err
}
fmt.Println(info.Description())
```

## dmabufs

| Package | Purpose |
| --- | --- |
| `dmabuf` | `Buffer` describes size, format, modifier and planes; `BeginCPUWrite`, `EndCPUWrite`, `ImportSyncFile`, `ExportSyncFile` and `Wait` synchronize access |
| `dmabufwl` | Builds `zwp_linux_buffer_params_v1` (`Params`) and reads the compositor's feedback (`DefaultFeedback`, `WatchSurfaceFeedback`, `Feedback.Preferred`) |
| `udmabuf` | Allocates linear, CPU-visible dmabufs through `/dev/udmabuf`, without a GPU library |
| `dmabufprobe` | Picks the modifier for a screencopy into GPU memory: `First` tries `Layouts` in order; `ErrNoLayout` means none is shared |

Keep a `Buffer`'s plane fds open while the compositor-side buffer lives.

## motion

| Call | Does |
| --- | --- |
| `SpringStep`, `SpringPosition` | A damped spring from any position and velocity, so a retargeted one keeps its motion |
| `NewCubicBezier` | The CSS timing function |

```go
x, v = motion.SpringStep(omega, zeta, x, v, dt.Seconds())
eased := motion.NewCubicBezier(0.25, 0.1, 0.25, 1).Ease(progress)
```

Results are the same bits on every architecture.
