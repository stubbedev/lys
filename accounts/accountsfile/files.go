package accountsfile

import (
	"bytes"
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

// Adopt copies the former file to where the accounts are now, once, and leaves
// a link to there in its place: a Mail from before lys-accounts that still runs
// deletes the mail of every account when the file is gone. A link, or a file in
// a linked directory, belongs to whoever made it: it stays, is read where it
// is, and the error says so with accountsapi.ErrLinked.
func (s Store) Adopt() (moved bool, err error) {
	path, err := s.Path()
	if err != nil {
		return false, err
	}
	link, err := s.formerLink()
	if err != nil {
		return false, err
	}
	if path != s.Former {
		if link != "" {
			return false, nil
		}
		return false, s.linkFormer()
	}
	if link != "" {
		return false, accountsapi.ErrLinked.Errorf("%s is a link, so the accounts are read there; have what makes it write %s instead", link, s.File)
	}
	data, err := os.ReadFile(s.Former)
	if err != nil {
		return false, fmt.Errorf("move the accounts: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.File), 0o700); err != nil {
		return false, fmt.Errorf("move %s: %w", s.Former, err)
	}
	if err := atomicfile.CreateFile(s.File, data, 0o600); err != nil {
		return false, fmt.Errorf("move the accounts, which are read where they are: %w", err)
	}
	return true, s.linkFormer()
}

// formerLink is what of the former path is a link, "" for nothing.
func (s Store) formerLink() (string, error) {
	for _, p := range [...]string{s.Former, filepath.Dir(s.Former)} {
		link, err := linked(p)
		if err != nil {
			return "", err
		}
		if link {
			return p, nil
		}
	}
	return "", nil
}

// linkFormer puts a link to the file in place of a former one that holds the
// same. Another one is somebody's, and stays.
func (s Store) linkFormer() error {
	former, err := os.ReadFile(s.Former)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the former accounts: %w", err)
	}
	data, err := os.ReadFile(s.File)
	if err != nil {
		return fmt.Errorf("read the accounts: %w", err)
	}
	if !bytes.Equal(former, data) {
		return nil
	}
	target, err := filepath.Rel(filepath.Dir(s.Former), s.File)
	if err != nil {
		return fmt.Errorf("link %s to %s: %w", s.Former, s.File, err)
	}
	return atomicfile.Symlink(target, s.Former)
}

// Load reads the file. One that is not there is accountsapi.ErrNoFile, which is
// not the same as a file without accounts.
func (s Store) Load() (Config, error) {
	path, err := s.Path()
	if err != nil {
		return Config{}, err
	}
	data, err := os.ReadFile(path) //nolint:gosec // the user's own accounts file
	if err != nil {
		if found, lookErr := there(path); lookErr == nil && !found {
			return Config{}, accountsapi.ErrNoFile.Errorf("%s is not there; only a file that is read adds or removes accounts", path)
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
