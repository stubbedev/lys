package client

import (
	"fmt"
	"os"

	"github.com/stubbedev/lys/desktop/mime"
)

type LocalFile struct {
	Size  int64
	Media string
}

type LocalFiles interface {
	Inspect(path string) (LocalFile, error)
	Open(path string) (*os.File, error)
}

type OSFiles struct {
	MIME *mime.Database
}

func (o OSFiles) Inspect(path string) (LocalFile, error) {
	info, err := os.Stat(path)
	if err != nil {
		return LocalFile{}, err
	}
	if !info.Mode().IsRegular() {
		return LocalFile{}, fmt.Errorf("attach %s: not a file", path)
	}
	media, err := o.MIME.TypeOfFile(path)
	if err != nil {
		return LocalFile{}, err
	}
	return LocalFile{Size: info.Size(), Media: media}, nil
}

func (OSFiles) Open(path string) (*os.File, error) { return os.Open(path) } //nolint:gosec // a file the user picked to attach
