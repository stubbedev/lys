package textscheme

import (
	"testing"

	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/highlight"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/uifont"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	diffShotW = 560
	diffShotH = 300
	diffPx    = 13
)

// coloredDiff is a diff whose changed lines have every color code has.
func coloredDiff(t *testing.T) *widget.DiffView {
	t.Helper()
	face, err := render.LoadFont(uifont.Mono)
	if err != nil {
		t.Fatal(err)
	}
	golang, ok := highlight.Lookup("go")
	if !ok {
		t.Fatal("Go is not highlighted")
	}
	const (
		before = "package greet\n\n// Hello greets name.\nfunc Hello(name string) error {\n\t// a comment\n\tconst times = 1\n\treturn say(\"hello\\n\", name, times, nil)\n}\n"
		after  = "package greet\n\n// Hello greets name.\nfunc Hello(name string) error {\n\t// another comment\n\tconst times = 3\n\treturn say(\"hello there\\n\", name, times, nil)\n}\n"
	)
	v := widget.NewDiffView(widget.TextFace{Font: face, Px: diffPx}, widget.NewDiffText(before, after, golang), widget.DiffConfig{Context: 1})
	v.SetScheme(For(widget.Current()))
	return v
}

func paintDiff(t *testing.T, scale render.DeviceScale) (pix []byte, stride, w, h int) {
	t.Helper()
	v := coloredDiff(t)
	widget.SetDeviceScale(v, scale)
	widget.SizeWithin(v, widget.Size{W: diffShotW, H: diffShotH})
	v.Arrange(render.Rect{W: diffShotW, H: diffShotH})
	w, h = diffShotW*scale.Num/scale.Denom, diffShotH*scale.Num/scale.Denom
	stride = render.Stride(w)
	pix = make([]byte, stride*h)
	cv := render.NewScaled(pix, stride, w, h, scale)
	cv.Clear(cv.Rect(), widget.Current().Bg)
	v.Paint(cv)
	return pix, stride, w, h
}

func TestGoldenColoredDiff(t *testing.T) {
	was := widget.Current()
	t.Cleanup(func() { widget.SetTheme(was) })
	for scheme, th := range map[string]*widget.Theme{"diff": widget.DarkTheme(), "diff-light": widget.LightTheme()} {
		widget.SetTheme(th)
		for of, scale := range map[string]render.DeviceScale{"": {Num: 1, Denom: 1}, "-2x": {Num: 2, Denom: 1}} {
			pix, stride, w, h := paintDiff(t, scale)
			golden.Check(t, "testdata/golden", scheme+of, render.NRGBA(pix, stride, w, h), golden.Tolerance{})
		}
	}
}
