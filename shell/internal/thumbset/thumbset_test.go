package thumbset

import (
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/thumbnail"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/internal/handoff"
	"github.com/stubbedev/lys/ui/widget"
)

type loop struct {
	mu      sync.Mutex
	queue   []func()
	work    sync.WaitGroup
	handoff handoff.Handoffs
	forgot  []render.ImageID
}

func (l *loop) invoke(fn func()) {
	l.mu.Lock()
	l.queue = append(l.queue, fn)
	l.mu.Unlock()
}

func (l *loop) pump() {
	for {
		l.work.Wait()
		l.mu.Lock()
		q := l.queue
		l.queue = nil
		l.mu.Unlock()
		if len(q) == 0 {
			return
		}
		for _, fn := range q {
			fn()
		}
	}
}

func newSet(t *testing.T) (*Set, *loop, *thumbnail.Thumbnailer) {
	t.Helper()
	t.Setenv(xdg.CacheHomeEnv, t.TempDir())
	th := thumbnail.New(thumbnail.Defaults(xdg.OS, mime.Load(xdg.OS.DataSearchPath())))
	l := &loop{}
	s := New(Deps{
		Thumbnailer: th, Invoke: l.invoke, Spawn: l.work.Go, Work: &l.handoff,
		ForgetImage: func(id render.ImageID) { l.forgot = append(l.forgot, id) },
		Shown:       func() []Key { return nil },
		DevicePx:    func(px int) int { return px },
	}, 1<<20)
	t.Cleanup(func() {
		s.Release()
		l.pump()
		l.handoff.Close()
	})
	return s, l, th
}

func photo(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(png.Encode(f, image.NewRGBA(image.Rect(0, 0, 40, 30))), f.Close()); err != nil {
		t.Fatal(err)
	}
	return path
}

func square(ctx context.Context, th *thumbnail.Thumbnailer, path string, px int) (thumbnail.Raster, error) {
	return th.Square(ctx, path, mediatype.PNG, px)
}

// A cell shows its icon until the thumbnail lands, then the thumbnail;
// a file without one keeps its icon for good, and is looked up once.
func TestACellShowsItsThumbnailOnceItLandsAndItsIconWithoutOne(t *testing.T) {
	s, l, _ := newSet(t)
	cases := []struct {
		name    string
		path    string
		picture bool
	}{
		{"picture", photo(t), true},
		{"missing", filepath.Join(t.TempDir(), "gone.png"), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var shown widget.Widget
			key := Key{Path: c.path, Px: 32}
			first := s.Thumb(key, "image-x-generic", func(w widget.Widget) { shown = w }, func(ctx context.Context, th *thumbnail.Thumbnailer, px int) (thumbnail.Raster, error) {
				return square(ctx, th, c.path, px)
			})
			if _, ok := first.(*Slot); !ok {
				t.Fatalf("before its lookup landed the cell shows %T, want its icon's slot", first)
			}
			l.pump()
			_, isPicture := shown.(*Picture)
			if isPicture != c.picture {
				t.Errorf("after the lookup the cell shows %T, want a picture %v", shown, c.picture)
			}
			if r, landed := s.Found(key); !landed || (r != nil) != c.picture {
				t.Errorf("the set holds %v (landed %v), want a thumbnail %v", r, landed, c.picture)
			}
			again := s.Thumb(key, "image-x-generic", func(widget.Widget) {}, nil)
			if _, isSlot := again.(*Slot); isSlot {
				t.Error("a cell built again looks its file up again")
			}
		})
	}
}

// A thumbnail that finished after its set ended is freed instead of
// held.
func TestAThumbnailLandingAfterItsSetEndedIsFreed(t *testing.T) {
	s, _, th := newSet(t)
	path := photo(t)
	late, err := square(context.Background(), th, path, 32)
	if err != nil {
		t.Fatal(err)
	}
	s.End()
	s.land(&job{key: Key{Path: path, Px: 32}, stop: func() {}}, late, nil)
	if s.Len() != 0 {
		t.Error("a thumbnail that finished after its set ended landed")
	}
	if live := th.Live(); live != 0 {
		t.Errorf("the late thumbnail is still allocated (%d)", live)
	}
}
