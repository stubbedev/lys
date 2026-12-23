package recorder

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/service/recorder/webcamframe"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/sharepickeripc"
)

// sourceFile keeps the output or region the user let the recorder
// remember, in the state directory, as the picker's payload.
const sourceFile = "recorder-source"

// pickerAppID names the recorder to the share picker.
const pickerAppID = identity.Name

// dismissTimeout bounds taking down a picker whose start was
// cancelled.
const dismissTimeout = 2 * time.Second

// audioFragment is the PCM chunk a source delivers, in frames: 10 ms.
const audioFragment = audioRate / 100

// errNoFocusedOutput is a replay set to the focused output when the
// compositor names none.
var errNoFocusedOutput = errors.New("recorder: the compositor reports no focused output")

// ErrPickerCancelled is a start the user dismissed at the picker.
var ErrPickerCancelled = dbusx.ErrCancelled.Errorf("recorder: nothing was picked to record")

// Picker shows the share picker: sharepickeripc.Client.
type Picker interface {
	Pick(ctx context.Context, caller portaldialogs.Caller, r sharepickeripc.Request) (string, error)
	Dismiss(ctx context.Context, handle string) error
}

// LogicalSize is an output's size in the compositor's logical space,
// false when the output is not known: what a region is measured in.
type LogicalSize func(output string) (image.Point, bool)

// GPUEngine is the production Engine: the share picker for an output or
// a region of one, screencopy into a buffer on the GPU behind it, the
// GPU's H.264 encoder, and the audio service for the microphone and the
// desktop.
type GPUEngine struct {
	picker     Picker
	audio      *pulse.Service
	stateDir   string
	logical    LogicalSize
	focused    func() (string, bool)
	openDevice func(uint64) (*gpu.Device, error)
	wall       wallClock
	picks      atomic.Uint64
}

// GPUEngineDeps is what a GPUEngine records by: the share picker, the
// audio service (nil when there is no audio server, which fails a
// recording that asks for sound), what regions are measured in, the
// focused output's name, and the directory the pick is remembered in
// ("" remembers nothing).
type GPUEngineDeps struct {
	Picker   Picker
	Audio    *pulse.Service
	Logical  LogicalSize
	Focused  func() (string, bool)
	StateDir string
}

// NewGPUEngine records by d.
func NewGPUEngine(d GPUEngineDeps) *GPUEngine {
	return &GPUEngine{picker: d.Picker, audio: d.Audio, logical: d.Logical, focused: d.Focused, stateDir: d.StateDir, openDevice: func(dev uint64) (*gpu.Device, error) { return gpu.OpenNode(xdg.OS, dev) }, wall: systemClock{}}
}

// OpenSession implements Engine: the remembered output or region, else
// the one the user picks, opened for capture on its GPU.
func (e *GPUEngine) OpenSession(ctx context.Context, cursor capture.CursorMode) (Session, error) {
	if target, ok := e.rememberedSource(); ok {
		s, err := openScreen(target, cursor, e.logical, e.openDevice)
		if !errors.Is(err, errOutputGone) {
			return e.session(s, err)
		}
		log.Printf("recorder: the output of the remembered %s is gone; asking again", target.Payload())
		e.forgetSource()
	}
	target, remember, err := e.pick(ctx)
	if err != nil {
		return nil, err
	}
	s, err := openScreen(target, cursor, e.logical, e.openDevice)
	if err == nil && remember {
		e.rememberSource(target)
	}
	return e.session(s, err)
}

// OpenOutput implements Engine: output, or the focused one, opened for
// capture on its GPU with no picker.
func (e *GPUEngine) OpenOutput(output string, cursor capture.CursorMode) (Session, error) {
	if output == config.ReplayOutputFocused {
		focused, ok := e.focused()
		if !ok {
			return nil, errNoFocusedOutput
		}
		output = focused
	}
	return e.session(openScreen(sharepickeripc.Target{Kind: sharepickeripc.TargetOutput, Name: output}, cursor, e.logical, e.openDevice))
}

// recordable is a target the recorder captures: an output or a region.
func recordable(t sharepickeripc.Target) bool {
	return t.Kind == sharepickeripc.TargetOutput || t.Kind == sharepickeripc.TargetRegion
}

func (e *GPUEngine) session(s *screen, err error) (Session, error) {
	if err != nil {
		return nil, err
	}
	return &gpuSession{screen: s, audio: e.audio, wall: e.wall}, nil
}

// pick asks the share picker for one output or region. A cancelled ctx
// takes the picker down.
func (e *GPUEngine) pick(ctx context.Context) (target sharepickeripc.Target, remember bool, err error) {
	handle := fmt.Sprintf("/dev/stubbe/lys/Recorder/pick/%d", e.picks.Add(1))
	reply, err := e.picker.Pick(ctx, portaldialogs.Caller{Handle: handle, AppID: pickerAppID}, sharepickeripc.Request{
		Sources: sharepickeripc.SourceOutputs | sharepickeripc.SourceRegions, AllowToken: e.stateDir != "",
	})
	if ctx.Err() != nil {
		dctx, cancel := context.WithTimeout(context.Background(), dismissTimeout)
		defer cancel()
		if derr := e.picker.Dismiss(dctx, handle); derr != nil {
			log.Printf("recorder: take down the cancelled picker: %v", derr)
		}
		return sharepickeripc.Target{}, false, ctx.Err()
	}
	if err != nil {
		return sharepickeripc.Target{}, false, fmt.Errorf("recorder: the share picker: %w", err)
	}
	if reply == "" {
		return sharepickeripc.Target{}, false, ErrPickerCancelled
	}
	remember, targets, ok := sharepickeripc.ParseReply(reply)
	if !ok || len(targets) != 1 || !recordable(targets[0]) {
		return sharepickeripc.Target{}, false, fmt.Errorf("recorder: the share picker replied %q, not one output or region", reply)
	}
	return targets[0], remember, nil
}

func (e *GPUEngine) sourcePath() string { return filepath.Join(e.stateDir, sourceFile) }

// rememberedSource is the output or region a past pick let the
// recorder keep.
func (e *GPUEngine) rememberedSource() (sharepickeripc.Target, bool) {
	if e.stateDir == "" {
		return sharepickeripc.Target{}, false
	}
	data, err := os.ReadFile(e.sourcePath())
	if errors.Is(err, os.ErrNotExist) {
		return sharepickeripc.Target{}, false
	}
	if err != nil {
		log.Printf("recorder: read the remembered source: %v", err)
		return sharepickeripc.Target{}, false
	}
	t, ok := sharepickeripc.ParseTarget(strings.TrimSpace(string(data)))
	if !ok || !recordable(t) {
		log.Printf("recorder: %s holds %q, not an output or region; asking again", e.sourcePath(), data)
		e.forgetSource()
		return sharepickeripc.Target{}, false
	}
	return t, true
}

func (e *GPUEngine) rememberSource(t sharepickeripc.Target) {
	if err := os.MkdirAll(e.stateDir, 0o700); err != nil {
		log.Printf("recorder: remember %s: %v", t.Payload(), err)
		return
	}
	if err := atomicfile.WriteFile(e.sourcePath(), []byte(t.Payload()+"\n"), 0o600); err != nil {
		log.Printf("recorder: remember %s: %v", t.Payload(), err)
	}
}

func (e *GPUEngine) forgetSource() {
	if err := os.Remove(e.sourcePath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("recorder: forget the remembered source: %v", err)
	}
}

// gpuSession is an opened screen, held across the start delay, and the
// one capture it runs, which Close ends before it releases the screen
// the capture encodes from.
type gpuSession struct {
	screen  *screen
	audio   *pulse.Service
	wall    wallClock
	capture *recording
}

// errSessionCaptures is a second capture asked of a session.
var errSessionCaptures = errors.New("recorder: the session already runs a capture")

// Start implements Session: the parts opts asks for, into a new file.
func (g *gpuSession) Start(opts Options, term func(err error)) (Recording, error) {
	if g.capture != nil {
		return nil, errSessionCaptures
	}
	parts, err := g.parts(opts)
	if err != nil {
		return nil, err
	}
	rec, err := startRecording(parts, opts, term)
	if err != nil {
		return nil, err
	}
	g.capture = rec
	return rec, nil
}

// StartReplay implements Session: the parts opts asks for, into a ring
// holding span.
func (g *gpuSession) StartReplay(opts Options, span time.Duration, term func(err error), onKey func()) (Replay, error) {
	if g.capture != nil {
		return nil, errSessionCaptures
	}
	parts, err := g.parts(opts)
	if err != nil {
		return nil, err
	}
	rp, err := startReplay(parts, span, term, onKey)
	if err != nil {
		return nil, err
	}
	g.capture = rp.rec
	return rp, nil
}

// parts are the encoder on the screen's GPU, the webcam and the audio
// sources opts asks for.
func (g *gpuSession) parts(opts Options) (recordingParts, error) {
	sources, err := audioSources(g.audio, opts)
	if err != nil {
		return recordingParts{}, err
	}
	fps := max(opts.Framerate, 1)
	video, err := newGPUVideo(g.screen, fps)
	if err != nil {
		return recordingParts{}, err
	}
	parts := recordingParts{video: video, audio: sources, fps: fps, wall: g.wall}
	if opts.Webcam != nil {
		size := g.screen.frameSize()
		width, errW := intconv.Exact[int32](size.X)
		height, errH := intconv.Exact[int32](size.Y)
		if err := errors.Join(errW, errH); err != nil {
			return recordingParts{}, errors.Join(fmt.Errorf("recorder: a %dx%d frame: %w", size.X, size.Y, err), video.Close())
		}
		parts.camRect = webcamframe.Rect(opts.Webcam.Placement, width, height)
		cam, err := openWebcam(opts.Webcam.Device, parts.camRect.Size())
		if err != nil {
			return recordingParts{}, errors.Join(err, video.Close())
		}
		parts.cam = cam
	}
	return parts, nil
}

// Close ends the session's capture, unless a Stop already has, then
// releases the screen.
func (g *gpuSession) Close() error {
	var err error
	if g.capture != nil {
		err = g.capture.end()
	}
	return errors.Join(err, g.screen.Close())
}

// audioSources are the captures opts asks for: the desktop (the
// default sink's monitor) and the microphone.
func audioSources(audio *pulse.Service, opts Options) ([]startAudio, error) {
	var targets []pulse.CaptureTarget
	if opts.SystemAudio {
		targets = append(targets, pulse.CaptureDefaultMonitor())
	}
	if opts.Microphone {
		mic := pulse.CaptureDefaultInput()
		if opts.MicrophoneDevice != "" {
			var err error
			if mic, err = pulse.CaptureNamed(opts.MicrophoneDevice); err != nil {
				return nil, fmt.Errorf("recorder: microphone: %w", err)
			}
		}
		targets = append(targets, mic)
	}
	if len(targets) == 0 {
		return nil, nil
	}
	if audio == nil {
		return nil, fmt.Errorf("recorder: %s asked for, but no audio server is connected", targets)
	}
	sources := make([]startAudio, len(targets))
	for i, t := range targets {
		sources[i] = func(onData func([]byte)) (audioCapture, error) {
			c, err := audio.Capture(t, pulse.CaptureSpec{Name: identity.Name + " recorder", Rate: audioRate, Channels: audioChannels, FragmentFrames: audioFragment}, onData)
			if err != nil {
				return nil, fmt.Errorf("recorder: capture %s: %w", t, err)
			}
			return c, nil
		}
	}
	return sources, nil
}
