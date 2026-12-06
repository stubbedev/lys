package scale

import (
	"errors"
	"image"
	"net"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/wlr"
)

// fakeSurface records the wl_surface scale requests.
type fakeSurface struct {
	scale     int32
	scales    int
	transform int32
	err       error
}

func (f *fakeSurface) SetBufferScale(s int32) error {
	f.scale = s
	f.scales++
	return f.err
}

func (f *fakeSurface) SetBufferTransform(t int32) error {
	f.transform = t
	return f.err
}

// fakeViewport records the wp_viewport destination requests.
type fakeViewport struct {
	destW, destH int32
	dests        int
	sources      [][4]float32
	destroyed    int
	err          error
}

func (f *fakeViewport) SetSource(x, y, w, h float32) error {
	f.sources = append(f.sources, [4]float32{x, y, w, h})
	return f.err
}

func (f *fakeViewport) SetDestination(w, h int32) error {
	f.destW, f.destH = w, h
	f.dests++
	return f.err
}

func (f *fakeViewport) Destroy() error {
	f.destroyed++
	return f.err
}

func TestDeviceSizeRoundsToNearest(t *testing.T) {
	tests := []struct {
		name    string
		v       int
		frac120 uint32
		want    int
	}{
		{"1x keeps the size", 100, 120, 100},
		{"2x doubles", 100, 240, 200},
		{"1.25 rounds a quarter down", 33, 150, 41},
		{"1.25 rounds three quarters up", 35, 150, 44},
		{"1.25 exact", 40, 150, 50},
		{"1.5 rounds a half away from zero", 101, 180, 152},
		{"1.5 exact", 100, 180, 150},
		{"1.75 rounds a quarter down", 3, 210, 5},
		{"zero scale is 1x", 100, 0, 100},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := DeviceSize(tc.v, tc.frac120); got != tc.want {
				t.Errorf("DeviceSize(%d, %d) = %d, want %d", tc.v, tc.frac120, got, tc.want)
			}
		})
	}
}

func TestIntegerScaleRoundsUp(t *testing.T) {
	if got := IntegerScale(120); got != 1 {
		t.Errorf("IntegerScale(120) = %d, want 1", got)
	}
	if got := IntegerScale(150); got != 2 {
		t.Errorf("IntegerScale(150) = %d, want 2 (1.25 needs a 2x integer fallback)", got)
	}
	if got := IntegerScale(0); got != 1 {
		t.Errorf("IntegerScale(0) = %d, want 1", got)
	}
}

func TestApplyIntegerFallback(t *testing.T) {
	// No viewport: the controller publishes the rounded-up integer
	// buffer scale on wl_surface, exactly the pre-fractional behavior.
	surf := &fakeSurface{}
	c := &Controller{surf: surf}

	if c.Fractional() {
		t.Error("a controller without protocol objects must report integer mode")
	}
	if err := c.Apply(150, 100, 50); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if surf.scale != 2 {
		t.Errorf("set_buffer_scale = %d, want 2", surf.scale)
	}
	// A surface without a size yet must not touch the wire: the first
	// configure has not arrived.
	surf.scale = 0
	if err := c.Apply(150, 0, 0); err != nil {
		t.Fatalf("apply before configure: %v", err)
	}
	if surf.scale != 0 {
		t.Errorf("set_buffer_scale = %d before configure, want untouched", surf.scale)
	}
}

func TestApplyFractionalSetsDestination(t *testing.T) {
	// With a viewport the destination is the logical size and the
	// buffer scale stays 1, per the fractional-scale protocol.
	surf := &fakeSurface{}
	vp := &fakeViewport{}
	c := &Controller{surf: surf, viewport: vp}

	if !c.Fractional() {
		t.Error("a controller with a viewport must report fractional mode")
	}
	if err := c.Apply(150, 100, 50); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if vp.destW != 100 || vp.destH != 50 {
		t.Errorf("destination = %dx%d, want 100x50 (logical)", vp.destW, vp.destH)
	}
	if surf.scale != 0 {
		t.Errorf("set_buffer_scale = %d, want untouched (must stay 1 in fractional mode)", surf.scale)
	}
}

// Apply sends the scale state once: frames at one size send one
// destination, and a size change sends the new one; without a viewport
// the buffer scale goes out when the integer scale changes, not when
// the size does.
func TestApplySendsOnlyAChange(t *testing.T) {
	vp := &fakeViewport{}
	c := &Controller{surf: &fakeSurface{}, viewport: vp}
	for range 5 {
		if err := c.Apply(150, 100, 50); err != nil {
			t.Fatal(err)
		}
	}
	if vp.dests != 1 {
		t.Errorf("5 frames at 100x50 sent %d destinations, want 1", vp.dests)
	}
	if err := c.Apply(150, 120, 50); err != nil {
		t.Fatal(err)
	}
	if vp.dests != 2 || vp.destW != 120 {
		t.Errorf("a resize to 120x50 left %d destinations, the last %dx%d, want a second at 120x50", vp.dests, vp.destW, vp.destH)
	}

	surf := &fakeSurface{}
	c = &Controller{surf: surf}
	for _, size := range [][2]int{{100, 50}, {120, 50}} {
		if err := c.Apply(150, size[0], size[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Apply(240, 120, 50); err != nil {
		t.Fatal(err)
	}
	if surf.scales != 1 {
		t.Errorf("scales 150, 150, 240 at two sizes sent %d buffer scales, want 1 (both round up to 2)", surf.scales)
	}
	if err := c.Apply(360, 120, 50); err != nil {
		t.Fatal(err)
	}
	if surf.scales != 2 || surf.scale != 3 {
		t.Errorf("scale 360 left %d buffer scales, the last %d, want a second at 3", surf.scales, surf.scale)
	}
}

// A send that failed is not taken for sent: the next Apply tries again.
func TestApplyRetriesAFailedSend(t *testing.T) {
	vp := &fakeViewport{err: errors.New("boom")}
	c := &Controller{surf: &fakeSurface{}, viewport: vp}
	_ = c.Apply(150, 100, 50)
	vp.err = nil
	if err := c.Apply(150, 100, 50); err != nil || vp.dests != 2 {
		t.Errorf("the apply after a failed one sent %d destinations with %v, want it sent again", vp.dests, err)
	}
}

func TestApplyPropagatesWireErrors(t *testing.T) {
	boom := errors.New("boom")
	surf := &fakeSurface{err: boom}
	c := &Controller{surf: surf}
	if err := c.Apply(240, 10, 10); !errors.Is(err, boom) {
		t.Errorf("apply error = %v, want the wire error", err)
	}
	vp := &fakeViewport{err: boom}
	c2 := &Controller{surf: &fakeSurface{}, viewport: vp}
	if err := c2.Apply(240, 10, 10); !errors.Is(err, boom) {
		t.Errorf("apply error = %v, want the wire error", err)
	}
}

func TestSetTransform(t *testing.T) {
	surf := &fakeSurface{}
	c := &Controller{surf: surf}
	if err := c.SetTransform(3); err != nil {
		t.Fatalf("set transform: %v", err)
	}
	if surf.transform != 3 {
		t.Errorf("set_buffer_transform = %d, want 3", surf.transform)
	}
}

func TestPreferredScaleHandler(t *testing.T) {
	var got []uint32
	c := &Controller{onPreferred: func(f uint32) { got = append(got, f) }}

	c.HandleWpScaleV1PreferredScale(wlr.WpScaleV1PreferredScaleEvent{Scale: 150})
	c.HandleWpScaleV1PreferredScale(wlr.WpScaleV1PreferredScaleEvent{Scale: 0})
	if len(got) != 1 || got[0] != 150 {
		t.Errorf("preferred scales = %v, want [150] (zero events dropped)", got)
	}

	// A nil handler must not panic (popups bind without one).
	var none Controller
	none.HandleWpScaleV1PreferredScale(wlr.WpScaleV1PreferredScaleEvent{Scale: 240})
}

func TestDestroyReleasesTheViewportOnce(t *testing.T) {
	vp := &fakeViewport{}
	c := &Controller{surf: &fakeSurface{}, viewport: vp}
	if err := c.Destroy(); err != nil {
		t.Fatal(err)
	}
	if err := c.Destroy(); err != nil {
		t.Fatal(err)
	}
	if vp.destroyed != 1 {
		t.Errorf("viewport destroyed %d times, want once", vp.destroyed)
	}
	if c.Fractional() {
		t.Error("a destroyed controller still reports fractional scaling")
	}
	if err := c.Apply(150, 10, 10); err != nil {
		t.Errorf("Apply on a destroyed controller = %v, want an inert no-op", err)
	}
	var none *Controller
	if err := none.Destroy(); err != nil {
		t.Errorf("nil controller Destroy = %v", err)
	}
}

func TestDestroyReportsTheWireError(t *testing.T) {
	broken := errors.New("connection gone")
	c := &Controller{surf: &fakeSurface{}, viewport: &fakeViewport{err: broken}}
	if err := c.Destroy(); !errors.Is(err, broken) {
		t.Errorf("Destroy = %v, want %v", err, broken)
	}
}

func TestCropShowsTheBuffersCornerOnlyWhenItChanges(t *testing.T) {
	vp := &fakeViewport{}
	c := &Controller{surf: &fakeSurface{}, viewport: vp}
	for _, crop := range [][2]int{{0, 0}, {300, 200}, {300, 200}, {310, 200}, {0, 0}, {0, 0}} {
		if err := c.Crop(crop[0], crop[1]); err != nil {
			t.Fatal(err)
		}
	}
	want := [][4]float32{{0, 0, 300, 200}, {0, 0, 310, 200}, {-1, -1, -1, -1}}
	if len(vp.sources) != len(want) {
		t.Fatalf("set_source %v, want %v", vp.sources, want)
	}
	for i := range want {
		if vp.sources[i] != want[i] {
			t.Errorf("set_source %d = %v, want %v", i, vp.sources[i], want[i])
		}
	}
	if err := (&Controller{surf: &fakeSurface{}}).Crop(10, 10); err == nil {
		t.Error("a surface without a viewport cropped")
	}
}

// An Applier without a viewport sends the integer buffer scale once per
// scale, whatever the size; with one, the destination once per size.
func TestAnApplierSendsOnlyChanges(t *testing.T) {
	surf := &fakeSurface{}
	a := &Applier{surf: surf}
	for _, s := range []struct {
		frac120 uint32
		w, h    int
	}{{120, 10, 10}, {120, 20, 20}, {110, 20, 20}, {240, 20, 20}, {240, 30, 20}} {
		if err := a.Apply(s.frac120, s.w, s.h); err != nil {
			t.Fatal(err)
		}
	}
	if surf.scales != 2 || surf.scale != 2 {
		t.Errorf("without a viewport: %d buffer scales sent, the last %d; want 2, the last 2", surf.scales, surf.scale)
	}
	vp := &fakeViewport{}
	a = &Applier{surf: &fakeSurface{}, viewport: vp}
	for _, s := range []struct {
		frac120 uint32
		w, h    int
	}{{150, 10, 10}, {180, 10, 10}, {180, 20, 10}, {180, 20, 10}} {
		if err := a.Apply(s.frac120, s.w, s.h); err != nil {
			t.Fatal(err)
		}
	}
	if vp.dests != 2 || vp.destW != 20 || vp.destH != 10 {
		t.Errorf("with a viewport: %d destinations sent, the last %dx%d; want 2, the last 20x10", vp.dests, vp.destW, vp.destH)
	}
}

// Over without a viewport scales by the integer buffer scale.
func TestOverWithoutAViewportIsInteger(t *testing.T) {
	a, err := Over(&wl.Surface{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if a.viewport != nil {
		t.Errorf("Over without a viewport holds %v", a.viewport)
	}
}

// Neither constructor takes a nil surface: one would pass Apply's check
// for a surface as a non-nil interface and send on nothing.
func TestANilSurfaceIsRefused(t *testing.T) {
	if c, err := New(nil, nil, nil); !errors.Is(err, errNoSurface) || c != nil {
		t.Errorf("New(nil surface) = %v, %v, want %v", c, err, errNoSurface)
	}
	if a, err := Over(nil, nil); !errors.Is(err, errNoSurface) || a != nil {
		t.Errorf("Over(nil surface) = %v, %v, want %v", a, err, errNoSurface)
	}
	c, err := New(nil, &wl.Surface{}, nil)
	if err != nil || c.surf == nil {
		t.Errorf("New(surface) = %v, %v, want a controller over it", c, err)
	}
}

// Show sends the part of the buffers the viewport shows once per
// change, an empty part as the whole buffer, and refuses a surface
// without a viewport.
func TestShowSendsTheSourceOnlyWhenItChanges(t *testing.T) {
	vp := &fakeViewport{}
	a := &Applier{surf: &fakeSurface{}, viewport: vp}
	for _, src := range []image.Rectangle{
		image.Rect(4, 2, 36, 18), image.Rect(4, 2, 36, 18), image.Rect(0, 0, 32, 16),
		image.Rect(5, 5, 5, 9),
		{},
		image.Rect(0, 0, 32, 16),
	} {
		if err := a.Show(src); err != nil {
			t.Fatal(err)
		}
	}
	want := [][4]float32{{4, 2, 32, 16}, {0, 0, 32, 16}, {-1, -1, -1, -1}, {0, 0, 32, 16}}
	if len(vp.sources) != len(want) {
		t.Fatalf("set_source %v, want %v", vp.sources, want)
	}
	for i := range want {
		if vp.sources[i] != want[i] {
			t.Errorf("set_source %d = %v, want %v", i, vp.sources[i], want[i])
		}
	}
	if err := (&Applier{surf: &fakeSurface{}}).Show(image.Rect(0, 0, 8, 8)); err == nil {
		t.Error("a surface without a viewport showed part of its buffers")
	}
}

// closedGlobals binds wp_viewporter and wp_fractional_scale_manager_v1
// on a connection that is closed already, so creating an object of
// either fails.
func closedGlobals(t *testing.T) (*wlr.WpViewporter, *wlr.WpScaleManagerV1) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "wayland")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	display, err := wl.Connect(path)
	if err != nil {
		t.Fatal(err)
	}
	peer, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = peer.Close() })
	ctx := display.Context()
	vp, mgr := wlr.NewWpViewporter(ctx), wlr.NewWpScaleManagerV1(ctx)
	if err := ctx.Close(); err != nil {
		t.Fatal(err)
	}
	return vp, mgr
}

// A compositor offering the fractional-scale protocols whose objects
// cannot be made fails the controller, where one without them scales by
// the integer buffer scale.
func TestAFailedProtocolObjectFailsTheController(t *testing.T) {
	vp, mgr := closedGlobals(t)
	if c, err := wire(&wl.Surface{}, vp, nil, nil); err == nil || c != nil {
		t.Errorf("wire with a failing viewport = %v, %v, want an error", c, err)
	}
	if c, err := wire(&wl.Surface{}, nil, mgr, nil); err == nil || c != nil {
		t.Errorf("wire with a failing fractional scale = %v, %v, want an error", c, err)
	}
	c, err := wire(&wl.Surface{}, nil, nil, nil)
	if err != nil || c.Fractional() {
		t.Errorf("wire without the protocols = %v, %v, want an integer controller", c, err)
	}
}
