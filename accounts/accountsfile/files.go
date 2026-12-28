package accountsfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mail/mailapi"
)

const (
	directory = "lys"
	// FileName is the file in its directory.
	FileName = "accounts.yaml"
)

// Store is the accounts file on the disk. Former is where it was while the
// accounts were Mail's.
type Store struct {
	Table  provider.Table
	File   string
	Former string
}

func NewStore(table provider.Table, env xdg.Env) (Store, error) {
	dir, ok := env.ConfigDir(directory)
	former, formerOK := env.ConfigDir(mailapi.Program)
	if !ok || !formerOK {
		return Store{}, errors.New("neither XDG_CONFIG_HOME nor HOME is an absolute path")
	}
	return Store{Table: table, File: filepath.Join(dir, FileName), Former: filepath.Join(former, FileName)}, nil
}

func there(path string) (bool, error) {
	_, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look for %s: %w", path, err)
	}
	return true, nil
}

func linked(path string) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look at %s: %w", path, err)
	}
	return info.Mode()&fs.ModeSymlink != 0, nil
}

// Path is the file in use: the former one as long as it was not moved.
func (s Store) Path() (string, error) {
	for _, path := range [...]string{s.File, s.Former} {
		found, err := there(path)
		if err != nil {
			return "", err
		}
		if found {
			return path, nil
		}
	}
	return s.File, nil
}

// Adopt moves the former file to where the accounts are now, once. A link, or
// a file in a linked directory, belongs to whoever made it: it stays, is read
// where it is, and the error says so with accountsapi.ErrLinked.
func (s Store) Adopt() (moved bool, err error) {
	path, err := s.Path()
	if err != nil || path != s.Former {
		return false, err
	}
	for _, p := range [...]string{s.Former, filepath.Dir(s.Former)} {
		link, err := linked(p)
		if err != nil {
			return false, err
		}
		if link {
			return false, accountsapi.ErrLinked.Errorf("%s is a link, so the accounts are read there; have what makes it write %s instead", p, s.File)
		}
	}
	if err := os.MkdirAll(filepath.Dir(s.File), 0o700); err != nil {
		return false, fmt.Errorf("move %s: %w", s.Former, err)
	}
	if err := os.Rename(s.Former, s.File); err != nil {
		return false, fmt.Errorf("move the accounts, which are read where they are: %w", err)
	}
	return true, nil
}

func (s Store) Load() (Config, error) {
	path, err := s.Path()
	if err != nil {
		return Config{}, err
	}
	data, err := os.ReadFile(path) //nolint:gosec // the user's own accounts file
	if err != nil {
		if found, lookErr := there(path); lookErr == nil && !found {
			return Config{}, nil
		}
		return Config{}, fmt.Errorf("read the accounts: %w", err)
	}
	cfg, err := Parse(s.Table, data)
	if err != nil {
		return Config{}, accountsapi.ErrBadFile.Errorf("%s: %v", path, err)
	}
	return cfg, nil
}

func (s Store) Save(cfg Config) error {
	data, err := Encode(s.Table, cfg)
	if err != nil {
		return err
	}
	path, err := s.Path()
	if err != nil {
		return err
	}
	link, err := linked(path)
	if err != nil {
		return err
	}
	if link {
		return accountsapi.ErrLinked.Errorf("write %s: it is a link; change the accounts where it is made", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := atomicfile.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
