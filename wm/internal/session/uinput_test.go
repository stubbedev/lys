package session

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/uaccess"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/looptest"
	"github.com/stubbedev/lys/wm/internal/testenv"
	"github.com/stubbedev/lys/wm/internal/xkb"
)

const (
	uiSetEvBit        = 0x40045564
	uiSetKeyBit       = 0x40045565
	uiSetRelBit       = 0x40045566
	uiSetLEDBit       = 0x40045569
	uiSetSwBit        = 0x4004556d
	uiSetAbsBit       = 0x40045567
	uiSetPropBit      = 0x4004556e
	uiAbsSetup        = 0x401c5504
	uiDevCreate       = 0x5501
	uiDevDestroy      = 0x5502
	uiDevSetup        = 0x405c5503
	uiGetSysname      = 0x8040552c
	evSyn             = 0
	evRel             = 2
	evAbs             = 3
	evSw              = 5
	swHeadphoneInsert = 2
	relX              = 0
	relY              = 1
	relWheel          = 8
	relWheelHi        = 11
	busUSB            = 3
	busVirtual        = 6
	busI2C            = 0x18
	inputPropPointer  = 0
	absX              = 0x00
	absY              = 0x01
	absMTSlot         = 0x2f
	absMTPositionX    = 0x35
	absMTPositionY    = 0x36
	absMTTrackingID   = 0x39
	evdevRevoke       = 0x40044591
)

type uinputAbsSetup struct {
	code                                            uint16
	_                                               uint16
	value, minimum, maximum, fuzz, flat, resolution int32
}

type uinputAxis struct {
	code     uint16
	max, res int32
}

type uinputSpec struct {
	name string
	bus  uint16
	bits []uinputBit
	axes []uinputAxis
}

const virtualMouse = "lys-wm virtual mouse"

type uinputSetup struct {
	bustype, vendor, product, version uint16
	name                              [80]byte
	ffEffectsMax                      uint32
}

type virtualDevice struct {
	f    *os.File
	node string
}

func ioctl(fd uintptr, req uintptr, arg uintptr) error {
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, fd, req, arg); errno != 0 {
		return errno
	}
	return nil
}

const virtualKeyboard = "lys-wm virtual keyboard"

type uinputBit struct{ req, v uintptr }

var mouseBits = []uinputBit{
	{uiSetEvBit, evdev.EvKey},
	{uiSetEvBit, evRel},
	{uiSetKeyBit, evdev.BTNLeft},
	{uiSetKeyBit, evdev.BTNRight},
	{uiSetRelBit, relX},
	{uiSetRelBit, relY},
	{uiSetRelBit, relWheel},
	{uiSetRelBit, relWheelHi},
}

func newVirtualMouse(t testing.TB) *virtualDevice {
	t.Helper()
	return newVirtualDevice(t, virtualMouse, mouseBits)
}

func newVirtualKeyboard(t *testing.T) *virtualDevice {
	t.Helper()
	return newVirtualDevice(t, virtualKeyboard, []uinputBit{
		{uiSetEvBit, evdev.EvKey},
		{uiSetEvBit, evdev.EvLED},
		{uiSetKeyBit, evdev.KeyCapsLock},
		{uiSetLEDBit, evdev.LEDCapsL},
	})
}

func newVirtualDevice(t testing.TB, devName string, bits []uinputBit) *virtualDevice {
	t.Helper()
	return newUinputDevice(t, uinputSpec{name: devName, bus: busVirtual, bits: bits})
}

func newUinputDevice(t testing.TB, spec uinputSpec) *virtualDevice {
	t.Helper()
	testenv.OwnSeat(t, "create input devices, which every session on the machine sees")
	f, err := os.OpenFile("/dev/uinput", os.O_RDWR|unix.O_NONBLOCK, 0)
	if err != nil {
		t.Skipf("no uinput here: %v", err)
	}
	t.Cleanup(func() { _ = f.Close() })
	fd := f.Fd()
	l, added := watchInputAdds(t)
	bits := slices.Clone(spec.bits)
	if len(spec.axes) > 0 {
		bits = append(bits, uinputBit{uiSetEvBit, evAbs})
	}
	for _, a := range spec.axes {
		bits = append(bits, uinputBit{uiSetAbsBit, uintptr(a.code)})
	}
	for _, b := range bits {
		if err := ioctl(fd, b.req, b.v); err != nil {
			t.Fatalf("uinput bit %#x %d: %v", b.req, b.v, err)
		}
	}
	setup := uinputSetup{bustype: spec.bus, vendor: 0x1234, product: 0x5678}
	copy(setup.name[:], spec.name)
	if err := ioctl(fd, uiDevSetup, uintptr(unsafe.Pointer(&setup))); err != nil {
		t.Fatalf("uinput setup: %v", err)
	}
	for _, a := range spec.axes {
		abs := uinputAbsSetup{code: a.code, maximum: a.max, resolution: a.res}
		if err := ioctl(fd, uiAbsSetup, uintptr(unsafe.Pointer(&abs))); err != nil {
			t.Fatalf("uinput axis %#x: %v", a.code, err)
		}
	}
	if err := ioctl(fd, uiDevCreate, 0); err != nil {
		t.Fatalf("uinput create: %v", err)
	}
	t.Cleanup(func() { _ = ioctl(fd, uiDevDestroy, 0) })
	var name [64]byte
	if err := ioctl(fd, uiGetSysname, uintptr(unsafe.Pointer(&name))); err != nil {
		t.Fatalf("uinput sysname: %v", err)
	}
	sys := filepath.Join(SystemRoots().Sys, "devices/virtual/input", strings.TrimRight(string(name[:]), "\x00"))
	var node string
	looptest.RunUntil(t, l, "udevd's add of the event node under "+sys, func() bool {
		for syspath, devnode := range added {
			if filepath.Dir(syspath) == sys && strings.HasPrefix(filepath.Base(syspath), "event") {
				node = devnode
				return true
			}
		}
		return false
	})
	r, err := os.Open(node)
	if errors.Is(err, os.ErrPermission) {
		t.Skipf("udev never let this user read the event node: %v", err)
	}
	if err != nil {
		t.Fatalf("open the event node udevd added: %v", err)
	}
	_ = r.Close()
	return &virtualDevice{f: f, node: node}
}

func watchInputAdds(t testing.TB) (*loop.Loop, map[string]string) {
	t.Helper()
	l, err := loop.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	added := map[string]string{}
	m, err := Watch(l, SystemRoots(), UdevFilter{Seat: uaccess.DefaultSeat, Subsystems: []Subsystem{Input}}, func(ev UdevEvent) error {
		switch ev.Action {
		case Overflow:
			return errors.New("udev events overflowed while waiting for a virtual device's event node")
		case Add:
			added[ev.Syspath] = ev.Devnode
		}
		return nil
	})
	if err != nil {
		t.Fatalf("watch udev for the virtual device: %v", err)
	}
	t.Cleanup(func() { _ = m.Close() })
	return l, added
}

func (v *virtualDevice) awaitLED(t *testing.T, code uint16, value int32) {
	t.Helper()
	buf := make([]byte, 24)
	waittest.Until(t, func() bool {
		for {
			n, err := unix.Read(int(v.f.Fd()), buf)
			if errors.Is(err, unix.EAGAIN) {
				return false
			}
			if err != nil {
				t.Fatal(err)
			}
			if n == len(buf) && binary.NativeEndian.Uint16(buf[16:]) == evdev.EvLED && binary.NativeEndian.Uint16(buf[18:]) == code && int32(binary.NativeEndian.Uint32(buf[20:])) == value {
				return true
			}
		}
	}, fmt.Sprintf("LED %d to become %d", code, value))
}

func (v *virtualDevice) emit(t testing.TB, events ...[3]int32) {
	t.Helper()
	buf := make([]byte, 0, 24*(len(events)+1))
	for _, e := range append(events, [3]int32{evSyn, 0, 0}) {
		buf = append(buf, make([]byte, 16)...)
		buf = binary.NativeEndian.AppendUint16(buf, uint16(e[0]))
		buf = binary.NativeEndian.AppendUint16(buf, uint16(e[1]))
		buf = binary.NativeEndian.AppendUint32(buf, uint32(e[2]))
	}
	if _, err := v.f.Write(buf); err != nil {
		t.Fatal(err)
	}
}

type inputRecorder struct {
	backend.Handler
	devices []backend.Device
	axes    []backend.PointerAxis
}

func (r *inputRecorder) DeviceAdded(d backend.Device) error {
	r.devices = append(r.devices, d)
	return nil
}

func (r *inputRecorder) DeviceRemoved(backend.Device) error { return nil }

func (r *inputRecorder) Input(_ backend.Device, e backend.Event) error {
	if a, ok := e.(*backend.PointerAxis); ok {
		r.axes = append(r.axes, *a)
	}
	return nil
}

func (in *Libinput) waitAxis(t *testing.T, rec *inputRecorder) backend.PointerAxis {
	t.Helper()
	looptest.RunUntil(t, in.loop, "a scroll event", func() bool { return len(rec.axes) > 0 })
	a := rec.axes[0]
	rec.axes = rec.axes[:0]
	return a
}

func TestLibinputAppliesAndReappliesPointerSettings(t *testing.T) {
	mouse := newVirtualMouse(t)
	in := libinput(t, grabbingOpener{PlainOpener{}})
	rec := &inputRecorder{}
	in.Start(rec)
	scrolling := DefaultInputConfig()
	scrolling.Classes[backend.ClassPointer].DeviceConfig = DeviceConfig{NaturalScroll: new(true), ScrollFactor: new(2.0)}
	if err := in.Reconfigure(scrolling); err != nil {
		t.Fatal(err)
	}
	in.addNow(t, mouse.node)
	looptest.RunUntil(t, in.loop, "the mouse's DeviceAdded", func() bool { return len(rec.devices) > 0 })
	if len(rec.devices) != 1 || rec.devices[0].Name() != virtualMouse {
		t.Fatalf("added %v", rec.devices)
	}
	click := func() backend.PointerAxis {
		mouse.emit(t, [3]int32{evRel, relWheel, 1}, [3]int32{evRel, relWheelHi, 120})
		return in.waitAxis(t, rec)
	}
	if a := click(); a.Value120 != 240 || a.Value <= 0 {
		t.Fatalf("a wheel click up with natural scrolling and factor 2: %+v", a)
	}
	if err := in.Reconfigure(DefaultInputConfig()); err != nil {
		t.Fatal(err)
	}
	if a := click(); a.Value120 != -120 || a.Value >= 0 {
		t.Fatalf("a wheel click up after reloading to the defaults: %+v", a)
	}
	tapping := DefaultInputConfig()
	tapping.Devices = map[string]NamedDeviceConfig{virtualMouse: {DeviceConfig: DeviceConfig{Tap: new(true)}}}
	err := in.Reconfigure(tapping)
	if err == nil || !strings.Contains(err.Error(), `"`+virtualMouse+`" has no tap setting`) {
		t.Fatalf("tapping on a mouse: %v", err)
	}
}

func TestLibinputSetsKeyboardLEDs(t *testing.T) {
	kbd := newVirtualKeyboard(t)
	in := libinput(t, PlainOpener{})
	rec := &inputRecorder{}
	in.Start(rec)
	in.addNow(t, kbd.node)
	looptest.RunUntil(t, in.loop, "the keyboard's DeviceAdded", func() bool { return len(rec.devices) > 0 })
	if len(rec.devices) != 1 || rec.devices[0].Name() != virtualKeyboard {
		t.Fatalf("added %v", rec.devices)
	}
	leds, ok := rec.devices[0].(backend.KeyboardLEDs)
	if !ok {
		t.Fatal("a libinput keyboard has no LEDs to set")
	}
	leds.SetLEDs(xkb.Locks{Caps: true})
	kbd.awaitLED(t, evdev.LEDCapsL, 1)
	leds.SetLEDs(xkb.Locks{})
	kbd.awaitLED(t, evdev.LEDCapsL, 0)
}

type motionRecorder struct {
	backend.Handler
	motions []backend.PointerMotion
	frames  int
	count   int
	stopAt  int
	loop    *loop.Loop
}

func (*motionRecorder) DeviceAdded(backend.Device) error   { return nil }
func (*motionRecorder) DeviceRemoved(backend.Device) error { return nil }

func TestLibinputPointerMotionBecomesEvents(t *testing.T) {
	mouse := newVirtualMouse(t)
	in := libinput(t, grabbingOpener{PlainOpener{}})
	rec := &motionRecorder{}
	in.Start(rec)
	in.addNow(t, mouse.node)
	mouse.emit(t, [3]int32{evRel, relX, 7}, [3]int32{evRel, relY, -3})
	looptest.RunUntil(t, in.loop, "a motion and its frame", func() bool { return len(rec.motions) > 0 && rec.frames > 0 })
	m := rec.motions[0]
	if m.Time <= 0 || m.DX <= 0 || m.DY >= 0 || m.UnaccelDX != 7 || m.UnaccelDY != -3 {
		t.Fatalf("the motion arrived as %+v", m)
	}
	if rec.frames != len(rec.motions) {
		t.Fatalf("%d frames for %d motions", rec.frames, len(rec.motions))
	}
}

func BenchmarkLibinputMotion(b *testing.B) {
	mouse := newVirtualMouse(b)
	in := libinput(b, grabbingOpener{PlainOpener{}})
	rec := &motionRecorder{loop: in.loop}
	in.Start(rec)
	in.addNow(b, mouse.node)
	events := binaryMotions(50)
	b.ReportAllocs()
	b.ResetTimer()
	for rec.count < b.N {
		b.StopTimer()
		if _, err := mouse.f.Write(events); err != nil {
			b.Fatal(err)
		}
		rec.stopAt = rec.count + 50
		b.StartTimer()
		if err := in.loop.Run(); err != nil {
			b.Fatal(err)
		}
	}
}

func binaryMotions(n int) []byte {
	var buf []byte
	event := func(typ, code uint16, value int32) {
		buf = append(buf, make([]byte, 16)...)
		buf = binary.NativeEndian.AppendUint16(buf, typ)
		buf = binary.NativeEndian.AppendUint16(buf, code)
		buf = binary.NativeEndian.AppendUint32(buf, uint32(value))
	}
	for i := range n {
		event(evRel, relX, int32(1-2*(i%2)))
		event(evSyn, 0, 0)
	}
	return buf
}

func (r *motionRecorder) Input(_ backend.Device, e backend.Event) error {
	switch e := e.(type) {
	case *backend.PointerMotion:
		r.count++
		if r.count == r.stopAt {
			r.loop.Stop()
		}
		if len(r.motions) < 8 {
			r.motions = append(r.motions, *e)
		}
	case *backend.PointerFrame:
		r.frames++
	}
	return nil
}

const (
	virtualTouchpad = "lys-wm virtual touchpad"
	dockMouse       = "lys-wm virtual dock mouse"
)

func newVirtualTouchpad(t *testing.T) *virtualDevice {
	t.Helper()
	return newUinputDevice(t, uinputSpec{
		name: virtualTouchpad,
		bus:  busI2C,
		bits: []uinputBit{
			{uiSetEvBit, evdev.EvKey},
			{uiSetPropBit, inputPropPointer},
			{uiSetKeyBit, evdev.BTNLeft},
			{uiSetKeyBit, evdev.BTNRight},
			{uiSetKeyBit, evdev.BTNToolFinger},
			{uiSetKeyBit, evdev.BTNTouch},
			{uiSetKeyBit, evdev.BTNToolDoubleTap},
		},
		axes: []uinputAxis{
			{code: absX, max: 1000, res: 10},
			{code: absY, max: 600, res: 10},
			{code: absMTSlot, max: 1},
			{code: absMTPositionX, max: 1000, res: 10},
			{code: absMTPositionY, max: 600, res: 10},
			{code: absMTTrackingID, max: 65535},
		},
	})
}

type holderOpener struct {
	mu       sync.Mutex
	held     map[Device]int
	inactive bool
}

func (o *holderOpener) setActive(active bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.inactive = !active
}

func newHolderOpener(t *testing.T) *holderOpener {
	o := &holderOpener{held: map[Device]int{}}
	t.Cleanup(func() {
		o.mu.Lock()
		defer o.mu.Unlock()
		for _, fd := range o.held {
			_ = unix.Close(fd)
		}
	})
	return o
}

func (o *holderOpener) TakeDevice(path string) (TakenDevice, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	d, err := DeviceOf(path)
	if err != nil {
		return TakenDevice{}, err
	}
	if o.inactive {
		t, err := PlainOpener{}.TakeDevice(path)
		if err != nil {
			return TakenDevice{}, err
		}
		if err := ioctl(uintptr(t.FD), evdevRevoke, 0); err != nil {
			return TakenDevice{}, errors.Join(fmt.Errorf("revoke %s as a paused session's take: %w", path, err), unix.Close(t.FD))
		}
		t.Inactive = true
		return t, nil
	}
	fd, held := o.held[d]
	if !held {
		t, err := PlainOpener{}.TakeDevice(path)
		if err != nil {
			return TakenDevice{}, err
		}
		fd = t.FD
		o.held[d] = fd
	}
	dup, err := unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return TakenDevice{}, fmt.Errorf("duplicate %s: %w", path, err)
	}
	return TakenDevice{FD: dup, Device: d}, nil
}

func (o *holderOpener) ReleaseDevice(d Device) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	fd, held := o.held[d]
	if !held {
		return nil
	}
	delete(o.held, d)
	return errors.Join(ioctl(uintptr(fd), evdevRevoke, 0), unix.Close(fd))
}

type dockRecorder struct {
	backend.Handler
	added, removed, pressed []string
}

func (r *dockRecorder) DeviceAdded(d backend.Device) error {
	r.added = append(r.added, d.Name())
	return nil
}

func (r *dockRecorder) DeviceRemoved(d backend.Device) error {
	r.removed = append(r.removed, d.Name())
	return nil
}

func (r *dockRecorder) Input(d backend.Device, e backend.Event) error {
	if b, ok := e.(*backend.PointerButton); ok && b.Pressed {
		r.pressed = append(r.pressed, d.Name())
	}
	return nil
}

func TestRemovingADocksMouseLeavesTheInternalTouchpadInTheSetDeliveringEvents(t *testing.T) {
	touchpad := newVirtualTouchpad(t)
	mouse := newUinputDevice(t, uinputSpec{name: dockMouse, bus: busUSB, bits: mouseBits})
	in := libinputReporting(t, newHolderOpener(t), func(err error) { t.Log(err) })
	rec := &dockRecorder{}
	in.Start(rec)
	config := DefaultInputConfig()
	config.Classes[backend.ClassTouchpad].DeviceConfig = DeviceConfig{DisabledOnExternalMouse: new(true)}
	if err := in.Reconfigure(config); err != nil {
		t.Fatal(err)
	}
	in.addNow(t, touchpad.node)
	in.addNow(t, mouse.node)
	looptest.RunUntil(t, in.loop, "the touchpad's and the dock mouse's DeviceAdded", func() bool { return len(rec.added) == 2 })
	if err := in.Park(); err != nil {
		t.Fatal(err)
	}
	mouse.emit(t, [3]int32{evRel, relX, 5})
	in.onReader(t, "the dock's mouse moves, which suspends the touchpad, and goes, which resumes it", func(r *inputReader) error {
		if err := r.read(loop.Readable); err != nil {
			return err
		}
		r.remove(mouse.node)
		return nil
	})
	if err := in.Unpark(); err != nil {
		t.Fatal(err)
	}
	in.reader.work.Wait()
	touchpad.emit(t, [3]int32{evdev.EvKey, evdev.BTNLeft, 1})
	touchpad.emit(t, [3]int32{evdev.EvKey, evdev.BTNLeft, 0})
	looptest.RunUntil(t, in.loop, "a click on the touchpad, or its removal", func() bool {
		return len(rec.pressed) > 0 || slices.Contains(rec.removed, virtualTouchpad)
	})
	if slices.Contains(rec.removed, virtualTouchpad) {
		t.Fatalf("the touchpad left the device set when the dock's mouse went; removed %v", rec.removed)
	}
	if !slices.Equal(rec.removed, []string{dockMouse}) || !slices.Equal(rec.pressed, []string{virtualTouchpad}) {
		t.Fatalf("removed %v and clicked %v, want the dock's mouse removed and the touchpad clicked", rec.removed, rec.pressed)
	}
}

func TestAMouseRevokedAsItsSessionPausesComesBackOnTheResume(t *testing.T) {
	mouse := newVirtualMouse(t)
	opener := newHolderOpener(t)
	in := libinputReporting(t, opener, func(err error) { t.Errorf("revoking and resuming the mouse reported %v", err) })
	rec := &dockRecorder{}
	in.Start(rec)
	in.AddLater(mouse.node)
	looptest.RunUntil(t, in.loop, "the mouse's DeviceAdded", func() bool { return len(rec.added) == 1 })
	d, err := DeviceOf(mouse.node)
	if err != nil {
		t.Fatal(err)
	}
	opener.setActive(false)
	if err := opener.ReleaseDevice(d); err != nil {
		t.Fatal(err)
	}
	looptest.RunUntil(t, in.loop, "the revoked mouse's DeviceRemoved", func() bool { return len(rec.removed) == 1 })
	waittest.Until(t, func() bool {
		var retaking bool
		in.onReader(t, "look for the revoked mouse's take", func(r *inputReader) error {
			_, retaking = r.adding[mouse.node]
			return nil
		})
		return !retaking
	}, "the paused session's answer to the revoked mouse's take")
	in.Suspend()
	opener.setActive(true)
	in.ResumeLater()
	looptest.RunUntil(t, in.loop, "the mouse's DeviceAdded after the resume", func() bool { return len(rec.added) == 2 })
	mouse.emit(t, [3]int32{evdev.EvKey, evdev.BTNLeft, 1})
	mouse.emit(t, [3]int32{evdev.EvKey, evdev.BTNLeft, 0})
	looptest.RunUntil(t, in.loop, "a click on the resumed mouse", func() bool { return len(rec.pressed) > 0 })
}

func TestAMouseRemovedAfterALibinputResumeLeavesLibinput(t *testing.T) {
	mouse := newVirtualMouse(t)
	in := libinput(t, PlainOpener{})
	rec := &dockRecorder{}
	in.Start(rec)
	in.addNow(t, mouse.node)
	in.onReader(t, "suspend, resume and remove the mouse", func(r *inputReader) error {
		r.suspend()
		if err := r.resume(); err != nil {
			return err
		}
		r.remove(mouse.node)
		if len(r.devices) != 0 {
			return fmt.Errorf("libinput still has %d devices after the mouse was removed following a resume", len(r.devices))
		}
		return nil
	})
	looptest.RunUntil(t, in.loop, "the mouse's removals", func() bool { return len(rec.removed) == 2 })
	if !slices.Equal(rec.added, []string{virtualMouse, virtualMouse}) {
		t.Fatalf("added %v, want the mouse once before and once after the resume", rec.added)
	}
}

func TestAMouseRevokedWhileItsSessionIsActiveIsReportedAndClicksAgain(t *testing.T) {
	mouse := newVirtualMouse(t)
	opener := newHolderOpener(t)
	var drops []error
	in := libinputReporting(t, opener, func(err error) {
		if !errors.Is(err, errDropped) {
			t.Errorf("revoking the mouse reported %v", err)
			return
		}
		drops = append(drops, err)
	})
	rec := &dockRecorder{}
	in.Start(rec)
	in.AddLater(mouse.node)
	looptest.RunUntil(t, in.loop, "the mouse's DeviceAdded", func() bool { return len(rec.added) == 1 })
	d, err := DeviceOf(mouse.node)
	if err != nil {
		t.Fatal(err)
	}
	if err := opener.ReleaseDevice(d); err != nil {
		t.Fatal(err)
	}
	looptest.RunUntil(t, in.loop, "the mouse added back after the revoke", func() bool { return len(rec.added) == 2 && len(drops) > 0 })
	if len(drops) != 1 || !strings.Contains(drops[0].Error(), mouse.node) || !strings.Contains(drops[0].Error(), virtualMouse) || !slices.Equal(rec.removed, []string{virtualMouse}) {
		t.Fatalf("revoking the mouse of an active session reported %v and removed %v, want one drop naming %q at %s", drops, rec.removed, virtualMouse, mouse.node)
	}
	mouse.emit(t, [3]int32{evdev.EvKey, evdev.BTNLeft, 1})
	mouse.emit(t, [3]int32{evdev.EvKey, evdev.BTNLeft, 0})
	looptest.RunUntil(t, in.loop, "a click on the mouse added back", func() bool { return len(rec.pressed) > 0 })
}
