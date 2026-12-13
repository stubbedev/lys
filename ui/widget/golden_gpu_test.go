package widget

import (
	"errors"
	"fmt"
	"image/color"
	"os"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/gputest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
)

// goldenDevice is the GPU the goldens also render on when
// LYS_TEST_GPU asks for it, opened once for the run.
var goldenDevice = sync.OnceValues(func() (*gpu.Device, error) {
	if _, err := gputest.Setup(os.Setenv); err != nil {
		return nil, err
	}
	return gpu.Open(xdg.OS)
})

// checkGoldenGPU renders the recorded golden on the GPU and fails on
// any pixel differing from want, the CPU's, by more than
// gputest.AxisSampleDiff in a channel: the GPU's shaders run the CPU's
// integer and float32 arithmetic step for step, but for the samples of
// a layer or picture the CPU composites through a map that scales and
// moves.
func checkGoldenGPU(t *testing.T, name string, l *render.List, want []byte, w, h int) {
	t.Helper()
	d, err := goldenDevice()
	if err != nil {
		t.Fatalf("%s: GPU for LYS_TEST_GPU=%s: %v", name, os.Getenv("LYS_TEST_GPU"), err)
	}
	tg, err := d.NewOffscreen(w, h)
	if err != nil {
		t.Fatal(err)
	}
	defer tg.Close()
	waittest.UntilSlow(t, func() bool {
		err = d.Render(l, tg)
		return !errors.Is(err, gpu.ErrBusy)
	}, name+": the GPU to take the render")
	if err != nil {
		t.Fatalf("%s: rendering on the GPU: %v", name, err)
	}
	got, err := tg.ReadPixels()
	if err != nil {
		t.Fatal(err)
	}
	stride := render.Stride(w)
	bad := 0
	var first string
	for y := range h {
		for x := range w {
			c := render.ColorFromBytes(want[y*stride+x*4:])
			cpu, gp := color.RGBA{R: c.R(), G: c.G(), B: c.B(), A: c.A()}, got.RGBAAt(x, y)
			if !gputest.Within(gp, cpu, gputest.AxisSampleDiff) {
				if bad == 0 {
					first = fmt.Sprintf("(%d, %d): gpu %v cpu %v", x, y, gp, cpu)
				}
				bad++
			}
		}
	}
	if bad > 0 {
		t.Errorf("%s: the GPU's pixels differ from the CPU's by more than %d at %d pixels, first %s", name, gputest.AxisSampleDiff, bad, first)
	}
}
