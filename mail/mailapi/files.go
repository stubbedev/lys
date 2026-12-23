package mailapi

import (
	"fmt"
	"mime"
	"os"
	"path/filepath"

	"github.com/stubbedev/lys/lib/intconv"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// OpenFiles opens the files at paths to hand them over the bus, so that
// nobody else opens a path. Close them once the call that carries them has
// returned.
func OpenFiles(paths []string) ([]File, Received, error) {
	files := make([]File, 0, len(paths))
	opened := make(Received, 0, len(paths))
	for _, path := range paths {
		f, err := os.Open(path) //nolint:gosec // a file its owner chose to send
		if err != nil {
			opened.Close()
			return nil, nil, fmt.Errorf("attach a file: %w", err)
		}
		opened = append(opened, f)
		files = append(files, File{Name: filepath.Base(path), Data: dbus.UnixFD(intconv.Must[int32](f.Fd()))})
	}
	return files, opened, nil
}

// Attached are files as a draft carries them, each of the media type its
// name ends in.
func Attached(files []File) []DraftFile {
	out := make([]DraftFile, len(files))
	for i, f := range files {
		f.Type = mime.TypeByExtension(filepath.Ext(f.Name))
		out[i] = DraftFile{File: f}
	}
	return out
}
