// Package helped decodes pictures as package imagedecode does, and
// those it leaves to lys-docthumb (imagedecode.ErrNeedsHelper: a
// colour profile of tables, CMYK or Lab, a CMYK TIFF) through the helper
// beside the running program, which converts their colours.
package helped

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"os"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/imagedecode"
)

// Open decodes the picture at path as imagedecode.Open does, or through
// lys-docthumb where it needs it.
func Open(path string) (image.Image, error) {
	return open(dochelper.Locate, path)
}

// Decode decodes picture bytes as imagedecode.Decode does, or through
// lys-docthumb where they need it, from a private file they are written
// to for its run.
func Decode(data []byte) (image.Image, error) {
	return decode(dochelper.Locate, data)
}

// locate finds lys-docthumb, "" asking for the running program's own.
type locate func(path string) (string, error)

func open(helper locate, path string) (image.Image, error) {
	img, err := imagedecode.Open(path)
	if !errors.Is(err, imagedecode.ErrNeedsHelper) {
		return img, err
	}
	return viaHelper(helper, path)
}

func decode(helper locate, data []byte) (image.Image, error) {
	img, err := imagedecode.Decode(data)
	if !errors.Is(err, imagedecode.ErrNeedsHelper) {
		return img, err
	}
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

// viaHelper is the picture at path as lys-docthumb decodes it, of at
// most dochelper.MaxPictureBytes of pixels.
func viaHelper(helper locate, path string) (image.Image, error) {
	exe, err := helper("")
	if err != nil {
		return nil, fmt.Errorf("%s needs %s, which is not found: %w", path, dochelper.Program, err)
	}
	return dochelper.DecodePicture(context.Background(), exe, path, dochelper.MaxPictureBytes/4, dochelper.RequestTimeout, func(w, h int) (*image.RGBA, error) {
		return image.NewRGBA(image.Rect(0, 0, w, h)), nil
	})
}
