// Package thumbnail makes and reads the thumbnails of files for every
// surface that shows them, all with lys's own decoders: the
// freedesktop thumbnail cache, pictures decoded in process within a
// decode budget and turned as their EXIF orientation says, documents
// drawn by lys-docthumb in a child process of its own, and videos'
// frames decoded in process; at most Workers at once, into rasters held
// off the Go heap. Nothing but lys-docthumb is ever run.
package thumbnail

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/memory-go"
	"golang.org/x/image/draw"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/imagedecode"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/offheap"
)

// maxSourceBytes skips raster images too large to decode for a
// thumbnail.
const maxSourceBytes = 32 << 20

// Workers is how many thumbnails a Thumbnailer makes at once, and
// DecodeBudget how many bytes of source pixels their decodes hold at
// once by default: two 24-megapixel JPEGs, or one progressive one.
const (
	Workers      = 4
	DecodeBudget = 96 << 20
)

// ErrTooLarge is a raster source past the size a thumbnail is decoded
// from.
var ErrTooLarge = errors.New("thumbnail: image too large to thumbnail")

// ErrNone is a file with no cached thumbnail, nothing to make one with,
// or a fresh record that making one failed. The reasons nothing makes
// one are errors that are ErrNone too.
var ErrNone = errors.New("thumbnail: no thumbnail")

// The reasons a file has no thumbnail to make, each ErrNone: lys
// decodes no file of its type, no GPU here decodes its video (the codec
// on the device, or Vulkan at all), it holds no video track, or the
// document helper is not installed.
var (
	ErrNoDecoder  = fmt.Errorf("%w: lys decodes no file of this type", ErrNone)
	ErrVideoOnGPU = fmt.Errorf("%w: no GPU here decodes the video", ErrNone)
	ErrNoVideo    = fmt.Errorf("%w: the file holds no video track", ErrNone)
	ErrNoHelper   = fmt.Errorf("%w: %s is not installed", ErrNone, dochelper.Program)
)

// rasterExts are the extensions of the image types decoded in process.
var rasterExts = imagedecode.Extensions()

// isRaster reports an image decoded in process, by extension.
func isRaster(path string) bool {
	return slices.Contains(rasterExts, strings.ToLower(strings.TrimPrefix(filepath.Ext(path), ".")))
}

// Raster is a thumbnail whose pixels its Thumbnailer holds off the Go
// heap, drawn by its identity; the Thumbnailer's Free frees them.
type Raster struct {
	Image render.StillImage
	pix   memory.Slice[byte]
}

// Config is what a Thumbnailer runs with: the decode budget it shares,
// how long lys-docthumb runs (and a video's frame decodes on the GPU),
// where lys-docthumb is installed, the database whose lineage says which
// types are documents, the environment whose cache home holds the
// freedesktop thumbnail cache and whose GPU decodes video, and the
// clock a document's current time (a date field) is read from. An empty
// DocumentHelper is the running program's lys-docthumb as
// dochelper.Beside finds it, next to the program or in
// <prefix>/libexec/<program>/; a set one must be an absolute path to a
// file called dochelper.Program. Every other field must be set; Defaults
// makes one.
type Config struct {
	Budget         *Budget
	RunTimeout     time.Duration
	DocumentHelper string
	MIME           *mime.Database
	Env            xdg.Env
	Now            func() time.Time
}

// Defaults is the Config of a session with env and db: a budget of
// DecodeBudget bytes of its own, DefaultRunTimeout, and the running
// program's lys-docthumb, and the wall clock.
func Defaults(env xdg.Env, db *mime.Database) Config {
	return Config{Budget: NewBudget(DecodeBudget), RunTimeout: DefaultRunTimeout, MIME: db, Env: env, Now: time.Now}
}

// Thumbnailer makes thumbnails off the loop: at most Workers at once,
// their decodes within its budget, into rasters it holds.
type Thumbnailer struct {
	core *core
}

// core is what a Thumbnailer holds: mem the rasters it makes, decodes
// the pixels of the pictures it decodes them from. decode opens a
// raster image as small as keeps both its sides at least side pixels,
// store writes a cache file whole, the document helper (found on first use)
// runs for at most runTimeout each, and frames reads a video's keyframe
// back from the GPU within it.
type core struct {
	mem        memory.Shared
	decodes    memory.Shared
	workers    chan struct{}
	budget     *Budget
	decode     func(ctx context.Context, path string, side int) (imagedecode.Scaled, error)
	store      func(path string, data []byte) error
	runTimeout time.Duration
	mime       *mime.Database
	now        func() time.Time
	// cacheRoot is the freedesktop thumbnail cache, "" when the
	// environment names no cache home.
	cacheRoot string
	documents func() (docHelper, error)
	frames    keyframes
}

// New is a Thumbnailer as cfg says, finding lys-docthumb on first use.
// Without it documents have no thumbnail (ErrNoHelper), and why is
// logged once. A cfg missing a field it must have panics.
func New(cfg Config) *Thumbnailer {
	switch {
	case cfg.Budget == nil:
		panic("thumbnail: a Thumbnailer needs a decode budget")
	case cfg.RunTimeout <= 0:
		panic(fmt.Sprintf("thumbnail: a Thumbnailer needs a positive run timeout, not %v", cfg.RunTimeout))
	case cfg.MIME == nil:
		panic("thumbnail: a Thumbnailer needs a MIME database")
	case cfg.Env == nil:
		panic("thumbnail: a Thumbnailer needs an environment")
	case cfg.Now == nil:
		panic("thumbnail: a Thumbnailer needs a clock")
	}
	env := cfg.Env
	c := &core{
		workers: make(chan struct{}, Workers), budget: cfg.Budget,
		store: storeThumbnail, runTimeout: cfg.RunTimeout, mime: cfg.MIME, now: cfg.Now,
		cacheRoot: cacheRootOf(env),
		frames:    newGPUWorker(func() (*gpu.Device, error) { return gpu.Open(env) }, gpuIdle),
	}
	c.decode = func(ctx context.Context, path string, side int) (imagedecode.Scaled, error) {
		return imagedecode.OpenAtLeast(ctx, &c.decodes, path, side)
	}
	c.documents = sync.OnceValues(func() (docHelper, error) {
		h, err := newDocHelper(cfg.DocumentHelper)
		if err != nil {
			log.Printf("thumbnail: documents have no thumbnails, as %s is not run: %v", dochelper.Program, err)
			return docHelper{}, fmt.Errorf("%w: %w", ErrNoHelper, err)
		}
		return h, nil
	})
	return &Thumbnailer{core: c}
}

// Square is the file's thumbnail as an exact px square, centre-cropped
// to fill (every thumbnail is the same size, so rows align whatever the
// source's aspect ratio). It is the one the freedesktop cache holds for
// it; else, unless a fresh fail entry says making one failed before,
// one made with lys's own decoders (make), written to the cache for
// every app and the next reader. It
// waits its turn among the workers and for its decode's bytes in the
// budget, and gives up with ctx's error once ctx is done. The caller
// frees the result.
func (th *Thumbnailer) Square(ctx context.Context, path, mimeType string, px int) (Raster, error) {
	var out Raster
	err := th.withWorker(ctx, func() error {
		src, err := th.source(ctx, path, mimeType, px)
		if err != nil {
			return err
		}
		out, err = th.squareCrop(src.img, px)
		return errors.Join(err, src.free())
	})
	return out, err
}

// Fit is the file's image fitted into a w x h box, its aspect kept and
// never scaled up, and the source's pixel size as shown: a raster image
// decoded in process whole within the budget, else the thumbnail the cache holds or
// one made at the box's size (whose source size is not known). The
// caller frees the result.
func (th *Thumbnailer) Fit(ctx context.Context, path, mimeType string, w, h int) (Raster, image.Point, error) {
	var out Raster
	var size image.Point
	err := th.withWorker(ctx, func() error {
		var src source
		var err error
		inProcess := decodesInProcess(path)
		if inProcess {
			var info os.FileInfo
			var pic made
			if info, err = os.Stat(path); err == nil {
				pic, err = th.core.decodePicture(ctx, path, info, max(w, h))
			}
			src, size = source{img: pic.img, held: pic.held}, pic.size
			inProcess = !errors.Is(err, imagedecode.ErrNeedsHelper)
		}
		if !inProcess {
			src, err = th.source(ctx, path, mimeType, flavorFor(max(w, h)).px)
		}
		if err != nil {
			return err
		}
		out, err = th.fitRaster(src.img, w, h)
		return errors.Join(err, src.free())
	})
	return out, size, err
}

// Image is the file's thumbnail fitted into a px square, its aspect
// kept, on the Go heap: the one the cache holds, else one made as Square
// makes it.
func (th *Thumbnailer) Image(ctx context.Context, path, mimeType string, px int) (image.Image, error) {
	var out image.Image
	err := th.withWorker(ctx, func() error {
		src, err := th.source(ctx, path, mimeType, px)
		if err != nil {
			return err
		}
		b := src.img.Bounds()
		dst := image.NewRGBA(image.Rectangle{Max: FitSize(b, px, px)})
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src.img, b, draw.Src, nil)
		out = dst
		return src.free()
	})
	return out, err
}

// File is the cache file holding the file's thumbnail of at least px
// where there is one, else the one made as Square makes it and written
// there. Without a cache directory to write to there is no such file:
// ErrNone.
func (th *Thumbnailer) File(ctx context.Context, path, mimeType string, px int) (string, error) {
	var out string
	err := th.withWorker(ctx, func() error {
		src, err := th.source(ctx, path, mimeType, px)
		if err != nil {
			return err
		}
		if src.file == "" {
			return errors.Join(ErrNone, src.free())
		}
		out = src.file
		return src.free()
	})
	return out, err
}

// withWorker runs fn once a worker is free, or gives up with ctx's
// error once ctx is done.
func (th *Thumbnailer) withWorker(ctx context.Context, fn func() error) error {
	select {
	case th.core.workers <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-th.core.workers }()
	return fn()
}

// source is an image a thumbnail is made from, the cache file holding
// it ("" for none), and the pixels off the Go heap img lies in, which
// free frees (none for an image on the heap).
type source struct {
	img  image.Image
	file string
	held imagedecode.Decoded
}

func (s source) free() error { return s.held.Free() }

// source is the image a thumbnail of px is made from: the one the
// cache holds, else, unless a fresh fail entry says making one failed
// before, the one make makes, written to the cache fitted to px's size.
// A failure is recorded unless it is ctx's, ErrTooLarge or ErrNone.
func (th *Thumbnailer) source(ctx context.Context, path, mimeType string, px int) (source, error) {
	info, err := os.Stat(path)
	if err != nil {
		return source{}, err
	}
	tc, err := cacheFor(th.core.cacheRoot, path, info)
	if err != nil {
		return source{}, err
	}
	return th.sourceIn(ctx, tc, mimeType, px, func() (string, os.FileInfo, error) { return path, info, nil })
}

// Remote is a file on a network location as its listing states it:
// its URI, which keys its thumbnail in the cache as the spec says, its
// modification time and size, and Fetch, which makes a local copy of
// it to make a thumbnail from, only once the cache holds none.
type Remote struct {
	URI      string
	Modified time.Time
	Size     int64
	Fetch    func(ctx context.Context) (string, error)
}

// SquareRemote is the thumbnail of the file r states as Square makes
// one: the cache's under r's URI, else one made from the copy r
// fetches and written there for the next reader.
func (th *Thumbnailer) SquareRemote(ctx context.Context, r Remote, mimeType string, px int) (Raster, error) {
	var out Raster
	err := th.withWorker(ctx, func() error {
		src, err := th.sourceIn(ctx, cacheOf(th.core.cacheRoot, r.URI, r.Modified, r.Size), mimeType, px, func() (string, os.FileInfo, error) {
			path, err := r.Fetch(ctx)
			if err != nil {
				return "", nil, err
			}
			info, err := os.Stat(path)
			return path, info, err
		})
		if err == nil {
			out, err = th.squareCrop(src.img, px)
		}
		return err
	})
	return out, err
}

// sourceIn is source for the file at tc's place in the cache, which
// local reaches on the local disk once one must be made.
func (th *Thumbnailer) sourceIn(ctx context.Context, tc thumbCache, mimeType string, px int, local func() (string, os.FileInfo, error)) (source, error) {
	if img, file, err := tc.lookup(px); err == nil {
		return source{img: img, file: file}, nil
	}
	if tc.failed() {
		return source{}, ErrNone
	}
	path, info, err := local()
	if err != nil {
		return source{}, err
	}
	flavor := flavorFor(px)
	m, err := th.core.make(ctx, path, info, mimeType, flavor.px)
	if err != nil {
		if ctx.Err() == nil && !errors.Is(err, ErrTooLarge) && !errors.Is(err, ErrNone) {
			th.writeFail(tc)
		}
		return source{}, err
	}
	if tc.root == "" {
		return source{img: m.img, held: m.held}, nil
	}
	if err := th.cache(tc, m, flavor); err != nil {
		log.Printf("thumbnail: caching the thumbnail of %s: %v", tc.uri, err)
		return source{img: m.img, held: m.held}, nil
	}
	return source{img: m.img, file: tc.path(flavor.dir), held: m.held}, nil
}

// made is a thumbnail's image, its source's pixel size as shown, zero
// where it is not known, and the pixels off the Go heap img lies in.
type made struct {
	img  image.Image
	size image.Point
	held imagedecode.Decoded
}

// Makes reports whether th makes thumbnails of the file at path of
// mimeType: a raster image, a document lys-docthumb draws (as
// dochelper.ReadsFile says, by th's MIME database), a picture it
// decodes (imagedecode.ConfinedTypes) or a 3D model it draws
// (dochelper.ModelFile), a video.
func (th *Thumbnailer) Makes(path, mimeType string) bool {
	return isRaster(path) || th.core.byHelper(path, mimeType) || isVideo(mimeType)
}

// byHelper reports whether lys-docthumb makes the thumbnail of the file
// at path of mimeType: a document it draws, a picture it alone decodes,
// or a 3D model it draws (dochelper.ModelFile).
func (c *core) byHelper(path, mimeType string) bool {
	return dochelper.ReadsFile(c.mime, path, mimeType) || IsConfined(c.mime, mimeType) || dochelper.ModelFile(c.mime, path, mimeType)
}

// IsConfined reports whether files of mimeType, by db's lineage, are
// pictures decoded only in lys-docthumb (imagedecode.ConfinedTypes).
func IsConfined(db *mime.Database, mimeType string) bool {
	return slices.ContainsFunc(imagedecode.ConfinedTypes(), func(t string) bool { return db.IsA(mimeType, t) })
}

// Picture is the picture at path, of a type decoded only in lys-docthumb
// (IsConfined), as it decodes it, of at most maxPixels pixels, into the
// raster alloc makes (dochelper.DecodePicture): run within th's run
// timeout. Without the helper it is ErrNoHelper.
func (th *Thumbnailer) Picture(ctx context.Context, path string, maxPixels int, alloc func(w, h int) (*image.RGBA, error)) (*image.RGBA, error) {
	h, err := th.core.documents()
	if err != nil {
		return nil, err
	}
	return dochelper.DecodePicture(ctx, h.path, dochelper.Picture{Input: path, MaxPixels: maxPixels}, th.core.runTimeout, alloc)
}

// ModelPicture is the 3D model at path (dochelper.ModelFile) as the
// helper draws it seen as view, of at most maxPixels pixels, into the
// raster alloc makes, as Picture is.
func (th *Thumbnailer) ModelPicture(ctx context.Context, path string, view dochelper.ModelView, maxPixels int, alloc func(w, h int) (*image.RGBA, error)) (*image.RGBA, error) {
	h, err := th.core.documents()
	if err != nil {
		return nil, err
	}
	return dochelper.DecodePicture(ctx, h.path, dochelper.Picture{Input: path, View: view, MaxPixels: maxPixels}, th.core.runTimeout, alloc)
}

// make makes the file's thumbnail at size with lys's own decoders: a
// raster image decoded in process, a document of a type lys-docthumb
// thumbnails or a picture it alone decodes, or a raster image whose
// colour profile only it converts by (imagedecode.ErrNeedsHelper),
// made by it, a video's frame decoded in process. Any other file is
// ErrNoDecoder.
func (c *core) make(ctx context.Context, path string, info os.FileInfo, mimeType string, size int) (made, error) {
	if decodesInProcess(path) {
		m, err := c.decodePicture(ctx, path, info, size)
		if !errors.Is(err, imagedecode.ErrNeedsHelper) {
			return m, err
		}
	}
	switch {
	case isRaster(path) || c.byHelper(path, mimeType):
		h, err := c.documents()
		if err != nil {
			return made{}, err
		}
		return h.thumbnail(ctx, c, path, size)
	case isVideo(mimeType):
		return c.videoFrame(ctx, path, size)
	}
	return made{}, ErrNoDecoder
}

// decodesInProcess reports whether the file at path is a raster image
// decoded in process: one whose colour profile, if any, package icc
// converts by.
func decodesInProcess(path string) bool {
	return isRaster(path) && !imagedecode.NeedsHelperFile(path)
}

// decodePicture decodes a raster image within the byte budget, no
// smaller than a box side square holds and as small as its format
// decodes, as its EXIF orientation shows it: a picture stored turned or
// mirrored is first scaled to fit the box, then turned upright.
func (c *core) decodePicture(ctx context.Context, path string, info os.FileInfo, box int) (made, error) {
	if info.Size() > maxSourceBytes {
		return made{}, ErrTooLarge
	}
	pic, err := c.decodeWithin(ctx, path, box)
	if err != nil {
		return made{}, err
	}
	orient := imagedecode.Orientation(path)
	if orient == exif.TopLeft {
		return made{img: pic.Image, size: pic.Size, held: pic.Decoded}, nil
	}
	b := pic.Image.Bounds()
	stored := image.NewRGBA(image.Rectangle{Max: FitSize(b, box, box)})
	draw.ApproxBiLinear.Scale(stored, stored.Rect, pic.Image, b, draw.Src, nil)
	if err := pic.Free(); err != nil {
		return made{}, fmt.Errorf("thumbnail: freeing the decode of %s: %w", path, err)
	}
	w, h := orient.Size(stored.Rect.Dx(), stored.Rect.Dy())
	shown := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := orient.Draw(shown, stored); err != nil {
		return made{}, fmt.Errorf("thumbnail: turning %s upright: %w", path, err)
	}
	sw, sh := orient.Size(pic.Size.X, pic.Size.Y)
	return made{img: shown, size: image.Pt(sw, sh)}, nil
}

// decodeWithin decodes the image file at path, no smaller than side on
// either side, once the bytes its whole decode takes are free in the
// budget: a scaled decode of a progressive JPEG still holds every
// coefficient while it runs.
func (c *core) decodeWithin(ctx context.Context, path string, side int) (imagedecode.Scaled, error) {
	need, err := imagedecode.DecodeBytes(path)
	if err != nil {
		return imagedecode.Scaled{}, err
	}
	release, err := c.budget.Acquire(ctx, need)
	if err != nil {
		return imagedecode.Scaled{}, err
	}
	defer release()
	return c.decode(ctx, path, side)
}

// cache writes m, fitted to flavor, as the file's thumbnail there.
func (th *Thumbnailer) cache(tc thumbCache, m made, flavor thumbSize) error {
	sourceRect := image.Rectangle{Max: m.size}
	if b := m.img.Bounds(); b.Dx() <= flavor.px && b.Dy() <= flavor.px {
		return th.encodeAndStore(tc, m.img, sourceRect, flavor)
	}
	fitted, err := th.fitRaster(m.img, flavor.px, flavor.px)
	if err != nil {
		return err
	}
	err = th.encodeAndStore(tc, fitted.Image, sourceRect, flavor)
	return errors.Join(err, th.Free(fitted))
}

func (th *Thumbnailer) encodeAndStore(tc thumbCache, img image.Image, source image.Rectangle, flavor thumbSize) error {
	data, err := tc.encode(img, source)
	if err != nil {
		return err
	}
	return th.core.store(tc.path(flavor.dir), data)
}

// FitSize is the size b scales to inside a w x h box, its aspect kept
// and never larger than b.
func FitSize(b image.Rectangle, w, h int) image.Point {
	if b.Dx() <= w && b.Dy() <= h {
		return b.Size()
	}
	if b.Dx()*h >= b.Dy()*w {
		return image.Pt(w, max(1, b.Dy()*w/b.Dx()))
	}
	return image.Pt(max(1, b.Dx()*h/b.Dy()), h)
}

// fitRaster is src scaled into a w x h box as FitSize says.
func (th *Thumbnailer) fitRaster(src image.Image, w, h int) (Raster, error) {
	size := FitSize(src.Bounds(), w, h)
	dst, pix, err := offheap.NewRGBA(&th.core.mem, size.X, size.Y)
	if err != nil {
		return Raster{}, err
	}
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	return Raster{Image: render.NewStillImage(dst), pix: pix}, nil
}

// writeFail records that no thumbnail could be made for the file as
// it is now, so no reader tries again until it changes.
func (th *Thumbnailer) writeFail(tc thumbCache) {
	if tc.root == "" {
		return
	}
	data, err := tc.encode(image.NewRGBA(image.Rect(0, 0, 1, 1)), image.Rectangle{})
	if err == nil {
		err = th.core.store(tc.failPath(), data)
	}
	if err != nil {
		log.Printf("thumbnail: recording the failed thumbnail of %s: %v", tc.uri, err)
	}
}

// squareCrop scales the largest centred square of src to px.
func (th *Thumbnailer) squareCrop(src image.Image, px int) (Raster, error) {
	dst, pix, err := offheap.NewRGBA(&th.core.mem, px, px)
	if err != nil {
		return Raster{}, err
	}
	b := src.Bounds()
	side := min(b.Dx(), b.Dy())
	crop := image.Rect(0, 0, side, side).Add(b.Min).Add(image.Pt((b.Dx()-side)/2, (b.Dy()-side)/2))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, crop, draw.Src, nil)
	return Raster{Image: render.NewStillImage(dst), pix: pix}, nil
}

// Free frees the rasters' pixels; nothing may draw them any more.
func (th *Thumbnailer) Free(rasters ...Raster) error {
	pix := make([]memory.Slice[byte], len(rasters))
	for i, r := range rasters {
		pix[i] = r.pix
	}
	return offheap.Free(&th.core.mem, pix...)
}

// Live is how many rasters th and its views made that are not freed.
func (th *Thumbnailer) Live() int { return th.core.mem.Stats().Live }
