package widget

import (
	"bytes"
	"fmt"
	"image"

	"github.com/stubbedev/lys/lib/icons"
	"github.com/stubbedev/lys/lib/lru"
	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/internal/style"
)

type cssImage struct {
	icon      *render.Icon
	published bool
}

type cssImageCache struct {
	imgs *lru.Cache[string, cssImage]
}

const cssImageBudget = 32 << 20

var cssImages = cssImageCache{imgs: lru.New[string, cssImage](cssImageBudget)}

type cssImageKey string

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

func (c *cssImageCache) settled(path string) (*render.Icon, bool) {
	img, ok := c.imgs.Get(path)
	return img.icon, ok && img.published
}

func (c *cssImageCache) decode(path string) error {
	var err error
	c.imgs.Fetch(path, func() (cssImage, int) {
		var icon *render.Icon
		icon, err = decodeCSSImage(path)
		return cssImage{icon: icon}, cssImageCost(path, icon)
	})
	return err
}

func (c *cssImageCache) publish(path string) bool {
	img, ok := c.imgs.Get(path)
	if !ok {
		return false
	}
	img.published = true
	c.imgs.Put(path, img, cssImageCost(path, img.icon))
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
	if _, ok := cssImages.settled(path); ok {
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
	loadAsset(cssImageKey(path), l, func() {
		failed = cssImages.decode(path)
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
func decodeCSSImage(path string) (*render.Icon, error) {
	data, err := readAssetFile(path, cssImageLimit)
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
