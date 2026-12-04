package session

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

type fakePathDevice struct {
	node string
	live bool
	refs int
}

type fakePathEvent struct {
	typ int32
	h   uintptr
}

type fakePathLibinput struct {
	devices map[uintptr]*fakePathDevice
	listed  []string
	events  []fakePathEvent
	current fakePathEvent
	next    uintptr
}

func (l *fakePathLibinput) enable(node string) uintptr {
	l.next++
	l.devices[l.next] = &fakePathDevice{node: node, live: true, refs: 1}
	l.events = append(l.events, fakePathEvent{evDeviceAdded, l.next})
	return l.next
}

func (l *fakePathLibinput) disable(h uintptr) {
	d := l.devices[h]
	if !d.live {
		return
	}
	d.live = false
	l.events = append(l.events, fakePathEvent{evDeviceRemoved, h})
	l.unref(h)
}

func (l *fakePathLibinput) unref(h uintptr) uintptr {
	d := l.devices[h]
	d.refs--
	if d.refs < 0 {
		panic("a libinput device was unreferenced more often than referenced")
	}
	return 0
}

func (l *fakePathLibinput) addDevice(_ uintptr, path string) uintptr {
	l.listed = append(l.listed, path)
	return l.enable(path)
}

func (l *fakePathLibinput) removeDevice(h uintptr) {
	node := l.devices[h].node
	if i := slices.Index(l.listed, node); i >= 0 {
		l.listed = slices.Delete(l.listed, i, i+1)
	}
	l.disable(h)
}

func (l *fakePathLibinput) suspend(uintptr) {
	for _, h := range l.liveHandles() {
		l.disable(h)
	}
}

func (l *fakePathLibinput) resume(uintptr) int32 {
	for _, node := range l.listed {
		l.enable(node)
	}
	return 0
}

func (l *fakePathLibinput) drop(node string) {
	for _, h := range l.liveHandles() {
		if l.devices[h].node == node {
			l.disable(h)
		}
	}
}

func (l *fakePathLibinput) liveHandles() []uintptr {
	var live []uintptr
	for h := uintptr(1); h <= l.next; h++ {
		if l.devices[h].live {
			live = append(live, h)
		}
	}
	return live
}

func (l *fakePathLibinput) open(node string) int {
	n := 0
	for _, h := range l.liveHandles() {
		if l.devices[h].node == node {
			n++
		}
	}
	return n
}

func (l *fakePathLibinput) leaked() []uintptr {
	var held []uintptr
	for h := uintptr(1); h <= l.next; h++ {
		if l.devices[h].refs != 0 {
			held = append(held, h)
		}
	}
	return held
}

func (l *fakePathLibinput) getEvent(uintptr) uintptr {
	if len(l.events) == 0 {
		return 0
	}
	l.current, l.events = l.events[0], l.events[1:]
	return 1
}

const fakeNode = "/dev/input/event7"

func fakePathReader(t *testing.T) (*inputReader, *fakePathLibinput) {
	t.Helper()
	r, _ := fakeConfigurable(fakeSettings{profile: accelAdaptive, tapMap: TapLRM, click: ClickButtonAreas, scroll: ScrollTwoFinger, button: 0x112, area: Area{X2: 1, Y2: 1}})
	r.config = DefaultInputConfig()
	r.fn.config.tapFingers = func(uintptr) int32 { return 0 }
	r.li, r.paths = 1, map[string]uintptr{}
	l := &fakePathLibinput{devices: map[uintptr]*fakePathDevice{}}
	r.fn.addDevice, r.fn.removeDevice = l.addDevice, l.removeDevice
	r.fn.suspend, r.fn.resume = l.suspend, l.resume
	r.fn.getEvent = l.getEvent
	r.fn.eventType = func(uintptr) int32 { return l.current.typ }
	r.fn.eventDevice = func(uintptr) uintptr { return l.current.h }
	r.fn.destroyEvent = func(uintptr) {}
	r.fn.deviceName = func(h uintptr) string { return "fake mouse at " + l.devices[h].node }
	r.fn.deviceRef = func(h uintptr) uintptr {
		l.devices[h].refs++
		return h
	}
	r.fn.deviceUnref = l.unref
	r.fn.udevDevice = func(h uintptr) uintptr { return h }
	r.fn.udevDevnode = func(h uintptr) string { return l.devices[h].node }
	r.fn.udevProperty = func(uintptr, string) string { return "" }
	r.fn.udevUnref = func(uintptr) uintptr { return 0 }
	return r, l
}

func (r *inputReader) takeRecords() []inputRecord {
	records := slices.Clone(r.filling.records)
	r.filling.reset()
	return records
}

func reportsOf(records []inputRecord) []error {
	var errs []error
	for _, rec := range records {
		if rec.kind == inputReport || rec.kind == inputFailure {
			errs = append(errs, rec.err)
		}
	}
	return errs
}

func kindsOf(records []inputRecord) []recordKind {
	var kinds []recordKind
	for _, rec := range records {
		if rec.kind == deviceAdded || rec.kind == deviceRemoved {
			kinds = append(kinds, rec.kind)
		}
	}
	return kinds
}

func TestADeviceLibinputDropsIsReportedAndAddedAgainOnTheNextScan(t *testing.T) {
	r, l := fakePathReader(t)
	if err := r.add(fakeNode); err != nil {
		t.Fatal(err)
	}
	r.takeRecords()
	l.drop(fakeNode)
	r.drain()
	records := r.takeRecords()
	errs := reportsOf(records)
	if len(errs) != 1 || !errors.Is(errs[0], errDropped) || !strings.Contains(errs[0].Error(), fakeNode) || !strings.Contains(errs[0].Error(), "fake mouse at "+fakeNode) {
		t.Fatalf("libinput dropping the device reported %v, want one report naming the device and %s", errs, fakeNode)
	}
	if !slices.Equal(kindsOf(records), []recordKind{deviceRemoved}) {
		t.Fatalf("the drop recorded %v, want the device's removal", kindsOf(records))
	}
	if _, listed := r.paths[fakeNode]; listed || slices.Contains(l.listed, fakeNode) {
		t.Fatalf("after the drop lys-wm still lists %v and libinput %v, want %s in neither", r.paths, l.listed, fakeNode)
	}
	if err := r.add(fakeNode); err != nil {
		t.Fatal(err)
	}
	if got := kindsOf(r.takeRecords()); !slices.Equal(got, []recordKind{deviceAdded}) || l.open(fakeNode) != 1 {
		t.Fatalf("the next scan recorded %v and left %d devices open at %s, want the device added again, once", got, l.open(fakeNode), fakeNode)
	}
	r.suspend()
	if err := r.resume(); err != nil {
		t.Fatal(err)
	}
	if n := l.open(fakeNode); n != 1 {
		t.Fatalf("a resume after the device came back opened it %d times, want once", n)
	}
	r.remove(fakeNode)
	if errs := reportsOf(r.takeRecords()); len(errs) != 0 || l.open(fakeNode) != 0 {
		t.Fatalf("removing the device reported %v and left %d open at %s", errs, l.open(fakeNode), fakeNode)
	}
	if held := l.leaked(); len(held) != 0 {
		t.Fatalf("devices %v are still referenced after the last removal", held)
	}
}

func TestADeviceLysWmRemovesOrLibinputSuspendsIsNotReportedAsDropped(t *testing.T) {
	r, l := fakePathReader(t)
	if err := r.add(fakeNode); err != nil {
		t.Fatal(err)
	}
	r.suspend()
	if errs := reportsOf(r.takeRecords()); len(errs) != 0 {
		t.Fatalf("a suspend reported %v", errs)
	}
	if _, listed := r.paths[fakeNode]; !listed || !slices.Contains(l.listed, fakeNode) {
		t.Fatalf("a suspend left lys-wm listing %v and libinput %v, want %s kept for the resume", r.paths, l.listed, fakeNode)
	}
	if err := r.resume(); err != nil {
		t.Fatal(err)
	}
	if l.open(fakeNode) != 1 {
		t.Fatalf("the resume left %d devices open at %s, want 1", l.open(fakeNode), fakeNode)
	}
	r.remove(fakeNode)
	if errs := reportsOf(r.takeRecords()); len(errs) != 0 {
		t.Fatalf("a removal lys-wm asked for reported %v", errs)
	}
}

func TestADeviceRemovedAfterAResumeLeavesLibinput(t *testing.T) {
	r, l := fakePathReader(t)
	if err := r.add(fakeNode); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		r.suspend()
		if err := r.resume(); err != nil {
			t.Fatal(err)
		}
	}
	r.remove(fakeNode)
	if n := l.open(fakeNode); n != 0 || slices.Contains(l.listed, fakeNode) {
		t.Fatalf("removing %s after two resumes left %d devices open and libinput listing %v", fakeNode, n, l.listed)
	}
	if held := l.leaked(); len(held) != 0 {
		t.Fatalf("devices %v are still referenced after the removal", held)
	}
	if err := r.add(fakeNode); err != nil {
		t.Fatal(err)
	}
	if n := l.open(fakeNode); n != 1 {
		t.Fatalf("adding %s again after the removal opened it %d times, want once", fakeNode, n)
	}
}
