package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/ipc"
	csb "github.com/stubbedev/lys/wm/internal/protocol/client/systembell"
	cwlr "github.com/stubbedev/lys/wm/internal/protocol/client/wlrlayershell"
	"github.com/stubbedev/lys/wm/internal/testclient"
	"github.com/stubbedev/lys/wm/internal/wm"
)

type classedDevice struct {
	name  string
	class backend.DeviceClass
}

func (d classedDevice) Name() string                       { return d.name }
func (classedDevice) Capabilities() backend.Capability     { return backend.Pointer }
func (d classedDevice) Class() (backend.DeviceClass, bool) { return d.class, true }

type streamed struct {
	Event     string               `json:"event"`
	Window    *wm.WindowID         `json:"window"`
	Change    string               `json:"change"`
	Namespace string               `json:"namespace"`
	Floating  bool                 `json:"floating"`
	Group     *wmipc.Group         `json:"group"`
	Action    string               `json:"action"`
	Opened    *wmipc.WindowDetails `json:"-"`
	Raw       string               `json:"-"`
}

func parseStreamed(t *testing.T, line string) streamed {
	t.Helper()
	var e streamed
	var opened struct {
		Window json.RawMessage `json:"window"`
	}
	if err := json.Unmarshal([]byte(line), &opened); err != nil {
		t.Fatalf("event %s: %v", line, err)
	}
	if strings.HasPrefix(line, `{"event":"open"`) {
		var w wmipc.WindowDetails
		if err := json.Unmarshal(opened.Window, &w); err != nil {
			t.Fatalf("open event %s: %v", line, err)
		}
		e.Event, e.Opened, e.Raw = "open", &w, line
		return e
	}
	if err := json.Unmarshal([]byte(line), &e); err != nil {
		t.Fatalf("event %s: %v", line, err)
	}
	e.Raw = line
	return e
}

func awaitStreamed(t *testing.T, lines <-chan string, what string, match func(streamed) bool) streamed {
	t.Helper()
	var seen []string
	defer func() {
		if t.Failed() {
			t.Logf("the event stream carried, before %s:\n%s", what, strings.Join(seen, "\n"))
		}
	}()
	for {
		line := nextEvent(t, lines, what)
		seen = append(seen, line)
		if e := parseStreamed(t, line); match(e) {
			return e
		}
	}
}

func windowIDTitled(t *testing.T, h *Harness, title string) wm.WindowID {
	t.Helper()
	for _, w := range query(h, (*wmclient.Client).WindowDetails) {
		if w.Title == title {
			return w.ID
		}
	}
	t.Fatalf("no window titled %s", title)
	return 0
}

func TestModeGroupLayerAndBellEventsAndTheLayerAndDeviceQueries(t *testing.T) {
	t.Parallel()
	h := Start(t, desktop)
	lines := h.watch()
	c := testclient.Connect(t, h.Socket())
	a := c.Window("a", quadrants)
	a.AwaitMapped("a to map")
	b := c.Window("b", quadrants)
	b.AwaitMapped("b to map")
	ida, idb := windowIDTitled(t, h, "a"), windowIDTitled(t, h, "b")

	h.dispatch("togglefloating")
	awaitStreamed(t, lines, "b's floating mode", func(e streamed) bool {
		return e.Event == "mode" && *e.Window == idb && e.Floating
	})
	if w := query(h, (*wmclient.Client).ActiveWindowDetails); w.Group != nil {
		t.Fatalf("the floating window reports group %+v", *w.Group)
	}
	h.dispatch("togglefloating")
	awaitStreamed(t, lines, "b tiled again", func(e streamed) bool {
		return e.Event == "mode" && *e.Window == idb && !e.Floating
	})
	h.dispatch("makegroup tab")
	tabs := awaitStreamed(t, lines, "b entering a tab group", func(e streamed) bool {
		return e.Event == "group" && *e.Window == idb && e.Group != nil && e.Group.Layout == "tab"
	})
	for _, w := range query(h, (*wmclient.Client).WindowDetails) {
		if w.ID == idb && (w.Group == nil || *w.Group != *tabs.Group) {
			t.Fatalf("b reports group %+v, its event %+v", w.Group, *tabs.Group)
		}
		if w.ID == ida && (w.Group == nil || w.Group.ID == tabs.Group.ID || w.Group.Layout != "h") {
			t.Fatalf("a reports group %+v beside b's tab group %+v", w.Group, *tabs.Group)
		}
	}

	bar := c.Layer(testclient.LayerSpec{Layer: cwlr.ZwlrLayerShellV1LayerTop, Anchor: cwlr.ZwlrLayerSurfaceV1AnchorTop | cwlr.ZwlrLayerSurfaceV1AnchorLeft | cwlr.ZwlrLayerSurfaceV1AnchorRight, Size: image.Pt(0, 30), Namespace: "bar", Interactivity: cwlr.ZwlrLayerSurfaceV1KeyboardInteractivityOnDemand}, testclient.Fill(0, 0, 0xff))
	bar.AwaitMapped("the bar to map")
	opened := awaitStreamed(t, lines, "the bar opening", func(e streamed) bool { return e.Event == "layer" && e.Change == "open" })
	if opened.Namespace != "bar" || !strings.Contains(opened.Raw, `"output":"HEADLESS-1","layer":"top"`) {
		t.Fatalf("layer event %s", opened.Raw)
	}
	layers := query(h, (*wmclient.Client).Layers)
	if len(layers) != 1 || layers[0].Namespace != "bar" || layers[0].Rect != (wmipc.Rect{Width: desktop.Size.X, Height: 30}) || layers[0].Keyboard != wmipc.KeyboardOnDemand {
		t.Fatalf("layers %+v", layers)
	}
	if err := errors.Join(bar.Destroy(), c.Display.Roundtrip()); err != nil {
		t.Fatal(err)
	}
	awaitStreamed(t, lines, "the bar closing", func(e streamed) bool { return e.Event == "layer" && e.Change == "close" && e.Namespace == "bar" })

	devices := query(h, (*wmclient.Client).DeviceDetails)
	keyboard := slices.IndexFunc(devices, func(d wmipc.DeviceDetails) bool { return slices.Contains(d.Capabilities, wmipc.CapKeyboard) })
	pointer := slices.IndexFunc(devices, func(d wmipc.DeviceDetails) bool { return slices.Contains(d.Capabilities, wmipc.CapPointer) })
	if keyboard < 0 || pointer < 0 || devices[keyboard].Layout == nil || devices[keyboard].Name == "" {
		t.Fatalf("devices %+v", devices)
	}
	if devices[keyboard].Class != wmipc.ClassNone || devices[pointer].Class != wmipc.ClassNone {
		t.Fatalf("the headless keyboard and pointer, which no input section configures, are classed: %+v", devices)
	}
	classed := []classedDevice{{"Synaptics TM3276", backend.ClassTouchpad}, {"TPPS/2 IBM TrackPoint", backend.ClassTrackpoint}, {"Logitech G305", backend.ClassPointer}}
	h.Do(func(_ *headless.Backend, comp *compositor.Compositor) error {
		var errs []error
		for _, d := range classed {
			errs = append(errs, comp.DeviceAdded(d))
		}
		return errors.Join(errs...)
	})
	devices = query(h, (*wmclient.Client).DeviceDetails)
	for want, name := range map[wmipc.DeviceClass]string{wmipc.ClassTouchpad: classed[0].name, wmipc.ClassTrackpoint: classed[1].name, wmipc.ClassPointer: classed[2].name} {
		at := slices.IndexFunc(devices, func(d wmipc.DeviceDetails) bool { return d.Name == name })
		if at < 0 || devices[at].Class != want || !slices.Contains(devices[at].Capabilities, wmipc.CapPointer) {
			t.Fatalf("%s is not a %s pointer: %+v", name, want, devices)
		}
	}

	bell, err := csb.NewXdgSystemBellV1(c.Display, 1)
	if err != nil {
		t.Fatal(err)
	}
	c.Bind(bell)
	if err := errors.Join(bell.Ring(a.Surface), c.Display.Roundtrip()); err != nil {
		t.Fatal(err)
	}
	awaitStreamed(t, lines, "a's bell", func(e streamed) bool { return e.Event == "bell" && e.Window != nil && *e.Window == ida })
}

func TestAWatchWithASnapshotMissesNoWindowMappedMeanwhile(t *testing.T) {
	t.Parallel()
	h := Start(t, desktop)
	c := testclient.Connect(t, h.Socket())
	const rounds, perRound = 3, 4
	var streams []<-chan string
	for r := range rounds {
		subscribed := make(chan (<-chan string), 1)
		go func() {
			stream, err := h.lysWM().WatchSnapshot(context.Background())
			if err != nil {
				t.Error(err)
				subscribed <- nil
				return
			}
			subscribed <- h.linesOf(stream)
		}()
		for i := range perRound {
			w := c.Window(fmt.Sprintf("w%d-%d", r, i), quadrants)
			w.AwaitMapped("a window to map")
		}
		lines := <-subscribed
		if lines == nil {
			t.FailNow()
		}
		streams = append(streams, lines)
	}
	for _, w := range query(h, (*wmclient.Client).WindowDetails) {
		for i, lines := range streams {
			awaitStreamed(t, lines, fmt.Sprintf("window %s opening on stream %d", w.Title, i), func(e streamed) bool {
				return e.Event == "open" && e.Opened.ID == w.ID
			})
		}
	}
}

func TestABatchOfDispatchesLandsAsOneBurst(t *testing.T) {
	t.Parallel()
	h := Start(t, desktop)
	c := testclient.Connect(t, h.Socket())
	for _, name := range []string{"a", "b", "c"} {
		w := c.Window(name, quadrants)
		w.AwaitMapped(name + " to map")
	}
	lines := h.watch()
	batch := []string{"move left", "move left", "focus right"}
	if err := h.lysWM().Dispatch(t.Context(), batch...); err != nil {
		t.Fatal(err)
	}
	if err := h.lysWM().Dispatch(t.Context(), "submap done"); err != nil {
		t.Fatal(err)
	}
	var got []streamed
	awaitStreamed(t, lines, "the end of the burst", func(e streamed) bool {
		got = append(got, e)
		return e.Event == "submap"
	})
	first := slices.IndexFunc(got, func(e streamed) bool { return e.Event == "dispatch" })
	if first < 0 || len(got) < first+3 {
		t.Fatalf("events %v", raws(got))
	}
	for i, a := range batch {
		if e := got[first+i]; e.Event != "dispatch" || e.Action != a {
			t.Fatalf("the batch's dispatches are not one burst: %v", raws(got))
		}
	}
	rects := map[wm.WindowID]int{}
	for _, e := range got {
		if e.Event == "rect" {
			rects[*e.Window]++
		}
	}
	if len(rects) == 0 {
		t.Fatalf("the batch moved no window: %v", raws(got))
	}
	for id, n := range rects {
		if n != 1 {
			t.Fatalf("window %d sent %d rect events for one batch: %v", id, n, raws(got))
		}
	}
}

func raws(events []streamed) string {
	out := make([]string, len(events))
	for i, e := range events {
		out[i] = e.Raw
	}
	return strings.Join(out, "\n")
}

func TestPickWindowAnswersTheClickedWindowAndEscapeCancels(t *testing.T) {
	t.Parallel()
	h := Start(t, desktop)
	c := testclient.Connect(t, h.Socket())
	left := c.Window("left", quadrants)
	left.AwaitMapped("left to map")
	right := c.Window("right", quadrants)
	right.AwaitMapped("right to map")
	idLeft := windowIDTitled(t, h, "left")
	pick := func() <-chan string {
		answer := make(chan string, 1)
		go func() {
			got, err := h.lysWM().PickWindow(t.Context())
			if err != nil {
				answer <- "error: " + err.Error()
				return
			}
			answer <- fmt.Sprint(got)
		}()
		h.Eventually("the crosshair", func(_ *headless.Backend, comp *compositor.Compositor) bool { return comp.CursorShape() == "crosshair" })
		return answer
	}
	answer := pick()
	h.click(0, 100, 400, btnLeft)
	if got := <-answer; got != fmt.Sprint(idLeft) {
		t.Fatalf("picking the left window answered %s, want %d", got, idLeft)
	}
	h.Eventually("the default cursor back", func(_ *headless.Backend, comp *compositor.Compositor) bool { return comp.CursorShape() != "crosshair" })

	answer = pick()
	h.tap(keyEsc)
	if got := <-answer; !strings.Contains(got, compositor.ErrPickCancelled.Error()) {
		t.Fatalf("escape answered %s", got)
	}
	h.Eventually("the default cursor back", func(_ *headless.Backend, comp *compositor.Compositor) bool { return comp.CursorShape() != "crosshair" })
}

func (h *Harness) stateChanges() int {
	h.t.Helper()
	n := 0
	h.Do(func(*headless.Backend, *compositor.Compositor) error {
		n = h.announced
		return nil
	})
	return n
}

func TestOnlyALayerCommitThatChangesTheLayerAnnouncesAStateChange(t *testing.T) {
	t.Parallel()
	h := Start(t, desktop)
	lines := h.watch()
	c := testclient.Connect(t, h.Socket())
	bar := c.Layer(testclient.LayerSpec{Layer: cwlr.ZwlrLayerShellV1LayerTop, Anchor: cwlr.ZwlrLayerSurfaceV1AnchorTop | cwlr.ZwlrLayerSurfaceV1AnchorLeft, Size: image.Pt(200, 30), Namespace: "bar"}, testclient.Fill(0, 0, 0xff))
	bar.AwaitMapped("the bar to map")
	opened := func(e streamed) bool { return e.Event == "layer" && e.Change == "open" && e.Namespace == "bar" }
	awaitStreamed(t, lines, "the bar opening", opened)

	const frames = 120
	before, drawn := h.stateChanges(), bar.Frames
	c.DispatchUntil("the bar to draw its frames", func() bool { return bar.Frames >= drawn+frames })
	c.Sync()
	if n := h.stateChanges() - before; n != 0 {
		t.Fatalf("%d frames of a bar announced %d state changes, want none", frames, n)
	}

	at := func(l wmipc.Layer) bool { return l.Rect == wmipc.Rect{Width: 200, Height: 30} }
	for _, step := range []struct {
		what   string
		change func() error
		want   func(wmipc.Layer) bool
	}{
		{"its margin", func() error { return bar.Layer.SetMargin(5, 0, 0, 7) }, func(l wmipc.Layer) bool { return l.Rect == wmipc.Rect{X: 7, Y: 5, Width: 200, Height: 30} }},
		{"its margin back", func() error { return bar.Layer.SetMargin(0, 0, 0, 0) }, at},
		{"its size", func() error { return bar.Layer.SetSize(300, 40) }, func(l wmipc.Layer) bool { return l.Rect.Width == 300 && l.Rect.Height == 40 }},
		{"its layer", func() error { return bar.Layer.SetLayer(cwlr.ZwlrLayerShellV1LayerOverlay) }, func(l wmipc.Layer) bool { return l.Layer == wmipc.LayerOverlay }},
		{"its keyboard interactivity", func() error {
			return bar.Layer.SetKeyboardInteractivity(cwlr.ZwlrLayerSurfaceV1KeyboardInteractivityOnDemand)
		}, func(l wmipc.Layer) bool { return l.Keyboard == wmipc.KeyboardOnDemand }},
	} {
		before := h.stateChanges()
		if err := errors.Join(step.change(), bar.Surface.Commit()); err != nil {
			t.Fatal(err)
		}
		c.Sync()
		if h.stateChanges() == before {
			t.Errorf("a commit that changes %s announced no state change", step.what)
		}
		c.DispatchUntil(step.what+" to show in the layers query", func() bool {
			layers := query(h, (*wmclient.Client).Layers)
			return len(layers) == 1 && step.want(layers[0])
		})
	}

	bar.Stop()
	settled := bar.Frames
	c.DispatchUntil("the bar's last frame", func() bool { return bar.Frames > settled })
	for range 2 {
		if err := errors.Join(bar.Surface.Attach(nil, 0, 0), bar.Surface.Commit()); err != nil {
			t.Fatal(err)
		}
		c.Sync()
		awaitStreamed(t, lines, "the bar closing", func(e streamed) bool { return e.Event == "layer" && e.Change == "close" && e.Namespace == "bar" })
		if err := bar.Surface.Commit(); err != nil {
			t.Fatal(err)
		}
		shown := bar.Frames
		c.DispatchUntil("the bar to map again, as it was", func() bool { return bar.Frames > shown })
		awaitStreamed(t, lines, "the bar opening again", opened)
	}
}

func TestReadingWhatWatchersSeeAllocatesNothingHoweverManyWindows(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	h := Start(t, desktop)
	c := testclient.Connect(t, h.Socket())
	bar := c.Layer(topBar(cwlr.ZwlrLayerSurfaceV1KeyboardInteractivityNone), testclient.Fill(0, 0, 0xff))
	bar.AwaitMapped("the bar to map")
	bar.Stop()
	for n := 1; n <= 20; n++ {
		w := c.Window(fmt.Sprintf("window %d", n), quadrants)
		w.Stop()
		w.AwaitMapped("the window to map")
		if n%5 == 0 {
			h.dispatch("togglefloating")
		}
		if n != 1 && n != 20 {
			continue
		}
		h.Do(func(_ *headless.Backend, comp *compositor.Compositor) error {
			watched := ipc.NewFollower(comp)
			watched.CatchUp()
			read := func() {
				if events := watched.AppendChanges(nil); len(events) != 0 {
					t.Errorf("reading an unchanged compositor again gave %#v", events)
				}
			}
			got := testbuild.AllocatedAfter(func() {
				read()
				read()
			}, read)
			if got.Mallocs != 0 {
				t.Errorf("reading the state of %d windows allocated %d objects and %d bytes, want none", n, got.Mallocs, got.Bytes)
			}
			return nil
		})
	}
}
