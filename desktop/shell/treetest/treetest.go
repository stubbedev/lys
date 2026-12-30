// Package treetest walks lys-ui widget trees for the shell's surface
// tests: find the button a user would click, read what the labels say.
package treetest

import (
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/desktop/icons"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/srcroot"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/fontfiles"
	"github.com/stubbedev/lys/ui/widget"
)

// Loop stands in for the process's one UI goroutine in the surface
// harnesses: lys-ui keeps its style and layout scratch per process, so
// every harness in a test binary runs its widget work under this one
// lock, never a lock of its own (a finished test's harness can still be
// draining while the next one builds).
var Loop sync.Mutex

// Liveness is how long a surface harness waits for a surface to open or
// a request to be answered before failing: a guard against a hang, not
// a speed bound. The first surface of a test binary compiles the whole
// stylesheet bundle, which the race detector under a parallel test run
// stretches past a couple of seconds.
const Liveness = 2 * time.Minute

// Walk visits w and every descendant, depth first: a hidden
// revealer's content too, which its Children leave out.
func Walk(w widget.Widget, visit func(widget.Widget)) {
	if w == nil {
		return
	}
	visit(w)
	if r, ok := w.(*widget.Revealer); ok {
		Walk(r.Child(), visit)
		return
	}
	if c, ok := w.(interface{ Children() []widget.Widget }); ok {
		for _, k := range c.Children() {
			Walk(k, visit)
		}
	}
}

// Contains reports whether w is root or one of its descendants.
func Contains(root, w widget.Widget) bool {
	found := false
	Walk(root, func(k widget.Widget) { found = found || k == w })
	return found
}

// All is every widget of type T under root, in walk order.
func All[T widget.Widget](root widget.Widget) []T {
	var out []T
	Walk(root, func(w widget.Widget) {
		if t, ok := w.(T); ok {
			out = append(out, t)
		}
	})
	return out
}

// First is the first widget of type T under root.
func First[T widget.Widget](t *testing.T, root widget.Widget) T {
	t.Helper()
	all := All[T](root)
	if len(all) == 0 {
		var zero T
		t.Fatalf("no %T in the tree", zero)
		return zero
	}
	return all[0]
}

// Button is the first button whose accessible name is name.
func Button(t *testing.T, root widget.Widget, name string) *widget.Button {
	t.Helper()
	// The first in walk order; a toggle button clicks through its
	// embedded button.
	var found *widget.Button
	Walk(root, func(w widget.Widget) {
		if found != nil || widget.Describe(w).Name != name {
			return
		}
		switch b := w.(type) {
		case *widget.Button:
			found = b
		case *widget.ToggleButton:
			found = &b.Button
		}
	})
	if found == nil {
		t.Fatalf("no %q button", name)
	}
	return found
}

// WithClass is every widget under root carrying class.
func WithClass(root widget.Widget, class string) []widget.Widget {
	var out []widget.Widget
	Walk(root, func(w widget.Widget) {
		if widget.HasClass(w, class) {
			out = append(out, w)
		}
	})
	return out
}

// Labels is the text of every label under root, in walk order.
func Labels(root widget.Widget) []string {
	var out []string
	for _, l := range All[*widget.Label](root) {
		out = append(out, l.Text())
	}
	return out
}

// Font is the Go Regular face the widget tests measure and paint text
// with.
func Font(t *testing.T) render.Font {
	t.Helper()
	return loaded(t, goregular.TTF)
}

func loaded(t *testing.T, ttf []byte) *render.Typeface {
	t.Helper()
	face, err := render.LoadFont(ttf)
	if err != nil {
		t.Fatalf("test font: %v", err)
	}
	return face
}

// Faces has the families and weights that a stylesheet asks for be ones that do
// not depend on the fonts installed, for the duration of the test: mono for a
// family that is fixed in width, and else those of Font.
func Faces(t *testing.T) {
	t.Helper()
	regular, bold := loaded(t, goregular.TTF), loaded(t, gobold.TTF)
	resolveFaces(t, func(weight int) (render.Font, bool) {
		if weight >= semibold {
			return bold, true
		}
		return regular, true
	})
}

// ShippedFaces has a window be drawn in the faces lys ships, for the duration
// of the test, and gives their variants: what a picture for the manual shows.
func ShippedFaces(t *testing.T) widget.VariantFunc {
	t.Helper()
	sans, err := fontfiles.EmbeddedSans()
	if err != nil {
		t.Fatal(err)
	}
	bold := sans.Weighted(int(font.WeightBold))
	// The text itself is in sans, which has every weight.
	resolveFaces(t, func(int) (render.Font, bool) { return nil, false })
	return func(b, _ bool) *render.Typeface {
		if b {
			return bold
		}
		return sans
	}
}

// resolveFaces has text be drawn in the mono face lys ships where its family is
// fixed in width, and else in what sans has for its weight, until the test ends.
func resolveFaces(t *testing.T, sans func(weight int) (render.Font, bool)) {
	t.Helper()
	mono, err := fontfiles.EmbeddedMono()
	if err != nil {
		t.Fatal(err)
	}
	widget.SetFaceResolver(func(family string, weight int) (render.Font, bool) {
		if strings.Contains(strings.ToLower(family), "mono") {
			return mono, true
		}
		return sans(weight)
	})
	t.Cleanup(func() { widget.SetFaceResolver(nil) })
}

// semibold is the least weight that Faces sets in bold.
const semibold = 600

// Variants are the bold and slanted faces of Font, so that a picture has the
// same ones whatever fonts are installed.
func Variants(t *testing.T) widget.VariantFunc {
	t.Helper()
	base, bold, italic, both := loaded(t, goregular.TTF), loaded(t, gobold.TTF), loaded(t, goitalic.TTF), loaded(t, gobolditalic.TTF)
	return func(b, i bool) *render.Typeface {
		switch {
		case b && i:
			return both
		case b:
			return bold
		case i:
			return italic
		}
		return base
	}
}

// Monospace has text in columns drawn in Go Mono until the test ends, whatever
// fonts are installed and whichever of them the theme names.
func Monospace(t *testing.T) {
	t.Helper()
	mono := loaded(t, gomono.TTF)
	widget.SetFaceResolver(func(family string, _ int) (render.Font, bool) {
		return mono, strings.Contains(strings.ToLower(family), "mono")
	})
	t.Cleanup(func() { widget.SetFaceResolver(nil) })
}

// IconTheme points theme icon lookups at a temp hicolor theme holding
// one solid square SVG app icon per name, for the duration of the test.
func IconTheme(t *testing.T, names ...string) {
	t.Helper()
	const square = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><rect width="16" height="16" fill="#e04020"/></svg>`
	apps := map[string][]byte{}
	for _, n := range names {
		apps[n] = []byte(square)
	}
	searchIcons(t, themeOf(t, apps))
}

// themeOf is a directory with a hicolor theme of the SVG icons apps.
func themeOf(t *testing.T, icons map[string][]byte) string {
	t.Helper()
	base := t.TempDir()
	apps := filepath.Join(base, "hicolor", "scalable", "apps")
	if err := os.MkdirAll(apps, 0o750); err != nil {
		t.Fatal(err)
	}
	index := "[Icon Theme]\nName=Hicolor\nDirectories=scalable/apps\n\n[scalable/apps]\nSize=48\nMinSize=8\nMaxSize=512\nType=Scalable\n"
	if err := os.WriteFile(filepath.Join(base, "hicolor", "index.theme"), []byte(index), 0o600); err != nil {
		t.Fatal(err)
	}
	for n, svg := range icons {
		if err := os.WriteFile(filepath.Join(apps, n+".svg"), svg, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return base
}

// BundledIcons has theme icons be those lys ships, and those of the apps in the
// SVG files at paths in the repository, for the duration of the test.
func BundledIcons(t *testing.T, paths ...string) {
	t.Helper()
	root, _, err := srcroot.Module(".")
	if err != nil {
		t.Fatal(err)
	}
	widget.SetIconNamespace(icons.IconsSubdir, icons.AllPrefixes())
	t.Cleanup(func() { widget.SetIconNamespace("", nil) })
	apps := map[string][]byte{}
	for _, path := range paths {
		svg, err := fs.ReadFile(os.DirFS(root), path)
		if err != nil {
			t.Fatal(err)
		}
		apps[strings.TrimSuffix(filepath.Base(path), ".svg")] = svg
	}
	searchIcons(t, filepath.Join(root, "desktop", "resources", "icons"), themeOf(t, apps))
}

func searchIcons(t *testing.T, bases ...string) {
	t.Helper()
	widget.SetIconSearchPaths(bases)
	widget.RefreshIcons()
	t.Cleanup(func() {
		widget.SetIconSearchPaths(nil)
		widget.RefreshIcons()
	})
}

// Ink counts the pixels w paints when laid out at its natural size.
func Ink(w widget.Widget) int {
	sz := widget.SizeWithin(w, widget.Size{W: 256, H: 256})
	widget.ArrangeOwn(w, render.Rect{W: max(sz.W, 1), H: max(sz.H, 1)})
	data := make([]byte, render.Stride(256)*256)
	cv := render.NewScaled(data, render.Stride(256), 256, 256, render.DeviceScale{Num: 1, Denom: 1})
	widget.PaintRoot(cv, w)
	n := 0
	for i := 3; i < len(data); i += 4 {
		if data[i] > 0 {
			n++
		}
	}
	return n
}

// Pointer lays root out in a w x h rect and returns a Router over it
// with the pointer resting on target's centre, and that point: the real
// input path, hit testing and the pointer and scroll hooks included.
func Pointer(root widget.Widget, target widget.Boundser, w, h int) (*widget.Router, widget.Point) {
	widget.ArrangeOwn(root, render.Rect{W: w, H: h})
	b := target.Bounds()
	p := widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	r := &widget.Router{Root: root}
	r.Move(p)
	return r, p
}

// RenderedTextPx is the font size l's text renders at in face: the
// cascade's font-size, else the constructor's, read off how much its
// measured width grows by eight more probe glyphs, unclipped, so
// padding and borders cancel out.
func RenderedTextPx(l *widget.Label, face render.Font) float64 {
	text, ell, chars, maxChars := l.Text(), l.Ellipsize(), l.WidthChars(), l.MaxWidthChars()
	defer func() {
		l.SetText(text)
		l.SetEllipsize(ell)
		l.SetWidthChars(chars)
		l.SetMaxWidthChars(maxChars)
	}()
	l.SetEllipsize(widget.EllipsizeNone)
	l.SetWidthChars(0)
	l.SetMaxWidthChars(0)
	const probe = "MMMMMMMM"
	l.SetText(probe)
	short := l.Measure(widget.Row, widget.Unknown).Nat
	l.SetText(probe + probe)
	long := l.Measure(widget.Row, widget.Unknown).Nat
	return float64(long-short) / (face.Shape(probe, 1000).Advance() / 1000)
}

// OffScale names every laid-out, shown label Walk reaches under root
// whose rendered size is none of sizes, within the rounding of its
// measured width. A button's content is out of its reach: lys-ui's
// Button lists no Children.
func OffScale(root widget.Widget, face render.Font, sizes []float64) []string {
	var out []string
	for _, l := range All[*widget.Label](root) {
		if !widget.IsVisible(l) || l.Bounds().Empty() {
			continue
		}
		px := RenderedTextPx(l, face)
		if !slices.ContainsFunc(sizes, func(s float64) bool { return math.Abs(s-px) <= 0.02*s }) {
			out = append(out, fmt.Sprintf("%q %.2fpx %v", l.Text(), px, l.Classes()))
		}
	}
	return out
}

// LabelReading is the first label Walk reaches under root whose text
// is text.
func LabelReading(t *testing.T, root widget.Widget, text string) *widget.Label {
	t.Helper()
	for _, l := range All[*widget.Label](root) {
		if l.Text() == text {
			return l
		}
	}
	t.Fatalf("no %q label", text)
	return nil
}

// ButtonTextPx is the font size two buttons of one build render their
// labels at in face, read off how much wider the one with the longer
// accessible name measures: their padding, borders and icons cancel
// out, so it needs no reach into a button's content.
func ButtonTextPx(a, b *widget.Button, face render.Font) float64 {
	grow := a.Measure(widget.Row, widget.Unknown).Nat - b.Measure(widget.Row, widget.Unknown).Nat
	unit := (face.Shape(widget.Describe(a).Name, 1000).Advance() - face.Shape(widget.Describe(b).Name, 1000).Advance()) / 1000
	return float64(grow) / unit
}

// KeySym reads each code as the keysym of the same number, so a
// surface harness presses a key by its symbol: OnKey(r, Code(xkb.KeyEscape), 0).
func KeySym(code uint32) xkb.Keysym { return xkb.Keysym(code) }

// Code is the code KeySym reads as sym.
func Code(sym xkb.Keysym) uint32 { return uint32(sym) }
