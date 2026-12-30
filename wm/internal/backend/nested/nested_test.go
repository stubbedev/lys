package nested

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	compositors "github.com/stubbedev/lys/lib/compositor"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/fdtest"
	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wldisplay"
	"github.com/stubbedev/lys/lib/wltest"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/gpu"
	"github.com/stubbedev/lys/wm/internal/loop"
	cw "github.com/stubbedev/lys/wm/internal/protocol/client/wayland"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/render/vulkan"
	"github.com/stubbedev/lys/wm/internal/server"
	"github.com/stubbedev/lys/wm/internal/testenv"
	"github.com/stubbedev/lys/wm/internal/wire"
	"github.com/stubbedev/lys/wm/internal/wlclient/feedback"
)

var _ backend.Backend = (*Backend)(nil)

type sway struct {
	dir    string
	socket string
	env    []string
}

func startSway(t *testing.T) *sway {
	t.Helper()
	bin := wltest.Compositor(t, "sway")
	testenv.Require(t, "swaymsg")
	testenv.Require(t, "grim")
	dir := testenv.SocketDir(t)
	cfg := filepath.Join(dir, "config")
	if err := os.WriteFile(cfg, []byte("output * mode 640x480\ndefault_border none\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &sway{dir: dir, env: append(os.Environ(),
		xdg.RuntimeDirEnv+"="+dir,
		"WLR_BACKENDS=headless",
		"WLR_LIBINPUT_NO_DEVICES=1",
		"WLR_RENDERER=pixman",
		dbusx.SessionBusEnv+"=disabled:",
	)}
	var log bytes.Buffer
	cmd := exec.CommandContext(context.Background(), bin, "-c", cfg)
	cmd.Env, cmd.Stdout, cmd.Stderr = s.env, &log, &log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if t.Failed() {
			t.Logf("sway log:\n%s", log.String())
		}
	})
	waittest.UntilSlow(t, func() bool {
		sockets, _ := filepath.Glob(filepath.Join(dir, "wayland-[0-9]*"))
		ipc, _ := filepath.Glob(filepath.Join(dir, "sway-ipc.*.sock"))
		for _, p := range sockets {
			if !strings.HasSuffix(p, ".lock") && len(ipc) > 0 {
				s.socket = p
				s.env = append(s.env, wldisplay.Env+"="+p, compositors.SwaySocketEnv+"="+ipc[0])
				return true
			}
		}
		return false
	}, "sway to start")
	return s
}

func (s *sway) run(t *testing.T, name string, args ...string) []byte {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), name, args...)
	cmd.Env = s.env
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s %v: %v", name, args, err)
	}
	return out
}

func (s *sway) pixel(t *testing.T, x, y int) [3]byte {
	t.Helper()
	ppm := s.run(t, "grim", "-t", "ppm", "-")
	var w, h, maxval int
	var header int
	if _, err := fmt.Sscanf(string(ppm), "P6\n%d %d\n%d\n", &w, &h, &maxval); err != nil {
		t.Fatalf("grim output is not a PPM: %v", err)
	}
	for lines := 0; lines < 3; header++ {
		if ppm[header] == '\n' {
			lines++
		}
	}
	i := header + (y*w+x)*3
	return [3]byte(ppm[i : i+3])
}

func (s *sway) eventuallyShows(t *testing.T, x, y int) {
	t.Helper()
	want := [3]byte{compositor.Background.R(), compositor.Background.G(), compositor.Background.B()}
	waittest.UntilSlow(t, func() bool { return s.pixel(t, x, y) == want }, fmt.Sprintf("host pixel (%d, %d) to show lys-wm's background %v", x, y, want))
}

func TestNestedInSway(t *testing.T) {
	host := startSway(t)
	l, err := loop.New()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	b, err := New(l, host.socket, Options{Renderer: Soft})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	runtime := testenv.SocketDir(t)
	display, err := server.New(l, server.Options{Now: time.Now, RuntimeDir: runtime, Report: func(err error) { t.Error(err) }})
	if err != nil {
		t.Fatal(err)
	}
	comp, err := compositor.New(l, display, b, compositor.PlainConfig(testenv.Keymap(t), testenv.Font(t), testenv.Report(t)))
	if err != nil {
		t.Fatal(errors.Join(err, display.Close()))
	}
	defer func() {
		if err := errors.Join(display.Close(), comp.Close()); err != nil {
			t.Error(err)
		}
	}()
	done := make(chan error, 1)
	go func() { done <- l.Run() }()
	on := func(f func()) {
		ran := make(chan struct{})
		if err := l.Post(func() error {
			f()
			close(ran)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		select {
		case <-ran:
		case err := <-done:
			t.Fatalf("loop ended: %v", err)
		}
	}

	host.eventuallyShows(t, 320, 240)
	waittest.Until(t, func() bool {
		var host hostTiming
		on(func() { host = b.Outputs()[0].host })
		return host.vblank > 0
	}, "the nested output to take the host's presentation times")
	on(func() {
		if lead := b.Outputs()[0].LatchLead(); lead != 0 {
			t.Errorf("lead %v from a headless sway that reports no refresh, want none", lead)
		}
	})

	host.run(t, "swaymsg", "output", "HEADLESS-1", "mode", "800x600")
	waittest.Until(t, func() bool {
		var size image.Point
		on(func() { size = b.Outputs()[0].State().Mode.Size })
		return size == image.Pt(800, 600)
	}, "the nested output to follow the host output to 800x600")
	host.eventuallyShows(t, 790, 590)

	host.run(t, "swaymsg", `[app_id="lys-wm"]`, "kill")
	if err := waittest.For(t, done, "lys-wm to stop after its last host window closed"); !errors.Is(err, ErrClosed) {
		t.Fatalf("Run = %v, want ErrClosed after the host closed the window", err)
	}
}

type recorder struct {
	events        []backend.Event
	presentations []backend.Presentation
}

func (r *recorder) OutputAdded(backend.Output) error   { return nil }
func (r *recorder) OutputRemoved(backend.Output) error { return nil }
func (r *recorder) OutputChanged(backend.Output) error { return nil }
func (r *recorder) OutputDamaged(backend.Output) error { return nil }
func (r *recorder) Frame(backend.Output) error         { return nil }
func (r *recorder) DeviceAdded(backend.Device) error   { return nil }
func (r *recorder) DeviceRemoved(backend.Device) error { return nil }

func (r *recorder) Presented(_ backend.Output, p backend.Presentation) error {
	r.presentations = append(r.presentations, p)
	return nil
}

func (r *recorder) Input(_ backend.Device, e backend.Event) error {
	r.events = append(r.events, e)
	return nil
}

const rigStart = 42 * time.Second

func inputRig(t *testing.T) (*Backend, *Output, *recorder) {
	t.Helper()
	l, _, err := loop.NewManual(rigStart)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	r := &recorder{}
	b := &Backend{loop: l, handler: r}
	o := &Output{backend: b, surface: &cw.WlSurface{}, size: image.Pt(200, 100)}
	o.clock = backend.NewFrameClock(l.Compose, func() bool { return false }, func() error { return nil }, nil)
	b.outputs = []*Output{o}
	return b, o, r
}

func fixed(v float64) wire.Fixed { return wire.FixedFromFloat(v) }

func TestPointerEventsAreNormalisedToTheOutput(t *testing.T) {
	b, o, r := inputRig(t)
	p := pointerEvents{&Pointer{backend: b, value120: map[cw.WlPointerAxis]int32{}}}
	for _, err := range []error{
		p.Motion(nil, 0, fixed(10), fixed(10)),
		func() error { p.output = o; return nil }(),
		p.Motion(nil, 0, fixed(50), fixed(25)),
		p.Button(nil, 0, 0, evdev.BTNLeft, cw.WlPointerButtonStatePressed),
		p.AxisSource(nil, cw.WlPointerAxisSourceFinger),
		p.AxisValue120(nil, cw.WlPointerAxisVerticalScroll, 120),
		p.Axis(nil, 0, cw.WlPointerAxisVerticalScroll, fixed(15)),
		p.Frame(nil),
		p.Axis(nil, 0, cw.WlPointerAxisHorizontalScroll, fixed(-3)),
		p.Leave(nil, 0, o.surface),
		p.Motion(nil, 0, fixed(10), fixed(10)),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(r.events) != 5 {
		t.Fatalf("events = %#v, want motion, button, axis, frame, axis", r.events)
	}
	if m := r.events[0].(backend.PointerMotionAbsolute); m.Output != o || m.X != 0.25 || m.Y != 0.25 {
		t.Errorf("motion = %+v, want (0.25, 0.25) on the output", m)
	}
	if bt := r.events[1].(backend.PointerButton); bt.Button != 272 || !bt.Pressed {
		t.Errorf("button = %+v", bt)
	}
	if a := r.events[2].(backend.PointerAxis); a.Source != backend.Finger || a.Value120 != 120 || a.Value != 15 || a.Orientation != backend.Vertical {
		t.Errorf("axis = %+v", a)
	}
	if a := r.events[4].(backend.PointerAxis); a.Source != backend.Wheel || a.Value120 != 0 || a.Orientation != backend.Horizontal {
		t.Errorf("axis after the frame = %+v, want the source and value120 reset", a)
	}
}

func TestKeyboardReleasesHeldKeysOnLeave(t *testing.T) {
	b, _, r := inputRig(t)
	k := keyboardEvents{&Keyboard{backend: b, pressed: map[uint32]bool{}}}
	for _, err := range []error{
		k.Key(nil, 0, 0, 30, cw.WlKeyboardKeyStatePressed),
		k.Key(nil, 0, 0, 31, cw.WlKeyboardKeyStatePressed),
		k.Key(nil, 0, 0, 31, cw.WlKeyboardKeyStateRepeated),
		k.Key(nil, 0, 0, 31, cw.WlKeyboardKeyStateReleased),
		k.Leave(nil, 0, nil),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	for _, e := range r.events {
		key := e.(backend.Key)
		got = append(got, fmt.Sprintf("%d:%t", key.Code, key.Pressed))
	}
	if want := []string{"30:true", "31:true", "31:false", "30:false"}; !slices.Equal(got, want) {
		t.Fatalf("keys = %v, want %v: repeats dropped and held keys released on leave", got, want)
	}
}

func TestKeymapIsReadFromTheHost(t *testing.T) {
	b, _, _ := inputRig(t)
	k := keyboardEvents{&Keyboard{backend: b, pressed: map[uint32]bool{}}}
	fd, err := unix.MemfdCreate("keymap", unix.MFD_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	text := "xkb_keymap { };\x00"
	if _, err := unix.Write(fd, []byte(text)); err != nil {
		t.Fatal(err)
	}
	keymap := fdtest.WatchFD(t, fd)
	if err := k.Keymap(nil, cw.WlKeyboardKeymapFormatXkbV1, fd, uint32(len(text))); err != nil {
		t.Fatal(err)
	}
	if got := string(k.Keyboard.Keymap()); got != "xkb_keymap { };" {
		t.Fatalf("keymap = %q", got)
	}
	if keymap.Open(t) {
		t.Fatalf("the keymap fd %d was left open", fd)
	}
}

func TestRepeatInfoIsTheHostsLast(t *testing.T) {
	b, _, _ := inputRig(t)
	k := keyboardEvents{&Keyboard{backend: b, pressed: map[uint32]bool{}}}
	if rate, delay, advertised := k.Keyboard.RepeatInfo(); advertised {
		t.Fatalf("a keyboard whose host sent no repeat_info reports %d,%d as advertised", rate, delay)
	}
	if err := k.RepeatInfo(nil, 40, 250); err != nil {
		t.Fatal(err)
	}
	if rate, delay, advertised := k.Keyboard.RepeatInfo(); !advertised || rate != 40 || delay != 250 {
		t.Fatalf("repeat info = %d,%d,%v, want the host's 40,250", rate, delay, advertised)
	}
	if err := k.RepeatInfo(nil, 20, 500); err != nil {
		t.Fatal(err)
	}
	if rate, delay, advertised := k.Keyboard.RepeatInfo(); !advertised || rate != 20 || delay != 500 {
		t.Fatalf("repeat info = %d,%d,%v, want the host's last, 20,500", rate, delay, advertised)
	}
}

func TestAHostRepeatRateOfZeroReportsNoRepeat(t *testing.T) {
	b, _, _ := inputRig(t)
	k := keyboardEvents{&Keyboard{backend: b, pressed: map[uint32]bool{}}}
	if err := k.RepeatInfo(nil, 0, 250); err != nil {
		t.Fatal(err)
	}
	if rate, delay, advertised := k.Keyboard.RepeatInfo(); !advertised || rate != 0 || delay != 250 {
		t.Fatalf("repeat info = %d,%d,%v, want an advertised rate of 0 the host turned repeat off with", rate, delay, advertised)
	}
}

func TestTouchTracksPointsPerOutput(t *testing.T) {
	b, o, r := inputRig(t)
	tc := touchEvents{&Touch{backend: b, outputs: map[int32]*Output{}}}
	for _, err := range []error{
		tc.Down(nil, 0, 0, o.surface, 1, fixed(100), fixed(50)),
		tc.Down(nil, 0, 0, o.surface, 2, fixed(20), fixed(10)),
		tc.Motion(nil, 0, 1, fixed(150), fixed(50)),
		tc.Up(nil, 0, 0, 1),
		tc.Frame(nil),
		tc.Cancel(nil),
		tc.Motion(nil, 0, 2, fixed(1), fixed(1)),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(r.events) != 6 {
		t.Fatalf("events = %#v", r.events)
	}
	if d := r.events[0].(backend.TouchDown); d.Output != o || d.X != 0.5 || d.Y != 0.5 {
		t.Errorf("down = %+v", d)
	}
	if m := r.events[2].(backend.TouchMotion); m.X != 0.75 {
		t.Errorf("motion = %+v", m)
	}
	if c := r.events[5].(backend.TouchCancel); c.ID != 2 {
		t.Errorf("cancel = %+v, want the remaining point 2", c)
	}
}

func TestHostInputAndPresentationsAreStampedByTheLoopClock(t *testing.T) {
	b, o, r := inputRig(t)
	p := pointerEvents{&Pointer{backend: b, value120: map[cw.WlPointerAxis]int32{}}}
	p.output = o
	k := keyboardEvents{&Keyboard{backend: b, pressed: map[uint32]bool{}}}
	tc := touchEvents{&Touch{backend: b, outputs: map[int32]*Output{}}}
	for _, err := range []error{
		p.Motion(nil, 0, fixed(50), fixed(25)),
		p.Button(nil, 0, 0, evdev.BTNLeft, cw.WlPointerButtonStatePressed),
		p.Axis(nil, 0, cw.WlPointerAxisVerticalScroll, fixed(15)),
		p.Frame(nil),
		k.Key(nil, 0, 0, 30, cw.WlKeyboardKeyStatePressed),
		k.Leave(nil, 0, nil),
		tc.Down(nil, 0, 0, o.surface, 1, fixed(100), fixed(50)),
		tc.Motion(nil, 0, 1, fixed(150), fixed(50)),
		tc.Up(nil, 0, 0, 1),
		tc.Frame(nil),
		tc.Down(nil, 0, 0, o.surface, 2, fixed(100), fixed(50)),
		tc.Cancel(nil),
		o.frameDone(),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(r.events) != 12 {
		t.Fatalf("events = %#v, want twelve", r.events)
	}
	for _, e := range r.events {
		if got := e.Timestamp(); got != rigStart {
			t.Errorf("%T stamped %v, want the loop's %v", e, got, rigStart)
		}
	}
	if len(r.presentations) != 1 || r.presentations[0].Time != rigStart {
		t.Fatalf("presentations = %+v, want one at the loop's %v", r.presentations, rigStart)
	}
}

type idleFrames struct {
	recorder
	limit  int
	frames int
}

func (h *idleFrames) OutputAdded(o backend.Output) error { return o.ScheduleFrame() }

func (h *idleFrames) Frame(o backend.Output) error {
	if h.frames++; h.frames > h.limit {
		return nil
	}
	return o.ScheduleFrame()
}

func TestFramesThatPresentNothingWaitForTheHost(t *testing.T) {
	host := startSway(t)
	l, err := loop.New()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	b, err := New(l, host.socket, Options{Renderer: Soft})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	const span = 200 * time.Millisecond
	h := &idleFrames{limit: int(span/(16*time.Millisecond)) + 3}
	if err := b.Start(h); err != nil {
		t.Fatal(err)
	}
	stop, err := l.AddTimer(func() error {
		l.Stop()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stop.Remove()
	if err := stop.Arm(span); err != nil {
		t.Fatal(err)
	}
	if err := l.Run(); err != nil {
		t.Fatal(err)
	}
	if h.frames == 0 || h.frames > h.limit {
		t.Fatalf("%d frames that presented nothing in %v, want between 1 and %d", h.frames, span, h.limit)
	}
}

func hostTaking(modifiers ...fourcc.Modifier) feedback.Feedback {
	var fb feedback.Feedback
	formats := make([]gpu.FormatModifier, len(modifiers))
	for i, m := range modifiers {
		formats[i] = gpu.FormatModifier{Format: dmabufFormat, Modifier: m}
	}
	fb.Tranches = []feedback.Tranche{{Formats: formats}}
	return fb
}

func TestAHostLayoutIsChosenFromWhatBothSidesTake(t *testing.T) {
	const tiled = fourcc.Modifier(1)
	for _, tc := range []struct {
		name     string
		host     []fourcc.Modifier
		rendered []fourcc.Modifier
		want     hostLayout
		ok       bool
	}{
		{"a shared modifier", []fourcc.Modifier{tiled}, []fourcc.Modifier{tiled}, hostLayout{direct: true}, true},
		{"implicit only, the device renders linear", []fourcc.Modifier{fourcc.Invalid}, []fourcc.Modifier{tiled, fourcc.Linear}, hostLayout{modifier: fourcc.Invalid}, true},
		{"implicit only, the device renders no linear", []fourcc.Modifier{fourcc.Invalid}, []fourcc.Modifier{tiled}, hostLayout{modifier: fourcc.Invalid, copied: true}, true},
		{"linear only, the device renders no linear", []fourcc.Modifier{fourcc.Linear}, []fourcc.Modifier{tiled}, hostLayout{modifier: fourcc.Linear, copied: true}, true},
		{"nothing in common", []fourcc.Modifier{tiled + 1}, []fourcc.Modifier{tiled}, hostLayout{}, false},
	} {
		host := hostTaking(tc.host...)
		got, ok := chooseHostLayout(host, tc.rendered, hostImports(host, tc.rendered))
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: %+v, %v, want %+v, %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

func TestVulkanSharesLinearBytesWithAHostOfImplicitModifiers(t *testing.T) {
	r := testenv.VulkanDMABUFs(t)
	rendered, err := r.ExportModifiers(dmabufFormat)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(rendered, fourcc.Linear) {
		t.Skipf("%s renders no linear; TestVulkanCopiesLinearBytes covers it", r.Device().Name())
	}
	s := &vulkanStack{r: r}
	modifiers, err := s.modifiers(hostTaking(fourcc.Invalid))
	if err != nil {
		t.Fatal(err)
	}
	checkLinearBytes(t, r, s, modifiers, r, fourcc.Linear)
}

func TestVulkanCopiesLinearBytesForADeviceThatRendersNoLinear(t *testing.T) {
	r := testenv.VulkanDMABUFs(t)
	checkLinearBytes(t, r, &vulkanStack{r: r, layout: hostLayout{modifier: fourcc.Invalid, copied: true}}, nil, r, fourcc.Linear)
}

func TestAVulkanStackLeavesNoDescriptorOfABufferItFreed(t *testing.T) {
	r := testenv.VulkanDMABUFs(t)
	rendered, err := r.ExportModifiers(dmabufFormat)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		layout    hostLayout
		modifiers []fourcc.Modifier
	}{
		{"rendered in place", hostLayout{direct: true}, rendered},
		{"copied into", hostLayout{modifier: fourcc.Linear, copied: true}, nil},
	} {
		s := &vulkanStack{r: r, layout: tc.layout}
		before := testenv.OpenDMABUFs(t)
		b, err := s.allocate(image.Pt(16, 8), tc.modifiers)
		if err != nil {
			t.Fatalf("a buffer %s: %v", tc.name, err)
		}
		if held := testenv.OpenDMABUFs(t); held < before+len(b.dmabuf.Planes) {
			t.Errorf("a buffer %s: %d dma-buf descriptors are open while it is shared, %d before: its %d planes are not among them", tc.name, held, before, len(b.dmabuf.Planes))
		}
		if err := b.free(); err != nil {
			t.Fatalf("a buffer %s: %v", tc.name, err)
		}
		if open := testenv.OpenDMABUFs(t); open != before {
			t.Errorf("a buffer %s: %d dma-buf descriptors are open after it was freed, %d before it was allocated", tc.name, open, before)
		}
	}
}

type dmabufHost interface {
	render.Renderer
	ImportTexture(b gpu.DMABUF) (render.Texture, error)
}

func checkLinearBytes(t *testing.T, r *vulkan.Renderer, s *vulkanStack, modifiers []fourcc.Modifier, host dmabufHost, as fourcc.Modifier) {
	t.Helper()
	size := image.Pt(16, 8)
	b, err := s.allocate(size, modifiers)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := b.free(); err != nil {
			t.Error(err)
		}
	}()
	if b.dmabuf.Modifier != fourcc.Invalid {
		t.Errorf("the host is told about modifier %v, want the implicit one", b.dmabuf.Modifier)
	}
	p, err := r.Begin(b.target, render.Region{image.Rectangle{Max: size}})
	if err != nil {
		t.Fatal(err)
	}
	p.Clear(render.Color(0xffff0000))
	p.FillRect(image.Rect(0, 4, 16, 8), render.Color(0xff0000ff), render.Mask{})
	if err := p.End(); err != nil {
		t.Fatal(err)
	}
	if b.prepare != nil {
		if err := b.prepare(); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Finish(); err != nil {
		t.Fatal(err)
	}
	imported := b.dmabuf
	imported.Modifier = as
	tex, err := host.ImportTexture(imported)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tex.Destroy(); err != nil {
			t.Error(err)
		}
	}()
	out, err := host.NewTarget(size)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := out.Destroy(); err != nil {
			t.Error(err)
		}
	}()
	p, err = host.Begin(out, render.Region{image.Rectangle{Max: size}})
	if err != nil {
		t.Fatal(err)
	}
	p.Clear(render.Color(0))
	p.DrawTexture(tex, render.FRect{W: 16, H: 8}.Source(), image.Rectangle{Max: size}, render.Normal, 1, render.Mask{})
	if err := p.End(); err != nil {
		t.Fatal(err)
	}
	pix := make([]byte, size.X*4*size.Y)
	if err := out.Read(pix, size.X*4); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		at   image.Point
		want [3]byte
	}{{image.Pt(8, 1), [3]byte{0, 0, 0xff}}, {image.Pt(8, 6), [3]byte{0xff, 0, 0}}} {
		at := c.at.Y*size.X*4 + c.at.X*4
		if got := [3]byte(pix[at : at+3]); got != c.want {
			t.Errorf("%v reads BGR %v, want %v", c.at, got, c.want)
		}
	}
}
