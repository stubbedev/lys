package imagedecode

import (
	"bytes"
	"image"
	"image/color"
	"runtime"
	"runtime/metrics"
	"testing"

	"github.com/gen2brain/h265/heic"

	"github.com/stubbedev/lys/lib/third_party/jxl"
)

func goroutinesCreated(t *testing.T) uint64 {
	t.Helper()
	s := []metrics.Sample{{Name: "/sched/goroutines-created:goroutines"}}
	metrics.Read(s)
	if s[0].Value.Kind() != metrics.KindUint64 {
		t.Fatalf("%s has kind %v", s[0].Name, s[0].Value.Kind())
	}
	return s[0].Value.Uint64()
}

func TestHEIFAndJPEGXLDecodesLeaveAProcessorToTheFrameLoop(t *testing.T) {
	const w, h = 1024, 768
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.Set(x, y, color.NRGBA{uint8(x), uint8(y), uint8(x ^ y), 255})
		}
	}
	var heicData, jxlData bytes.Buffer
	if err := heic.Encode(&heicData, src, heic.EncodeOptions{Quality: 60}); err != nil {
		t.Fatal(err)
	}
	if err := jxl.Encode(&jxlData, src, jxl.EncodeOptions{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	paths := map[string]string{"heic": write(t, "picture.heic", heicData.Bytes()), "jxl": write(t, "picture.jxl", jxlData.Bytes())}
	runtime.GC()
	old := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(old)
	for _, c := range []struct {
		procs   int
		spreads bool
	}{{1, false}, {2, false}, {4, true}} {
		runtime.GOMAXPROCS(c.procs)
		for _, name := range []string{"heic", "jxl"} {
			before := goroutinesCreated(t)
			if _, err := Open(paths[name]); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			created := goroutinesCreated(t) - before
			if spread := created > 0; spread != c.spreads {
				t.Errorf("GOMAXPROCS %d: decoding the %s picture started %d goroutines, want spreading %v", c.procs, name, created, c.spreads)
			}
		}
	}
}
