package widget

import (
	"bytes"
	"fmt"
	"image"
	"maps"
	"path/filepath"
	"slices"
	"sync"

	"github.com/stubbedev/lys/lib/icons"
	"github.com/stubbedev/lys/lib/lru"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/style"
)

type cssImage struct {
	icon      *render.Icon
	file      styleFile
	published bool
}

type cssImageCache struct {
	imgs *lru.Cache[string, cssImage]
}

const cssImageBudget = 32 << 20

var cssImages = newCSSImageCache(cssImageBudget)

func newCSSImageCache(budget int) cssImageCache {
	return cssImageCache{imgs: lru.NewEvicting(budget, func(path string, _ cssImage) { unwatchImage(path) })}
}

var (
	imageFilesMu sync.Mutex
	imageFiles   = map[string]styleFile{}
)

func unwatchImage(path string) {
	imageFilesMu.Lock()
	defer imageFilesMu.Unlock()
	delete(imageFiles, path)
}

func watchImage(f styleFile) {
	watchMu.Lock()
	defer watchMu.Unlock()
	imageFilesMu.Lock()
	imageFiles[f.path] = f
	imageFilesMu.Unlock()
	rearmWatchLocked()
}

func watchedImageDirsLocked(dirs []string) []string {
	imageFilesMu.Lock()
	defer imageFilesMu.Unlock()
	for path := range imageFiles {
		dirs = append(dirs, filepath.Dir(path))
	}
	return dirs
}

type cssImageKey string

type cssImageWatchKey struct{}

type cssImageReload struct {
	was styleFile
	img cssImage
	err error
}

func cssImagesChanged() {
	imageFilesMu.Lock()
	files := slices.Collect(maps.Values(imageFiles))
	imageFilesMu.Unlock()
	if len(files) == 0 {
		return
	}
	var reloads []cssImageReload
	l := currentLoop()
	fx := effectsOf(l)
	loadAsset(cssImageWatchKey{}, l, func() {
		for _, f := range files {
			if fx.changed(f) {
				reloads = append(reloads, fx.reloadCSSImage(f))
			}
		}
	}, func() {
		applied := false
		for _, r := range reloads {
			applied = applyCSSImageReload(r) || applied
		}
		if applied {
			bumpStyleGen("css image")
		}
	})
}

func (fx assetEffects) reloadCSSImage(was styleFile) cssImageReload {
	img, err := fx.readCSSImage(was.path)
	img.published = true
	return cssImageReload{was: was, img: img, err: err}
}

// readCSSImage is the image at path and the file it was read from, for
// the watch to hear it change: one that does not decode still names its
// file, and one whose file is unknown is shown and not watched.
func (fx assetEffects) readCSSImage(path string) (cssImage, error) {
	file, statErr := fx.stat(path)
	icon, err := fx.decodeCSSImage(path)
	if err == nil {
		err = statErr
	}
	return cssImage{icon: icon, file: file}, err
}

func applyCSSImageReload(r cssImageReload) bool {
	path := r.was.path
	imageFilesMu.Lock()
	current := imageFiles[path] == r.was
	if current {
		delete(imageFiles, path)
	}
	imageFilesMu.Unlock()
	if !current {
		return false
	}
	if r.err != nil {
		style.Warn(fmt.Sprintf("url(%s): %v", path, r.err))
	}
	if r.img.file.path == "" {
		return cssImages.imgs.Remove(path)
	}
	if _, cached := cssImages.imgs.Get(path); !cached {
		return false
	}
	cssImages.imgs.Put(path, r.img, cssImageCost(path, r.img.icon))
	watchImage(r.img.file)
	return true
}

// bgImageFor is the decoded image of a url() file, nil while it decodes
// and for one that does not load: the box then paints its background
// color alone. It reads nothing: the restyle that saw the url asked for
// the file, and a file the budget evicted since is asked for again for
// the widget painting, which paints again once it lands.
func bgImageFor(path string) *render.Icon {
	if path == "" {
		return nil
	}
	img, ok := cssImages.imgs.Get(path)
	if !ok {
		if n := shapingNode.Load(); n != nil {
			requestCSSImage(path, n)
		}
		return nil
	}
	return img.icon
}

func (c *cssImageCache) settled(path string) bool {
	img, ok := c.imgs.Get(path)
	return ok && img.published
}

func (c *cssImageCache) decode(fx assetEffects, path string) error {
	var err error
	c.imgs.Fetch(path, func() (cssImage, int) {
		var img cssImage
		img, err = fx.readCSSImage(path)
		return img, cssImageCost(path, img.icon)
	})
	return err
}

func (c *cssImageCache) publish(path string) bool {
	img, ok := c.imgs.Get(path)
	if !ok {
		return false
	}
	if img.published {
		return true
	}
	img.published = true
	c.imgs.Put(path, img, cssImageCost(path, img.icon))
	if img.file.path != "" {
		watchImage(img.file)
	}
	return true
}

func cssImageCost(path string, icon *render.Icon) int {
	if icon == nil {
		return len(path)
	}
	w, h := icon.Size()
	return w * h * 4
}

func requestCSSImage(path string, n *node) {
	if path == "" {
		return
	}
	if cssImages.settled(path) {
		return
	}
	l := currentLoop()
	var owed func()
	if n != nil && l != nil {
		owed = owe(n)
	}
	loadCSSImage(path, n, l, owed)
}

func loadCSSImage(path string, n *node, l *eventLoop, owed func()) {
	var failed error
	fx := effectsOf(l)
	loadAsset(cssImageKey(path), l, func() {
		failed = cssImages.decode(fx, path)
	}, func() {
		if !cssImages.publish(path) {
			loadCSSImage(path, n, l, owed)
			return
		}
		if failed != nil {
			style.Warn(fmt.Sprintf("url(%s): %v", path, failed))
		}
		if owed != nil {
			owed()
		}
		if n != nil && l != nil {
			n.Invalidate()
		}
	})
}

// decodeCSSImage reads and decodes a url() file at its natural size,
// capped; it reads only its argument, so it may run off the loop.
func (fx assetEffects) decodeCSSImage(path string) (*render.Icon, error) {
	data, err := fx.read(path, cssImageLimit)
	if err != nil {
		return nil, err
	}
	w, h := 256, 256
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width > 0 {
		w, h = min(cfg.Width, 2048), min(cfg.Height, 2048)
	}
	return icons.DecodeImage(data, path, w, h, render.StrokeRegular)
}

const cssImageLimit = 64 << 20

func (n *node) requestStyleImages(v *style.Values) {
	for _, src := range v.Bg.Images {
		requestCSSImage(src.URL, n)
	}
	requestCSSImage(v.Mask.Image.URL, n)
	requestCSSImage(v.BorderImage.Source.URL, n)
}

func (n *node) requestPseudoImages() {
	if n.pseudo == nil {
		return
	}
	for i := range n.pseudo {
		pv := &n.pseudo[i]
		n.requestStyleImages(pv)
		requestCSSImage(pv.ContentURL, n)
	}
}
