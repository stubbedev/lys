package compositor

import (
	"image"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"

	"github.com/stubbedev/lys/wm/internal/render"
)

type blockedWriter struct {
	entered, release chan struct{}
	rows             []byte
	closed           bool
}

func (w *blockedWriter) Write(f func(data []byte, stride int) error) error {
	close(w.entered)
	<-w.release
	return f(w.rows, 4)
}

func (w *blockedWriter) Close() error {
	w.closed = true
	return nil
}

func TestCancelReturnsWhileACopyIsStuckOnClientMemory(t *testing.T) {
	w := &blockedWriter{entered: make(chan struct{}), release: make(chan struct{}), rows: make([]byte, 16)}
	r := &asyncRead{c: &Compositor{}}
	pix := []byte{1, 2, 3, 4, 1, 2, 3, 4, 1, 2, 3, 4, 1, 2, 3, 4}
	copied := make(chan error, 1)
	go func() {
		copied <- r.copyRows(w, render.Pixels{Data: pix, Stride: 4}, render.Region{image.Rect(0, 0, 1, 4)})
	}()
	<-w.entered
	cancelled := make(chan struct{})
	go func() {
		r.cancel()
		close(cancelled)
	}()
	waittest.For(t, cancelled, "cancel to return while the copy is stuck in Write")
	close(w.release)
	if err := <-copied; err != nil {
		t.Fatal(err)
	}
	if !w.closed {
		t.Fatal("the mapping was not released")
	}
	for i, b := range w.rows {
		if b != 0 {
			t.Fatalf("byte %d was written after the read was cancelled", i)
		}
	}
}

func TestACaptureCopiesOnlyTheRegionItUpdates(t *testing.T) {
	src := make([]byte, 4*4*4)
	for i := range src {
		src[i] = byte(i + 1)
	}
	dst := make([]byte, 4*4*4)
	n := copyRegion(render.Pixels{Data: dst, Stride: 16}, render.Pixels{Data: src, Stride: 16}, render.Region{image.Rect(1, 1, 3, 2), image.Rect(0, 3, 1, 4)}, func() bool { return false })
	if n != 12 {
		t.Fatalf("copied %d bytes, want 12", n)
	}
	for y := range 4 {
		for x := range 4 {
			in := image.Pt(x, y).In(image.Rect(1, 1, 3, 2)) || image.Pt(x, y).In(image.Rect(0, 3, 1, 4))
			for b := range 4 {
				i := y*16 + x*4 + b
				if want := map[bool]byte{true: src[i], false: 0}[in]; dst[i] != want {
					t.Fatalf("byte %d of pixel %d,%d is %d, want %d", b, x, y, dst[i], want)
				}
			}
		}
	}
}

func TestACaptureCopiesWhatItsUpdateNames(t *testing.T) {
	size := image.Pt(4, 4)
	src := make([]byte, 4*size.X*size.Y)
	for _, tc := range []struct {
		name   string
		update captureUpdate
		want   uint64
	}{
		{"nothing changed", damageUpdate{}, 0},
		{"an emptied damage list", damageUpdate{sinceBuffer: render.Region{}}, 0},
		{"one rect", damageUpdate{sinceBuffer: render.Region{image.Rect(1, 1, 3, 2)}}, 8},
		{"the whole buffer", wholeUpdate{}, uint64(len(src))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dst := make([]byte, len(src))
			if n := copyRegion(render.Pixels{Data: dst, Stride: 4 * size.X}, render.Pixels{Data: src, Stride: 4 * size.X}, tc.update.copied(size), func() bool { return false }); n != tc.want {
				t.Fatalf("copied %d bytes, want %d", n, tc.want)
			}
		})
	}
}

func TestAKeptCaptureTargetRepaintsWhatChangedSinceItsLastCapture(t *testing.T) {
	size := image.Pt(4, 4)
	since := render.Region{image.Rect(0, 0, 1, 1)}
	if got := (damageUpdate{sinceCapture: since, sinceBuffer: render.Region{image.Rect(0, 0, 2, 2)}}).refreshed(size); !slices.Equal(got, since) {
		t.Fatalf("a damaged update refreshes %v, want %v", got, since)
	}
	if got := (damageUpdate{}).refreshed(size); len(got) != 0 {
		t.Fatalf("an update with no damage refreshes %v, want nothing", got)
	}
	if got, want := (wholeUpdate{}).refreshed(size), (render.Region{image.Rectangle{Max: size}}); !slices.Equal(got, want) {
		t.Fatalf("a whole update refreshes %v, want %v", got, want)
	}
}
