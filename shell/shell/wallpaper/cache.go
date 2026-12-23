package wallpaper

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/identity"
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

func programFile() string {
	path, err := os.Executable()
	if err != nil {
		log.Printf("wallpaper: every login draws the built-in wallpaper: %v", err)
		return ""
	}
	return path
}

// cacheKey is what the cache keeps key's raster under. The built-in
// wallpaper is made from the program that draws it, so another version of
// the program draws its own.
func cacheKey(key rasterKey, program string) rastercache.Key {
	path := key.path
	if path == builtinWallpaper {
		path = program
	}
	return rastercache.Key{Path: path, Variant: []string{
		string(key.fit), strconv.Itoa(key.box.w), strconv.Itoa(key.box.h), strconv.FormatFloat(key.box.scale, 'g', -1, 64),
	}}
}

func loadRaster(c *rastercache.Cache, mem *memory.Shared, key rasterKey, kept rastercache.Key) (*raster, error) {
	stored, err := c.Find(kept)
	if stored == nil || err != nil {
		return nil, err
	}
	if size := stored.Size(); size.X > key.box.w || size.Y > key.box.h {
		return nil, errors.Join(fmt.Errorf("its cached raster is %v, larger than the %dx%d output", size, key.box.w, key.box.h), stored.Close())
	}
	img, pix, err := stored.Read(mem)
	if err != nil {
		return nil, errors.Join(err, stored.Close())
	}
	return &raster{image: render.NewStillImage(img), scale: widget.ImageScaleDown, pix: pix, again: stored}, nil
}

// storeRaster writes r, made from the file source identifies, to c as key
// and returns what reads it back: nil when c holds another raster by then.
func storeRaster(c *rastercache.Cache, key rastercache.Key, r *raster, source rastercache.Source) (rastercache.Reader, error) {
	if err := c.Store(key, source, r.image.RGBA); err != nil {
		return nil, err
	}
	stored, err := c.Find(key)
	if stored == nil || err != nil {
		return nil, err
	}
	if stored.Size() != r.size() {
		return nil, stored.Close()
	}
	return stored, nil
}
