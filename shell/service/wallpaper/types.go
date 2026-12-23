package wallpaper

import (
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/imagedecode"
	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/xdg"
)

// Output is one output's wallpaper, scaling, and cycle position.
// An empty Wallpaper means none is set. Own is the image the output has to
// itself, which a cycle leaves alone, "" for none.
type Output struct {
	Wallpaper  string
	Own        string
	FitMode    wallpapermode.FitMode
	CycleIndex int
}

// Images are what an output shows until something else is set on it: Own,
// which a cycle leaves alone, else the image of the cycle, else Single.
// Either is "" for none.
type Images struct{ Own, Single string }

// render shows the output its image of cfg's pool, unless it has its own
// or the pool emptied.
func (o *Output) render(cfg *Cycling) {
	if img, ok := cfg.ImageAt(o.CycleIndex); ok && o.Own == "" {
		o.Wallpaper = img
	}
}

// advance steps the cycle index forward, wrapping at count.
func (o *Output) advance(count int) {
	if count > 0 {
		o.CycleIndex = (o.CycleIndex + 1) % count
	}
}

// previous steps the cycle index back, wrapping at zero.
func (o *Output) previous(count int) {
	if count > 0 {
		if o.CycleIndex == 0 {
			o.CycleIndex = count - 1
		} else {
			o.CycleIndex--
		}
	}
}

// Cycling is the shared cycling pool and timing
// (CyclingConfig). Per-output positions live in Output.
type Cycling struct {
	Directory string
	Images    []string
	Mode      wallpapermode.CyclingMode
	Interval  time.Duration
}

// ImageAt is the image at index, wrapping; false for an empty pool.
func (c *Cycling) ImageAt(index int) (string, bool) {
	if len(c.Images) == 0 {
		return "", false
	}
	return c.Images[index%len(c.Images)], true
}

// ImageCount is the pool size.
func (c *Cycling) ImageCount() int { return len(c.Images) }

func (c *Cycling) equal(o *Cycling) bool {
	if c == nil || o == nil {
		return c == o
	}
	return c.Directory == o.Directory && c.Mode == o.Mode && c.Interval == o.Interval && slices.Equal(c.Images, o.Images)
}

func (c *Cycling) clone() *Cycling {
	if c == nil {
		return nil
	}
	out := *c
	out.Images = slices.Clone(c.Images)
	return &out
}

// DirectoryNotFoundError is a cycling directory that does not exist.
type DirectoryNotFoundError struct{ Path string }

func (e *DirectoryNotFoundError) Error() string { return "directory not found: " + e.Path }

func (e *DirectoryNotFoundError) Unwrap() error { return dbusx.ErrNotFound }

// NoImagesFoundError is a cycling directory without a supported image.
type NoImagesFoundError struct{ Path string }

func (e *NoImagesFoundError) Error() string { return "no images found in directory: " + e.Path }

func (e *NoImagesFoundError) Unwrap() error { return dbusx.ErrNotFound }

// ImageNotFoundError is a wallpaper path that does not exist.
type ImageNotFoundError struct{ Path string }

func (e *ImageNotFoundError) Error() string { return "image not found: " + e.Path }

func (e *ImageNotFoundError) Unwrap() error { return dbusx.ErrNotFound }

type notCyclingError struct{}

func (notCyclingError) Error() string { return "no wallpapers are cycling" }

func (notCyclingError) Unwrap() error { return dbusx.ErrNotFound }

// newCycling scans directory into a pool ordered by mode.
func newCycling(directory string, mode wallpapermode.CyclingMode, interval time.Duration, rng *rand.Rand) (*Cycling, error) {
	if !exists(directory) {
		return nil, &DirectoryNotFoundError{Path: directory}
	}
	images, err := ScanImages(directory)
	if err != nil {
		return nil, err
	}
	if len(images) == 0 {
		return nil, &NoImagesFoundError{Path: directory}
	}
	orderImages(images, mode, rng)
	return &Cycling{Directory: directory, Images: images, Mode: mode, Interval: interval}, nil
}

// refreshed is the pool rescanned: an emptied
// directory empties the pool rather than failing.
func (c *Cycling) refreshed(rng *rand.Rand) (*Cycling, error) {
	images, err := ScanImages(c.Directory)
	if err != nil {
		return nil, err
	}
	out := *c
	orderImages(images, c.Mode, rng)
	out.Images = images
	return &out, nil
}

func orderImages(images []string, mode wallpapermode.CyclingMode, rng *rand.Rand) {
	switch mode {
	case wallpapermode.CyclingSequential:
		slices.Sort(images)
	case wallpapermode.CyclingShuffle:
		rng.Shuffle(len(images), func(i, j int) { images[i], images[j] = images[j], images[i] })
	}
}

// ScanImages lists the directory's entries with the extension of a
// format the wallpaper decodes (imagedecode.Extensions), matched
// case-insensitively, without looking at the entry type, so a directory
// named x.png is listed too.
func ScanImages(directory string) ([]string, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, fmt.Errorf("I/O error: %w", err)
	}
	decoded := imagedecode.Extensions()
	images := []string{}
	for _, e := range entries {
		if ext, ok := extension(e.Name()); ok && slices.Contains(decoded, strings.ToLower(ext)) {
			images = append(images, filepath.Join(directory, e.Name()))
		}
	}
	return images, nil
}

// extension is the text after the last dot, where a
// leading dot alone (".png") names the file rather than starting an
// extension.
func extension(name string) (string, bool) {
	i := strings.LastIndexByte(name, '.')
	if i <= 0 {
		return "", false
	}
	return name[i+1:], true
}

// exists reports whether stat succeeds, following symlinks.
func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// PicturesDir is env's XDG_PICTURES_DIR, "" when the user has none:
// the pictures folder WallpaperConfig.PickerDirs falls back to. The
// error reports a user-dirs.dirs that cannot say where it is.
func PicturesDir(env xdg.Env) (string, error) {
	dir, _, err := env.UserDir(xdg.Pictures)
	return dir, err
}

// PickerImages lists the supported images of every directory, sorted by
// path and each once. A directory that does not exist has none; one that
// cannot be read is skipped with its error returned.
func PickerImages(dirs []string) ([]string, error) {
	var (
		images []string
		errs   []error
	)
	for _, dir := range dirs {
		found, err := ScanImages(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("listing wallpapers in %s: %w", dir, err))
			continue
		}
		images = append(images, found...)
	}
	slices.Sort(images)
	return slices.Compact(images), errors.Join(errs...)
}
