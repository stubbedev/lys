package colorpicker

import (
	"image"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/colorformat"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/shell/shell/loupe"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

func TestParseHex(t *testing.T) {
	if c, ok := parseHex("#FF8000"); !ok || c != (colorformat.RGB{R: 255, G: 128, B: 0}) {
		t.Errorf("#FF8000 = %v %v", c, ok)
	}
	if c, ok := parseHex("  #000000 "); !ok || c != (colorformat.RGB{}) {
		t.Errorf("padded = %v %v", c, ok)
	}
	for _, bad := range []string{"FF8000", "#FFF", "#GGGGGG", "", "#FF80001", "#FF800080"} {
		if _, ok := parseHex(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestPushHistory(t *testing.T) {
	var h []colorformat.RGB
	for i := range 10 {
		h = pushHistory(h, colorformat.RGB{R: uint8(i)})
	}
	if len(h) != historyMax || h[0].R != 9 || h[historyMax-1].R != 2 {
		t.Fatalf("history = %v", h)
	}
	h = pushHistory(h, colorformat.RGB{R: 5})
	if h[0].R != 5 || len(h) != historyMax {
		t.Fatalf("re-pick = %v", h)
	}
	for _, c := range h[1:] {
		if c.R == 5 {
			t.Fatal("the re-picked color kept its old slot")
		}
	}
}

func requireHistory(t *testing.T, path string) []colorformat.RGB {
	t.Helper()
	h, err := loadHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestHistoryPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), identity.Name, "color-history")
	if err := saveHistory(path, []colorformat.RGB{{R: 1, G: 2, B: 3}, {R: 255, G: 255, B: 255}}); err != nil {
		t.Fatal(err)
	}
	if got := requireHistory(t, path); len(got) != 2 || got[0] != (colorformat.RGB{R: 1, G: 2, B: 3}) {
		t.Fatalf("round trip = %v", got)
	}
	if err := os.WriteFile(path, []byte("#010203\ngarbage\n#FFFFFF\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := requireHistory(t, path); len(got) != 2 {
		t.Fatalf("garbage lines survived: %v", got)
	}
	if got := requireHistory(t, filepath.Join(t.TempDir(), "missing")); got != nil {
		t.Fatalf("missing file = %v", got)
	}
	if err := saveHistory("", []colorformat.RGB{{R: 1, G: 1, B: 1}}); err != nil {
		t.Errorf("no path keeps no history, which is no failure: %v", err)
	}
}

func TestAHistoryThatCannotBeKeptIsAnError(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	swatches := []colorformat.RGB{{R: 1, G: 2, B: 3}}
	for what, path := range map[string]string{"a path under a file": filepath.Join(file, "color-history"), "a directory": dir} {
		if err := saveHistory(path, swatches); err == nil {
			t.Errorf("saving to %s succeeds", what)
		}
		if got, err := loadHistory(path); err == nil {
			t.Errorf("loading %s = %v, want an error", what, got)
		}
	}
}

func TestSavingTheHistoryReplacesTheFileWhole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "color-history")
	if err := saveHistory(path, []colorformat.RGB{{R: 1, G: 2, B: 3}}); err != nil {
		t.Fatal(err)
	}
	old, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = old.Close() }()
	if err := saveHistory(path, []colorformat.RGB{{R: 4, G: 5, B: 6}}); err != nil {
		t.Fatal(err)
	}
	if kept, err := io.ReadAll(old); err != nil || string(kept) != "#010203\n" {
		t.Errorf("a reader of the old history got %q, %v, want it whole", kept, err)
	}
}

func TestHistoryPath(t *testing.T) {
	t.Setenv(xdg.DataHomeEnv, "/data")
	if got := HistoryPath(); got != "/data/lys-shell/color-history" {
		t.Errorf("xdg = %q", got)
	}
	t.Setenv("HOME", "/home/u")
	for _, ignored := range []string{"", "relative/data"} {
		t.Setenv(xdg.DataHomeEnv, ignored)
		if got := HistoryPath(); got != "/home/u/.local/share/lys-shell/color-history" {
			t.Errorf("XDG_DATA_HOME %q: home = %q", ignored, got)
		}
	}
	t.Setenv("HOME", "")
	if got := HistoryPath(); got != "" {
		t.Errorf("no home = %q", got)
	}
}

// gradient is a 2x physical frame over a 60x40 logical output.
func gradient() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 120, 80))
	for y := range 80 {
		for x := range 120 {
			img.SetRGBA(x, y, color.RGBA{uint8(x * 2), uint8(y * 3), 7, 255})
		}
	}
	return img
}

func TestClickPicksAndRemembers(t *testing.T) {
	dir := t.TempDir()
	p := &Picker{historyPath: filepath.Join(dir, "h")}
	ch := make(chan result, 1)
	p.reply = ch
	l := &surface{p: p, frame: loupe.NewFrame(render.NewStillImage(gradient())), logical: image.Pt(60, 40)}
	l.Arrange(render.Rect{W: 60, H: 40})
	l.ClickAt(widget.Point{X: 10, Y: 5})
	r := <-ch
	if !r.ok || r.pick.Color != (colorformat.RGB{R: 40, G: 30, B: 7}) {
		t.Fatalf("pick = %+v", r)
	}
	if len(p.history) != 1 || p.history[0] != r.pick.Color {
		t.Fatalf("history = %v", p.history)
	}
	if got := requireHistory(t, p.historyPath); len(got) != 1 {
		t.Fatalf("the pick was not persisted: %v", got)
	}
	red, green, blue := r.pick.Color.Float()
	if red != 40.0/255 || green != 30.0/255 || blue != 7.0/255 {
		t.Fatalf("Float = %v %v %v", red, green, blue)
	}
}

func TestCancelRemembersNothing(t *testing.T) {
	p := &Picker{historyPath: filepath.Join(t.TempDir(), "h")}
	ch := make(chan result, 1)
	p.reply = ch
	p.cancel()
	if r := <-ch; r.ok {
		t.Fatal("cancel reported a pick")
	}
	if len(p.history) != 0 {
		t.Fatal("cancel entered the history")
	}
	if _, err := os.Stat(p.historyPath); err == nil {
		t.Fatal("cancel wrote the history file")
	}
}

func TestLoupePaints(t *testing.T) {
	const w, h = 400, 400
	data := make([]byte, render.Stride(w)*h)
	cv := render.New(data, render.Stride(w), w, h)
	img := gradient()
	box := render.Rect{W: w, H: h}
	at := func(x, y int) render.Color { return render.ColorFromBytes(data[y*render.Stride(w)+x*4:]) }

	l := &surface{p: &Picker{format: config.ColorFormatHex}, frame: loupe.NewFrame(render.NewStillImage(img)), logical: image.Pt(60, 40), cursor: loupe.Cursor{X: 50, Y: 50}}
	l.drawLoupe(cv, box)
	// The grid's top-left cell sits just right-below the cursor offset
	// and shows the pixel radius cells up-left of the center.
	c := l.frame.Under(l.logical, l.cursor)
	want := img.RGBAAt(max(c.X-loupe.Radius, 0), max(c.Y-loupe.Radius, 0))
	if got := at(50+24+1, 50+24+1); got != render.RGB(want.R, want.G, want.B) {
		t.Fatalf("grid cell = %#x, want %v", uint32(got), want)
	}
	// The recent swatches sit along the bottom, the first red.
	rects := stripRects(box, 2)
	drawStrip(cv, []colorformat.RGB{{R: 255, G: 0, B: 0}, {R: 0, G: 0, B: 255}}, rects, -1)
	if got := at(rects[0].X+5, rects[0].Y+5); got != render.RGB(255, 0, 0) {
		t.Fatalf("swatch = %#x", uint32(got))
	}
	if rects[0].Y+rects[0].H != h-stripMargin || rects[1].X-rects[0].X != stripSwatch+swatchGap {
		t.Errorf("strip = %+v", rects)
	}

	// Near the bottom-right corner the card flips to the cursor's
	// other side and stays on screen.
	for i := range data {
		data[i] = 0
	}
	l.cursor = loupe.Cursor{X: w - 5, Y: h - 5}
	l.drawLoupe(cv, box)
	if got := at(w-5-24-1, h-5-24-1); got.A() == 0 {
		t.Fatal("the flipped card did not paint up-left of the cursor")
	}
	if got := at(w-1, h-1); got.A() != 0 {
		t.Fatal("the card painted past the cursor corner")
	}
}

// Frames that match no monitor leave nothing to pick from: the request
// fails naming both, instead of passing for the user's cancel, and is
// answered.
func TestNoMatchingFrameFails(t *testing.T) {
	p := &Picker{outputs: func() []*app.Output { return []*app.Output{{Name: "DP-1"}} }}
	ch := make(chan result, 1)
	p.show(map[string]render.StillImage{"HDMI-A-1": render.NewStillImage(gradient())}, ch, Options{Format: config.ColorFormatHex})
	r := <-ch
	if r.ok || r.err == nil || !strings.Contains(r.err.Error(), "HDMI-A-1") || !strings.Contains(r.err.Error(), "DP-1") {
		t.Fatalf("unmatched frames answered %+v, want an error naming the frame and the output", r)
	}
	if p.reply != nil {
		t.Error("the failed request stayed open")
	}
}

// A cancel for a request already over leaves the one open now alone.
func TestCancelIsForItsOwnRequest(t *testing.T) {
	p := &Picker{}
	open, over := make(chan result, 1), make(chan result, 1)
	p.reply = open
	p.cancelOpen(over)
	if p.reply != open || len(open) != 0 || len(over) != 0 {
		t.Fatal("a stale cancel answered the open request")
	}
	p.cancelOpen(open)
	if r := <-open; r.ok || r.err != nil {
		t.Fatalf("the cancel answered %+v", r)
	}
}

// The surface paints the frozen frame from its own pixels, at the 2x
// device scale it was captured at, allocating nothing: no resampled
// copy, and no allocation for the runtime to start a collection in. A
// paint is counted in allocations averaged over many, as one stray
// allocation of another goroutine is no paint's. The click still reads
// the frame pixel under the pointer.
func TestSurfacePaintsTheFrame(t *testing.T) {
	frame := gradient()
	l := &surface{p: &Picker{}, frame: loupe.NewFrame(render.NewStillImage(frame)), logical: image.Pt(60, 40)}
	l.Arrange(render.Rect{W: 60, H: 40})
	data := make([]byte, render.Stride(120)*80)
	cv := render.NewScaled(data, render.Stride(120), 120, 80, render.DeviceScale{Num: 2, Denom: 1})
	if n := testbuild.AllocsPerRun(100, func() { l.Paint(cv) }); n != 0 {
		t.Errorf("a paint allocates %v times, want never", n)
	}
	for _, p := range []image.Point{{0, 0}, {37, 21}, {119, 79}} {
		want := frame.RGBAAt(p.X, p.Y)
		if got := render.ColorFromBytes(data[p.Y*render.Stride(120)+p.X*4:]); got != render.RGB(want.R, want.G, want.B) {
			t.Errorf("device pixel %v = %#x, want the frame's %v", p, uint32(got), want)
		}
	}
}

func TestTabCyclesTheReadoutAndThePickUsesIt(t *testing.T) {
	p := &Picker{historyPath: filepath.Join(t.TempDir(), "h"), configured: func() config.ColorFormat { return config.ColorFormatRGB }}
	if f := p.startFormat(""); f != config.ColorFormatRGB {
		t.Fatalf("first pick starts in %s, want the configured one", f)
	}
	ch := make(chan result, 1)
	p.reply, p.format = ch, p.startFormat("")
	l := &surface{p: p, frame: loupe.NewFrame(render.NewStillImage(gradient())), logical: image.Pt(60, 40), hoverSwatch: -1}
	p.views = []*surface{l}
	l.Arrange(render.Rect{W: 60, H: 40})
	p.key(nil, xkb.KeyTab, 0)
	if p.format != config.ColorFormatHSL {
		t.Fatalf("Tab moved the readout to %s", p.format)
	}
	l.ClickAt(widget.Point{X: 10, Y: 5})
	r := <-ch
	if r.pick.Format != config.ColorFormatHSL || r.pick.Text() != r.pick.Color.Format(config.ColorFormatHSL) {
		t.Fatalf("pick = %+v", r.pick)
	}
	if f := p.startFormat(""); f != config.ColorFormatHSL {
		t.Errorf("the next pick starts in %s, want the one used", f)
	}
	if f := p.startFormat(config.ColorFormatCMYK); f != config.ColorFormatCMYK {
		t.Errorf("an asked-for format starts in %s", f)
	}
	cancelled := make(chan result, 1)
	p.reply = cancelled
	p.key(nil, xkb.KeyEscape, 0)
	if r := <-cancelled; r.ok {
		t.Error("Escape picked")
	}
}

func TestFormatsCycleBackToTheFirst(t *testing.T) {
	f := config.ColorFormats[0]
	for range config.ColorFormats {
		f = f.Next()
	}
	if f != config.ColorFormats[0] {
		t.Errorf("cycling every format ends at %s", f)
	}
}

func TestClickingARecentSwatchPicksItAgain(t *testing.T) {
	old, older := colorformat.RGB{R: 1, G: 2, B: 3}, colorformat.RGB{R: 200, G: 100, B: 50}
	p := &Picker{historyPath: filepath.Join(t.TempDir(), "h"), history: []colorformat.RGB{old, older}, format: config.ColorFormatRGB}
	ch := make(chan result, 1)
	p.reply = ch
	l := &surface{p: p, frame: loupe.NewFrame(render.NewStillImage(gradient())), logical: image.Pt(400, 300), hoverSwatch: -1}
	l.Arrange(render.Rect{W: 400, H: 300})
	rects := stripRects(l.Bounds(), 2)
	at := widget.Point{X: rects[1].X + 3, Y: rects[1].Y + 3}
	l.HoverMove(at)
	if l.hoverSwatch != 1 || l.CursorName() != xcursor.ShapeDefault {
		t.Fatalf("over the swatch: hover %d, cursor %q", l.hoverSwatch, l.CursorName())
	}
	l.ClickAt(at)
	r := <-ch
	if !r.ok || r.pick.Color != older || r.pick.Text() != "rgb(200, 100, 50)" {
		t.Fatalf("pick = %+v", r)
	}
	if p.history[0] != older || p.history[1] != old {
		t.Errorf("history = %v, want the re-picked swatch first", p.history)
	}
	l.HoverMove(widget.Point{X: 5, Y: 5})
	if l.hoverSwatch != -1 || l.CursorName() != "none" {
		t.Errorf("off the strip: hover %d, cursor %q", l.hoverSwatch, l.CursorName())
	}
	p.noLoupe = true
	if l.CursorName() != xcursor.ShapeCrosshair {
		t.Errorf("without the loupe the cursor is %q", l.CursorName())
	}
}

// around is the least rectangle around rects.
func around(rects []render.Rect) render.Rect {
	var all render.Rect
	for _, r := range rects {
		all = all.Union(r)
	}
	return all
}

// A motion repaints the loupe's card where it was and where it is, and the ring
// of the swatches it crosses; a pointer that rests repaints nothing.
func TestAMotionRepaintsOnlyTheLoupeAndTheRing(t *testing.T) {
	const w, h = 800, 600
	p := &Picker{history: []colorformat.RGB{{R: 1, G: 2, B: 3}, {R: 200, G: 100, B: 50}}, format: config.ColorFormatHex}
	l := &surface{p: p, frame: loupe.NewFrame(render.NewStillImage(gradient())), logical: image.Pt(w, h), hoverSwatch: -1}
	p.views = []*surface{l}
	d := treetest.NewFrames(treetest.DrawRaster)
	d.Start(t, l, w, h, render.FractionalDenom, render.Color(0xff000000))
	d.Settle(t, 4)
	card := func(x, y float64) render.Rect {
		return readout{}.card(l.Bounds(), loupe.Cursor{X: x, Y: y})
	}
	swatches := stripRects(l.Bounds(), len(p.history))
	over := func(i int) widget.Point { return widget.Point{X: swatches[i].X + 3, Y: swatches[i].Y + 3} }
	for _, c := range []struct {
		name string
		do   func()
		want []render.Rect
	}{
		{"the pointer comes", func() { l.HoverMove(widget.Point{X: 100, Y: 100}) }, []render.Rect{card(100, 100)}},
		{"it rests", func() { l.HoverMove(widget.Point{X: 100, Y: 100}) }, nil},
		{"it goes far", func() { l.HoverMove(widget.Point{X: 500, Y: 300}) }, []render.Rect{card(100, 100), card(500, 300)}},
		{"another format", func() { p.key(nil, xkb.KeyTab, 0) }, []render.Rect{card(500, 300)}},
		{"onto a swatch", func() { l.HoverMove(over(0)) }, []render.Rect{card(500, 300), swatches[0]}},
		{"within it", func() { l.HoverMove(widget.Point{X: over(0).X + 1, Y: over(0).Y}) }, nil},
		{"onto the next", func() { l.HoverMove(over(1)) }, []render.Rect{swatches[0], swatches[1]}},
		{"off the output", func() { l.SetHovered(false) }, []render.Rect{swatches[1]}},
	} {
		c.do()
		if got, want := around(d.Frame(t).Damage), around(c.want); got != want {
			t.Errorf("%s repaints %+v, want %+v", c.name, got, want)
		}
		d.CheckWhole(t)
	}
}
