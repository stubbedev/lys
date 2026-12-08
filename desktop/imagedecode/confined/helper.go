package confined

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"os"

	xdraw "golang.org/x/image/draw"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/imagedecode"
)

// maxPictureFile bounds the bytes of a picture the helper reads whole.
const maxPictureFile = 1 << 30

// thumbnailPixels bounds the pixels of a picture decoded for its
// thumbnail.
const thumbnailPixels = 1 << 26

// headBytes is how much of a file IsFile reads to tell its format: an X
// bitmap's width define lies in its first lines.
const headBytes = 256

// IsFile reports whether the file at path begins a picture of a format
// the package decodes.
func IsFile(path string) (bool, error) {
	f, err := os.Open(path) //nolint:gosec // the input a helper's command line names
	if err != nil {
		return false, fmt.Errorf("%s: %w", dochelper.Program, err)
	}
	defer f.Close()
	head := make([]byte, headBytes)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return false, fmt.Errorf("%s: reading %s: %w", dochelper.Program, path, err)
	}
	return Is(head[:n]), nil
}

// DecodeFile decodes the picture at path, of at most maxPixels pixels,
// to fit a square of side (0 its full size, as DecodeToFit), its
// failures told as the helper's (dochelper.ErrTooLarge, ErrUnsupported,
// ErrDamaged).
func DecodeFile(path string, maxPixels, side int) (*image.NRGBA, error) {
	data, err := readPicture(path)
	if err != nil {
		return nil, err
	}
	return decodeData(data, maxPixels, side)
}

// readPicture is the bytes of the picture file at path, within
// maxPictureFile.
func readPicture(path string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // the input a helper's command line names
	if err != nil {
		return nil, fmt.Errorf("%s: %w", dochelper.Program, err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxPictureFile+1))
	if err != nil {
		return nil, fmt.Errorf("%s: reading %s: %w", dochelper.Program, path, err)
	}
	if len(data) > maxPictureFile {
		return nil, fmt.Errorf("%w: %s is more than %d bytes", dochelper.ErrTooLarge, path, maxPictureFile)
	}
	return data, nil
}

// decodeData is DecodeFile of a picture's bytes.
func decodeData(data []byte, maxPixels, side int) (*image.NRGBA, error) {
	img, err := DecodeToFit(data, maxPixels, side)
	switch {
	case errors.Is(err, ErrTooLarge):
		return nil, fmt.Errorf("%w: %w", dochelper.ErrTooLarge, err)
	case errors.Is(err, ErrUnknown), errors.Is(err, ErrUnsupported), errors.Is(err, ErrNoPreview):
		return nil, fmt.Errorf("%w: %w", dochelper.ErrUnsupported, err)
	case err != nil:
		return nil, fmt.Errorf("%w: %w", dochelper.ErrDamaged, err)
	}
	if n, ok := img.(*image.NRGBA); ok {
		return n, nil
	}
	n := image.NewNRGBA(img.Bounds())
	draw.Draw(n, n.Bounds(), img, img.Bounds().Min, draw.Src)
	return n, nil
}

// Answer answers a picture request: the picture decoded and its pixels
// written (dochelper.WritePixels). The helper caps its memory to
// req.Memory first.
func Answer(req dochelper.PictureRequest) error {
	img, err := DecodeFile(req.Input, req.MaxPixels, 0)
	if err != nil {
		return err
	}
	f, err := os.Create(req.Output)
	if err != nil {
		return fmt.Errorf("%s: %w", dochelper.Program, err)
	}
	return errors.Join(dochelper.WritePixels(f, img), f.Close())
}

// Thumbnail answers a thumbnail request for a picture the package
// decodes: the picture, from the cheapest of its sizes that fills a
// req.Size square, turned as its EXIF orientation shows it where it is
// of a format decoded in process (a raw file's comes turned), fitted
// into the square, as a PNG.
func Thumbnail(req dochelper.Request) error {
	data, err := readPicture(req.Input)
	if err != nil {
		return err
	}
	decoded, err := decodeData(data, thumbnailPixels, req.Size)
	if err != nil {
		return err
	}
	img := image.Image(decoded)
	if isProfiled(data) {
		if img, err = oriented(decoded, imagedecode.OrientationOf(data, req.Input)); err != nil {
			return fmt.Errorf("%w: turning %s as it shows: %w", dochelper.ErrDamaged, req.Input, err)
		}
	}
	b := img.Bounds()
	scale := min(float64(req.Size)/float64(b.Dx()), float64(req.Size)/float64(b.Dy()), 1)
	w, h := max(1, int(float64(float64(b.Dx())*scale))), max(1, int(float64(float64(b.Dy())*scale)))
	thumb := image.NewNRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(thumb, thumb.Bounds(), img, b, draw.Src, nil)
	f, err := os.Create(req.Output)
	if err != nil {
		return fmt.Errorf("%s: %w", dochelper.Program, err)
	}
	return errors.Join((&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(f, thumb), f.Close())
}
