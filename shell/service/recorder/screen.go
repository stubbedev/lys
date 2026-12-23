package recorder

import (
	"errors"
	"fmt"
	"image"
	"log"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/dmabufprobe"
	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/shell/service/sharepickeripc"
)

// The H.264 stream: a keyframe every two seconds at constant quality.
const (
	videoQP           = 20
	keyframeEverySecs = 2
)

// ErrNoVideoEncoder is a GPU that cannot encode H.264: the recorder
// has no other encoder.
var ErrNoVideoEncoder = gpu.ErrNoVideoEncoder

// errOutputGone is an output that left the compositor.
var errOutputGone = errors.New("recorder: the output is gone")

// screen is an output captured into GPU memory: the capture connection,
// the Vulkan device behind the DRM device the compositor names, and two
// buffers on it, in the first modifier that probes, that a damage-driven
// capture copies frames of the whole output into, one while the other
// holds the latest frame. source is the part of a buffer recorded: all
// of it for an output, a region's pixels for a region.
type screen struct {
	client   *capture.Client
	output   capture.Output
	capture  capture.DmabufCapture
	dev      *gpu.Device
	frames   *doubleBuffer[screenBuffer]
	modifier fourcc.Modifier
	source   image.Rectangle
}

// screenBuffer is one of the screen's buffers and the compositor's
// import of it.
type screenBuffer struct {
	buf      *gpu.Buffer
	imported *capture.DmabufBuffer
}

func (b screenBuffer) close() {
	if b.imported != nil {
		b.imported.Destroy()
	}
	if b.buf != nil {
		b.buf.Close()
	}
}

// openScreen opens target, an output or a region of one in its logical
// coordinates (measured by logical), for capture into a buffer the
// device the compositor names can encode. A device without an H.264
// encoder is ErrNoVideoEncoder, found before any buffer is allocated.
func openScreen(target sharepickeripc.Target, cursor capture.CursorMode, logical LogicalSize, openDevice func(uint64) (*gpu.Device, error)) (_ *screen, err error) {
	output := target.Name
	c, err := capture.Connect()
	if err != nil {
		return nil, fmt.Errorf("recorder: connect to the compositor: %w", err)
	}
	o, ok := c.OutputByName(output)
	if !ok {
		return nil, errors.Join(fmt.Errorf("%w: %s", errOutputGone, output), closeClient(c, output))
	}
	s := &screen{client: c, output: o}
	defer func() {
		if err != nil {
			err = errors.Join(err, s.Close())
		}
	}()
	offered, err := outputDmabufFormat(c, o, cursor)
	if err != nil {
		return nil, fmt.Errorf("recorder: output %s offers no capture into GPU memory: %w", output, err)
	}
	if s.source, err = targetSource(target, logical, image.Pt(offered.Width, offered.Height), o.Transform); err != nil {
		return nil, err
	}
	if s.dev, err = openDevice(offered.Device); err != nil {
		return nil, fmt.Errorf("recorder: the GPU output %s is drawn on: %w", output, err)
	}
	if err := requireH264(s.dev); err != nil {
		return nil, err
	}
	exported, err := s.dev.ExportModifiers(offered.Fourcc)
	if err != nil {
		return nil, fmt.Errorf("recorder: the modifiers %s allocates %v in: %w", s.dev.Name(), offered.Fourcc, err)
	}
	probed, layout, err := dmabufprobe.First(dmabufprobe.Layouts(offered.Modifiers, nil, exported), func(l dmabufprobe.Layout) (probedBuffer, error) {
		return s.probe(offered, l.Modifier, cursor)
	})
	if err != nil {
		return nil, fmt.Errorf("recorder: output %s: no %dx%d %v buffer on %s takes its frames: %w", output, offered.Width, offered.Height, offered.Fourcc, s.dev.Name(), err)
	}
	s.capture, s.modifier = probed.capture, layout.Modifier
	back, err := s.allocate(offered, layout.Modifier)
	if err != nil {
		probed.buf.close()
		return nil, fmt.Errorf("recorder: output %s: the second buffer: %w", output, err)
	}
	s.frames = newDoubleBuffer(probed.buf, back, func(b screenBuffer) error {
		_, err := s.capture.Capture(b.imported)
		return err
	})
	log.Printf("recorder: capturing %s (%dx%d %v, transform %d, recording %v) on %s in modifier %s", target.Payload(), offered.Width, offered.Height,
		offered.Fourcc, o.Transform, s.source, s.dev.Name(), s.modifier)
	return s, nil
}

// outputDmabufFormat is the dmabuf layout the output's capture prefers,
// read from a capture opened for it and closed again.
func outputDmabufFormat(c *capture.Client, o capture.Output, cursor capture.CursorMode) (capture.DmabufFormat, error) {
	probe, err := c.OpenOutputDmabufCapture(o, cursor)
	if err != nil {
		return capture.DmabufFormat{}, err
	}
	formats, err := probe.Formats()
	if err := errors.Join(err, probe.Close()); err != nil {
		return capture.DmabufFormat{}, err
	}
	if len(formats) == 0 {
		return capture.DmabufFormat{}, errors.New("the capture offers no dmabuf format")
	}
	return formats[0], nil
}

// targetSource is the part of the output's buffer target records: the
// whole buffer for an output, the region's pixels for a region.
func targetSource(target sharepickeripc.Target, logical LogicalSize, buffer image.Point, t capture.Transform) (image.Rectangle, error) {
	if target.Kind != sharepickeripc.TargetRegion {
		return image.Rectangle{Max: buffer}, nil
	}
	size, ok := logical(target.Name)
	if !ok {
		return image.Rectangle{}, fmt.Errorf("%w: %s has no logical size", errOutputGone, target.Name)
	}
	region := image.Rect(int(target.X), int(target.Y), int(target.X+target.Width), int(target.Y+target.Height))
	return regionSource(region, size, buffer, t)
}

// requireH264 is ErrNoVideoEncoder for a device whose video queue does
// not encode H.264, or that has none, with the reason the device gives:
// the encoder it refuses to make says why (no video queue, a missing
// extension, no queue family coding H.264), before anything is
// allocated.
func requireH264(d *gpu.Device) error {
	if slices.Contains(d.Codecs(), gpu.H264) {
		return nil
	}
	enc, err := d.NewEncoder(gpu.EncoderConfig{Codec: gpu.H264, Width: 16, Height: 16, FrameRate: 1, KeyInterval: 1, QP: videoQP})
	if err == nil {
		return errors.Join(
			fmt.Errorf("recorder: %w: %s lists no %s among %v, yet made an encoder for it", ErrNoVideoEncoder, d.Name(), gpu.H264, d.Codecs()),
			closeEncoder(enc, "the probe "+gpu.H264.String()+" encoder", d.Name()),
		)
	}
	return fmt.Errorf("recorder: %w", err)
}

// probedBuffer is a buffer a capture of its own copied its first frame
// into.
type probedBuffer struct {
	buf     screenBuffer
	capture capture.DmabufCapture
}

// probe allocates a buffer in modifier, has the compositor import it,
// and has a new capture of the output copy its first frame into it: the
// capture the recording then goes on with.
func (s *screen) probe(offered capture.DmabufFormat, modifier fourcc.Modifier, cursor capture.CursorMode) (probedBuffer, error) {
	b, err := s.allocate(offered, modifier)
	if err != nil {
		return probedBuffer{}, err
	}
	k, err := s.client.OpenOutputDmabufCapture(s.output, cursor)
	if err != nil {
		b.close()
		return probedBuffer{}, fmt.Errorf("open the capture: %w", err)
	}
	if _, err := k.Capture(b.imported); err != nil {
		b.close()
		return probedBuffer{}, errors.Join(fmt.Errorf("copy a frame into it: %w", err), k.Close())
	}
	return probedBuffer{buf: b, capture: k}, nil
}

// allocate allocates a buffer of offered's size and format in modifier
// and has the compositor import it.
func (s *screen) allocate(offered capture.DmabufFormat, modifier fourcc.Modifier) (screenBuffer, error) {
	b, err := s.dev.NewBuffer(offered.Width, offered.Height, offered.Fourcc, []fourcc.Modifier{modifier})
	if err != nil {
		return screenBuffer{}, err
	}
	imported, err := s.client.ImportDmabuf(b.Dmabuf())
	if err != nil {
		b.Close()
		return screenBuffer{}, fmt.Errorf("import: %w", err)
	}
	return screenBuffer{buf: b, imported: imported}, nil
}

// frameSize is the recorded frame's size in pixels: the source turned
// upright.
func (s *screen) frameSize() image.Point {
	return uprightSize(s.source.Size(), s.output.Transform)
}

// Close ends the capture, waits for a copy it wakes, and releases the
// buffers, the device and the connection.
func (s *screen) Close() error {
	var err error
	if s.capture != nil {
		if cerr := s.capture.Close(); cerr != nil {
			err = fmt.Errorf("recorder: close the capture of %s: %w", s.output.Name, cerr)
		}
	}
	if s.frames != nil {
		bufs, cerr := s.frames.close()
		if !errors.Is(cerr, capture.ErrClosed) {
			err = errors.Join(err, cerr)
		}
		for _, b := range bufs {
			b.close()
		}
	}
	if s.dev != nil {
		s.dev.Close()
	}
	return errors.Join(err, closeClient(s.client, s.output.Name))
}

func closeClient(c *capture.Client, output string) error {
	if err := c.Close(); err != nil {
		return fmt.Errorf("recorder: close the compositor connection capturing %s: %w", output, err)
	}
	return nil
}

// gpuVideo encodes the screen's buffer after each copy: the production
// videoEncoder. The encoder lives on the screen's device and is closed
// with the recording; the screen stays the session's.
type gpuVideo struct {
	s   *screen
	enc *gpu.Encoder
	// failing is whether the copies fail, logged when that starts and
	// when it stops rather than per frame.
	failing bool
}

// newGPUVideo makes the H.264 encoder for the screen at fps: its source
// turned upright by the output's transform.
func newGPUVideo(s *screen, fps uint32) (*gpuVideo, error) {
	size := s.frameSize()
	enc, err := s.dev.NewEncoder(gpu.EncoderConfig{
		Codec: gpu.H264, Width: size.X, Height: size.Y, Source: s.source, Transform: gpu.Transform(s.output.Transform),
		FrameRate: int(fps), KeyInterval: int(fps) * keyframeEverySecs, QP: videoQP,
	})
	if err != nil {
		return nil, fmt.Errorf("recorder: a %dx%d H.264 encoder at %d fps on %s: %w", size.X, size.Y, fps, s.dev.Name(), err)
	}
	if ps := enc.ParameterSets(); len(ps) != 2 {
		return nil, errors.Join(
			fmt.Errorf("recorder: the H.264 encoder on %s gave %d parameter sets, want an SPS and a PPS", s.dev.Name(), len(ps)),
			closeEncoder(enc, "the "+gpu.H264.String()+" encoder for "+s.output.Name, s.dev.Name()),
		)
	}
	log.Print(encodingLine(s.dev.Name(), enc.Backend()))
	return &gpuVideo{s: s, enc: enc}, nil
}

// encodingLine is the log line a recording's encoder announces itself
// with: the device, and whether its Vulkan video queue or its VA-API
// driver encodes.
func encodingLine(device string, backend gpu.EncoderBackend) string {
	return fmt.Sprintf("recorder: encoding %s on %s through %s", gpu.H264, device, backend)
}

func (v *gpuVideo) ParameterSets() (sps, pps []byte) {
	ps := v.enc.ParameterSets()
	return ps[0], ps[1]
}

func (v *gpuVideo) SetOverlay(img *image.RGBA, dst image.Rectangle) error {
	return v.enc.SetOverlay(img, dst)
}

// Frame encodes the output's latest frame: the one a copy that landed
// since the last tick brought, else the last one again, so a still
// output costs the compositor no copy and the file keeps its frame rate.
// A failed copy keeps the last frame, unless the output is gone or
// changed size, which ends the recording.
func (v *gpuVideo) Frame(pts time.Duration) ([]gpu.Packet, error) {
	front, err := v.s.frames.advance()
	switch {
	case err == nil:
		if v.failing {
			log.Printf("recorder: copying %s recovered", v.s.output.Name)
			v.failing = false
		}
	case errors.Is(err, capture.ErrSessionStopped):
		return nil, fmt.Errorf("%w: %s", errOutputGone, v.s.output.Name)
	case errors.Is(err, capture.ErrReconfigured):
		return nil, fmt.Errorf("recorder: output %s changed size mid-recording: %w", v.s.output.Name, err)
	case !v.failing:
		log.Printf("recorder: copying %s failing, the last frame repeated: %v", v.s.output.Name, err)
		v.failing = true
	}
	pkts, err := v.enc.Encode(front.buf, pts)
	if err != nil {
		return nil, fmt.Errorf("recorder: encode the frame at %v: %w", pts, err)
	}
	return pkts, nil
}

func (v *gpuVideo) Flush() ([]gpu.Packet, error) { return v.enc.Flush() }

func (v *gpuVideo) Close() error {
	return closeEncoder(v.enc, "the "+gpu.H264.String()+" encoder recording "+v.s.output.Name, v.s.dev.Name())
}

func closeEncoder(enc *gpu.Encoder, what, device string) error {
	if err := enc.Close(); err != nil {
		return fmt.Errorf("recorder: close %s on %s: %w", what, device, err)
	}
	return nil
}
