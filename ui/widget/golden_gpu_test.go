package widget

import (
	"errors"
	"image"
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
// gputest.AxisSampleDiff in a channel and one more per over-blend
// render.Blends counts there: the GPU's shaders run the CPU's integer
// and float32 arithmetic step for step, but for the samples of a layer
// or picture the CPU composites through a map that scales and moves,
// and its blender rounds its own way.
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
	blends := render.NewBlends(w, h, l.Scale())
	defer blends.Close()
	blends.Play(l)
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
	cpu := gputest.ARGB8888{Pix: want, Stride: render.Stride(w)}
	if err := gputest.Compare(got, cpu, image.Pt(w, h), gputest.Bound{Base: gputest.AxisSampleDiff, Blends: blends}); err != nil {
		t.Errorf("%s: %v", name, err)
	}
}
