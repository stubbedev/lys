// Package greeterconfig is what a user may change of the login screen
// the system shows: the login keys config.GreeterApplyKeys names and a
// background image, written to the greeter's runtime file
// (config.GreeterRuntimePath) and beside it, never to its system config.
//
// A Change is staged by the user who makes it, with that user's rights:
// Stage and NewChange read the background image, so no privileged
// process ever opens a path a user names. Check, run by whoever may
// write the system config (root, or lys-login's display manager), trusts
// nothing in a Change but the allowlisted keys, and Write takes only
// what Check passed.
package greeterconfig

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/atomicfile"
)

// MaxImage bounds the background image a Change carries.
const MaxImage = 32 << 20

// MaxStaged bounds a Change's staged config text.
const MaxStaged = 1 << 20

var ErrInvalid = errors.New("invalid login screen change")

// Change is a staged change of the login screen.
type Change struct {
	// Staged is the staged config: a login table, or its keys at the top
	// level.
	Staged string `json:"staged"`
	// Image is the background an image-mode Staged names, read by the
	// user who staged it; nil for the other modes.
	Image *Image `json:"image,omitempty"`
}

// Image is a background image's bytes and its file extension.
type Image struct {
	// Ext is the extension, with its dot ("" without one).
	Ext  string `json:"ext"`
	Data []byte `json:"data"`
}

type Checked struct {
	login map[string]any
	image *Image
}

func Stage(path string) (Change, error) {
	text, err := readBounded(path, MaxStaged)
	if err != nil {
		return Change{}, fmt.Errorf("read the staged config: %w", err)
	}
	c, err := NewChange(string(text))
	if err != nil {
		return Change{}, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

func NewChange(staged string) (Change, error) {
	c := Change{Staged: staged}
	login, err := c.login()
	if err != nil {
		return Change{}, err
	}
	src, err := imagePath(login)
	if err != nil {
		return Change{}, err
	}
	if src == "" {
		return c, nil
	}
	data, err := readBounded(src, MaxImage)
	if err != nil {
		return Change{}, fmt.Errorf("read the background image: %w", err)
	}
	c.Image = &Image{Ext: filepath.Ext(src), Data: data}
	return c, nil
}

func (c Change) Check() (Checked, error) {
	login, err := c.login()
	if err != nil {
		return Checked{}, err
	}
	src, err := imagePath(login)
	if err != nil {
		return Checked{}, err
	}
	switch {
	case src == "":
		return Checked{login: login}, nil
	case c.Image == nil:
		return Checked{}, fmt.Errorf("%w: an image background without the image", ErrInvalid)
	case !imageExt.MatchString(c.Image.Ext):
		return Checked{}, fmt.Errorf("%w: background image extension %q is not a plain extension", ErrInvalid, c.Image.Ext)
	case len(c.Image.Data) > MaxImage:
		return Checked{}, fmt.Errorf("%w: the background image is over %d bytes", ErrInvalid, MaxImage)
	}
	return Checked{login: login, image: c.Image}, nil
}

// Write puts the change in the runtime file at runtimePath, keeping its
// other tables, and the image it carries beside it.
func Write(c Checked, runtimePath string) (string, error) {
	dir := filepath.Dir(runtimePath)
	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // the greeter user reads its runtime file
		return "", fmt.Errorf("create %s: %w", dir, err)
	}
	login := maps.Clone(c.login)
	if c.image != nil {
		dest, err := c.image.write(dir)
		if err != nil {
			return "", err
		}
		login[backgroundImageKey] = dest
	}
	root, err := readTree(runtimePath)
	if errors.Is(err, os.ErrNotExist) {
		root, err = map[string]any{}, nil
	}
	if err != nil {
		return "", err
	}
	root["login"] = login
	if err := writeTree(runtimePath, root); err != nil {
		return "", err
	}
	return runtimePath, nil
}

// ErrBothRuntimes is a runtime file beside the greeter's system config
// while the one at its runtime path exists too: Migrate cannot tell
// which of them the login screen should show.
var ErrBothRuntimes = errors.New("the login screen's changes are in two files")

// Migrate moves the runtime file lys-login kept beside the greeter's
// system config at configPath, with the background image it wrote
// there, to runtimePath, rewriting the image's path. It reports whether
// there was one to move. Nothing is dropped: a file it cannot read,
// parse or move, a background it names that is gone, or a file at
// runtimePath already, is an error that leaves the former file where
// it is.
func Migrate(configPath, runtimePath string) (bool, error) {
	former := config.RuntimeOverlayPath(configPath)
	if former == runtimePath {
		return false, nil
	}
	root, err := readTree(former)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	switch _, err := os.Lstat(runtimePath); {
	case err == nil:
		return false, fmt.Errorf("move %s to %s: %w: remove the one the login screen should not show", former, runtimePath, ErrBothRuntimes)
	case !errors.Is(err, os.ErrNotExist):
		return false, fmt.Errorf("move %s to %s: %w", former, runtimePath, err)
	}
	dir := filepath.Dir(runtimePath)
	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // the greeter user reads its runtime file
		return false, fmt.Errorf("move %s: create %s: %w", former, dir, err)
	}
	image := ""
	if login, ok := root["login"].(map[string]any); ok {
		if path, ok := login[backgroundImageKey].(string); ok && isWrittenBackground(path, filepath.Dir(former)) {
			data, err := os.ReadFile(path) //nolint:gosec // the background lys-login wrote beside the system config
			if err != nil {
				return false, fmt.Errorf("move %s: the background it names: %w", former, err)
			}
			dest := filepath.Join(dir, filepath.Base(path))
			if err := atomicfile.WriteFile(dest, data, 0o644); err != nil {
				return false, fmt.Errorf("move %s: write %s: %w", path, dest, err)
			}
			login[backgroundImageKey], image = dest, path
		}
	}
	if err := writeTree(runtimePath, root); err != nil {
		return false, fmt.Errorf("move %s: %w", former, err)
	}
	if image != "" {
		if err := os.Remove(image); err != nil {
			return false, fmt.Errorf("move %s: remove the moved %s: %w", former, image, err)
		}
	}
	if err := os.Remove(former); err != nil {
		return false, fmt.Errorf("move %s to %s: remove it: %w", former, runtimePath, err)
	}
	return true, nil
}

func isWrittenBackground(path, dir string) bool {
	return filepath.Dir(path) == dir && strings.HasPrefix(filepath.Base(path), backgroundName+".")
}

func readTree(path string) (map[string]any, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the greeter's runtime file
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	root, err := config.ParseYAML(string(data))
	if err != nil {
		return nil, fmt.Errorf("existing %s is invalid: %w", path, err)
	}
	return root, nil
}

func writeTree(path string, root map[string]any) error {
	out, err := config.YAMLDocument(root)
	if err != nil {
		return fmt.Errorf("serialize %s: %w", path, err)
	}
	if err := atomicfile.WriteFile(path, []byte(out), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func (c Change) login() (map[string]any, error) {
	if len(c.Staged) > MaxStaged {
		return nil, fmt.Errorf("%w: the staged config is over %d bytes", ErrInvalid, MaxStaged)
	}
	table, err := config.ParseYAML(c.Staged)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid YAML: %w", ErrInvalid, err)
	}
	var source any = table
	if inner, ok := table["login"].(map[string]any); ok {
		source = inner
	}
	login := map[string]any{}
	for _, key := range config.GreeterApplyKeys {
		v, ok := config.PathValue(source, key)
		if !ok {
			continue
		}
		if err := config.InsertPath(login, key, v); err != nil {
			return nil, fmt.Errorf("%w: staged %s: %w", ErrInvalid, key, err)
		}
	}
	if len(login) == 0 {
		return nil, fmt.Errorf("%w: no recognised login screen keys", ErrInvalid)
	}
	return login, nil
}

// imagePath is the image login has as its background, "" for none.
func imagePath(login map[string]any) (string, error) {
	mode, err := textAt(login, backgroundModeKey)
	if err != nil || config.LockBackground(mode) != config.BackgroundImage {
		return "", err
	}
	return textAt(login, backgroundImageKey)
}

// textAt is the text at key, "" for a key that is absent.
func textAt(login map[string]any, key string) (string, error) {
	v, ok := login[key]
	if !ok {
		return "", nil
	}
	text, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("%w: staged %s is %v, not text", ErrInvalid, key, v)
	}
	return text, nil
}

const (
	backgroundName     = "greeter-background"
	backgroundModeKey  = "background-mode"
	backgroundImageKey = "background-image"
)

var imageExt = regexp.MustCompile(`^(\.[A-Za-z0-9]{1,8})?$`)

func (img Image) write(dir string) (string, error) {
	ext := img.Ext
	if ext == "" {
		ext = ".img"
	}
	dest := filepath.Join(dir, backgroundName+ext)
	if err := atomicfile.WriteFile(dest, img.Data, 0o644); err != nil {
		return "", fmt.Errorf("write %s: %w", dest, err)
	}
	return dest, nil
}

func readBounded(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // a path the caller names, read with its rights
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s is over %d bytes", path, limit)
	}
	return data, nil
}
