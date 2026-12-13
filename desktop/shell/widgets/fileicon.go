package widgets

import (
	"errors"
	"io/fs"
	"log"
	"path/filepath"
	"sync"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// maxFileIconDecodes bounds the preloads running at once, so a dead mount holds a
// few goroutines rather than one per icon.
const maxFileIconDecodes = 4

// FileIcon is an icon file to show: Path at Size logical pixels, showing
// Fallback, a theme name or "" for nothing, until Path is decoded.
type FileIcon struct {
	Path, Fallback string
	Size           int
}

// FileIcons shows icon files decoded off the loop, delivering each through
// post: at most maxFileIconDecodes decode at once, and a file several icons
// wait on at one scale decodes once for all of them.
type FileIcons struct {
	loads *fileIconLoads
	post  func(func())
}

type fileIconKey struct {
	path  string
	size  int
	scale render.DeviceScale
}

type fileIconLoads struct {
	slots   chan struct{}
	mu      sync.Mutex
	waiters map[fileIconKey][]func()
}

// NewFileIcons is file icons delivered through post, which runs a function
// on the loop from any goroutine.
func NewFileIcons(post func(func())) *FileIcons {
	return &FileIcons{
		loads: &fileIconLoads{slots: make(chan struct{}, maxFileIconDecodes), waiters: map[fileIconKey][]func(){}},
		post:  post,
	}
}

// Through is f delivering through post instead: the same decodes, so a file
// both ask for decodes once.
func (f *FileIcons) Through(post func(func())) *FileIcons {
	return &FileIcons{loads: f.loads, post: post}
}

// Icon is an icon showing icon's fallback until its file has been decoded
// off the loop at its tree's scale, so no paint reads the file. A file that
// would paint nothing (missing, a FIFO or device, undecodable) keeps the
// fallback. ready runs on the loop once the file shows; it may be nil.
func (f *FileIcons) Icon(icon FileIcon, ready func()) *widget.Icon {
	w := widget.NewThemeIconFallback(icon.Fallback, icon.Size)
	show := func() {
		w.SetThemeName(icon.Path)
		if ready != nil {
			ready()
		}
	}
	go f.post(func() { f.showAtScale(w, icon, show) })
	return w
}

// AppIcon is a desktop entry's Icon= value as an icon: a file decoded
// off the loop when the value is a path, else the theme name with GTK's
// app icon fallbacks; nil when the entry names none.
func (f *FileIcons) AppIcon(name string, size int) *widget.Icon {
	if name == "" {
		return nil
	}
	if filepath.IsAbs(name) {
		return f.Icon(FileIcon{Path: name, Size: size}, nil)
	}
	return widget.NewThemeIconFallback(name, size)
}

// showAtScale shows icon's file in w once it is decoded at the scale w's
// tree presents at, so its first paint there decodes nothing; a widget in
// no scaled tree yet is decoded at 1x, which tells whether it paints at all.
func (f *FileIcons) showAtScale(w *widget.Icon, icon FileIcon, show func()) {
	scale := deviceScaleOf(w)
	if scale.Num == 0 {
		scale = render.DeviceScale{Num: 1, Denom: 1}
	}
	f.loads.request(fileIconKey{path: icon.Path, size: icon.Size, scale: scale}, func() {
		f.post(func() {
			if now := deviceScaleOf(w); now.Num != 0 && now != scale && !widget.ThemeIconPreloaded(icon.Path, icon.Size, now.Num, now.Denom) {
				f.showAtScale(w, icon, show)
				return
			}
			show()
		})
	})
}

func deviceScaleOf(w *widget.Icon) render.DeviceScale {
	num, denom := widget.DeviceScaleOf(w)
	return render.DeviceScale{Num: num, Denom: denom}
}

func (l *fileIconLoads) request(key fileIconKey, done func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	waiters, running := l.waiters[key]
	l.waiters[key] = append(waiters, done)
	if !running {
		go l.load(key)
	}
}

func (l *fileIconLoads) load(key fileIconKey) {
	l.slots <- struct{}{}
	err := widget.PreloadThemeIcon(key.path, key.size, key.scale.Num, key.scale.Denom)
	<-l.slots
	l.mu.Lock()
	waiters := l.waiters[key]
	delete(l.waiters, key)
	l.mu.Unlock()
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("icon: %v", err)
		}
		return
	}
	for _, done := range waiters {
		done()
	}
}
