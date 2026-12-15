package wallpaper

import (
	"errors"
	"fmt"
	"log"
	"strconv"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/offheap"
	"github.com/stubbedev/lys/desktop/rastercache"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

func openRasterCache() *rastercache.Cache {
	c, err := rastercache.Open(identity.Name, "wallpaper")
	if err != nil {
		log.Printf("wallpaper: every login decodes the wallpaper: %v", err)
		return nil
	}
	return c
}

func cacheKey(key rasterKey) rastercache.Key {
	return rastercache.Key{Path: key.path, Variant: []string{
		string(key.fit), strconv.Itoa(key.box.w), strconv.Itoa(key.box.h), strconv.FormatFloat(key.box.scale, 'g', -1, 64),
	}}
}

func loadRaster(c *rastercache.Cache, mem *memory.Shared, key rasterKey) (*raster, error) {
	img, pix, err := c.Load(mem, cacheKey(key))
	if img == nil || err != nil {
		return nil, err
	}
	if size := img.Rect.Size(); size.X > key.box.w || size.Y > key.box.h {
		return nil, errors.Join(fmt.Errorf("its cached raster is %v, larger than the %dx%d output", size, key.box.w, key.box.h), offheap.Free(mem, pix))
	}
	return &raster{image: render.NewStillImage(img), scale: widget.ImageScaleDown, pix: pix}, nil
}
