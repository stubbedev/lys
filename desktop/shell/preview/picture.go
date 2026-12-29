package preview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/image/draw"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/imagedecode"
	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	uidoc "github.com/stubbedev/lys/ui/document"
)

// Memory is a picture held in memory rather than in a file, as a copied
// one is: the name its preview shows it by ("" for none), and Read,
// which gives its encoded bytes off the loop when it loads.
type Memory struct {
	Name string
	Read func() ([]byte, error)
}

// markdownPictures decodes the pictures a Markdown file shows, from the
// folder the file is in, within the pictures' budget: one off the loop
// with the file itself, so the document it makes holds them.
type markdownPictures struct {
	ctx  context.Context
	dir  string
	pics *Pictures
	free []func()
}

// resolve fills in the pixels of the pictures in blocks, in place,
// those of the blocks the quotes and lists in them hold too, leaving a
// picture it cannot have its description alone.
func (m *markdownPictures) resolve(blocks []uidoc.Block) { resolvePictures(blocks, m.load) }

// resolvePictures fills in the pictures in blocks, and in the blocks the
// quotes and lists among them hold, with what load gives for each one's
// destination.
func resolvePictures(blocks []uidoc.Block, load func(destination string) (image.Image, image.Point)) {
	for i, b := range blocks {
		switch b := b.(type) {
		case uidoc.Picture:
			b.Image, b.Size = load(b.Destination)
			blocks[i] = b
		case uidoc.Gallery:
			for k, one := range b.Pictures {
				b.Pictures[k].Image, b.Pictures[k].Size = load(one.Destination)
			}
		case uidoc.Quote:
			resolvePictures(b.Blocks, load)
		case uidoc.List:
			for _, item := range b.Items {
				resolvePictures(item.Blocks, load)
			}
		}
	}
}

// load decodes the picture destination names in the folder the Markdown
// file is in: nil and no size for one this preview does not read (a
// destination with a scheme, which it never fetches) and for one that
// does not decode.
func (m *markdownPictures) load(destination string) (image.Image, image.Point) {
	path := localPicture(m.dir, destination)
	if path == "" {
		return nil, image.Point{}
	}
	need, err := imagedecode.DecodeBytes(path)
	if err != nil {
		return nil, image.Point{}
	}
	c := m.pics.hold(m.ctx, decoding{info: Info{Type: mediatype.AnyImage}, name: path, need: need, orient: func() exif.Orientation { return imagedecode.Orientation(path) }, decode: func() (imagedecode.Decoded, error) {
		return imagedecode.OpenOffHeap(&m.pics.mem, path)
	}})
	if c.renderer != Image || c.picture.img == nil {
		return nil, image.Point{}
	}
	if c.picture.free != nil {
		m.free = append(m.free, c.picture.free)
	}
	if c.picture.orient == exif.TopLeft {
		return c.picture.img, c.picture.size
	}
	turned, err := upright(c.picture.img, c.picture.orient, c.picture.size)
	if err != nil {
		log.Printf("preview: turning %s upright: %v", path, err)
		return nil, image.Point{}
	}
	return turned, c.picture.size
}

// release lets go of the pictures decoded, once nothing draws them.
func (m *markdownPictures) release() {
	release := slices.Clip(m.free)
	m.free = nil
	render.Retire(func() {
		for _, free := range release {
			free()
		}
	})
}

// localPicture is the path destination names in the folder dir, "" for
// a destination that is no local file: one with a scheme (an http or
// data URL, say), which a preview never fetches.
func localPicture(dir, destination string) string {
	if destination == "" || strings.HasPrefix(destination, "//") {
		return ""
	}
	path := destination
	if u, err := url.Parse(destination); err == nil {
		if u.Scheme != "" {
			return ""
		}
		if u.Path != "" {
			path = u.Path
		}
	}
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(dir, path)
}

// shownFile is a file a view shows: its path, or a picture in memory's
// name, and what the view says of it.
type shownFile struct {
	path string
	info Info
}

// loadPicture decodes the picture f whole within the budget, an
// animated GIF, APNG, AVIF or HEIF as every frame of its animation, in
// the orientation its file records, a stand-in fitting fit first.
func loadPicture(ctx context.Context, p *Pictures, f shownFile, fit image.Point) Content {
	path, info := f.path, f.info
	orient := func() exif.Orientation { return imagedecode.Orientation(path) }
	need, animated, err := fileAnimationBytes(path)
	if err != nil {
		return failed(info, Unreadable, err)
	}
	if animated {
		return p.hold(ctx, decoding{info: info, name: path, need: need + info.Size, orient: orient, decode: func() (imagedecode.Decoded, error) {
			data, err := os.ReadFile(path) //nolint:gosec // the file being previewed
			if err != nil {
				return imagedecode.Decoded{}, err
			}
			return decodeAnimation(data)
		}})
	}
	if need, err = imagedecode.DecodeBytes(path); err != nil {
		return failed(info, Undecodable, err)
	}
	full := func() (imagedecode.Decoded, error) { return imagedecode.OpenOffHeap(&p.mem, path) }
	d := decoding{info: info, name: path, need: need, orient: orient, decode: full}
	if c, ok := p.holdStandIn(ctx, d, fit); ok {
		return c
	}
	return p.hold(ctx, d)
}

// loadConfined is the picture f of a type decoded only in
// lys-docthumb (thumbnail.IsConfined), or one it alone converts
// (imagedecode.ErrNeedsHelper), as src's thumbnailer has the helper
// decode it, shown as orient says (a confined type comes as it shows), of at most as many pixels as the budget holds: read
// into a raster off the Go heap once the budget holds its bytes. Without
// a thumbnailer, or a helper, it does not decode.
func loadConfined(ctx context.Context, src Sources, f shownFile, orient exif.Orientation) Content {
	path := f.path
	return loadHelped(ctx, src, helped{path: path, info: f.info, orient: orient, decode: func(maxPixels int, alloc func(w, h int) (*image.RGBA, error)) (*image.RGBA, error) {
		return src.Thumbnails.Picture(ctx, dochelper.Picture{Input: path, MaxPixels: maxPixels}, alloc)
	}})
}

// helped is a picture the helper makes: the file at path, what the view
// says of it, how it is turned, and the decode that has the helper make
// it, of at most maxPixels pixels, into the raster alloc makes.
type helped struct {
	path   string
	info   Info
	orient exif.Orientation
	decode func(maxPixels int, alloc func(w, h int) (*image.RGBA, error)) (*image.RGBA, error)
}

// loadHelped is pic as the helper makes it, of at most as many pixels
// as the budget holds, into a raster off the Go heap once the budget
// holds its bytes, turned as pic says. Without a thumbnailer to run the
// helper it does not decode.
func loadHelped(ctx context.Context, src Sources, pic helped) Content {
	path, info, orient, decode := pic.path, pic.info, pic.orient, pic.decode
	if src.Thumbnails == nil {
		return failed(info, Undecodable, fmt.Errorf("preview: %s is decoded by %s, which nothing runs here", path, dochelper.Program))
	}
	p := src.Pictures
	var dec imagedecode.Decoded
	release := func() {}
	alloc := func(w, h int) (*image.RGBA, error) {
		r, err := p.budget.Acquire(ctx, 4*int64(w)*int64(h))
		if err != nil {
			return nil, err
		}
		d, img, err := imagedecode.OffHeapRGBA(&p.mem, w, h)
		if err != nil {
			r()
			return nil, err
		}
		dec, release = d, r
		return img, nil
	}
	free := func() {
		if err := dec.Free(); err != nil {
			log.Printf("preview: freeing the picture of %s: %v", path, err)
		}
		release()
	}
	maxPixels := int(min(p.budget.Total(), dochelper.MaxPictureBytes) / 4)
	img, err := decode(maxPixels, alloc)
	switch {
	case errors.Is(err, dochelper.ErrTooLarge):
		free()
		return failed(info, TooLarge, err)
	case err != nil:
		free()
		return failed(info, Undecodable, err)
	}
	w, h := orient.Size(img.Rect.Dx(), img.Rect.Dy())
	return Content{info: info, renderer: Image, picture: picture{img: img, orient: orient, size: image.Pt(w, h), free: free}}
}

// holdStandIn shows the picture d names, a file, first as a quick
// downscaled decode (imagedecode.OpenStandIn) for a view fitting it
// into fit, d's decode decoding the picture itself once the stand-in
// shows; the budget holds both. false when the picture has no quicker
// decode, or its stand-in failed, and hold decodes it whole.
func (p *Pictures) holdStandIn(ctx context.Context, d decoding, fit image.Point) (Content, bool) {
	info, name, orient, full := d.info, d.name, d.orient, d.decode
	need := d.need + d.need/4
	if need > p.budget.Total() {
		return Content{}, false
	}
	release, err := p.budget.Acquire(ctx, need)
	if err != nil {
		return failed(info, Unreadable, err), true
	}
	stand, ok, err := imagedecode.OpenStandIn(&p.mem, name, fit)
	if err != nil || !ok {
		if err != nil {
			log.Printf("preview: a quick decode of %s: %v", name, err)
		}
		release()
		return Content{}, false
	}
	o := orient()
	w, h := o.Size(stand.Size.X, stand.Size.Y)
	r := &refinement{decode: full, stored: stand.Size}
	free := func() {
		if err := errors.Join(stand.Free(), r.release()); err != nil {
			log.Printf("preview: freeing the picture of %s: %v", name, err)
		}
		release()
	}
	return Content{info: info, renderer: Image, picture: picture{img: stand.Image, orient: o, size: image.Pt(w, h), free: free, refine: r}}, true
}

// loadMemory decodes page of the picture m holds as loadPictureFile
// decodes a file's, its type the format its bytes are in.
func loadMemory(ctx context.Context, src Sources, m Memory, page int) Content {
	data, err := m.Read()
	if err != nil {
		return failed(Info{Type: mediatype.AnyImage}, Unreadable, fmt.Errorf("preview: reading the picture %q: %w", m.Name, err))
	}
	info := Info{Type: mediatype.AnyImage, Size: int64(len(data))}
	b := pictureBytes{name: m.Name, r: bytes.NewReader(data), size: info.Size}
	if page > 0 {
		return b.counted(b.loadPage(ctx, src, info, page))
	}
	return b.counted(loadWholeMemory(ctx, src, shownFile{path: m.Name, info: info}, data))
}

// loadWholeMemory decodes the picture data holds, named as f, whole, as
// loadPicture decodes a file.
func loadWholeMemory(ctx context.Context, src Sources, f shownFile, data []byte) Content {
	name, info := f.path, f.info
	orient := func() exif.Orientation { return imagedecode.OrientationOf(data, name) }
	if imagedecode.NeedsHelper(bytes.NewReader(data)) {
		return loadWrittenConfined(ctx, src, bytes.NewReader(data), info, orient())
	}
	mimeType, need, err := imagedecode.MeasureData(data)
	if err != nil {
		return failed(info, Undecodable, fmt.Errorf("preview: the picture %q: %w", name, err))
	}
	info.Type, info.Description = mimeType, src.MIME.Comment(mimeType)
	animation, animated, err := imagedecode.AnimationBytes(bytes.NewReader(data))
	if err != nil {
		return failed(info, Undecodable, fmt.Errorf("preview: the picture %q: %w", name, err))
	}
	if animated {
		return src.Pictures.hold(ctx, decoding{info: info, name: name, need: animation, orient: orient, decode: func() (imagedecode.Decoded, error) {
			return decodeAnimation(data)
		}})
	}
	c := src.Pictures.hold(ctx, decoding{info: info, name: name, need: need, orient: orient, decode: func() (imagedecode.Decoded, error) {
		img, err := imagedecode.Decode(data)
		return imagedecode.Decoded{Image: img}, err
	}})
	if errors.Is(c.err, imagedecode.ErrNeedsHelper) {
		return loadWrittenConfined(ctx, src, bytes.NewReader(data), info, orient())
	}
	return c
}

// loadWrittenConfined is the picture picture writes as loadConfined has
// the helper decode it, from a private file it is written to for the
// run, shown as orient says.
func loadWrittenConfined(ctx context.Context, src Sources, picture io.WriterTo, info Info, orient exif.Orientation) Content {
	path, remove, err := writePrivate(picture)
	if err != nil {
		return failed(info, Unreadable, err)
	}
	defer remove()
	return loadConfined(ctx, src, shownFile{path: path, info: info}, orient)
}

// writePrivate writes what w writes to a private file, for the helper
// to read, which remove removes.
func writePrivate(w io.WriterTo) (path string, remove func(), err error) {
	f, err := os.CreateTemp("", "lys-preview-")
	if err != nil {
		return "", nil, fmt.Errorf("preview: a file for the helper to read: %w", err)
	}
	remove = func() {
		if err := os.Remove(f.Name()); err != nil {
			log.Printf("preview: removing %s: %v", f.Name(), err)
		}
	}
	if _, err := w.WriteTo(f); err != nil {
		remove()
		return "", nil, errors.Join(fmt.Errorf("preview: writing %s for the helper: %w", f.Name(), err), f.Close())
	}
	if err := f.Close(); err != nil {
		remove()
		return "", nil, fmt.Errorf("preview: writing %s for the helper: %w", f.Name(), err)
	}
	return f.Name(), remove, nil
}

// fileAnimationBytes is what decoding every frame of the animation at
// path holds, false when it is no animation.
func fileAnimationBytes(path string) (int64, bool, error) {
	f, err := os.Open(path) //nolint:gosec // the file being previewed
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = f.Close() }()
	need, animated, err := imagedecode.AnimationBytes(f)
	if err != nil {
		return 0, false, fmt.Errorf("preview: %s: %w", path, err)
	}
	return need, animated, nil
}

// decodeAnimation decodes an animated GIF, APNG, AVIF or HEIF on the Go heap,
// every frame composited.
func decodeAnimation(data []byte) (imagedecode.Decoded, error) {
	img, err := imagedecode.DecodeAnimation(data)
	return imagedecode.Decoded{Image: img}, err
}

// decoding is one picture to decode within the budget: what the view
// says of it, the name it goes by in messages, the bytes its decode
// takes, how its file says it is turned, and the decode.
type decoding struct {
	info   Info
	name   string
	need   int64
	orient func() exif.Orientation
	decode func() (imagedecode.Decoded, error)
}

// hold decodes d once the bytes its decode takes are free in the
// budget, and shows it turned as its file says. A picture past the
// whole budget is TooLarge, and one that does not decode Undecodable;
// either holds nothing.
func (p *Pictures) hold(ctx context.Context, d decoding) Content {
	info, name, need, orient, decode := d.info, d.name, d.need, d.orient, d.decode
	if need > p.budget.Total() {
		return failed(info, TooLarge, fmt.Errorf("preview: %s decodes to %d bytes, past the %d the budget holds", name, need, p.budget.Total()))
	}
	release, err := p.budget.Acquire(ctx, need)
	if err != nil {
		return failed(info, Unreadable, err)
	}
	dec, err := decode()
	if err != nil {
		release()
		return failed(info, Undecodable, fmt.Errorf("preview: decoding %s: %w", name, err))
	}
	o := orient()
	b := dec.Image.Bounds()
	w, h := o.Size(b.Dx(), b.Dy())
	free := func() {
		if err := dec.Free(); err != nil {
			log.Printf("preview: freeing the picture of %s: %v", name, err)
		}
		release()
	}
	return Content{info: info, renderer: Image, picture: picture{img: dec.Image, orient: o, size: image.Pt(w, h), free: free}}
}

// upright is a copy of img, stored turned as orient says, the way up it
// shows, scaled down to stay within fit.
func upright(img image.Image, orient exif.Orientation, fit image.Point) (*image.RGBA, error) {
	b := img.Bounds()
	w, h := orient.Size(fit.X, fit.Y)
	stored := image.NewRGBA(image.Rectangle{Max: render.FitSize(b, w, h)})
	draw.ApproxBiLinear.Scale(stored, stored.Rect, img, b, draw.Src, nil)
	if orient == exif.TopLeft {
		return stored, nil
	}
	w, h = orient.Size(stored.Rect.Dx(), stored.Rect.Dy())
	shown := image.NewRGBA(image.Rect(0, 0, w, h))
	return shown, orient.Draw(shown, stored)
}
