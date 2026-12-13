package brightness

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"
)

// fakeMonitor speaks DDC/CI's luminance get/set on one fake bus.
type fakeMonitor struct {
	mu      sync.Mutex
	current uint16
	max     uint16
	// failWrites NAKs that many Set VCP writes before accepting.
	failWrites int
	// corrupt flips the reply checksum.
	corrupt bool
	reply   []byte
	writes  []uint16
	closes  int // how many opened connections were closed
	hold    chan struct{}
	// asleep acknowledges Set VCP writes and drops them, as a monitor
	// waking from standby does.
	asleep bool
}

var errNAK = errors.New("i2c: NAK")

func (m *fakeMonitor) Write(p []byte) (int, error) {
	if m.hold != nil && len(p) > 2 && p[2] == 0x03 {
		<-m.hold
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(p) < 3 || p[0] != ddcSubAddress || p[len(p)-1] != checksum(ddcAddress<<1, p[:len(p)-1]) {
		return 0, errNAK
	}
	payload := p[2 : len(p)-1]
	switch payload[0] {
	case 0x01: // Get VCP Feature
		body := []byte{0x02, 0x00, payload[1], 0x00, byte(m.max >> 8), byte(m.max), byte(m.current >> 8), byte(m.current)}
		if payload[1] != vcpLuminance {
			body[1] = 0x01
		}
		frame := append([]byte{ddcAddress << 1, 0x80 | byte(len(body))}, body...)
		sum := checksum((ddcAddress<<1|1)^ddcSubAddress, frame[1:])
		if m.corrupt {
			sum ^= 0xff
		}
		m.reply = append(frame, sum)
	case 0x03: // Set VCP Feature
		if m.failWrites > 0 {
			m.failWrites--
			return 0, errNAK
		}
		value := uint16(payload[2])<<8 | uint16(payload[3])
		m.writes = append(m.writes, value)
		if !m.asleep {
			m.current = value
		}
	}
	return len(p), nil
}

func (m *fakeMonitor) Read(p []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.reply == nil {
		return 0, errNAK
	}
	n := copy(p, m.reply)
	m.reply = nil
	return n, nil
}

func (m *fakeMonitor) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closes++
	return nil
}

func (m *fakeMonitor) level() uint16 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.current
}

func (m *fakeMonitor) wake() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.asleep = false
}

func (m *fakeMonitor) written() []uint16 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]uint16(nil), m.writes...)
}

// fakeConn is one open of a fake monitor's node, as each open(2) of
// /dev/i2c-N is its own fd.
type fakeConn struct {
	m      *fakeMonitor
	closed bool
}

func (c *fakeConn) Write(p []byte) (int, error) {
	if c.closed {
		return 0, os.ErrClosed
	}
	return c.m.Write(p)
}

func (c *fakeConn) Read(p []byte) (int, error) {
	if c.closed {
		return 0, os.ErrClosed
	}
	return c.m.Read(p)
}

func (c *fakeConn) Close() error {
	c.closed = true
	return c.m.Close()
}

// silentBus is a bus with no DDC/CI display (a sensor, HDMI audio).
type silentBus struct{}

func (silentBus) Write(p []byte) (int, error) { return len(p), nil }
func (silentBus) Read([]byte) (int, error)    { return 0, errNAK }
func (silentBus) Close() error                { return nil }

// fakeI2C is a device directory holding i2c-N nodes whose buses open
// to the given fakes; nodes without an entry fail to open.
type fakeI2C struct {
	mu    sync.Mutex
	dir   string
	buses map[uint32]i2cBus
	sysfs *fakeSysfs
}

func newFakeI2C(t *testing.T) *fakeI2C {
	t.Helper()
	return &fakeI2C{dir: t.TempDir(), buses: map[uint32]i2cBus{}, sysfs: newFakeSysfs(t)}
}

func (f *fakeI2C) open(path string) (i2cBus, error) {
	n, err := strconv.ParseUint(filepath.Base(path)[len(i2cNodePrefix):], 10, 32)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	bus, ok := f.buses[uint32(n)]
	if !ok {
		return nil, os.ErrPermission
	}
	if m, ok := bus.(*fakeMonitor); ok {
		return &fakeConn{m: m}, nil
	}
	return bus, nil
}

func (f *fakeI2C) hardware() hardware {
	hw := f.sysfs.hardware()
	hw.devDir = f.dir
	hw.openBus = f.open
	hw.sleep, hw.now = func(time.Duration) {}, time.Now
	return hw
}

func (f *fakeI2C) plug(t *testing.T, n uint32, bus i2cBus) {
	t.Helper()
	f.plugAt(t, n, bus, f.sysfs.devices)
}

func (f *fakeI2C) plugOn(t *testing.T, n uint32, bus i2cBus, connector string) {
	t.Helper()
	f.plugAt(t, n, bus, f.sysfs.connector(connector))
}

func (f *fakeI2C) plugAt(t *testing.T, n uint32, bus i2cBus, parent string) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(f.sysfs.adapters, i2cNodePrefix+strconv.FormatUint(uint64(n), 10))); os.IsNotExist(err) {
		f.sysfs.adapter(n, parent)
	}
	path := filepath.Join(f.dir, i2cNodePrefix+strconv.FormatUint(uint64(n), 10))
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if bus != nil {
		f.buses[n] = bus
	}
}

func (f *fakeI2C) unplug(t *testing.T, n uint32) {
	t.Helper()
	if err := os.Remove(filepath.Join(f.dir, i2cNodePrefix+strconv.FormatUint(uint64(n), 10))); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.buses, n)
}

func TestEncodeCommandMatchesTheWireFormat(t *testing.T) {
	// ddcutil's well-known Get VCP 0x10 request.
	want := []byte{0x51, 0x82, 0x01, 0x10, 0xac}
	got := encodeCommand([]byte{0x01, vcpLuminance})
	if string(got) != string(want) {
		t.Errorf("packet = % x, want % x", got, want)
	}
}

func TestDecodeReplyValidatesFraming(t *testing.T) {
	body := []byte{0x02, 0x00, 0x10, 0x00, 0x00, 0x64, 0x00, 0x32}
	frame := append([]byte{0x6e, 0x88}, body...)
	frame = append(frame, checksum(0x50, frame))
	payload, err := decodeReply(frame)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	value, err := decodeVCP(payload)
	if err != nil || value.maximum != 100 || value.current != 50 {
		t.Errorf("vcp = %+v, %v; want 50 of 100", value, err)
	}

	bad := append([]byte(nil), frame...)
	bad[len(bad)-1] ^= 1
	if _, err := decodeReply(bad); !errors.Is(err, errDDCChecksum) {
		t.Errorf("bad checksum = %v", err)
	}
	if _, err := decodeReply(frame[:5]); !errors.Is(err, errDDCLength) {
		t.Errorf("short frame = %v", err)
	}
	noBit := append([]byte(nil), frame...)
	noBit[1] = 0x08
	if _, err := decodeReply(noBit); err == nil {
		t.Error("frame without the length bit decoded")
	}
}

func TestDecodeVCPRejectsErrorsAndBadShapes(t *testing.T) {
	for name, payload := range map[string][]byte{
		"unsupported": {0x02, 0x01, 0x10, 0, 0, 0, 0, 0},
		"unknown rc":  {0x02, 0x07, 0x10, 0, 0, 0, 0, 0},
		"opcode":      {0x03, 0x00, 0x10, 0, 0, 0, 0, 0},
		"length":      {0x02, 0x00, 0x10},
	} {
		if _, err := decodeVCP(payload); err == nil {
			t.Errorf("%s: decoded, want an error", name)
		}
	}
}

func noSleep(time.Duration) {}

func TestRetryReturnsFirstSuccessWithoutRetrying(t *testing.T) {
	calls := 0
	err := withRetry(noSleep, func() error { calls++; return nil })
	if err != nil || calls != 1 {
		t.Errorf("err = %v, calls = %d; want success after 1", err, calls)
	}
}

func TestRetryRecoversAfterTransientFailure(t *testing.T) {
	calls := 0
	err := withRetry(noSleep, func() error {
		calls++
		if calls < 2 {
			return errNAK
		}
		return nil
	})
	if err != nil || calls != 2 {
		t.Errorf("err = %v, calls = %d; want success after 2", err, calls)
	}
}

func TestRetryExhaustsAndReportsTheLastError(t *testing.T) {
	calls := 0
	err := withRetry(noSleep, func() error {
		calls++
		return errors.New("fail " + strconv.Itoa(calls))
	})
	if err == nil || err.Error() != "fail "+strconv.Itoa(ddcAttempts) || calls != ddcAttempts {
		t.Errorf("err = %v, calls = %d; want the attempt-%d error", err, calls, ddcAttempts)
	}
}

func TestHandleKeepsTheQuietTimeBetweenCommands(t *testing.T) {
	var slept []time.Duration
	at := time.Unix(1_700_000_000, 0)
	h := &ddcHandle{
		bus:   &fakeMonitor{max: 100},
		sleep: func(d time.Duration) { slept, at = append(slept, d), at.Add(d) },
		now:   func() time.Time { return at },
	}
	if err := h.setVCP(vcpLuminance, 10); err != nil {
		t.Fatal(err)
	}
	if err := h.setVCP(vcpLuminance, 20); err != nil {
		t.Fatal(err)
	}
	if len(slept) != 1 || slept[0] != commandDelay {
		t.Errorf("slept %v, want one wait of %v before the second command", slept, commandDelay)
	}
	at = at.Add(commandDelay)
	if err := h.setVCP(vcpLuminance, 30); err != nil {
		t.Fatal(err)
	}
	if len(slept) != 1 {
		t.Errorf("slept %v, want no wait once the quiet time has passed", slept)
	}
}

func TestScanKeepsOnlyAnsweringMonitors(t *testing.T) {
	fake := newFakeI2C(t)
	fake.plug(t, 7, &fakeMonitor{current: 30, max: 100})
	fake.plug(t, 2, silentBus{})
	fake.plug(t, 4, nil)                                             // cannot be opened
	fake.plug(t, 9, &fakeMonitor{current: 1, max: 1, corrupt: true}) // garbled reply
	if err := os.WriteFile(filepath.Join(fake.dir, "i2c-bogus"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	m := newDDCManager(fake.hardware())
	added, removed := m.refresh()
	if len(added) != 1 || added[0] != "ddci2c-7" || len(removed) != 0 {
		t.Fatalf("refresh = %v / %v, want ddci2c-7 added", added, removed)
	}
	devices := m.devices()
	if len(devices) != 1 {
		t.Fatalf("devices = %+v", devices)
	}
	if d := devices[0]; d.Type != TypeDDC || d.Brightness != 30 || d.Max != 100 || d.Percentage() != 30 {
		t.Errorf("device = %+v", d)
	}
}

func TestRefreshReconcilesUnplugs(t *testing.T) {
	fake := newFakeI2C(t)
	first := &fakeMonitor{current: 30, max: 100}
	fake.plug(t, 3, first)
	fake.plug(t, 5, &fakeMonitor{current: 60, max: 100})
	m := newDDCManager(fake.hardware())
	if added, _ := m.refresh(); len(added) != 2 {
		t.Fatalf("added = %v", added)
	}
	fake.unplug(t, 5)
	added, removed := m.refresh()
	if len(added) != 0 || len(removed) != 1 || removed[0] != "ddci2c-5" {
		t.Errorf("refresh = %v / %v, want ddci2c-5 removed only", added, removed)
	}
	if first.closes == 0 {
		t.Error("the replaced handle was not closed")
	}
	if err := m.setRaw("ddci2c-5", 10); !errors.Is(err, ErrDDCUnavailable) {
		t.Errorf("write to an unplugged monitor = %v, want ErrDDCUnavailable", err)
	}
}

func TestSetRawClampsAndRetries(t *testing.T) {
	fake := newFakeI2C(t)
	monitor := &fakeMonitor{current: 10, max: 80, failWrites: 2}
	fake.plug(t, 1, monitor)
	m := newDDCManager(fake.hardware())
	m.refresh()
	if err := m.setRaw("ddci2c-1", 500); err != nil {
		t.Fatalf("setRaw: %v", err)
	}
	if got := monitor.written(); len(got) != 1 || got[0] != 80 {
		t.Errorf("writes = %v, want one clamped to the max 80 after two NAKs", got)
	}
	if d := m.devices()[0]; d.Brightness != 80 {
		t.Errorf("cached level = %d, want 80", d.Brightness)
	}

	monitor.mu.Lock()
	monitor.failWrites = ddcAttempts
	monitor.mu.Unlock()
	if err := m.setRaw("ddci2c-1", 5); err == nil {
		t.Error("write NAK'd on every attempt: want an error")
	}
	if d := m.devices()[0]; d.Brightness != 80 {
		t.Errorf("a failed write changed the cached level to %d", d.Brightness)
	}
}

func TestSetRawFailsAWriteTheMonitorDropsAndCachesWhatItReads(t *testing.T) {
	fake := newFakeI2C(t)
	monitor := &fakeMonitor{current: 30, max: 100, asleep: true}
	fake.plug(t, 1, monitor)
	m := newDDCManager(fake.hardware())
	m.refresh()
	if err := m.setRaw("ddci2c-1", 90); !errors.Is(err, errDDCUnconfirmed) {
		t.Fatalf("a dropped write = %v, want errDDCUnconfirmed", err)
	}
	if d := m.devices()[0]; d.Brightness != 30 {
		t.Errorf("cached level after a dropped write = %d, want the 30 the monitor reads", d.Brightness)
	}
	monitor.wake()
	if err := m.setRaw("ddci2c-1", 90); err != nil {
		t.Fatalf("a write the monitor applies: %v", err)
	}
	if d := m.devices()[0]; d.Brightness != 90 {
		t.Errorf("cached level after an applied write = %d, want 90", d.Brightness)
	}
}

func TestClosedManagerOpensNothing(t *testing.T) {
	fake := newFakeI2C(t)
	monitor := &fakeMonitor{current: 30, max: 100}
	fake.plug(t, 3, monitor)
	opened := 0
	hw := fake.hardware()
	hw.openBus = func(path string) (i2cBus, error) {
		opened++
		return fake.open(path)
	}
	m := newDDCManager(hw)
	m.close()
	added, removed := m.refresh()
	if len(added)+len(removed) != 0 || opened != 0 || len(m.devices()) != 0 {
		t.Errorf("refresh after close: added %v, removed %v, %d buses opened", added, removed, opened)
	}
}

func TestScanFinishingAfterCloseReleasesWhatItOpened(t *testing.T) {
	fake := newFakeI2C(t)
	monitor := &fakeMonitor{current: 30, max: 100}
	fake.plug(t, 3, monitor)
	var m *ddcManager
	hw := fake.hardware()
	hw.openBus = func(path string) (i2cBus, error) {
		m.close()
		return fake.open(path)
	}
	m = newDDCManager(hw)
	added, _ := m.refresh()
	if len(added) != 0 || len(m.devices()) != 0 {
		t.Errorf("a scan outlasting close kept monitors: added %v, devices %v", added, m.devices())
	}
	monitor.mu.Lock()
	defer monitor.mu.Unlock()
	if monitor.closes == 0 {
		t.Error("a scan outlasting close left the bus open")
	}
}
