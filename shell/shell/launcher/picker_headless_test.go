package launcher

import (
	"context"
	"image"
	"image/png"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/thumbnail"
	"github.com/stubbedev/lys/desktop/thumbnail/thumbnailtest"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/app"

	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/internal/keytest"
	"github.com/stubbedev/lys/shell/internal/launcheripc"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
	"github.com/stubbedev/lys/shell/shell/quicklook"
)

// headlessWalls makes real thumbnails of real files; what it was told is
// read on the loop.
type headlessWalls struct {
	images   []string
	thumbs   *thumbnail.Thumbnailer
	previews []string
	ended    int
}

func (w *headlessWalls) Images() ([]string, error) { return w.images, nil }
func (w *headlessWalls) Shown(string) string       { return w.images[0] }
func (w *headlessWalls) Preview(p, _ string) error { w.previews = append(w.previews, p); return nil }
func (w *headlessWalls) EndPreview()               { w.ended++ }
func (w *headlessWalls) Commit(_, _ string, saved func(error)) error {
	saved(nil)
	return nil
}

func (w *headlessWalls) LoadThumbnail(path string) (image.Image, error) {
	return w.thumbs.Image(context.Background(), path, "", thumbnail.LargePx)
}

// On a real compositor the picker draws its grid with real thumbnails,
// previews where the arrow keys leave the selection, and Esc ends the
// preview; a second picker reads every thumbnail from the cache.
func TestHeadlessPickerPreviewsAndReadsItsThumbnailsBack(t *testing.T) {
	dir := t.TempDir()
	var images []string
	for i := range 6 {
		path := filepath.Join(dir, "wall"+string(rune('a'+i))+".png")
		img := image.NewRGBA(image.Rect(0, 0, 640, 360))
		for p := range img.Pix {
			img.Pix[p] = uint8(p*(i+1)) | 0x0f
		}
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		f.Close()
		images = append(images, path)
	}
	t.Setenv("XDG_CACHE_HOME", dir)
	walls := &headlessWalls{images: images, thumbs: thumbnail.New(thumbnail.Defaults(xdg.OS, mime.Load(xdg.OS.DataSearchPath())))}
	cfg := config.Defaults()
	sheet := apptheme.New(cfg).Sheet
	a := apptest.Run(t)
	font, err := app.Font("sans", 14)
	if err != nil {
		t.Fatal(err)
	}
	var layers []*app.LayerWindow
	s := New(systemEdges(Deps{
		MIME:      mime.Load(xdg.OS.DataSearchPath()),
		Getenv:    os.Getenv,
		Emoji:     modes.EmojiTable(os.Getenv),
		Now:       time.Now,
		Invoke:    a.Invoke,
		FileIcons: widgets.NewFileIcons(a.Invoke),
		After: func(d time.Duration, fn func()) func() {
			tm := time.AfterFunc(d, func() { a.Invoke(fn) })
			return func() { tm.Stop() }
		},
		Config: func() *config.Config { return cfg },
		Open: func(c app.LayerConfig) (Window, error) {
			w, err := a.NewLayer(c)
			layers = append(layers, w)
			return w, err
		},
		Font:          font,
		Sheet:         sheet,
		QuickLook:     quicklook.Of(a, sheet, func() *app.Output { return nil }),
		Wallpapers:    walls,
		FocusedOutput: func() (string, bool) { return "HEADLESS-1", true },
	}))
	open := func(id uint64) <-chan launcheripc.ServerFrame {
		mode := WallpaperMode
		sess, reply := launcheripc.NewSession(id, launcheripc.SessionOptions{Mode: &mode}, false, nil)
		s.Open(sess)
		return reply
	}
	reply := open(1)
	kb := keytest.Dial(t, a)
	keytest.AwaitFocus(t, a)
	apptest.Until(t, a, "every thumbnail", func() bool { return s.picker != nil && len(s.picker.cache.byKey) == len(images) })
	layer := apptest.On(a, func() *app.LayerWindow { return layers[len(layers)-1] })
	apptest.Drawn(t, a, layer.HostSurface(), func() { s.picker.frame.root.Invalidate() })
	first := thumbnailtest.Cached(t, dir, "large")
	if len(first) != len(images) {
		t.Errorf("the first picker cached %d thumbnails, want %d", len(first), len(images))
	}
	kb.Tap(keytest.Right)
	apptest.Until(t, a, "the preview", func() bool { return slices.Equal(walls.previews, images[1:2]) })
	kb.Tap(keytest.Escape)
	if f := apptest.Answer(t, "the reply", reply); f.Type != launcheripc.FrameCancelled {
		t.Errorf("escape answered %+v", f)
	}
	if ended := apptest.On(a, func() int { return walls.ended }); ended != 1 {
		t.Errorf("the preview ended %d times, want 1", ended)
	}

	reply = open(2)
	keytest.AwaitFocus(t, a)
	apptest.Until(t, a, "every thumbnail again", func() bool { return s.picker != nil && len(s.picker.cache.byKey) == len(images) })
	if again := thumbnailtest.Cached(t, dir, "large"); !maps.Equal(again, first) {
		t.Errorf("the second picker cached %v, the first %v: it made thumbnails again", again, first)
	}
	kb.Tap(keytest.Escape)
	apptest.Answer(t, "the second reply", reply)
}
