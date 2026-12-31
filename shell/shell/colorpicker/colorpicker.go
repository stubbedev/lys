// Package colorpicker is the magnifier-loupe color picker:
// a frozen-frame layer
// surface per monitor with a zoom loupe that follows the pointer - the
// magnified pixels around it, a crosshair on the exact pixel a click
// picks, and the color's readout in the chosen format, which Tab cycles -
// and a strip of recently picked swatches, a click on one picking it
// again. A click samples that pixel; Escape cancels. The screenshot host
// captures the frames and hands them over (it owns the capture path), and
// the portal's Screenshot.PickColor and `lysctl capture color` reach it
// over dev.stubbe.lys.Screenshot1.
package colorpicker

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/colorformat"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/shell/layers"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/shell/shell/keys"
	"github.com/stubbedev/lys/shell/shell/loupe"
	"github.com/stubbedev/lys/shell/shell/regionoverlay"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// Card geometry around the loupe's grid.
const (
	// historyMax is the most swatches kept.
	historyMax = 8

	panelPad = 10
	readoutH = 28
	// readoutTextX is where the readout's text starts, past its chip.
	readoutTextX = 28
	// cardBorder is how far the card reaches around the grid and the readout.
	cardBorder = 4
	swatchGap  = 4
	hexPx      = 13.0
	// stripSwatch and stripMargin size the recent swatches' strip at the
	// bottom of each output.
	stripSwatch = 28
	stripMargin = 24
)

// Colors of the loupe card.
var (
	cardBacking   = render.RGBA(20, 20, 26, 235)
	hexColor      = render.RGBA(255, 255, 255, 242)
	swatchOutline = render.RGBA(255, 255, 255, 77)
	swatchHover   = render.RGBA(255, 255, 255, 242)
)

// Options shape one pick.
type Options struct {
	// Format is the readout's first format; empty starts in the one the
	// last pick used, else the configured one.
	Format config.ColorFormat
	// NoLoupe shows a crosshair pointer over the frozen screen instead of
	// the magnifier.
	NoLoupe bool
}

// Pick is a picked color and the format the readout showed at the click.
type Pick struct {
	Color  colorformat.RGB
	Format config.ColorFormat
}

// Text is the color written in the format shown.
func (p Pick) Text() string { return p.Color.Format(p.Format) }

// result is one request's answer: a pick, a cancel, or a failure.
type result struct {
	pick Pick
	ok   bool
	err  error
}

// Picker is the picker component. Request is its entry point; the rest
// runs on the lys-ui loop goroutine.
type Picker struct {
	app     *app.Application
	gate    *regionoverlay.Gate
	outputs func() []*app.Output
	font    render.Font
	// historyPath is where the swatches persist; empty disables it.
	historyPath string
	// configured is the format a pick starts in until one is used.
	configured func() config.ColorFormat

	history []colorformat.RGB
	// used is the format the last pick was made in, empty before one.
	used     config.ColorFormat
	reply    chan result
	surfaces []*app.LayerWindow
	views    []*surface
	// format and noLoupe are the open request's readout and look.
	format  config.ColorFormat
	noLoupe bool
}

// Deps is what a picker is built on: the application, the shell's one
// capture gate, the outputs to cover, the readout's monospace bold face,
// where the history persists (HistoryPath for the real one, "" for none),
// and colorpicker.format.
type Deps struct {
	App         *app.Application
	Gate        *regionoverlay.Gate
	Outputs     func() []*app.Output
	Font        render.Font
	HistoryPath string
	Configured  func() config.ColorFormat
}

// New builds the picker on d, its history loaded.
func New(d Deps) *Picker {
	history, err := loadHistory(d.HistoryPath)
	if err != nil {
		log.Printf("color picker: %v", err)
	}
	return &Picker{app: d.App, gate: d.Gate, outputs: d.Outputs, font: d.Font, historyPath: d.HistoryPath, configured: d.Configured, history: history}
}

// HistoryPath is the persisted swatch file:
// $XDG_DATA_HOME/lys-shell/color-history, else ~/.local/share/lys-shell/color-history.
// Empty when neither is an absolute path.
func HistoryPath() string {
	dir, ok := xdg.OS.DataDir(identity.Name)
	if !ok {
		return ""
	}
	return filepath.Join(dir, "color-history")
}

// Request opens the picker over the frozen frames (keyed by connector),
// which frames captures once the gate admits the request, and blocks until
// a click picks a pixel or a recent swatch (ok), or the user cancels or
// ctx ends (not ok, no error). A monitor without a frame gets no surface;
// when no frame matches any monitor there is nothing to pick from, and that
// is an error naming both, not a cancel. While another session holds the
// gate the request opens nothing, takes no frames and answers
// regionoverlay.ErrBusy. Call it from any goroutine but the loop's.
func (p *Picker) Request(ctx context.Context, frames regionoverlay.Frames, opts Options) (Pick, bool, error) {
	show := func(frames map[string]render.StillImage, ch chan result) { p.show(frames, ch, opts) }
	r, err := regionoverlay.OpenSession(ctx, p.gate, regionoverlay.AppLoop(p.app), regionoverlay.Request[result]{
		Frames: frames,
		Show:   show,
		Cancel: p.cancelOpen,
	})
	if err != nil {
		return Pick{}, false, err
	}
	return r.pick, r.ok, r.err
}

// cancelOpen answers the request at ch, if it is still the open one, as
// cancelled.
func (p *Picker) cancelOpen(ch chan result) {
	if p.reply == ch {
		p.cancel()
	}
}

// startFormat is the readout's first format for a request asking for f.
func (p *Picker) startFormat(f config.ColorFormat) config.ColorFormat {
	switch {
	case f != "":
		return f
	case p.used != "":
		return p.used
	}
	return p.configured()
}

// key is the picker's keyboard: Escape cancels, Tab cycles the readout's
// format.
func (p *Picker) key(_ *widget.Router, sym xkb.Keysym, _ app.Mods) {
	switch sym {
	case xkb.KeyEscape:
		p.cancel()
	case xkb.KeyTab:
		p.format = p.format.Next()
		for _, v := range p.views {
			v.redraw()
		}
	}
}

func (p *Picker) show(frames map[string]render.StillImage, ch chan result, opts Options) {
	p.reply = ch
	p.format, p.noLoupe = p.startFormat(opts.Format), opts.NoLoupe
	for _, out := range p.outputs() {
		mon := regionoverlay.MonitorOf(out)
		frame, ok := frames[mon.Connector]
		if !ok || frame.RGBA == nil {
			continue
		}
		l := &surface{p: p, frame: loupe.NewFrame(frame), logical: image.Pt(mon.Width, mon.Height), hoverSwatch: -1}
		layer, err := p.app.NewLayer(regionoverlay.SurfaceOn(out, layers.ColorPicker, l, keys.OnKey(p.app.KeySym, p.key)))
		if err != nil {
			log.Printf("color picker: surface on %s: %v", mon.Connector, err)
			continue
		}
		p.surfaces = append(p.surfaces, layer)
		p.views = append(p.views, l)
	}
	if len(p.surfaces) == 0 {
		names := make([]string, 0, len(p.outputs()))
		for _, out := range p.outputs() {
			names = append(names, out.Name)
		}
		p.answer(result{err: fmt.Errorf("color picker: no captured frame matches an output (frames %v, outputs %v)", slices.Sorted(maps.Keys(frames)), names)})
	}
}

// cancel answers the open request with no pick and tears the surfaces
// down.
func (p *Picker) cancel() { p.answer(result{}) }

// finish answers the open request with c, remembering it in the history
// and its format for the next pick, and tears the surfaces down.
func (p *Picker) finish(c colorformat.RGB) {
	p.history = pushHistory(p.history, c)
	if err := saveHistory(p.historyPath, p.history); err != nil {
		log.Printf("color picker: %v", err)
	}
	p.used = p.format
	p.answer(result{pick: Pick{Color: c, Format: p.format}, ok: true})
}

// answer tears the surfaces down and then replies to the open request,
// if any: once the requester has its reply nothing draws its frames, so
// it may release them.
func (p *Picker) answer(r result) {
	for _, s := range p.surfaces {
		s.Close()
	}
	p.surfaces, p.views = nil, nil
	if p.reply != nil {
		p.reply <- r
		p.reply = nil
	}
}

// pushHistory moves c to the front, dropping its older copy and
// anything past historyMax.
func pushHistory(h []colorformat.RGB, c colorformat.RGB) []colorformat.RGB {
	out := []colorformat.RGB{c}
	for _, old := range h {
		if old != c && len(out) < historyMax {
			out = append(out, old)
		}
	}
	return out
}

// loadHistory reads the swatches, newest first; a file never written is
// an empty history.
func loadHistory(path string) ([]colorformat.RGB, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path) //nolint:gosec // the path is HistoryPath's fixed data-dir file
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the color history: %w", err)
	}
	var out []colorformat.RGB
	for line := range strings.SplitSeq(string(data), "\n") {
		if c, ok := parseHex(line); ok && len(out) < historyMax {
			out = append(out, c)
		}
	}
	return out, nil
}

// saveHistory persists the swatches, one #RRGGBB per line; an empty path
// keeps none.
func saveHistory(path string, h []colorformat.RGB) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // a plain data directory
		return fmt.Errorf("save the color history: %w", err)
	}
	var b strings.Builder
	for _, c := range h {
		b.WriteString(c.Hex())
		b.WriteByte('\n')
	}
	if err := atomicfile.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		return fmt.Errorf("save the color history: %w", err)
	}
	return nil
}

// parseHex reads one "#RRGGBB" line.
func parseHex(line string) (colorformat.RGB, bool) {
	line = strings.TrimSpace(line)
	c, ok := render.ParseHex(line)
	if !ok || len(line) != len("#RRGGBB") {
		return colorformat.RGB{}, false
	}
	return colorformat.RGB{R: c.R(), G: c.G(), B: c.B()}, true
}

// pixel reads img at frame coordinates as an opaque 8-bit color.
func pixel(img *image.RGBA, x, y int) colorformat.RGB {
	c := loupe.Pixel(img, x, y)
	return colorformat.RGB{R: c.R, G: c.G, B: c.B}
}

// surface is one monitor's picker surface.
type surface struct {
	widget.Base
	p       *Picker
	frame   loupe.Frame
	logical image.Point

	cursor    loupe.Cursor
	hasCursor bool
	// hoverSwatch is the recent swatch under the pointer, -1 for none.
	hoverSwatch int
	// card is where the loupe's card was last asked for, empty while none
	// shows.
	card render.Rect
}

// redraw owes the surface the loupe's card as it was and as it is now.
func (l *surface) redraw() {
	card := render.Rect{}
	if l.showsLoupe() {
		card = l.readout().card(l.Bounds(), l.cursor)
	}
	for _, r := range []render.Rect{l.card, card} {
		if !r.Empty() {
			l.InvalidateRect(r)
		}
	}
	l.card = card
}

// ring moves the ring to the swatch at, -1 for none.
func (l *surface) ring(at int) {
	if at == l.hoverSwatch {
		return
	}
	rects := stripRects(l.Bounds(), len(l.p.history))
	for _, i := range []int{l.hoverSwatch, at} {
		if i >= 0 {
			l.InvalidateRect(rects[i])
		}
	}
	l.hoverSwatch = at
}

// showsLoupe reports whether the pointer has the loupe beside it.
func (l *surface) showsLoupe() bool { return l.hasCursor && l.hoverSwatch < 0 && !l.p.noLoupe }

// Measure asks for nothing: the surface takes the whole output.
func (l *surface) Measure(widget.Axis, int) widget.Sizes { return widget.Sizes{} }

func (l *surface) HitTest(p widget.Point) widget.Widget { return l.HitLeaf(l, p) }

// CursorName implements widget.CursorNamer: the loupe replaces the
// pointer, a crosshair stands in without one, and over the recent
// swatches the pointer is the arrow that clicks one.
func (l *surface) CursorName() string {
	switch {
	case l.hoverSwatch >= 0:
		return xcursor.ShapeDefault
	case l.p.noLoupe:
		return xcursor.ShapeCrosshair
	}
	return "none"
}

// HoverMove implements widget.HoverMover.
func (l *surface) HoverMove(p widget.Point) {
	b := l.Bounds()
	at := loupe.Cursor{X: float64(p.X - b.X), Y: float64(p.Y - b.Y)}
	if l.hasCursor && at == l.cursor {
		return
	}
	l.cursor, l.hasCursor = at, true
	l.ring(swatchAt(stripRects(b, len(l.p.history)), p))
	l.redraw()
}

// SetHovered implements widget.HoverSetter: leaving hides the loupe.
func (l *surface) SetHovered(on bool) {
	if !on {
		l.hasCursor = false
		l.ring(-1)
		l.redraw()
	}
}

// ClickAt implements widget.Clicker: the release picks the recent swatch
// under it, else the pixel under it.
func (l *surface) ClickAt(p widget.Point) {
	b := l.Bounds()
	if i := swatchAt(stripRects(b, len(l.p.history)), p); i >= 0 {
		l.p.finish(l.p.history[i])
		return
	}
	at := l.frame.Under(l.logical, loupe.Cursor{X: float64(p.X - b.X), Y: float64(p.Y - b.Y)})
	l.p.finish(pixel(l.frame.RGBA, at.X, at.Y))
}

func (l *surface) Paint(cv *render.Canvas) {
	b := l.Bounds()
	l.frame.Draw(cv, b)
	drawStrip(cv, l.p.history, stripRects(b, len(l.p.history)), l.hoverSwatch)
	if l.showsLoupe() {
		l.drawLoupe(cv, b)
	}
}

// readout is what the loupe's card says of the frame pixel under the cursor:
// its color, and that as text, nil without a font.
type readout struct {
	center image.Point
	picked colorformat.RGB
	shaped *render.ShapedText
}

func (l *surface) readout() readout {
	center := l.frame.Under(l.logical, l.cursor)
	r := readout{center: center, picked: pixel(l.frame.RGBA, center.X, center.Y)}
	if l.p.font != nil {
		r.shaped = l.p.font.Shape(r.picked.Format(l.p.format), hexPx)
	}
	return r
}

// width is the card's without its border: the grid's, or the text's where
// that is wider.
func (r readout) width() int {
	if r.shaped == nil {
		return loupe.Size
	}
	return max(loupe.Size, readoutTextX+int(r.shaped.Advance()+0.5)+panelPad)
}

// card is where the card stands beside the cursor in box, its border
// included.
func (r readout) card(box render.Rect, cursor loupe.Cursor) render.Rect {
	size := image.Pt(r.width(), loupe.Size+readoutH)
	at := loupe.Place(box, cursor, size)
	return render.Rect{X: at.X - cardBorder, Y: at.Y - cardBorder, W: size.X + 2*cardBorder, H: size.Y + 2*cardBorder}
}

// drawLoupe paints the loupe card near the cursor (flipping to stay on
// screen): the magnified grid, the crosshair on the center pixel, and the
// color chip with its readout in the picker's format. box is the
// surface's logical rect.
func (l *surface) drawLoupe(cv *render.Canvas, box render.Rect) {
	r := l.readout()
	card := r.card(box, l.cursor)
	x0, y0 := card.X+cardBorder, card.Y+cardBorder

	cv.FillRect(card, cardBacking)
	l.frame.DrawGrid(cv, r.center, image.Pt(x0+(r.width()-loupe.Size)/2, y0))

	ry := y0 + loupe.Size
	cv.FillRect(render.Rect{X: x0, Y: ry + 4, W: 20, H: 20}, render.RGB(r.picked.R, r.picked.G, r.picked.B))
	if r.shaped != nil {
		l.p.font.Draw(cv, r.shaped, x0+readoutTextX, ry+19, hexColor)
	}
}

// stripRects are the n recent swatches' rects, centered along the bottom
// of box.
func stripRects(box render.Rect, n int) []render.Rect {
	if n == 0 {
		return nil
	}
	w := n*stripSwatch + (n-1)*swatchGap
	x := box.X + (box.W-w)/2
	y := box.Y + box.H - stripMargin - stripSwatch
	rects := make([]render.Rect, n)
	for i := range rects {
		rects[i] = render.Rect{X: x + i*(stripSwatch+swatchGap), Y: y, W: stripSwatch, H: stripSwatch}
	}
	return rects
}

// swatchAt is the index of the rect holding p, -1 for none.
func swatchAt(rects []render.Rect, p widget.Point) int {
	return slices.IndexFunc(rects, func(r render.Rect) bool {
		return p.X >= r.X && p.X < r.X+r.W && p.Y >= r.Y && p.Y < r.Y+r.H
	})
}

// drawStrip paints the recent swatches on a card, the hovered one ringed.
func drawStrip(cv *render.Canvas, history []colorformat.RGB, rects []render.Rect, hover int) {
	if len(rects) == 0 {
		return
	}
	first, last := rects[0], rects[len(rects)-1]
	cv.FillRect(render.Rect{X: first.X - panelPad, Y: first.Y - panelPad, W: last.X + last.W - first.X + 2*panelPad, H: stripSwatch + 2*panelPad}, cardBacking)
	for i, r := range rects {
		c := history[i]
		cv.FillRect(r, render.RGB(c.R, c.G, c.B))
		if i == hover {
			cv.BorderRect(r, 2, swatchHover)
			continue
		}
		cv.BorderRect(r, 1, swatchOutline)
	}
}
