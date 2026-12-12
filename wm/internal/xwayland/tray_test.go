package xwayland

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"
	"net"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/wm/internal/surface"
	"github.com/stubbedev/lys/wm/third_party/xgb"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

const (
	opCreateWindow      = 1
	opChangeWindowAttrs = 2
	opGetProperty       = 20
	opGetWindowAttrs    = 3
	opGetGeometry       = 14
	opCreateColormap    = 78
	opFreeColormap      = 79
	opDestroyWindow     = 4
	opChangeSaveSet     = 6
	opReparentWindow    = 7
	opMapWindow         = 8
	opUnmapWindow       = 10
	opConfigureWindow   = 12
	opSetSelectionOwner = 22
	opSendEvent         = 25
	opGetInputFocus     = 43
	damageOpcode        = 200
	damageOpCreate      = 1
	damageOpDestroy     = 2
)

const (
	testRoot  xproto.Window = 0x100
	testOwner xproto.Window = testWMBase | 0x50
	testIcon  xproto.Window = 0x600001
)

const (
	testRootVisual xproto.Visualid = 0x21
	testARGBVisual xproto.Visualid = 0x41
)

var rgbIcon = iconLook{depth: 24, visual: testRootVisual}

type xRequest struct {
	op, data byte
	body     []byte
}

func (r xRequest) word(i int) uint32 { return binary.LittleEndian.Uint32(r.body[4*i:]) }

type fakeX struct {
	t    *testing.T
	x    *xgb.Conn
	mu   sync.Mutex
	reqs []xRequest
}

func pad4(n int) int { return (n + 3) &^ 3 }

func startFakeX(t *testing.T) *fakeX {
	t.Helper()
	ours, theirs := net.Pipe()
	f := &fakeX{t: t}
	t.Cleanup(func() { _ = theirs.Close() })
	go f.serve(theirs)
	x, err := xgb.NewConnNet(ours)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(x.Close)
	xgb.RegisterExtension(x, "DAMAGE", damageOpcode, 90, 150)
	f.x = x
	return f
}

func (f *fakeX) serve(conn net.Conn) {
	head := make([]byte, 12)
	if _, err := io.ReadFull(conn, head); err != nil {
		return
	}
	auth := make([]byte, pad4(int(binary.LittleEndian.Uint16(head[6:])))+pad4(int(binary.LittleEndian.Uint16(head[8:]))))
	if _, err := io.ReadFull(conn, auth); err != nil {
		return
	}
	setup := make([]byte, 32)
	setup[0] = 1
	binary.LittleEndian.PutUint16(setup[2:], 11)
	binary.LittleEndian.PutUint16(setup[6:], 6)
	binary.LittleEndian.PutUint32(setup[12:], testWMBase)
	binary.LittleEndian.PutUint32(setup[16:], testMask)
	if _, err := conn.Write(setup); err != nil {
		return
	}
	var seq uint16
	for {
		h := make([]byte, 4)
		if _, err := io.ReadFull(conn, h); err != nil {
			return
		}
		body := make([]byte, int(binary.LittleEndian.Uint16(h[2:]))*4-4)
		if _, err := io.ReadFull(conn, body); err != nil {
			return
		}
		seq++
		var reply []byte
		switch h[0] {
		case opGetInputFocus:
			reply = make([]byte, 32)
		case opGetWindowAttrs:
			reply = make([]byte, 44)
			binary.LittleEndian.PutUint32(reply[4:], 3)
			binary.LittleEndian.PutUint32(reply[8:], uint32(testARGBVisual))
		case opGetGeometry:
			reply = make([]byte, 32)
			reply[1] = 32
		case opGetProperty:
			reply = make([]byte, 32)
		}
		if reply != nil {
			reply[0] = 1
			binary.LittleEndian.PutUint16(reply[2:], seq)
			if _, err := conn.Write(reply); err != nil {
				return
			}
		}
		if h[0] == opGetInputFocus {
			continue
		}
		f.mu.Lock()
		f.reqs = append(f.reqs, xRequest{op: h[0], data: h[1], body: body})
		f.mu.Unlock()
	}
}

func (f *fakeX) take() []xRequest {
	f.t.Helper()
	if _, err := xproto.GetInputFocus(f.x).Reply(); err != nil {
		f.t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	reqs := f.reqs
	f.reqs = nil
	return reqs
}

func find(reqs []xRequest, op byte, match func(xRequest) bool) (xRequest, bool) {
	for _, r := range reqs {
		if r.op == op && (match == nil || match(r)) {
			return r, true
		}
	}
	return xRequest{}, false
}

func on(w xproto.Window) func(xRequest) bool {
	return func(r xRequest) bool { return r.word(0) == uint32(w) }
}

type sentEvent struct {
	to   xproto.Window
	mask uint32
	ev   []byte
}

func sent(reqs []xRequest) []sentEvent {
	var out []sentEvent
	for _, r := range reqs {
		if r.op == opSendEvent {
			out = append(out, sentEvent{to: xproto.Window(r.word(0)), mask: r.word(1), ev: r.body[8:40]})
		}
	}
	return out
}

type trayItemLog struct {
	host    *fakeTray
	press   func(TrayButton)
	icons   []TrayIcon
	updates int
	closed  bool
}

func (i *trayItemLog) Update(icon TrayIcon) {
	i.icons = append(i.icons, icon)
	i.updates++
}

func (i *trayItemLog) Close() { i.closed = true }

type fakeTray struct {
	items []*trayItemLog
}

func (f *fakeTray) Dock(icon TrayIcon, press func(TrayButton)) TrayItem {
	it := &trayItemLog{host: f, press: press, icons: []TrayIcon{icon}}
	f.items = append(f.items, it)
	return it
}

type shownListener struct {
	quietListener
	mapped []xproto.Window
}

func (l *shownListener) XWindowMapped(w *Window) error {
	l.mapped = append(l.mapped, w.id)
	return nil
}

type trayRig struct {
	t       *testing.T
	x       *fakeX
	m       *wm
	host    *fakeTray
	shown   *shownListener
	reports []error
}

func newTrayRig(t *testing.T) *trayRig {
	t.Helper()
	r := &trayRig{t: t, x: startFakeX(t), host: &fakeTray{}, shown: &shownListener{}}
	var a atoms
	for i := range a {
		a[i] = xproto.Atom(1000 + i)
	}
	r.m = &wm{
		x: r.x.x, root: testRoot, rootVisual: testRootVisual, atoms: a, ids: idSpace{base: testWMBase, mask: testMask}, windows: map[xproto.Window]*Window{},
		listener: r.shown, report: func(err error) { r.reports = append(r.reports, err) },
		tray: newTray(r.host, testOwner),
	}
	r.m.post = func(f func(*wm) error) {
		if err := f(r.m); err != nil {
			t.Error(err)
		}
	}
	return r
}

func (r *trayRig) do(err error) {
	r.t.Helper()
	if err != nil {
		r.t.Fatal(err)
	}
}

func (r *trayRig) client(id xproto.Window, raw rawProps) {
	r.t.Helper()
	r.do(r.m.created(id, image.Rect(0, 0, 16, 16), false, raw))
}

func (r *trayRig) dock(id xproto.Window) xproto.Window {
	r.t.Helper()
	r.do(r.m.dockRequested(id, rgbIcon))
	ti := r.m.dockedIcon(id)
	if ti == nil {
		r.t.Fatalf("window %#x was not docked (reports %v)", id, r.reports)
	}
	return ti.container
}

func (r *trayRig) embed(id xproto.Window) xproto.Window {
	r.t.Helper()
	container := r.dock(id)
	r.do(r.m.trayReparented(id, container))
	r.do(r.m.configured(id, image.Rect(0, 0, trayIconSize, trayIconSize)))
	r.do(r.m.mapped(id, nil, false))
	r.x.take()
	return container
}

func (r *trayRig) paint(id xproto.Window) *trayItemLog {
	r.t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, trayIconSize, trayIconSize))
	img.Set(1, 1, color.NRGBA{R: 255, A: 255})
	r.do(r.m.trayPainted(id, img))
	if len(r.host.items) == 0 {
		r.t.Fatal("the painted icon never joined the tray")
	}
	return r.host.items[len(r.host.items)-1]
}

func wmClass(instance, class string) rawProps {
	return rawProps{atomWMClass: []byte(instance + "\x00" + class + "\x00")}
}

func TestADockRequestEmbedsTheIconInAContainerNeverShownAsAWindow(t *testing.T) {
	r := newTrayRig(t)
	r.client(testIcon, wmClass("figma.exe", "Wine"))
	container := r.dock(testIcon)
	reqs := r.x.take()
	create, ok := find(reqs, opCreateWindow, func(q xRequest) bool { return q.word(0) == uint32(container) })
	if !ok || xproto.Window(create.word(1)) != testRoot || create.data != 0 || create.word(5) != 0 {
		t.Fatalf("no container %#x created on the root in the icon's visual, the root's: %+v", container, reqs)
	}
	if _, ok := find(reqs, opCreateColormap, nil); ok {
		t.Error("a colormap was made for an icon in the root's visual")
	}
	if q, ok := find(reqs, opChangeSaveSet, on(testIcon)); !ok || q.data != xproto.SetModeInsert {
		t.Errorf("the icon was not put in the save-set, so it would die with lys-wm: %+v", q)
	}
	if q, ok := find(reqs, opReparentWindow, on(testIcon)); !ok || xproto.Window(q.word(1)) != container {
		t.Errorf("the icon was not reparented into its container: %+v", q)
	}
	if q, ok := find(reqs, opConfigureWindow, on(testIcon)); !ok || q.word(2) != trayIconSize || q.word(3) != trayIconSize {
		t.Errorf("the icon was not sized to %d pixels: %+v", trayIconSize, q)
	}
	if _, ok := find(reqs, damageOpcode, func(q xRequest) bool { return q.data == damageOpCreate && q.word(1) == uint32(testIcon) }); !ok {
		t.Error("no damage object watches the icon's pixels")
	}
	for _, w := range []xproto.Window{testIcon, container} {
		if _, ok := find(reqs, opMapWindow, on(w)); !ok {
			t.Errorf("window %#x was not mapped", w)
		}
	}
	events := sent(reqs)
	if len(events) != 1 || events[0].to != testIcon {
		t.Fatalf("sent %+v, want XEMBED_EMBEDDED_NOTIFY to the icon", events)
	}
	ev := xproto.ClientMessageEventNew(events[0].ev).(xproto.ClientMessageEvent)
	if ev.Type != r.m.atoms[atomXembed] || ev.Data.Data32[1] != xembedEmbeddedNotify || xproto.Window(ev.Data.Data32[3]) != container {
		t.Errorf("embedded notify %+v, want _XEMBED EMBEDDED_NOTIFY naming the container %#x", ev, container)
	}
	for _, w := range []xproto.Window{testIcon, container} {
		r.do(r.m.mapped(w, nil, w == container))
		r.m.windows[w].surface = &surface.Surface{}
		r.do(r.m.show(r.m.windows[w]))
	}
	if len(r.shown.mapped) != 0 {
		t.Fatalf("the compositor was handed %v as windows", r.shown.mapped)
	}
}

func TestAWindowThatIsNoClientToplevelIsNotDocked(t *testing.T) {
	r := newTrayRig(t)
	r.do(r.m.created(testWMBase|7, image.Rect(0, 0, 16, 16), false, nil))
	r.do(r.m.created(0x600009, image.Rect(0, 0, 16, 16), true, nil))
	for _, id := range []xproto.Window{0x600002, testWMBase | 7, 0x600009} {
		r.do(r.m.dockRequested(id, rgbIcon))
		if r.m.dockedIcon(id) != nil {
			t.Errorf("window %#x was docked", id)
		}
	}
	if reqs := r.x.take(); len(reqs) != 0 {
		t.Errorf("refusing sent %+v", reqs)
	}
	if len(r.reports) != 3 {
		t.Errorf("reports %v, want each refusal said", r.reports)
	}
}

func TestADockedIconJoinsTheTrayOnItsFirstPixelsAndFollowsItsTitle(t *testing.T) {
	r := newTrayRig(t)
	r.client(testIcon, wmClass("figma.exe", "Wine"))
	r.embed(testIcon)
	if len(r.host.items) != 0 {
		t.Fatal("the icon joined the tray before it had pixels")
	}
	it := r.paint(testIcon)
	if got := it.icons[0]; got.ID != "figma.exe" || got.Title != "Wine" || got.Image.NRGBAAt(1, 1) != (color.NRGBA{R: 255, A: 255}) {
		t.Errorf("docked %+v, want the instance as id, the class as title and the pixels", got)
	}
	r.paint(testIcon)
	if len(r.host.items) != 1 || it.updates != 1 {
		t.Fatalf("a repaint made %d items and %d updates, want 1 item updated once", len(r.host.items), it.updates)
	}
	r.do(r.m.propertyChanged(testIcon, atomNetWMName, []byte("Figma — 2 updates")))
	if got := it.icons[len(it.icons)-1]; got.Title != "Figma — 2 updates" || got.Image == nil {
		t.Errorf("after a title change %+v, want the new title with the pixels kept", got)
	}
}

func pressed(t *testing.T, reqs []xRequest) (press xproto.ButtonPressEvent, release xproto.ButtonReleaseEvent) {
	t.Helper()
	events := sent(reqs)
	if len(events) != 2 || events[0].to != testIcon || events[1].to != testIcon ||
		events[0].mask != xproto.EventMaskButtonPress || events[1].mask != xproto.EventMaskButtonRelease {
		t.Fatalf("sent %+v, want a button press and release to the icon", events)
	}
	return xproto.ButtonPressEventNew(events[0].ev).(xproto.ButtonPressEvent), xproto.ButtonReleaseEventNew(events[1].ev).(xproto.ButtonReleaseEvent)
}

func TestTrayPressesReachTheIconAsXButtonsAtItsCentre(t *testing.T) {
	r := newTrayRig(t)
	r.client(testIcon, wmClass("figma.exe", "Wine"))
	r.embed(testIcon)
	it := r.paint(testIcon)
	for _, c := range []struct {
		b      TrayButton
		detail xproto.Button
		state  uint16
	}{
		{TrayButtonLeft, 1, xproto.ButtonMask1},
		{TrayButtonMiddle, 2, xproto.ButtonMask2},
		{TrayButtonRight, 3, xproto.ButtonMask3},
		{TrayScrollUp, 4, xproto.ButtonMask4},
		{TrayScrollDown, 5, xproto.ButtonMask5},
		{TrayScrollLeft, 6, 0},
		{TrayScrollRight, 7, 0},
	} {
		it.press(c.b)
		press, release := pressed(t, r.x.take())
		if press.Detail != c.detail || release.Detail != c.detail || press.State != 0 || release.State != c.state {
			t.Errorf("button %d: press %+v release %+v, want X button %d released with state %#x", c.b, press, release, c.detail, c.state)
		}
		if press.Event != testIcon || press.EventX != trayIconSize/2 || press.EventY != trayIconSize/2 || !press.SameScreen {
			t.Errorf("button %d: press %+v, want it at the icon's centre", c.b, press)
		}
	}
	it.press(TrayButton(9))
	if reqs := r.x.take(); len(sent(reqs)) != 0 || len(r.reports) != 1 {
		t.Errorf("an unknown button sent %+v and reported %v, want nothing sent and one report", reqs, r.reports)
	}
}

func TestAnIconLeavesTheTrayWhenItsWindowIsDestroyed(t *testing.T) {
	r := newTrayRig(t)
	r.client(testIcon, wmClass("figma.exe", "Wine"))
	container := r.embed(testIcon)
	it := r.paint(testIcon)
	r.do(r.m.destroyed(testIcon))
	reqs := r.x.take()
	if !it.closed || r.m.dockedIcon(testIcon) != nil {
		t.Fatal("the destroyed icon stayed in the tray")
	}
	if _, ok := find(reqs, opDestroyWindow, on(container)); !ok {
		t.Errorf("the container outlived its icon: %+v", reqs)
	}
	if _, ok := find(reqs, opReparentWindow, nil); ok {
		t.Errorf("a destroyed icon was reparented: %+v", reqs)
	}
	it.press(TrayButtonLeft)
	if reqs := r.x.take(); len(sent(reqs)) != 0 {
		t.Errorf("a press on a gone icon sent %+v", reqs)
	}
}

func TestAnIconUnmappedByItsClientIsGivenBackToTheRoot(t *testing.T) {
	r := newTrayRig(t)
	r.client(testIcon, wmClass("figma.exe", "Wine"))
	container := r.dock(testIcon)
	r.do(r.m.unmapped(testIcon))
	if r.m.dockedIcon(testIcon) == nil {
		t.Fatal("the unmap a reparent makes undocked the icon")
	}
	r.do(r.m.trayReparented(testIcon, container))
	r.do(r.m.mapped(testIcon, nil, false))
	it := r.paint(testIcon)
	r.x.take()
	r.do(r.m.unmapped(testIcon))
	reqs := r.x.take()
	if !it.closed || r.m.dockedIcon(testIcon) != nil {
		t.Fatal("the unmapped icon stayed in the tray")
	}
	if q, ok := find(reqs, opReparentWindow, on(testIcon)); !ok || xproto.Window(q.word(1)) != testRoot {
		t.Errorf("the icon was not given back to the root: %+v", reqs)
	}
	if q, ok := find(reqs, opChangeSaveSet, on(testIcon)); !ok || q.data != xproto.SetModeDelete {
		t.Errorf("the icon stayed in the save-set: %+v", reqs)
	}
	if _, ok := find(reqs, opDestroyWindow, on(container)); !ok {
		t.Errorf("the container outlived the docking: %+v", reqs)
	}
	if r.m.windows[testIcon].docked {
		t.Error("the undocked window is still kept from being shown")
	}
}

func TestAnIconReparentedAwayLeavesTheTray(t *testing.T) {
	r := newTrayRig(t)
	r.client(testIcon, wmClass("figma.exe", "Wine"))
	container := r.embed(testIcon)
	it := r.paint(testIcon)
	r.do(r.m.trayReparented(testIcon, 0x600100))
	reqs := r.x.take()
	if !it.closed || r.m.dockedIcon(testIcon) != nil {
		t.Fatal("the icon reparented away stayed in the tray")
	}
	if _, ok := find(reqs, opReparentWindow, nil); ok {
		t.Errorf("the icon its client moved was reparented again: %+v", reqs)
	}
	if _, ok := find(reqs, opDestroyWindow, on(container)); !ok {
		t.Errorf("the container outlived the docking: %+v", reqs)
	}
}

func embedInfo(flags uint32) []byte {
	return binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, xembedVersion), flags)
}

func TestXEmbedMappedHidesAndShowsTheIconWithoutUndockingIt(t *testing.T) {
	r := newTrayRig(t)
	r.client(testIcon, wmClass("figma.exe", "Wine"))
	r.embed(testIcon)
	first := r.paint(testIcon)
	r.do(r.m.propertyChanged(testIcon, atomXembedInfo, embedInfo(0)))
	if _, ok := find(r.x.take(), opUnmapWindow, on(testIcon)); !ok || !first.closed {
		t.Fatal("an icon its client hid stayed mapped in the tray")
	}
	r.do(r.m.unmapped(testIcon))
	if r.m.dockedIcon(testIcon) == nil {
		t.Fatal("the unmap the tray made undocked the icon")
	}
	r.do(r.m.trayPainted(testIcon, image.NewNRGBA(image.Rect(0, 0, 1, 1))))
	if len(r.host.items) != 1 {
		t.Fatal("a hidden icon's pixels put it back in the tray")
	}
	r.do(r.m.propertyChanged(testIcon, atomXembedInfo, embedInfo(xembedMapped)))
	if _, ok := find(r.x.take(), opMapWindow, on(testIcon)); !ok {
		t.Fatal("an icon its client showed again was not mapped")
	}
	r.do(r.m.mapped(testIcon, nil, false))
	if second := r.paint(testIcon); second == first {
		t.Fatal("the shown icon did not rejoin the tray")
	}
}

func TestAnotherTrayManagerTakesTheIconsAndLysWMReclaimsTheTrayWhenItLeaves(t *testing.T) {
	r := newTrayRig(t)
	r.client(testIcon, wmClass("figma.exe", "Wine"))
	container := r.embed(testIcon)
	it := r.paint(testIcon)
	r.do(r.m.selectionOwned(r.m.atoms[atomNetSystemTrayS0], testOwner, 0))
	if reqs := r.x.take(); len(reqs) != 0 || it.closed {
		t.Fatalf("lys-wm's own claim sent %+v, closed %v", reqs, it.closed)
	}
	r.do(r.m.selectionOwned(r.m.atoms[atomNetSystemTrayS0], 0x800001, 0))
	reqs := r.x.take()
	if !it.closed || r.m.dockedIcon(testIcon) != nil {
		t.Fatal("the icons stayed docked under a manager that lost the tray")
	}
	if q, ok := find(reqs, opReparentWindow, on(testIcon)); !ok || xproto.Window(q.word(1)) != testRoot {
		t.Errorf("the icon was not given back to the root for the new manager: %+v", reqs)
	}
	if _, ok := find(reqs, opDestroyWindow, on(container)); !ok {
		t.Errorf("the container outlived the tray: %+v", reqs)
	}
	r.client(0x600005, nil)
	r.do(r.m.dockRequested(0x600005, rgbIcon))
	if r.m.dockedIcon(0x600005) != nil {
		t.Fatal("lys-wm docked an icon after losing the tray")
	}
	r.do(r.m.selectionOwned(r.m.atoms[atomNetSystemTrayS0], 0, 0))
	reqs = r.x.take()
	q, ok := find(reqs, opSetSelectionOwner, nil)
	if !ok || xproto.Window(q.word(0)) != testOwner || xproto.Atom(q.word(1)) != r.m.atoms[atomNetSystemTrayS0] {
		t.Fatalf("the tray was not reclaimed: %+v", reqs)
	}
	events := sent(reqs)
	if len(events) != 1 || events[0].to != testRoot || events[0].mask != xproto.EventMaskStructureNotify {
		t.Fatalf("sent %+v, want MANAGER broadcast on the root", events)
	}
	ev := xproto.ClientMessageEventNew(events[0].ev).(xproto.ClientMessageEvent)
	if ev.Type != r.m.atoms[atomManager] || xproto.Atom(ev.Data.Data32[1]) != r.m.atoms[atomNetSystemTrayS0] || xproto.Window(ev.Data.Data32[2]) != testOwner {
		t.Errorf("MANAGER %+v, want the tray selection and its owner", ev)
	}
	r.do(r.m.dockRequested(0x600005, rgbIcon))
	if r.m.dockedIcon(0x600005) == nil {
		t.Fatal("the reclaimed tray refused a dock request")
	}
}

func TestOnlyDockRequestsReachTheTray(t *testing.T) {
	r := newTrayRig(t)
	r.client(testIcon, wmClass("figma.exe", "Wine"))
	a := r.m.atoms
	var posted []func(*wm) error
	c := &xconn{x: r.x.x, atoms: a, tray: testOwner, post: func(f func(*wm) error) { posted = append(posted, f) }, report: func(err error) { t.Error(err) }}
	message := func(typ xproto.Atom, d ...uint32) xproto.ClientMessageEvent {
		return xproto.ClientMessageEvent{Format: 32, Window: testIcon, Type: typ, Data: xproto.ClientMessageDataUnionData32New(append(d, make([]uint32, 5-len(d))...))}
	}
	c.message(message(a[atomNetSystemTrayOpcode], 0, 1, 1000, 5, 1))
	c.message(message(a[atomNetSystemTrayOpcode], 0, 2, 1))
	c.message(message(a[atomXdndLeave], uint32(testIcon)))
	c.tray = 0
	c.message(message(a[atomNetSystemTrayOpcode], 0, trayRequestDock, uint32(testIcon)))
	if len(posted) != 0 {
		t.Fatalf("balloon messages, other messages or a disabled tray posted %d", len(posted))
	}
	c.tray = testOwner
	c.message(message(a[atomNetSystemTrayOpcode], 0, trayRequestDock, uint32(testIcon)))
	if len(posted) != 1 {
		t.Fatalf("a dock request posted %d times", len(posted))
	}
	r.x.take()
	r.do(posted[0](r.m))
	ti := r.m.dockedIcon(testIcon)
	if ti == nil || ti.colormap == 0 {
		t.Fatalf("the ARGB icon docked as %+v, want a colormap of its own", ti)
	}
	reqs := r.x.take()
	cmap, ok := find(reqs, opCreateColormap, nil)
	if !ok || xproto.Colormap(cmap.word(0)) != ti.colormap || xproto.Visualid(cmap.word(2)) != testARGBVisual {
		t.Errorf("colormap %+v, want one in the icon's visual", cmap)
	}
	create, ok := find(reqs, opCreateWindow, func(q xRequest) bool { return q.word(0) == uint32(ti.container) })
	if !ok || create.data != 32 || xproto.Visualid(create.word(5)) != testARGBVisual {
		t.Fatalf("container %+v, want it at the icon's depth 32 and visual, so its alpha survives", create)
	}
	r.do(r.m.destroyed(testIcon))
	if q, ok := find(r.x.take(), opFreeColormap, nil); !ok || xproto.Colormap(q.word(0)) != ti.colormap {
		t.Errorf("the container's colormap outlived it: %+v", q)
	}
}

func TestOnlyClientWindowsHaveTheirEventMaskSetOnCreation(t *testing.T) {
	r := newTrayRig(t)
	posted := 0
	c := &xconn{x: r.x.x, ids: r.m.ids, post: func(func(*wm) error) { posted++ }, report: func(err error) { t.Error(err) }}
	r.client(testIcon, nil)
	container := r.dock(testIcon)
	r.x.take()
	c.handle(xproto.CreateNotifyEvent{Parent: testRoot, Window: container, Width: trayIconSize, Height: trayIconSize, OverrideRedirect: true})
	if q, ok := find(r.x.take(), opChangeWindowAttrs, nil); ok {
		t.Fatalf("lys-wm's own tray container had its event mask replaced, losing its icon's destruction: %+v", q)
	}
	c.handle(xproto.CreateNotifyEvent{Parent: testRoot, Window: 0x600007, Width: 16, Height: 16})
	if q, ok := find(r.x.take(), opChangeWindowAttrs, on(0x600007)); !ok || q.word(1) != xproto.CwEventMask || q.word(2) != xproto.EventMaskPropertyChange {
		t.Errorf("a client's new window is not watched for property changes: %+v", q)
	}
	if posted != 2 {
		t.Errorf("posted %d creations, want both", posted)
	}
}

func TestTheTrayAdvertisesAnARGBVisualWhereThereIsOne(t *testing.T) {
	screen := &xproto.ScreenInfo{RootVisual: 0x21, AllowedDepths: []xproto.DepthInfo{
		{Depth: 24, Visuals: []xproto.VisualInfo{{VisualId: 0x21, Class: xproto.VisualClassTrueColor}}},
		{Depth: 32, Visuals: []xproto.VisualInfo{{VisualId: 0x40, Class: xproto.VisualClassDirectColor}, {VisualId: 0x41, Class: xproto.VisualClassTrueColor}}},
	}}
	if got := trayVisual(screen); got != 0x41 {
		t.Errorf("visual %#x, want the 32-bit true colour 0x41", got)
	}
	screen.AllowedDepths = screen.AllowedDepths[:1]
	if got := trayVisual(screen); got != 0x21 {
		t.Errorf("visual %#x without a 32-bit one, want the root's", got)
	}
}

func TestTrayIconPixelsDecodeUnpremultiplied(t *testing.T) {
	formats := newPixelFormats(&xproto.SetupInfo{
		PixmapFormats: []xproto.Format{{Depth: 24, BitsPerPixel: 32, ScanlinePad: 32}, {Depth: 32, BitsPerPixel: 32, ScanlinePad: 32}, {Depth: 16, BitsPerPixel: 16, ScanlinePad: 32}, {Depth: 1, BitsPerPixel: 1, ScanlinePad: 32}},
	}, &xproto.ScreenInfo{AllowedDepths: []xproto.DepthInfo{
		{Depth: 24, Visuals: []xproto.VisualInfo{{VisualId: 0x21, Class: xproto.VisualClassTrueColor, RedMask: 0xff0000, GreenMask: 0xff00, BlueMask: 0xff}}},
		{Depth: 32, Visuals: []xproto.VisualInfo{{VisualId: 0x41, Class: xproto.VisualClassTrueColor, RedMask: 0xff0000, GreenMask: 0xff00, BlueMask: 0xff}}},
		{Depth: 16, Visuals: []xproto.VisualInfo{{VisualId: 0x61, Class: xproto.VisualClassTrueColor, RedMask: 0xf800, GreenMask: 0x7e0, BlueMask: 0x1f}}},
		{Depth: 8, Visuals: []xproto.VisualInfo{{VisualId: 0x81, Class: xproto.VisualClassPseudoColor}}},
	}})
	argb, err := formats.of(32, 0x41)
	if err != nil {
		t.Fatal(err)
	}
	img, err := decodeImage(words(0x80800000, 0xff00ff00, 0x00000000, 0x40102030), image.Pt(2, 2), argb)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		x, y int
		want color.NRGBA
	}{
		{0, 0, color.NRGBA{R: 255, A: 0x80}},
		{1, 0, color.NRGBA{G: 255, A: 255}},
		{0, 1, color.NRGBA{}},
		{1, 1, color.NRGBA{R: 0x40, G: 0x80, B: 0xbf, A: 0x40}},
	} {
		if got := img.NRGBAAt(c.x, c.y); got != c.want {
			t.Errorf("ARGB pixel %d,%d: %v, want %v", c.x, c.y, got, c.want)
		}
	}
	rgb, err := formats.of(24, 0x21)
	if err != nil {
		t.Fatal(err)
	}
	img, err = decodeImage(words(0x00102030), image.Pt(1, 1), rgb)
	if err != nil || img.NRGBAAt(0, 0) != (color.NRGBA{R: 0x10, G: 0x20, B: 0x30, A: 255}) {
		t.Errorf("24-bit pixel %v, %v, want it opaque", img, err)
	}
	rgb.order = binary.BigEndian
	img, err = decodeImage([]byte{0, 0x10, 0x20, 0x30}, image.Pt(1, 1), rgb)
	if err != nil || img.NRGBAAt(0, 0) != (color.NRGBA{R: 0x10, G: 0x20, B: 0x30, A: 255}) {
		t.Errorf("big-endian pixel %v, %v", img, err)
	}
	high, err := formats.of(16, 0x61)
	if err != nil {
		t.Fatal(err)
	}
	img, err = decodeImage([]byte{0x1f, 0xf8, 0, 0}, image.Pt(1, 1), high)
	if err != nil || img.NRGBAAt(0, 0) != (color.NRGBA{R: 255, B: 255, A: 255}) {
		t.Errorf("16-bit pixel %v, %v, want magenta padded to its scanline", img, err)
	}
	if _, err := decodeImage(words(1, 2, 3), image.Pt(2, 2), argb); err == nil || !strings.Contains(err.Error(), "want 16") {
		t.Errorf("a short image decoded: %v", err)
	}
	for _, c := range []struct {
		depth  byte
		visual xproto.Visualid
	}{{32, 0x99}, {8, 0x81}, {1, 0x21}} {
		if _, err := formats.of(c.depth, c.visual); err == nil {
			t.Errorf("depth %d visual %#x decodes", c.depth, c.visual)
		}
	}
}

func TestXEmbedInfoSaysWhetherTheIconIsShown(t *testing.T) {
	for _, c := range []struct {
		raw    rawProps
		hidden bool
	}{
		{rawProps{}, false},
		{rawProps{atomXembedInfo: embedInfo(xembedMapped)}, false},
		{rawProps{atomXembedInfo: embedInfo(0)}, true},
	} {
		p, err := parseProps(c.raw)
		if err != nil || p.embedHidden != c.hidden {
			t.Errorf("%v: hidden %v, %v, want %v", c.raw, p.embedHidden, err, c.hidden)
		}
	}
	if _, err := parseProps(rawProps{atomXembedInfo: []byte{1}}); err == nil {
		t.Error("a short _XEMBED_INFO parsed")
	}
}

func TestOnlyWindowDrawableAndMatchErrorsMeanAnIconIsGoneOrHidden(t *testing.T) {
	for _, err := range []error{xproto.WindowError{}, xproto.DrawableError{}, xproto.MatchError{}} {
		if !hiddenOrGone(err) {
			t.Errorf("%T does not mean the icon is gone", err)
		}
	}
	if hiddenOrGone(xproto.AllocError{}) || hiddenOrGone(errors.New("connection reset")) {
		t.Error("an allocation or connection failure reads as the icon gone")
	}
}
