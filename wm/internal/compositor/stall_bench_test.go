package compositor

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/testenv"
)

func reportLatencies(b *testing.B, samples []time.Duration) {
	b.Helper()
	reportLatenciesAs(b, "", samples)
}

func reportLatenciesAs(b *testing.B, prefix string, samples []time.Duration) {
	b.Helper()
	slices.Sort(samples)
	at := func(q float64) float64 {
		return float64(samples[int(q*float64(len(samples)-1))]) / float64(time.Millisecond)
	}
	b.ReportMetric(at(0.5), prefix+"p50-ms")
	b.ReportMetric(at(0.99), prefix+"p99-ms")
	b.ReportMetric(at(1), prefix+"max-ms")
}

func BenchmarkStallShmUpload(b *testing.B) {
	full4K := image.Rect(0, 0, 3840, 2160)
	damages := []struct {
		name string
		size image.Point
		rect image.Rectangle
	}{
		{"4K-full", full4K.Max, full4K},
		{"1080p-full", image.Pt(1920, 1080), image.Rect(0, 0, 1920, 1080)},
		{"4K-terminal-line", full4K.Max, image.Rect(100, 800, 2100, 840)},
	}
	benchRenderer(b, "vulkan", func(b *testing.B, r render.Renderer) {
		for _, d := range damages {
			for _, staged := range []bool{false, true} {
				name := d.name
				if staged {
					name += "-staged"
				}
				b.Run(name, func(b *testing.B) { benchShmUpload(b, r, d.size, d.rect, staged) })
			}
		}
	})
}

func benchShmUpload(b *testing.B, r render.Renderer, size image.Point, rect image.Rectangle, staged bool) {
	stride := size.X * 4
	s, err := r.Stage(stride * size.Y)
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = s.Release() }()
	pix := s.Bytes()
	for i := range pix {
		pix[i] = byte(i)
	}
	px := render.Pixels{Data: pix, Stride: stride}
	if staged {
		px.Staging = s
	}
	tex, err := r.NewTexture(render.ARGB8888, size, stride, pix)
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = tex.Destroy() }()
	target, err := r.NewTarget(image.Pt(16, 16))
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = target.Destroy() }()
	samples := make([]time.Duration, 0, 1024)
	b.SetBytes(int64(rect.Dx() * rect.Dy() * 4))
	b.ReportAllocs()
	copied := r.Counts().CopiedBytes
	for b.Loop() {
		at := time.Now()
		if err := px.Into(tex, rect, rect.Min); err != nil {
			b.Fatal(err)
		}
		samples = append(samples, time.Since(at))
		p, err := r.Begin(target, render.Region{image.Rectangle{Max: target.Size()}})
		if err != nil {
			b.Fatal(err)
		}
		p.DrawTexture(tex, render.FRect{W: 16, H: 16}.Source(), image.Rectangle{Max: target.Size()}, render.Normal, 1, render.Mask{})
		if err := p.End(); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(r.Counts().CopiedBytes-copied)/float64(b.N), "loop-copied-B/op")
	reportLatencies(b, samples)
}

func dropPageCache(b *testing.B, path string) {
	b.Helper()
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		b.Fatalf("open %s to drop its pages: %v", path, err)
	}
	defer func() { _ = unix.Close(fd) }()
	if err := unix.Fadvise(fd, 0, 0, unix.FADV_DONTNEED); err != nil {
		b.Fatalf("drop the pages of %s: %v", path, err)
	}
}

func BenchmarkStallCursorThemeMiss(b *testing.B) {
	theme := testenv.CursorTheme(b)
	file := filepath.Join(os.Getenv("LYS_WM_TEST_XCURSOR_PATH"), "Vanilla-DMZ", "cursors", "left_ptr")
	shapes := []struct {
		name string
		px   int
		cold bool
	}{
		{"native-24", 24, false},
		{"native-24-cold", 24, true},
		{"resampled-30", 30, false},
		{"resampled-36", 36, false},
		{"resampled-36-cold", 36, true},
		{"resampled-72", 72, false},
	}
	for _, name := range []string{"soft", "vulkan"} {
		benchRenderer(b, name, func(b *testing.B, r render.Renderer) {
			for _, s := range shapes {
				b.Run(s.name, func(b *testing.B) {
					l, err := loop.New()
					if err != nil {
						b.Fatal(err)
					}
					defer l.Close()
					c := &Compositor{
						loop:         l,
						cursors:      CursorConfig{Theme: theme, Size: s.px},
						cursorLoader: loadCursorImage,
						renderer:     r,
						pointers:     map[cursorKey]*cursorTexture{},
						report:       func(err error) { b.Error(err) },
					}
					stalls := make([]time.Duration, 0, 1024)
					landings := make([]time.Duration, 0, 1024)
					b.ReportAllocs()
					for b.Loop() {
						for _, ct := range c.pointers {
							if err := ct.tex.Destroy(); err != nil {
								b.Fatal(err)
							}
						}
						clear(c.pointers)
						if s.cold {
							dropPageCache(b, file)
						}
						at := time.Now()
						if _, err := c.cursorTextureAt(xcursor.ShapeDefault, s.px); err != nil {
							b.Fatal(fmt.Errorf("the %s cursor: %w", s.name, err))
						}
						stalls = append(stalls, time.Since(at))
						c.offLoopWork.Wait()
						if err := l.Post(func() error {
							l.Stop()
							return nil
						}); err != nil {
							b.Fatal(err)
						}
						if err := l.Run(); err != nil {
							b.Fatal(err)
						}
						if _, ok := c.pointers[cursorKey{xcursor.ShapeDefault, s.px}]; !ok {
							b.Fatal("the themed cursor never landed")
						}
						landings = append(landings, time.Since(at))
					}
					reportLatenciesAs(b, "stall-", stalls)
					reportLatenciesAs(b, "landed-", landings)
				})
			}
		})
	}
}
