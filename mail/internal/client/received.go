package client

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/stubbedev/lys/mail/compose"
	"github.com/stubbedev/lys/mail/internal/client/clientbus"
	"github.com/stubbedev/lys/mail/shelf"
)

// errTooLarge is files coming to more than a message carries.
var errTooLarge = fmt.Errorf("the files come to more than the %d bytes a message carries", compose.MaxAttached)

type Shelved struct {
	Name  string
	Path  string
	Size  int64
	Media string
}

func Receive(on *shelf.Shelf, files LocalFiles, incoming []clientbus.Incoming) ([]Shelved, error) {
	out := make([]Shelved, 0, len(incoming))
	budget := int64(compose.MaxAttached)
	for _, in := range incoming {
		s, err := receiveOne(on, files, in, budget)
		if err != nil {
			return nil, errors.Join(err, discardAll(on, out))
		}
		budget -= s.Size
		out = append(out, s)
	}
	return out, nil
}

func receiveOne(on *shelf.Shelf, files LocalFiles, in clientbus.Incoming, budget int64) (Shelved, error) {
	limited := &io.LimitedReader{R: in.Data, N: budget + 1}
	path, err := on.File(in.Name, limited)
	if err != nil {
		return Shelved{}, fmt.Errorf("receive %q: %w", in.Name, err)
	}
	if limited.N == 0 {
		return Shelved{}, errors.Join(fmt.Errorf("receive %q: %w", in.Name, errTooLarge), on.Discard(path))
	}
	f, err := files.Inspect(path)
	if err != nil {
		return Shelved{}, errors.Join(fmt.Errorf("receive %q: %w", in.Name, err), on.Discard(path))
	}
	media := in.Type
	if media == "" {
		media = f.Media
	}
	return Shelved{Name: filepath.Base(path), Path: path, Size: f.Size, Media: media}, nil
}

func discardAll(on *shelf.Shelf, list []Shelved) error {
	errs := make([]error, 0, len(list))
	for _, s := range list {
		errs = append(errs, on.Discard(s.Path))
	}
	return errors.Join(errs...)
}

func discardShelved(cfg Config, list []Shelved) {
	if len(list) == 0 {
		return
	}
	cfg.Host.Spawn(func() {
		if err := discardAll(cfg.Shelf, list); err != nil {
			cfg.Log.Printf("mail: %v", err)
		}
	})
}
