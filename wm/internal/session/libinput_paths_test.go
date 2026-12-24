package session

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/looptest"
)

type fakeNodeOpener struct {
	mu       sync.Mutex
	refused  map[string]bool
	devices  map[string]Device
	held     map[Device]bool
	issued   map[int]Device
	revoked  map[int]bool
	inactive bool
}

func newFakeNodeOpener() *fakeNodeOpener {
	return &fakeNodeOpener{refused: map[string]bool{}, devices: map[string]Device{}, held: map[Device]bool{}, issued: map[int]Device{}, revoked: map[int]bool{}}
}

func (o *fakeNodeOpener) isRevoked(fd int32) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.revoked[int(fd)]
}

func (o *fakeNodeOpener) setActive(active bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.inactive = !active
}

func (o *fakeNodeOpener) refuse(path string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.refused[path] = true
}

func (o *fakeNodeOpener) TakeDevice(path string) (TakenDevice, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.refused[path] {
		return TakenDevice{}, fmt.Errorf("take %s: %w", path, unix.EPERM)
	}
	if _, err := os.Stat(path); err != nil {
		return TakenDevice{}, errors.New("session: the holder: " + err.Error())
	}
	fd, err := unix.Open(os.DevNull, unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		return TakenDevice{}, err
	}
	d, known := o.devices[path]
	if !known {
		d = Device{Major: 13, Minor: uint32(64 + len(o.devices))}
		o.devices[path] = d
	}
	o.issued[fd] = d
	o.revoked[fd] = o.inactive
	o.held[d] = true
	return TakenDevice{FD: fd, Device: d, Inactive: o.inactive}, nil
}

func (o *fakeNodeOpener) ReleaseDevice(d Device) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	for fd, of := range o.issued {
		if of == d {
			o.revoked[fd] = true
			delete(o.issued, fd)
		}
	}
	delete(o.held, d)
	return nil
}

func (o *fakeNodeOpener) holding() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.held)
}

func fakeDevnode(t *testing.T, name string) string {
	t.Helper()
	node := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(node, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return node
}

type fakePathDevice struct {
	node string
	fd   int32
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
	id      uintptr
	opener  *fakeNodeOpener
}

func (l *fakePathLibinput) enable(node string) uintptr {
	path, err := unix.BytePtrFromString(node)
	if err != nil {
		panic(err)
	}
	fd := openRestricted(path, unix.O_RDWR, l.id)
	if fd < 0 {
		return 0
	}
	if l.opener.isRevoked(fd) {
		closeRestricted(fd, l.id)
		return 0
	}
	l.next++
	l.devices[l.next] = &fakePathDevice{node: node, fd: fd, live: true, refs: 1}
	l.events = append(l.events, fakePathEvent{evDeviceAdded, l.next})
	return l.next
}

func (l *fakePathLibinput) disable(h uintptr) {
	d := l.devices[h]
	if !d.live {
		return
	}
	d.live = false
	closeRestricted(d.fd, l.id)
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
	h := l.enable(path)
	if h != 0 {
		l.listed = append(l.listed, path)
	}
	return h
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

func (l *fakePathLibinput) resume(li uintptr) int32 {
	for _, node := range l.listed {
		if l.enable(node) == 0 {
			l.suspend(li)
			return -1
		}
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

func (l *fakePathLibinput) press(node string) {
	for _, h := range l.liveHandles() {
		if l.devices[h].node != node {
			continue
		}
		if l.opener.isRevoked(l.devices[h].fd) {
			l.disable(h)
			continue
		}
		l.events = append(l.events, fakePathEvent{evKeyboardKey, h})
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

func fakePathReader(t *testing.T) (*inputReader, *fakePathLibinput, *fakeNodeOpener) {
	t.Helper()
	r, _ := fakeConfigurable(fakeSettings{profile: accelAdaptive, tapMap: TapLRM, click: ClickButtonAreas, scroll: ScrollTwoFinger, button: evdev.BTNMiddle, area: Area{X2: 1, Y2: 1}})
	r.config = DefaultInputConfig()
	r.fn.config.tapFingers = func(uintptr) int32 { return 0 }
	opener := newFakeNodeOpener()
	r.li, r.paths, r.fds, r.ready, r.adding, r.readded, r.opener = 1, map[string]uintptr{}, map[int32]Device{}, map[string]takenDevice{}, map[string]uint64{}, map[string]bool{}, opener
	var err error
	if r.loop, err = loop.New(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.loop.Close() })
	r.enroll()
	t.Cleanup(func() {
		r.work.Wait()
		r.forget()
	})
	l := &fakePathLibinput{devices: map[uintptr]*fakePathDevice{}, id: r.id, opener: opener}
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
	keys := fakeInput().fn
	r.fn.keyboardEvent, r.fn.keyTime, r.fn.key, r.fn.keyState = keys.keyboardEvent, keys.keyTime, keys.key, keys.keyState
	return r, l, opener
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

func settle(t *testing.T, r *inputReader) {
	t.Helper()
	looptest.RunUntil(t, r.loop, "the devices libinput dropped taken back from the session", func() bool { return len(r.adding) == 0 })
}

func TestADeviceRevokedAsItsSessionPausesStaysListedSilentlyForTheResume(t *testing.T) {
	r, l, opener := fakePathReader(t)
	fakeNode := fakeDevnode(t, "event7")
	if err := r.add(fakeNode); err != nil {
		t.Fatal(err)
	}
	r.takeRecords()
	opener.setActive(false)
	l.drop(fakeNode)
	r.drain()
	settle(t, r)
	records := r.takeRecords()
	if errs := reportsOf(records); len(errs) != 0 {
		t.Fatalf("libinput removing a device revoked as its session paused reported %v, want nothing", errs)
	}
	if !slices.Equal(kindsOf(records), []recordKind{deviceRemoved}) {
		t.Fatalf("the revoke recorded %v, want the device's removal", kindsOf(records))
	}
	if _, listed := r.paths[fakeNode]; !listed || !slices.Contains(l.listed, fakeNode) {
		t.Fatalf("after the revoke lys-wm lists %v and libinput %v, want %s kept in both for the resume", r.paths, l.listed, fakeNode)
	}
	r.work.Wait()
	if held := opener.holding(); held != 0 {
		t.Fatalf("the paused session still holds %d devices after the take that asked it", held)
	}
	r.suspend()
	opener.setActive(true)
	if err := r.resume(); err != nil {
		t.Fatal(err)
	}
	if got := kindsOf(r.takeRecords()); !slices.Equal(got, []recordKind{deviceAdded}) || l.open(fakeNode) != 1 {
		t.Fatalf("the resume recorded %v and left %d devices open at %s, want the device added again, once", got, l.open(fakeNode), fakeNode)
	}
	r.remove(fakeNode)
	if errs := reportsOf(r.takeRecords()); len(errs) != 0 || l.open(fakeNode) != 0 {
		t.Fatalf("removing the device reported %v and left %d open at %s", errs, l.open(fakeNode), fakeNode)
	}
	if held := l.leaked(); len(held) != 0 {
		t.Fatalf("devices %v are still referenced after the last removal", held)
	}
}

func TestADeviceLibinputDropsWhileItsSessionIsActiveIsReportedAndAddedBackWithAFreshFD(t *testing.T) {
	r, l, opener := fakePathReader(t)
	fakeNode := fakeDevnode(t, "event7")
	if err := r.add(fakeNode); err != nil {
		t.Fatal(err)
	}
	r.takeRecords()
	l.drop(fakeNode)
	r.drain()
	settle(t, r)
	records := r.takeRecords()
	errs := reportsOf(records)
	if len(errs) != 1 || !errors.Is(errs[0], errDropped) || !strings.Contains(errs[0].Error(), fakeNode) || !strings.Contains(errs[0].Error(), "fake mouse at "+fakeNode) {
		t.Fatalf("libinput dropping a device of an active session reported %v, want one drop naming it", errs)
	}
	if !slices.Equal(kindsOf(records), []recordKind{deviceRemoved, deviceAdded}) || l.open(fakeNode) != 1 || !slices.Equal(l.listed, []string{fakeNode}) {
		t.Fatalf("the drop recorded %v and left %d devices open, libinput listing %v; want the device removed and added back once", kindsOf(records), l.open(fakeNode), l.listed)
	}
	l.press(fakeNode)
	r.drain()
	if got := inputsOf(r.takeRecords()); !slices.Equal(got, []string{fakeNode}) {
		t.Fatalf("a key on the device added back delivered from %v, want %s", got, fakeNode)
	}
	r.work.Wait()
	if held := opener.holding(); held != 1 {
		t.Fatalf("the session holds %d devices, want the fresh take alone", held)
	}
	r.remove(fakeNode)
	r.work.Wait()
	if held, refs := opener.holding(), l.leaked(); held != 0 || len(refs) != 0 {
		t.Fatalf("after the removal the session still holds %d devices and libinput devices %v are referenced", held, refs)
	}
}

func TestADeviceIsAddedBackOnceUntilTheNextResume(t *testing.T) {
	r, l, opener := fakePathReader(t)
	fakeNode := fakeDevnode(t, "event7")
	if err := r.add(fakeNode); err != nil {
		t.Fatal(err)
	}
	dropAndSettle := func() []error {
		l.drop(fakeNode)
		r.drain()
		settle(t, r)
		return reportsOf(r.takeRecords())
	}
	if errs := dropAndSettle(); len(errs) != 1 || l.open(fakeNode) != 1 {
		t.Fatalf("the first drop reported %v and left %d open, want it reported and added back", errs, l.open(fakeNode))
	}
	opener.setActive(false)
	if errs := dropAndSettle(); len(errs) != 0 || !slices.Contains(l.listed, fakeNode) {
		t.Fatalf("a revoke as the session paused after the device was added back reported %v and left libinput listing %v, want it kept silently", errs, l.listed)
	}
	r.suspend()
	opener.setActive(true)
	if err := r.resume(); err != nil {
		t.Fatal(err)
	}
	r.takeRecords()
	if errs := dropAndSettle(); len(errs) != 1 || l.open(fakeNode) != 1 {
		t.Fatalf("a drop after the resume reported %v and left %d open, want it added back again", errs, l.open(fakeNode))
	}
	errs := dropAndSettle()
	if len(errs) != 1 || !errors.Is(errs[0], errDropped) || !strings.Contains(errs[0].Error(), "again") {
		t.Fatalf("a second drop before a resume reported %v, want one drop saying it was dropped again", errs)
	}
	if _, listed := r.paths[fakeNode]; listed || len(l.listed) != 0 || l.open(fakeNode) != 0 {
		t.Fatalf("after the second drop lys-wm lists %v, libinput %v with %d open; want it in neither until udev adds it", r.paths, l.listed, l.open(fakeNode))
	}
	if err := r.add(fakeNode); err != nil {
		t.Fatal(err)
	}
	if errs := dropAndSettle(); len(errs) != 1 || l.open(fakeNode) != 1 {
		t.Fatalf("a drop after udev added the device again reported %v and left %d open, want it added back", errs, l.open(fakeNode))
	}
}

func TestEveryDeviceRevokedBeforeItsSessionGoesInactiveResumesSilently(t *testing.T) {
	for _, order := range []string{"taken back before the session goes inactive", "the session goes inactive before they are taken back"} {
		t.Run(order, func(t *testing.T) {
			r, l, opener := fakePathReader(t)
			nodes := []string{fakeDevnode(t, "event3"), fakeDevnode(t, "event4"), fakeDevnode(t, "event5")}
			for _, node := range nodes {
				if err := r.add(node); err != nil {
					t.Fatal(err)
				}
			}
			r.takeRecords()
			opener.setActive(false)
			for _, node := range nodes {
				l.drop(node)
			}
			r.drain()
			if order == "taken back before the session goes inactive" {
				settle(t, r)
				r.suspend()
			} else {
				r.suspend()
				settle(t, r)
			}
			opener.setActive(true)
			records := resumeLaterAndWait(t, r)
			if errs := reportsOf(records); len(errs) != 0 || r.suspended {
				t.Fatalf("a VT switch away and back reported %v and left input suspended %t", errs, r.suspended)
			}
			for _, node := range nodes {
				if l.open(node) != 1 {
					t.Fatalf("after the VT switch %d devices are open at %s, want 1", l.open(node), node)
				}
				l.press(node)
			}
			r.drain()
			if got := inputsOf(r.takeRecords()); !slices.Equal(got, nodes) {
				t.Fatalf("keys after the VT switch came from %v, want %v", got, nodes)
			}
			r.work.Wait()
			if held := opener.holding(); held != len(nodes) {
				t.Fatalf("the session holds %d devices after the VT switch, want %d", held, len(nodes))
			}
		})
	}
}

func TestADeviceLysWmRemovesOrLibinputSuspendsIsNotReportedAsDropped(t *testing.T) {
	r, l, _ := fakePathReader(t)
	fakeNode := fakeDevnode(t, "event7")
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
	r, l, _ := fakePathReader(t)
	fakeNode := fakeDevnode(t, "event7")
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

func resumeLaterAndWait(t *testing.T, r *inputReader) []inputRecord {
	t.Helper()
	r.resumeLater()
	looptest.RunUntil(t, r.loop, "the resume", func() bool { return !r.suspended || len(reportsOf(r.filling.records)) > 0 })
	return r.takeRecords()
}

func inputsOf(records []inputRecord) []string {
	var nodes []string
	for _, rec := range records {
		if rec.kind == inputEvent {
			nodes = append(nodes, rec.dev.node)
		}
	}
	return nodes
}

func TestADeviceWhoseNodeWentAwayDuringASuspendIsDroppedAndTheRestResume(t *testing.T) {
	r, l, opener := fakePathReader(t)
	kept, gone := fakeDevnode(t, "event3"), fakeDevnode(t, "event4")
	for _, node := range []string{kept, gone} {
		if err := r.add(node); err != nil {
			t.Fatal(err)
		}
	}
	r.suspend()
	r.takeRecords()
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	records := resumeLaterAndWait(t, r)
	errs := reportsOf(records)
	if len(errs) != 1 || !errors.Is(errs[0], errDropped) || !strings.Contains(errs[0].Error(), gone) || !strings.Contains(errs[0].Error(), "fake mouse at "+gone) {
		t.Fatalf("resuming after %s went away reported %v, want one drop naming it", gone, errs)
	}
	if r.suspended || l.open(kept) != 1 || l.open(gone) != 0 || !slices.Equal(kindsOf(records), []recordKind{deviceAdded}) {
		t.Fatalf("the resume left input suspended %t, %d devices open at %s and %d at %s, and recorded %v; want %s alone added again", r.suspended, l.open(kept), kept, l.open(gone), gone, kindsOf(records), kept)
	}
	if _, listed := r.paths[gone]; listed || !slices.Equal(l.listed, []string{kept}) {
		t.Fatalf("after the resume lys-wm lists %v and libinput %v, want %s alone", r.paths, l.listed, kept)
	}
	l.press(kept)
	r.drain()
	if got := inputsOf(r.takeRecords()); !slices.Equal(got, []string{kept}) {
		t.Fatalf("a key on the device that stayed delivered from %v, want %s", got, kept)
	}
	r.remove(kept)
	r.work.Wait()
	if held, refs := opener.holding(), l.leaked(); held != 0 || len(refs) != 0 {
		t.Fatalf("after the last removal the opener still holds %d devices and libinput devices %v are referenced", held, refs)
	}
}

func TestAResumeRefusedForADeviceStillThereIsTheResumesError(t *testing.T) {
	r, l, opener := fakePathReader(t)
	kept, refused := fakeDevnode(t, "event3"), fakeDevnode(t, "event4")
	for _, node := range []string{kept, refused} {
		if err := r.add(node); err != nil {
			t.Fatal(err)
		}
	}
	r.suspend()
	r.takeRecords()
	opener.refuse(refused)
	records := resumeLaterAndWait(t, r)
	errs := reportsOf(records)
	if len(errs) != 1 || records[len(records)-1].kind != inputFailure || !errors.Is(errs[0], unix.EPERM) || errors.Is(errs[0], errDropped) || !strings.Contains(errs[0].Error(), "libinput_resume") || !strings.Contains(errs[0].Error(), refused) {
		t.Fatalf("a resume refused for %s recorded %v, want the resume to fail with the refusal", refused, errs)
	}
	if !r.suspended || l.open(kept) != 0 || !slices.Equal(l.listed, []string{kept, refused}) {
		t.Fatalf("a failed resume left input suspended %t, %d devices open at %s and libinput listing %v", r.suspended, l.open(kept), kept, l.listed)
	}
	r.work.Wait()
	if held := opener.holding(); held != 0 {
		t.Fatalf("after the failed resume the opener still holds %d devices", held)
	}
}

func awaitResume(t *testing.T, r *inputReader) {
	t.Helper()
	looptest.RunUntil(t, r.loop, "the resume", func() bool {
		return (!r.suspended && len(r.adding) == 0) || slices.ContainsFunc(r.filling.records, func(rec inputRecord) bool { return rec.kind == inputFailure })
	})
}

func TestADeviceTakenBackAsActiveJustBeforeItsSessionPausesDeliversAfterTheResume(t *testing.T) {
	for _, order := range []string{"added back before the suspend", "handed back after the suspend and the resume began"} {
		t.Run(order, func(t *testing.T) {
			r, l, opener := fakePathReader(t)
			fakeNode := fakeDevnode(t, "event7")
			if err := r.add(fakeNode); err != nil {
				t.Fatal(err)
			}
			r.takeRecords()
			l.drop(fakeNode)
			r.drain()
			r.work.Wait()
			if order == "added back before the suspend" {
				settle(t, r)
			}
			opener.setActive(false)
			r.suspend()
			opener.setActive(true)
			r.resumeLater()
			awaitResume(t, r)
			r.work.Wait()
			wantDrops := 0
			if order == "added back before the suspend" {
				wantDrops = 1
			}
			if errs := reportsOf(r.takeRecords()); len(errs) != wantDrops || slices.ContainsFunc(errs, func(err error) bool { return !errors.Is(err, errDropped) }) {
				t.Fatalf("the take back and the resume reported %v, want %d drops", errs, wantDrops)
			}
			l.press(fakeNode)
			r.drain()
			if got := inputsOf(r.takeRecords()); !slices.Equal(got, []string{fakeNode}) || l.open(fakeNode) != 1 {
				t.Fatalf("a key after the resume came from %v with %d devices open at %s, want one delivered from it", got, l.open(fakeNode), fakeNode)
			}
			if held := opener.holding(); held != 1 {
				t.Fatalf("the session holds %d devices after the resume, want 1", held)
			}
		})
	}
}

func TestADeviceWhoseNodeGoesAwayWhileItIsTakenBackAcrossAPauseIsDroppedAtTheResume(t *testing.T) {
	r, l, _ := fakePathReader(t)
	kept, gone := fakeDevnode(t, "event3"), fakeDevnode(t, "event4")
	for _, node := range []string{kept, gone} {
		if err := r.add(node); err != nil {
			t.Fatal(err)
		}
	}
	r.takeRecords()
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	l.drop(gone)
	r.drain()
	r.work.Wait()
	r.suspend()
	r.resumeLater()
	awaitResume(t, r)
	errs := reportsOf(r.takeRecords())
	if len(errs) != 1 || !errors.Is(errs[0], errDropped) || !strings.Contains(errs[0].Error(), gone) || r.suspended {
		t.Fatalf("resuming after %s went away during its take reported %v and left input suspended %t, want one drop naming it", gone, errs, r.suspended)
	}
	if _, listed := r.paths[gone]; listed || !slices.Equal(l.listed, []string{kept}) || l.open(kept) != 1 {
		t.Fatalf("after the resume lys-wm lists %v and libinput %v with %d open at %s, want %s alone", r.paths, l.listed, l.open(kept), kept, kept)
	}
}

func TestAResumeWhoseSessionPausesAgainBeforeItsDevicesAreTakenWaitsForTheNextResume(t *testing.T) {
	r, l, opener := fakePathReader(t)
	nodes := []string{fakeDevnode(t, "event3"), fakeDevnode(t, "event4")}
	for _, node := range nodes {
		if err := r.add(node); err != nil {
			t.Fatal(err)
		}
	}
	r.suspend()
	r.takeRecords()
	opener.setActive(false)
	r.resumeLater()
	looptest.RunUntil(t, r.loop, "the resume of a session that paused again", func() bool { return !r.resuming })
	if errs := reportsOf(r.takeRecords()); len(errs) != 0 || !r.suspended {
		t.Fatalf("a resume whose session paused again before its devices were taken reported %v and left input suspended %t, want nothing reported and input suspended", errs, r.suspended)
	}
	r.work.Wait()
	if held := opener.holding(); held != 0 {
		t.Fatalf("the paused session still holds %d devices the abandoned resume took", held)
	}
	for _, node := range nodes {
		if l.open(node) != 0 {
			t.Fatalf("the abandoned resume left %d devices open at %s", l.open(node), node)
		}
	}
	r.suspend()
	opener.setActive(true)
	if errs := reportsOf(resumeLaterAndWait(t, r)); len(errs) != 0 || r.suspended {
		t.Fatalf("the next resume reported %v and left input suspended %t", errs, r.suspended)
	}
	for _, node := range nodes {
		if l.open(node) != 1 {
			t.Fatalf("after the next resume %d devices are open at %s, want 1", l.open(node), node)
		}
		l.press(node)
	}
	r.drain()
	if got := inputsOf(r.takeRecords()); !slices.Equal(got, nodes) {
		t.Fatalf("keys after the next resume came from %v, want %v", got, nodes)
	}
}
