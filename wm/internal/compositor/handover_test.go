package compositor

import (
	"errors"
	"image"
	"os"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/data"
	"github.com/stubbedev/lys/wm/internal/handover"
	"github.com/stubbedev/lys/wm/internal/ipc"
	"github.com/stubbedev/lys/wm/internal/loop"
	cps "github.com/stubbedev/lys/wm/internal/protocol/client/primaryselection"
	cw "github.com/stubbedev/lys/wm/internal/protocol/client/wayland"
	cwdc "github.com/stubbedev/lys/wm/internal/protocol/client/wlrdatacontrol"
	cxo "github.com/stubbedev/lys/wm/internal/protocol/client/xdgoutput"
	cxdg "github.com/stubbedev/lys/wm/internal/protocol/client/xdgshell"
	cxti "github.com/stubbedev/lys/wm/internal/protocol/client/xdgtoplevelicon"
	sw "github.com/stubbedev/lys/wm/internal/protocol/server/wayland"
	"github.com/stubbedev/lys/wm/internal/server"
	"github.com/stubbedev/lys/wm/internal/surface"
	"github.com/stubbedev/lys/wm/internal/testenv"
	"github.com/stubbedev/lys/wm/internal/wire"
	"github.com/stubbedev/lys/wm/internal/wm"
)

type inputDevice backend.Capability

func (inputDevice) Name() string { return "test input" }

func (d inputDevice) Capabilities() backend.Capability { return backend.Capability(d) }

var inputDevices = []inputDevice{inputDevice(backend.Keyboard), inputDevice(backend.Pointer), inputDevice(backend.Touch)}

func (r *rig) plug() {
	r.t.Helper()
	r.on(func() {
		for _, d := range inputDevices {
			if err := r.comp.DeviceAdded(d); err != nil {
				r.t.Error(err)
			}
		}
	})
}

type seatLog struct{ caps []cw.WlSeatCapability }

func (s *seatLog) Capabilities(_ *cw.WlSeat, caps cw.WlSeatCapability) error {
	s.caps = append(s.caps, caps)
	return nil
}

func (*seatLog) Name(*cw.WlSeat, string) error { return nil }

type keymapTaker struct{ cw.WlKeyboardHandler }

func (keymapTaker) Keymap(_ *cw.WlKeyboard, _ cw.WlKeyboardKeymapFormat, fd int, _ uint32) error {
	return unix.Close(fd)
}

func (keymapTaker) RepeatInfo(*cw.WlKeyboard, int32, int32) error { return nil }

type touchCancelled struct{ cw.WlTouchHandler }

func (touchCancelled) Cancel(*cw.WlTouch) error { return nil }

func (r *rig) handOver() *rig {
	r.t.Helper()
	return r.handOverChecking(func(*rig, *HandoverState) {})
}

func (r *rig) handOverChecking(adopted func(next *rig, st *HandoverState)) *rig {
	r.t.Helper()
	var pair [2]int
	var err error
	if pair, err = unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0); err != nil {
		r.t.Fatal(err)
	}
	defer unix.Close(pair[0])
	defer unix.Close(pair[1])
	r.on(func() {
		fds := &handover.FDs{}
		defer fds.CloseOwned()
		if err = errors.Join(r.comp.display.Park(), r.comp.Settle()); err != nil {
			return
		}
		r.comp.Park()
		var st *HandoverState
		if st, _, err = r.comp.HandoverState(fds, func(*server.Client) bool { return false }); err == nil {
			err = handover.Send(pair[0], st, fds)
		}
	})
	if err != nil {
		r.t.Fatal(err)
	}
	st := &HandoverState{}
	fds, err := handover.Receive(pair[1], st)
	if err != nil {
		r.t.Fatal(err)
	}
	next := boot(r.t, func(l *loop.Loop, opts server.Options) (*server.Display, error) {
		return server.Adopt(l, opts, st.Display, fds)
	}, func(_ *loop.Loop, s *spyRenderer) backend.Backend { return fakeBackend{s} }, r.configure)
	var release func() error
	next.on(func() { release, err = next.comp.AdoptHandover(st, fds) })
	if err != nil {
		r.t.Fatal(err)
	}
	next.plug()
	next.on(func() { err = next.comp.FinishAdoption() })
	if err != nil {
		r.t.Fatal(err)
	}
	adopted(next, st)
	next.on(func() {
		err = errors.Join(release(), next.comp.CompleteAdoption())
		next.comp.display.TakeOver()
	})
	if err != nil {
		r.t.Fatal(err)
	}
	r.on(func() { r.comp.display.HandOver() })
	return next
}

func TestAnUpgradeKeepsAClientsInputObjectsThoughTheNextCompositorsDevicesComeLater(t *testing.T) {
	dir := testenv.SocketDir(t)
	old := boot(t, func(l *loop.Loop, opts server.Options) (*server.Display, error) {
		opts.RuntimeDir = dir
		return server.New(l, opts)
	}, func(_ *loop.Loop, s *spyRenderer) backend.Backend { return fakeBackend{s} }, func(*Config) {})
	old.on(func() { old.comp.display.KeepHandoverJournal() })
	old.plug()
	old.connect()
	seen := &seatLog{}
	seat, err := cw.NewWlSeat(old.client, 9, seen)
	must(t, err, old.registry.Bind(old.globals[cw.WlSeatInterface.Name], seat))
	keyboard, err := seat.GetKeyboard(keymapTaker{})
	must(t, err)
	pointer, err := seat.GetPointer(struct{ cw.WlPointerHandler }{})
	must(t, err)
	touch, err := seat.GetTouch(touchCancelled{})
	must(t, err)
	old.roundtrip()

	next := old.handOver()
	old.roundtrip()
	every := cw.WlSeatCapabilityKeyboard | cw.WlSeatCapabilityPointer | cw.WlSeatCapabilityTouch
	if len(seen.caps) == 0 || slices.ContainsFunc(seen.caps, func(caps cw.WlSeatCapability) bool { return caps != every }) {
		t.Fatalf("capabilities %v: the client was told of a loss though every device came back", seen.caps)
	}
	var kept []string
	next.on(func() {
		for _, o := range next.comp.display.Clients()[0].Objects() {
			if name := o.Base().Interface().Name; name == cw.WlKeyboardInterface.Name || name == cw.WlPointerInterface.Name || name == cw.WlTouchInterface.Name {
				kept = append(kept, name)
			}
		}
	})
	slices.Sort(kept)
	if want := []string{cw.WlKeyboardInterface.Name, cw.WlPointerInterface.Name, cw.WlTouchInterface.Name}; !slices.Equal(kept, want) {
		t.Fatalf("the next compositor rebuilt %v, want %v", kept, want)
	}
	must(t, keyboard.Release(), pointer.Release(), touch.Release())
	old.roundtrip()
}

func TestTheOldDisplayClosingLeavesTheNextCompositorsSocketAccepting(t *testing.T) {
	dir := testenv.SocketDir(t)
	old := boot(t, func(l *loop.Loop, opts server.Options) (*server.Display, error) {
		opts.RuntimeDir = dir
		return server.New(l, opts)
	}, func(_ *loop.Loop, s *spyRenderer) backend.Backend { return fakeBackend{s} }, func(*Config) {})
	old.on(func() { old.comp.display.KeepHandoverJournal() })
	old.connect()
	old.roundtrip()

	next := old.handOver()
	var err error
	old.on(func() { err = old.comp.display.Close() })
	if err != nil {
		t.Fatalf("closing the display that handed its socket over: %v", err)
	}
	path := next.comp.display.Path()
	for _, p := range []string{path, path + ".lock"} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("the old display's Close took %s from the next compositor: %v", p, err)
		}
	}
	next.connect()
	next.roundtrip()
	if _, ok := next.globals[cw.WlCompositorInterface.Name]; !ok {
		t.Fatalf("a client connecting after the old display closed saw globals %v", next.globals)
	}
}

type xdgOutputEvents struct{}

func (xdgOutputEvents) LogicalPosition(*cxo.ZxdgOutputV1, int32, int32) error { return nil }
func (xdgOutputEvents) LogicalSize(*cxo.ZxdgOutputV1, int32, int32) error     { return nil }
func (xdgOutputEvents) Done(*cxo.ZxdgOutputV1) error                          { return nil }
func (xdgOutputEvents) Name(*cxo.ZxdgOutputV1, string) error                  { return nil }
func (xdgOutputEvents) Description(*cxo.ZxdgOutputV1, string) error           { return nil }

type outputEvents struct{}

func (outputEvents) Geometry(*cw.WlOutput, int32, int32, int32, int32, cw.WlOutputSubpixel, string, string, cw.WlOutputTransform) error {
	return nil
}
func (outputEvents) Mode(*cw.WlOutput, cw.WlOutputMode, int32, int32, int32) error { return nil }
func (outputEvents) Done(*cw.WlOutput) error                                       { return nil }
func (outputEvents) Scale(*cw.WlOutput, int32) error                               { return nil }
func (outputEvents) Name(*cw.WlOutput, string) error                               { return nil }
func (outputEvents) Description(*cw.WlOutput, string) error                        { return nil }

func TestAnUpgradeKeepsAnXdgOutputOfAnOutputThatWentAway(t *testing.T) {
	dir := testenv.SocketDir(t)
	old := boot(t, func(l *loop.Loop, opts server.Options) (*server.Display, error) {
		opts.RuntimeDir = dir
		return server.New(l, opts)
	}, func(_ *loop.Loop, s *spyRenderer) backend.Backend { return fakeBackend{s} }, func(*Config) {})
	old.on(func() { old.comp.display.KeepHandoverJournal() })
	old.connect()
	var created wmipc.CreatedOutput
	var err error
	old.on(func() {
		created, err = old.comp.CreateOutput(ipc.OutputSpec{Size: image.Pt(640, 480), RefreshMHz: 60000})
	})
	must(t, err)
	old.roundtrip()
	out, err := cw.NewWlOutput(old.client, 4, outputEvents{})
	must(t, err, old.registry.Bind(old.globals[cw.WlOutputInterface.Name], out))
	manager, err := cxo.NewZxdgOutputManagerV1(old.client, 3)
	must(t, err, old.registry.Bind(old.globals[cxo.ZxdgOutputManagerV1Interface.Name], manager))
	xdgOutput, err := manager.GetXdgOutput(xdgOutputEvents{}, out)
	must(t, err)
	old.on(func() { err = old.comp.RemoveOutput(created.Name) })
	must(t, err)
	old.roundtrip()

	next := old.handOver()
	old.roundtrip()
	var kept []string
	next.on(func() {
		for _, o := range next.comp.display.Clients()[0].Objects() {
			kept = append(kept, o.Base().Interface().Name)
		}
	})
	if !slices.Contains(kept, cxo.ZxdgOutputV1Interface.Name) || !slices.Contains(kept, cxo.ZxdgOutputManagerV1Interface.Name) {
		t.Fatalf("the next compositor rebuilt %v, without the xdg-output of the output that went away", kept)
	}
	must(t, xdgOutput.Destroy(), manager.Destroy(), out.Release())
	old.roundtrip()
}

func TestAnUpgradeKeepsAPoweredOffOutputOffAndWaitsForNoFrameThere(t *testing.T) {
	dir := testenv.SocketDir(t)
	withScreen := func(cfg *Config) {
		cfg.VirtualOutputs = []VirtualOutput{{Name: "HEADLESS-SCREEN", Size: image.Pt(640, 480), RefreshMHz: 60000}}
	}
	old := boot(t, func(l *loop.Loop, opts server.Options) (*server.Display, error) {
		opts.RuntimeDir = dir
		return server.New(l, opts)
	}, func(_ *loop.Loop, s *spyRenderer) backend.Backend { return fakeBackend{s} }, withScreen)
	old.on(func() { old.comp.display.KeepHandoverJournal() })
	var err error
	old.on(func() { err = old.comp.dpms(wm.DPMSAction{Mode: wm.SwitchOff, Output: "HEADLESS-SCREEN"}) })
	must(t, err)

	var off []string
	var lit, waits []string
	old.handOverChecking(func(next *rig, st *HandoverState) {
		off = st.Off
		next.on(func() {
			for _, o := range next.comp.outputs {
				if next.comp.Powered(o) {
					lit = append(lit, o.Backend().Name())
				}
			}
			waits = next.comp.AdoptionUnshown()
		})
	})
	if !slices.Equal(off, []string{"HEADLESS-SCREEN"}) {
		t.Fatalf("the handover says outputs %v are off, want the one switched off", off)
	}
	if len(lit) != 0 {
		t.Fatalf("the next compositor lit %v, which the old one had switched off", lit)
	}
	if len(waits) != 0 {
		t.Fatalf("the next compositor waits for a frame on %v, which is off", waits)
	}
}

func TestAnUpgradeAfterALockHasComeAndGoneKeepsEveryOutputLit(t *testing.T) {
	dir := testenv.SocketDir(t)
	withScreen := func(cfg *Config) {
		cfg.VirtualOutputs = []VirtualOutput{{Name: "HEADLESS-SCREEN", Size: image.Pt(640, 480), RefreshMHz: 60000}}
	}
	old := boot(t, func(l *loop.Loop, opts server.Options) (*server.Display, error) {
		opts.RuntimeDir = dir
		return server.New(l, opts)
	}, func(_ *loop.Loop, s *spyRenderer) backend.Backend { return fakeBackend{s} }, withScreen)
	old.on(func() {
		old.comp.display.KeepHandoverJournal()
		for _, o := range old.comp.outputs {
			old.comp.blanked[o] = true
		}
	})

	var off, lit []string
	old.handOverChecking(func(next *rig, st *HandoverState) {
		off = st.Off
		next.on(func() {
			for _, o := range next.comp.outputs {
				if next.comp.Powered(o) {
					lit = append(lit, o.Backend().Name())
				}
			}
		})
	})
	if len(off) != 0 || !slices.Equal(lit, []string{"HEADLESS-SCREEN"}) {
		t.Fatalf("after a lock the handover says %v are off and the next compositor lights %v, want nothing off and the screen lit", off, lit)
	}
}

type textSource struct{ mimes []string }

func (s textSource) Client() *server.Client    { return nil }
func (s textSource) Mimes() []string           { return s.mimes }
func (textSource) Send(_ string, fd int) error { return unix.Close(fd) }
func (textSource) Cancel() error               { return nil }

type controlOffers struct {
	offers []*cwdc.ZwlrDataControlOfferV1
}

func (c *controlOffers) DataOffer(_ *cwdc.ZwlrDataControlDeviceV1, o *cwdc.ZwlrDataControlOfferV1) (cwdc.ZwlrDataControlOfferV1Handler, error) {
	c.offers = append(c.offers, o)
	return c, nil
}

func (*controlOffers) Offer(*cwdc.ZwlrDataControlOfferV1, string) error { return nil }

func (*controlOffers) Selection(*cwdc.ZwlrDataControlDeviceV1, *cwdc.ZwlrDataControlOfferV1) error {
	return nil
}

func (*controlOffers) Finished(*cwdc.ZwlrDataControlDeviceV1) error { return nil }

func (*controlOffers) PrimarySelection(*cwdc.ZwlrDataControlDeviceV1, *cwdc.ZwlrDataControlOfferV1) error {
	return nil
}

func TestAnUpgradeHandsOutTheNextServerIDTheClientExpects(t *testing.T) {
	dir := testenv.SocketDir(t)
	old := boot(t, func(l *loop.Loop, opts server.Options) (*server.Display, error) {
		opts.RuntimeDir = dir
		return server.New(l, opts)
	}, func(_ *loop.Loop, s *spyRenderer) backend.Backend { return fakeBackend{s} }, func(*Config) {})
	old.on(func() { old.comp.display.KeepHandoverJournal() })
	old.connect()
	seat, err := cw.NewWlSeat(old.client, 9, &seatLog{})
	must(t, err, old.registry.Bind(old.globals[cw.WlSeatInterface.Name], seat))
	manager, err := cwdc.NewZwlrDataControlManagerV1(old.client, 2)
	must(t, err, old.registry.Bind(old.globals[cwdc.ZwlrDataControlManagerV1Interface.Name], manager))
	seen := &controlOffers{}
	_, err = manager.GetDataDevice(seen, seat)
	must(t, err)
	surf, err := old.wlComp.CreateSurface(struct{ cw.WlSurfaceHandler }{})
	must(t, err)
	region, err := old.wlComp.CreateRegion()
	must(t, err)
	must(t, region.Add(0, 0, 10, 10), surf.SetInputRegion(region), region.Destroy(), surf.Commit())
	selection := func(r *rig, text string) {
		t.Helper()
		r.on(func() { err = r.comp.SetSelection(data.Clipboard, textSource{[]string{text}}) })
		must(t, err)
		old.roundtrip()
	}
	selection(old, mediatype.Text)
	var replayTemps bool
	next := old.handOverChecking(func(_ *rig, st *HandoverState) {
		replayTemps = st.Display.Clients[0].Temps > 0
	})
	if !replayTemps {
		t.Fatal("the handover rebuilt the client without a temporary object, so it cannot show a gap in the server ids")
	}
	selection(next, mediatype.HTML)
	if len(seen.offers) != 2 {
		t.Fatalf("the client saw %d offers, want one before and one after the upgrade", len(seen.offers))
	}
	if first, second := seen.offers[0].Base().ID(), seen.offers[1].Base().ID(); second != first+1 {
		t.Fatalf("the offer after the upgrade has id %#x, want %#x right after the one before", uint32(second), uint32(first+1))
	}
}

type dataSourceSink struct {
	cw.WlDataSourceHandler
	cancelled bool
}

func (s *dataSourceSink) Cancelled(*cw.WlDataSource) error {
	s.cancelled = true
	return nil
}

type dataOfferSink struct{ cw.WlDataOfferHandler }

func (*dataOfferSink) Offer(*cw.WlDataOffer, string) error { return nil }

type dataDeviceSink struct {
	cw.WlDataDeviceHandler
	selection bool
}

func (d *dataDeviceSink) DataOffer(*cw.WlDataDevice, *cw.WlDataOffer) (cw.WlDataOfferHandler, error) {
	return &dataOfferSink{}, nil
}

func (d *dataDeviceSink) Selection(_ *cw.WlDataDevice, o *cw.WlDataOffer) error {
	d.selection = o != nil
	return nil
}

type primarySourceSink struct {
	cps.ZwpPrimarySelectionSourceV1Handler
	cancelled bool
}

func (s *primarySourceSink) Cancelled(*cps.ZwpPrimarySelectionSourceV1) error {
	s.cancelled = true
	return nil
}

type primaryOfferSink struct {
	cps.ZwpPrimarySelectionOfferV1Handler
}

func (*primaryOfferSink) Offer(*cps.ZwpPrimarySelectionOfferV1, string) error { return nil }

type primaryDeviceSink struct {
	cps.ZwpPrimarySelectionDeviceV1Handler
	selection bool
}

func (d *primaryDeviceSink) DataOffer(*cps.ZwpPrimarySelectionDeviceV1, *cps.ZwpPrimarySelectionOfferV1) (cps.ZwpPrimarySelectionOfferV1Handler, error) {
	return &primaryOfferSink{}, nil
}

func (d *primaryDeviceSink) Selection(_ *cps.ZwpPrimarySelectionDeviceV1, o *cps.ZwpPrimarySelectionOfferV1) error {
	d.selection = o != nil
	return nil
}

type controlSourceSink struct{ cancelled bool }

func (*controlSourceSink) Send(_ *cwdc.ZwlrDataControlSourceV1, _ string, fd int) error {
	return unix.Close(fd)
}

func (s *controlSourceSink) Cancelled(*cwdc.ZwlrDataControlSourceV1) error {
	s.cancelled = true
	return nil
}

type handoverDrag struct{}

func (*handoverDrag) Client() *server.Client   { return nil }
func (*handoverDrag) Mimes() []string          { return []string{mediatype.Text} }
func (*handoverDrag) Send(string, int) error   { return nil }
func (*handoverDrag) Cancel() error            { return nil }
func (*handoverDrag) Actions() data.Action     { return sw.WlDataDeviceManagerDndActionCopy }
func (*handoverDrag) Target(*string) error     { return nil }
func (*handoverDrag) Action(data.Action) error { return nil }
func (*handoverDrag) DropPerformed() error     { return nil }
func (*handoverDrag) Finished() error          { return nil }

func TestAnUpgradeIsRefusedWhileASelectionDragIsInFlight(t *testing.T) {
	old := handoverBoot(t)
	var drag *data.Drag
	old.on(func() {
		var err error
		drag, err = old.comp.ForeignDrag(&handoverDrag{})
		if err != nil {
			t.Fatal(err)
		}
	})
	old.on(func() {
		blockers := old.comp.UpgradeBlockers()
		if len(blockers) != 1 || !strings.Contains(blockers[0], "a drag is in progress") {
			t.Fatalf("blockers with a drag in flight %v, want the defined refusal", blockers)
		}
	})
	old.on(func() {
		if err := drag.Cancel(); err != nil {
			t.Fatal(err)
		}
	})
	old.on(func() {
		if blockers := old.comp.UpgradeBlockers(); len(blockers) != 0 {
			t.Fatalf("blockers after the drag ended %v, want none", blockers)
		}
	})
}

func handoverBoot(t *testing.T) *rig {
	t.Helper()
	dir := testenv.SocketDir(t)
	r := boot(t, func(l *loop.Loop, opts server.Options) (*server.Display, error) {
		opts.RuntimeDir = dir
		return server.New(l, opts)
	}, func(_ *loop.Loop, s *spyRenderer) backend.Backend { return fakeBackend{s} }, func(*Config) {})
	r.on(func() { r.comp.display.KeepHandoverJournal() })
	r.connect()
	return r
}

func TestAnUpgradeKeepsASelectionSetThroughADataDevice(t *testing.T) {
	old := handoverBoot(t)
	seat, err := cw.NewWlSeat(old.client, 9, &seatLog{})
	must(t, err, old.registry.Bind(old.globals[cw.WlSeatInterface.Name], seat))
	manager, err := cw.NewWlDataDeviceManager(old.client, 3)
	must(t, err, old.registry.Bind(old.globals[cw.WlDataDeviceManagerInterface.Name], manager))
	device, err := manager.GetDataDevice(&dataDeviceSink{}, seat)
	must(t, err)
	primary, err := cps.NewZwpPrimarySelectionDeviceManagerV1(old.client, 1)
	must(t, err, old.registry.Bind(old.globals[cps.ZwpPrimarySelectionDeviceManagerV1Interface.Name], primary))
	primaryDevice, err := primary.GetDevice(&primaryDeviceSink{}, seat)
	must(t, err)
	sourceSink := &dataSourceSink{}
	source, err := manager.CreateDataSource(sourceSink)
	must(t, err, source.Offer(mediatype.Text), source.Offer(mediatype.HTML))
	primarySink := &primarySourceSink{}
	primarySource, err := primary.CreateSource(primarySink)
	must(t, err, primarySource.Offer(mediatype.Text))
	old.on(func() {
		err = old.comp.data.SetFocus(old.comp.display.Clients()[0])
	})
	must(t, err, device.SetSelection(source, 0), primaryDevice.SetSelection(primarySource, 0))
	old.roundtrip()

	next := old.handOver()
	old.roundtrip()
	var clipboard, primaryMimes []string
	next.on(func() {
		if src := next.comp.CurrentSelection(data.Clipboard); src != nil {
			clipboard = src.Mimes()
		}
		if src := next.comp.CurrentSelection(data.Primary); src != nil {
			primaryMimes = src.Mimes()
		}
	})
	if !slices.Equal(clipboard, []string{mediatype.Text, mediatype.HTML}) || !slices.Equal(primaryMimes, []string{mediatype.Text}) {
		t.Fatalf("after the upgrade the clipboard offers %v and the primary %v", clipboard, primaryMimes)
	}
	if sourceSink.cancelled || primarySink.cancelled {
		t.Fatalf("the surviving selection sources were cancelled: clipboard %v, primary %v", sourceSink.cancelled, primarySink.cancelled)
	}
}

func TestAnUpgradeKeepsASelectionSetThroughDataControl(t *testing.T) {
	old := handoverBoot(t)
	seat, err := cw.NewWlSeat(old.client, 9, &seatLog{})
	must(t, err, old.registry.Bind(old.globals[cw.WlSeatInterface.Name], seat))
	manager, err := cwdc.NewZwlrDataControlManagerV1(old.client, 2)
	must(t, err, old.registry.Bind(old.globals[cwdc.ZwlrDataControlManagerV1Interface.Name], manager))
	seen := &controlOffers{}
	device, err := manager.GetDataDevice(seen, seat)
	must(t, err)
	sink, primarySink := &controlSourceSink{}, &controlSourceSink{}
	source, err := manager.CreateDataSource(sink)
	must(t, err, source.Offer(mediatype.Text), source.Offer(mediatype.HTML))
	primarySource, err := manager.CreateDataSource(primarySink)
	must(t, err, primarySource.Offer(mediatype.Text), primarySource.Offer(mediatype.HTML))
	must(t, device.SetSelection(source), device.SetPrimarySelection(primarySource))
	old.roundtrip()

	next := old.handOver()
	old.roundtrip()
	var clipboard, primaryMimes []string
	next.on(func() {
		if src := next.comp.CurrentSelection(data.Clipboard); src != nil {
			clipboard = src.Mimes()
		}
		if src := next.comp.CurrentSelection(data.Primary); src != nil {
			primaryMimes = src.Mimes()
		}
	})
	if !slices.Equal(clipboard, []string{mediatype.Text, mediatype.HTML}) || !slices.Equal(primaryMimes, []string{mediatype.Text, mediatype.HTML}) {
		t.Fatalf("after the upgrade the clipboard offers %v and the primary %v", clipboard, primaryMimes)
	}
	if sink.cancelled || primarySink.cancelled {
		t.Fatalf("the surviving data control sources were cancelled: clipboard %v, primary %v", sink.cancelled, primarySink.cancelled)
	}
}

func TestAnUpgradeDoesNotResurrectADestroyedSelection(t *testing.T) {
	old := handoverBoot(t)
	seat, err := cw.NewWlSeat(old.client, 9, &seatLog{})
	must(t, err, old.registry.Bind(old.globals[cw.WlSeatInterface.Name], seat))
	manager, err := cwdc.NewZwlrDataControlManagerV1(old.client, 2)
	must(t, err, old.registry.Bind(old.globals[cwdc.ZwlrDataControlManagerV1Interface.Name], manager))
	seen := &controlOffers{}
	device, err := manager.GetDataDevice(seen, seat)
	must(t, err)
	source, err := manager.CreateDataSource(&controlSourceSink{})
	must(t, err, source.Offer(mediatype.Text), device.SetSelection(source))
	old.roundtrip()
	must(t, source.Destroy())
	old.roundtrip()
	var before data.Source
	old.on(func() { before = old.comp.CurrentSelection(data.Clipboard) })
	if before != nil {
		t.Fatal("the destroyed selection is still set before the upgrade")
	}

	next := old.handOver()
	old.roundtrip()
	var after data.Source
	next.on(func() { after = next.comp.CurrentSelection(data.Clipboard) })
	if after != nil {
		t.Fatalf("the upgrade resurrected a destroyed selection: %v", after.Mimes())
	}
}

func TestAnUpgradeRebuildsAShownSurfaceOfACompositorBoundBeforeDamageBuffer(t *testing.T) {
	dir := testenv.SocketDir(t)
	old := boot(t, func(l *loop.Loop, opts server.Options) (*server.Display, error) {
		opts.RuntimeDir = dir
		return server.New(l, opts)
	}, func(_ *loop.Loop, s *spyRenderer) backend.Backend { return fakeBackend{s} }, func(*Config) {})
	old.on(func() { old.comp.display.KeepHandoverJournal() })
	old.connect()
	compositor, err := cw.NewWlCompositor(old.client, 3)
	must(t, err, old.registry.Bind(old.globals[cw.WlCompositorInterface.Name], compositor))
	_, pool := old.pool(4 * 4 * 4)
	buffer, err := pool.CreateBuffer(&releases{}, 0, 4, 4, 16, cw.WlShmFormatXrgb8888)
	must(t, err)
	s, err := compositor.CreateSurface(struct{ cw.WlSurfaceHandler }{})
	must(t, err, s.Attach(buffer, 0, 0), s.Damage(0, 0, 4, 4), s.Commit())
	old.roundtrip()

	next := old.handOver()
	old.roundtrip()
	var version uint32
	var size image.Point
	next.on(func() {
		for _, o := range next.comp.display.Clients()[0].Objects() {
			res, ok := o.(*sw.WlSurface)
			if !ok {
				continue
			}
			shown, err := surface.From(res)
			must(t, err)
			version, size = res.Base().Version(), shown.Size()
		}
	})
	if version != 3 || size != image.Pt(4, 4) {
		t.Fatalf("the next compositor rebuilt a wl_surface of version %d and size %v, want version 3 and size 4x4", version, size)
	}
}

func TestAnUpgradeRebuildsASurfaceShowingABufferItsClientDestroyedOnceItWasReleased(t *testing.T) {
	dir := testenv.SocketDir(t)
	old := boot(t, func(l *loop.Loop, opts server.Options) (*server.Display, error) {
		opts.RuntimeDir = dir
		return server.New(l, opts)
	}, func(_ *loop.Loop, s *spyRenderer) backend.Backend { return fakeBackend{s} }, func(*Config) {})
	old.on(func() { old.comp.display.KeepHandoverJournal() })
	old.connect()
	compositor, err := cw.NewWlCompositor(old.client, 4)
	must(t, err, old.registry.Bind(old.globals[cw.WlCompositorInterface.Name], compositor))
	const side, stride = 4, 4 * 4
	mem, pool := old.pool(2 * side * stride)
	want := make([]byte, side*stride)
	for i := range side * side {
		copy(want[i*4:], []byte{byte(i * 15), byte(255 - i*15), byte(i * 7), 0xff})
	}
	copy(mem, want)
	released := &releases{}
	shown, err := pool.CreateBuffer(released, 0, side, side, stride, cw.WlShmFormatArgb8888)
	must(t, err)
	s, err := compositor.CreateSurface(struct{ cw.WlSurfaceHandler }{})
	must(t, err, s.Attach(shown, 0, 0), s.DamageBuffer(0, 0, side, side), s.Commit())
	waittest.Until(t, func() bool { old.roundtrip(); return released.n > 0 }, "the shown buffer released")
	must(t, shown.Destroy(), pool.Destroy())
	clear(mem)
	old.roundtrip()
	old.on(func() {
		if why := old.comp.display.Unkeepable(func(*server.Client) bool { return false }); len(why) != 0 {
			t.Errorf("a surface showing a released buffer its client destroyed refuses the upgrade: %+v", why)
		}
	})

	next := old.handOver()
	old.roundtrip()
	var got []byte
	var buffers int
	next.on(func() {
		for _, o := range next.comp.display.Clients()[0].Objects() {
			switch res := o.(type) {
			case *sw.WlSurface:
				rebuilt, err := surface.From(res)
				must(t, err)
				got, _, err = next.comp.ShownPixels(rebuilt)
				must(t, err)
			case *sw.WlBuffer:
				buffers++
			}
		}
	})
	if !slices.Equal(got, want) || buffers != 0 {
		t.Fatalf("the next compositor shows %v with %d wl_buffers, want the destroyed buffer's %v and no wl_buffer", got, buffers, want)
	}

	_, again := old.pool(side * stride)
	fresh, err := again.CreateBuffer(&releases{}, 0, side, side, stride, cw.WlShmFormatArgb8888)
	must(t, err, s.Attach(fresh, 0, 0), s.DamageBuffer(0, 0, side, side), s.Commit())
	old.roundtrip()
}

type iconSizesIgnored struct{}

func (iconSizesIgnored) IconSize(*cxti.XdgToplevelIconManagerV1, int32) error { return nil }
func (iconSizesIgnored) Done(*cxti.XdgToplevelIconManagerV1) error            { return nil }

func TestAnUpgradeRebuildsAnIconWhoseDestroyedBufferIDNowNamesAnotherBuffer(t *testing.T) {
	dir := testenv.SocketDir(t)
	old := boot(t, func(l *loop.Loop, opts server.Options) (*server.Display, error) {
		opts.RuntimeDir = dir
		return server.New(l, opts)
	}, func(_ *loop.Loop, s *spyRenderer) backend.Backend { return fakeBackend{s} }, func(*Config) {})
	old.on(func() { old.comp.display.KeepHandoverJournal() })
	old.connect()
	base, err := cxdg.NewXdgWmBase(old.client, 6, pongs{})
	must(t, err, old.registry.Bind(old.globals[cxdg.XdgWmBaseInterface.Name], base))
	icons, err := cxti.NewXdgToplevelIconManagerV1(old.client, 1, iconSizesIgnored{})
	must(t, err, old.registry.Bind(old.globals[cxti.XdgToplevelIconManagerV1Interface.Name], icons))
	s, err := old.wlComp.CreateSurface(struct{ cw.WlSurfaceHandler }{})
	must(t, err)
	seen := &configures{}
	xs, err := base.GetXdgSurface(acks{seen}, s)
	must(t, err)
	top, err := xs.GetToplevel(seen)
	must(t, err, s.Commit())
	const side, stride = 4, 4 * 4
	_, pool := old.pool(side * stride)
	square, err := pool.CreateBuffer(&releases{}, 0, side, side, stride, cw.WlShmFormatArgb8888)
	must(t, err)
	icon, err := icons.CreateIcon()
	must(t, err, icon.AddBuffer(square, 1), icons.SetIcon(top, icon), icon.Destroy(), square.Destroy())
	old.roundtrip()
	var named []wire.ObjectID
	for !slices.Contains(named, square.Base().ID()) {
		if len(named) == 4 {
			t.Fatalf("the client named its new buffers %v, never the destroyed icon buffer's %d", named, square.Base().ID())
		}
		wide, err := pool.CreateBuffer(&releases{}, 0, side, side/2, stride, cw.WlShmFormatArgb8888)
		must(t, err)
		named = append(named, wide.Base().ID())
	}
	old.roundtrip()

	next := old.handOver()
	old.roundtrip()
	var toplevels int
	next.on(func() {
		for _, o := range next.comp.display.Clients()[0].Objects() {
			if o.Base().Interface().Name == cxdg.XdgToplevelInterface.Name {
				toplevels++
			}
		}
	})
	if toplevels != 1 {
		t.Fatalf("the next compositor rebuilt %d xdg_toplevels, want the one with the icon", toplevels)
	}
}

func TestAnUpgradeKeepsAnIconsImageFromABufferItsClientDestroyed(t *testing.T) {
	dir := testenv.SocketDir(t)
	old := boot(t, func(l *loop.Loop, opts server.Options) (*server.Display, error) {
		opts.RuntimeDir = dir
		return server.New(l, opts)
	}, func(_ *loop.Loop, s *spyRenderer) backend.Backend { return fakeBackend{s} }, func(*Config) {})
	old.on(func() { old.comp.display.KeepHandoverJournal() })
	old.connect()
	base, err := cxdg.NewXdgWmBase(old.client, 6, pongs{})
	must(t, err, old.registry.Bind(old.globals[cxdg.XdgWmBaseInterface.Name], base))
	icons, err := cxti.NewXdgToplevelIconManagerV1(old.client, 1, iconSizesIgnored{})
	must(t, err, old.registry.Bind(old.globals[cxti.XdgToplevelIconManagerV1Interface.Name], icons))
	s, err := old.wlComp.CreateSurface(struct{ cw.WlSurfaceHandler }{})
	must(t, err)
	seen := &configures{}
	xs, err := base.GetXdgSurface(acks{seen}, s)
	must(t, err)
	top, err := xs.GetToplevel(seen)
	must(t, err, s.Commit())
	const side, stride = 4, 4 * 4
	mem, pool := old.pool(side * stride)
	for i := range side * side {
		copy(mem[i*4:], []byte{byte(i * 15), byte(255 - i*15), byte(i * 7), 0xff})
	}
	square, err := pool.CreateBuffer(&releases{}, 0, side, side, stride, cw.WlShmFormatArgb8888)
	must(t, err)
	icon, err := icons.CreateIcon()
	must(t, err, icon.AddBuffer(square, 1), icons.SetIcon(top, icon), s.Commit(), icon.Destroy(), square.Destroy(), pool.Destroy())
	old.roundtrip()
	clear(mem)
	var before, after []byte
	var oldCount, oldHas, oldOK, newCount, newHas, newOK int
	old.on(func() {
		ts := old.comp.shell.Toplevels()
		oldCount = len(ts)
		if oldCount == 1 && ts[0].Icon() != nil {
			oldHas = 1
			if img, ok := ts[0].Icon().Best(side); ok {
				oldOK = 1
				before = slices.Clone(img.Image.Pix)
			}
		}
	})
	if oldCount != 1 || oldHas == 0 || oldOK == 0 {
		t.Fatalf("the old compositor has %d toplevels and %d icons with %d images, want one with an icon image", oldCount, oldHas, oldOK)
	}

	next := old.handOver()
	old.roundtrip()
	next.on(func() {
		ts := next.comp.shell.Toplevels()
		newCount = len(ts)
		if newCount == 1 && ts[0].Icon() != nil {
			newHas = 1
			if img, ok := ts[0].Icon().Best(side); ok {
				newOK = 1
				after = slices.Clone(img.Image.Pix)
			}
		}
	})
	if newCount != 1 || newHas == 0 || newOK == 0 {
		t.Fatalf("the next compositor has %d toplevels and %d icons with %d images, want one with an icon image", newCount, newHas, newOK)
	}
	if !slices.Equal(after, before) {
		t.Fatalf("the next compositor kept icon pixels %v, want %v", after, before)
	}
}
