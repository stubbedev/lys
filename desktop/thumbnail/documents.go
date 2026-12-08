package thumbnail

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/i18n"
)

// DocumentMemory is the most memory lys-docthumb may hold making one
// thumbnail, with room above the 583 MiB the costliest page measured
// (two 14-megapixel JPEG 2000 layers) peaks at. Past it the helper dies
// and the thumbnail is dochelper.ErrTooLarge.
const DocumentMemory = 768 << 20

// DefaultRunTimeout is how long lys-docthumb may run before it counts
// as failed, and helperMaxBytes how large its PNG may be.
const (
	DefaultRunTimeout = dochelper.RequestTimeout
	helperMaxBytes    = 16 << 20
)

// outputName is the file lys-docthumb writes in its own temporary
// directory.
const outputName = "thumbnail.png"

// docHelper is lys-docthumb, the one program package thumbnail runs:
// the executable called dochelper.Program, and what it draws a
// document with, found the first time a document is drawn rather than
// when a picture is decoded, which needs none of it.
type docHelper struct {
	path    string
	drawing func() docDrawing
}

// docDrawing is what lys-docthumb draws a document with: the font
// directories it looks up the fonts a document does not carry in, the
// time zone it shows a document's times in, and the languages it says
// what a document composes in.
type docDrawing struct {
	fontDirs  []string
	zone      *time.Location
	languages []i18n.LangID
}

// newDocHelper is lys-docthumb at path, as dochelper.Locate finds it,
// reading the system's font directories, showing times in its time
// zone and saying what a document composes in the desktop's languages.
func newDocHelper(path string) (docHelper, error) {
	path, err := dochelper.Locate(path)
	if err != nil {
		return docHelper{}, err
	}
	return docHelper{path: path, drawing: sync.OnceValue(func() docDrawing {
		return docDrawing{fontDirs: dochelper.FontDirs(), zone: dochelper.Zone(), languages: i18n.RequestedLanguages()}
	})}, nil
}

// thumbnail runs lys-docthumb on input at size, as a child process with
// an empty environment, in a process group of its own killed whole at
// timeout or once ctx ends, writing into a temporary directory of its
// own, and decodes its PNG within the budget. A helper that fails is
// the error its exit status tells (dochelper.ExitError), wrapping what
// it printed; one that writes nothing, more than helperMaxBytes or an
// image that does not decode fails too.
func (h docHelper) thumbnail(ctx context.Context, c *core, input string, size int) (made, error) {
	dir, err := os.MkdirTemp("", "lys-docthumb-")
	if err != nil {
		return made{}, fmt.Errorf("%s on %s: %w", dochelper.Program, input, err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	output := filepath.Join(dir, outputName)
	d := h.drawing()
	req := dochelper.Request{Input: input, Output: output, Size: size, Memory: DocumentMemory, FontDirs: d.fontDirs, Zone: d.zone, Languages: d.languages, Now: time.Now()}
	if err := dochelper.Run(ctx, h.path, req.Args(), c.runTimeout); err != nil {
		return made{}, fmt.Errorf("%s on %s: %w", dochelper.Program, input, err)
	}
	info, err := os.Stat(output)
	if err != nil {
		return made{}, fmt.Errorf("%s on %s wrote nothing: %w", dochelper.Program, input, err)
	}
	if info.Size() > helperMaxBytes {
		return made{}, fmt.Errorf("%s on %s wrote %d bytes, more than %d", dochelper.Program, input, info.Size(), helperMaxBytes)
	}
	pic, err := c.decodeWithin(ctx, output, size)
	if err != nil {
		return made{}, fmt.Errorf("%s on %s: %w", dochelper.Program, input, err)
	}
	return made{img: pic.Image, held: pic.Decoded}, nil
}
