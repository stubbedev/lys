package model

import (
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"path/filepath"

	"github.com/stubbedev/lys/desktop/dochelper"
)

// PictureSide is the longer side, in pixels, of the picture of a model
// the helper draws for a viewer, within the pixels it is allowed.
const PictureSide = 1600

// Answer answers a picture request for the model at req.Input, of
// format f: the model drawn (Draw), its longer side PictureSide pixels
// or as long as req.MaxPixels allows, its pixels written
// (dochelper.WritePixels). What of it is drawn without what it names is
// said on stdout. The helper caps its memory to req.Memory first.
func Answer(req dochelper.PictureRequest, f dochelper.ModelFormat, stdout io.Writer) error {
	img, left, err := Draw(req.Input, f, min(PictureSide, int(math.Sqrt(float64(req.MaxPixels)))), req.View)
	if err != nil {
		return err
	}
	for _, l := range left {
		if _, err := fmt.Fprintln(stdout, l); err != nil {
			return fmt.Errorf("%s: %w", dochelper.Program, err)
		}
	}
	out, err := os.Create(req.Output)
	if err != nil {
		return fmt.Errorf("%s: %w", dochelper.Program, err)
	}
	return errors.Join(dochelper.WritePixels(out, img), out.Close())
}

// Draw draws the model at path, of format f, seen as view, its longer
// side side pixels (Render), the files it names read from beside it (ReadFile);
// left is why parts of it are drawn without what they name
// (Mesh.LeftOut). Its failures are told as the helper's.
func Draw(path string, f dochelper.ModelFormat, side int, view dochelper.ModelView) (img *image.NRGBA, left []error, err error) {
	m, err := ReadFile(path, f)
	if err != nil {
		return nil, nil, err
	}
	if img, err = Render(m, side, view); err != nil {
		return nil, nil, told(fmt.Errorf("%s: %w", path, err))
	}
	return img, m.LeftOut(), nil
}

// ReadFile reads the model at path, of format f, the files it names
// read from its directory and never outside it, its failures told as
// the helper's (dochelper.ErrTooLarge, ErrUnsupported, ErrDamaged).
func ReadFile(path string, f dochelper.ModelFormat) (*Mesh, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", dochelper.Program, err)
	}
	defer func() { _ = root.Close() }()
	read := func(name string) ([]byte, error) { return readInRoot(root, name) }
	data, err := read(filepath.Base(path))
	if err != nil {
		return nil, told(err)
	}
	m, err := Read(f, data, read)
	if err != nil {
		return nil, told(fmt.Errorf("%s: %w", path, err))
	}
	return m, nil
}

// readInRoot reads the file name, slash-separated, within root, of at
// most MaxInputBytes.
func readInRoot(root *os.Root, name string) ([]byte, error) {
	file, err := root.Open(filepath.FromSlash(name))
	if err != nil {
		return nil, fmt.Errorf("model: %w", err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, MaxInputBytes+1))
	if err != nil {
		return nil, fmt.Errorf("model: reading %s: %w", name, err)
	}
	if len(data) > MaxInputBytes {
		return nil, fmt.Errorf("%w: %s is more than %d bytes", ErrTooLarge, name, MaxInputBytes)
	}
	return data, nil
}

// helperErrors are the helper's failures each of the package's is told
// as.
var helperErrors = []struct{ ours, helpers error }{
	{ErrTooLarge, dochelper.ErrTooLarge},
	{ErrUnsupported, dochelper.ErrUnsupported},
	{ErrEmpty, dochelper.ErrUnsupported},
	{ErrDamaged, dochelper.ErrDamaged},
}

// told is err told as the helper's failure it is.
func told(err error) error {
	for _, e := range helperErrors {
		if errors.Is(err, e.ours) {
			return fmt.Errorf("%w: %w", e.helpers, err)
		}
	}
	return err
}
