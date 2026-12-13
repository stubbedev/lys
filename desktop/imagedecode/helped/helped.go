// Package helped decodes pictures as package imagedecode does, and
// those it leaves to lys-docthumb (imagedecode.ErrNeedsHelper: a
// colour profile of tables, CMYK or Lab, a CMYK TIFF) through the helper
// beside the running program, which converts their colours; either
// turned as the picture's EXIF orientation shows it.
package helped

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"log"
	"os"

	"github.com/stubbedev/lys/lib/exif"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/imagedecode"
)

// Open decodes the picture at path as imagedecode.Open does, or through
// lys-docthumb where it needs it, turned as it shows.
func Open(path string) (image.Image, error) {
	return open(dochelper.Locate, path)
}

// Decode decodes picture bytes as imagedecode.Decode does, or through
// lys-docthumb where they need it, from a private file they are written
// to for its run, turned as they show.
func Decode(data []byte) (image.Image, error) {
	return decode(dochelper.Locate, data)
}

// locate finds lys-docthumb, "" asking for the running program's own.
type locate func(path string) (string, error)

func open(helper locate, path string) (image.Image, error) {
	img, o, err := imagedecode.OpenWithOrientation(path)
	if errors.Is(err, imagedecode.ErrNeedsHelper) {
		img, err = viaHelper(helper, path)
	}
	if err != nil {
		return nil, err
	}
	return shown(img, o)
}

func decode(helper locate, data []byte) (image.Image, error) {
	img, err := imagedecode.Decode(data)
	if errors.Is(err, imagedecode.ErrNeedsHelper) {
		img, err = decodeViaHelper(helper, data)
	}
	if err != nil {
		return nil, err
	}
	return shown(img, imagedecode.OrientationOf(data, fmt.Sprintf("a picture of %d bytes", len(data))))
}

// decodeViaHelper is the picture data holds as lys-docthumb decodes it,
// from a private file it is written to for the run.
func decodeViaHelper(helper locate, data []byte) (image.Image, error) {
	f, err := os.CreateTemp("", "lys-picture-")
	if err != nil {
		return nil, fmt.Errorf("a file for %s to decode a picture from: %w", dochelper.Program, err)
	}
	defer func() {
		if err := os.Remove(f.Name()); err != nil {
			log.Printf("helped: removing %s: %v", f.Name(), err)
		}
	}()
	if _, err := f.Write(data); err != nil {
		return nil, errors.Join(fmt.Errorf("writing %s for %s: %w", f.Name(), dochelper.Program, err), f.Close())
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("writing %s for %s: %w", f.Name(), dochelper.Program, err)
	}
	return viaHelper(helper, f.Name())
}

// shown is img, stored as o says, as it shows: itself where it is
// stored so, else turned or mirrored into a new raster.
func shown(img image.Image, o exif.Orientation) (image.Image, error) {
	if o == exif.TopLeft {
		return img, nil
	}
	b := img.Bounds()
	src := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(src, src.Rect, img, b.Min, draw.Src)
	w, h := o.Size(b.Dx(), b.Dy())
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := o.Draw(dst, src); err != nil {
		return nil, fmt.Errorf("turning the picture as it shows: %w", err)
	}
	return dst, nil
}

// viaHelper is the picture at path as lys-docthumb decodes it, of at
// most dochelper.MaxPictureBytes of pixels.
func viaHelper(helper locate, path string) (image.Image, error) {
	exe, err := helper("")
	if err != nil {
		return nil, fmt.Errorf("%s needs %s, which is not found: %w", path, dochelper.Program, err)
	}
	return dochelper.DecodePicture(context.Background(), exe, dochelper.Picture{Input: path, MaxPixels: dochelper.MaxPictureBytes / 4}, dochelper.RequestTimeout, func(w, h int) (*image.RGBA, error) {
		return image.NewRGBA(image.Rect(0, 0, w, h)), nil
	})
}
