package xdg

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// UserDirectory is one of the user directories user-dirs.dirs names.
type UserDirectory uint8

// The user directories, each read from its XDG_<NAME>_DIR line.
const (
	Desktop UserDirectory = iota
	Documents
	Download
	Music
	Pictures
	PublicShare
	Templates
	Videos
)

// The names user-dirs.dirs, and an environment that overrules it, give two of
// the directories.
const (
	PicturesDirEnv = "XDG_PICTURES_DIR"
	VideosDirEnv   = "XDG_VIDEOS_DIR"
)

var userDirKeys = [...]string{
	Desktop:     "XDG_DESKTOP_DIR",
	Documents:   "XDG_DOCUMENTS_DIR",
	Download:    "XDG_DOWNLOAD_DIR",
	Music:       "XDG_MUSIC_DIR",
	Pictures:    PicturesDirEnv,
	PublicShare: "XDG_PUBLICSHARE_DIR",
	Templates:   "XDG_TEMPLATES_DIR",
	Videos:      VideosDirEnv,
}

func (d UserDirectory) key() string { return userDirKeys[d] }

// UserDir is dir as $XDG_CONFIG_HOME/user-dirs.dirs sets it (glib's
// g_get_user_special_dir), the value's leading $HOME expanded. It is
// not set, false with a nil error, when there is no config directory,
// no user-dirs.dirs or no line for dir. Every other failure is an
// error: the file could not be read, or dir's value is not a quoted
// absolute or $HOME-relative path.
func (e Env) UserDir(dir UserDirectory) (string, bool, error) {
	key := dir.key()
	config, ok := e.ConfigHome()
	if !ok {
		return "", false, nil
	}
	file := filepath.Join(config, "user-dirs.dirs")
	f, err := os.Open(file) //nolint:gosec // the user's own config file
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("xdg: user dir %s: %w", key, err)
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for line := 1; sc.Scan(); line++ {
		name, value, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
		if !ok || strings.TrimSpace(name) != key {
			continue
		}
		path, err := e.userDirValue(strings.TrimSpace(value))
		if err != nil {
			return "", false, fmt.Errorf("xdg: user dir %s: %s:%d: %w", key, file, line, err)
		}
		return path, true, nil
	}
	if err := sc.Err(); err != nil {
		return "", false, fmt.Errorf("xdg: user dir %s: reading %s: %w", key, file, err)
	}
	return "", false, nil
}

func (e Env) userDirValue(value string) (string, error) {
	if len(value) < 2 || value[0] != '"' || value[len(value)-1] != '"' {
		return "", fmt.Errorf("value %s is not quoted", value)
	}
	dir := value[1 : len(value)-1]
	if dir == "$HOME" || strings.HasPrefix(dir, "$HOME/") {
		home, ok := e.Home()
		if !ok {
			return "", fmt.Errorf("value %s is under $HOME, which is not an absolute path", value)
		}
		dir = home + strings.TrimPrefix(dir, "$HOME")
	}
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("value %s is not an absolute path", value)
	}
	return filepath.Clean(dir), nil
}
