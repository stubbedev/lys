package icons

import (
	"errors"
	"os"
	"path/filepath"
	"slices"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/xdg"
)

// This file holds the icon directory layout, index.theme, and the
// system icon paths.

const rootName = "icons"

const systemIconsPath = "/usr/share/" + identity.Name + "/" + rootName

const indexThemeContent = `[Icon Theme]
Name=lys-shell Icons
Comment=Icons installed by lys-shell
Directories=hicolor/scalable/actions

[hicolor/scalable/actions]
Size=48
MinSize=16
MaxSize=512
Type=Scalable
`

// Registry locates lys-shell's icon theme directory.
type Registry struct{ base string }

// NewRegistry uses the default directory.
func NewRegistry() (*Registry, error) {
	base, err := DefaultPath()
	if err != nil {
		return nil, err
	}
	return &Registry{base: base}, nil
}

// RegistryAt uses base as the theme root.
func RegistryAt(base string) *Registry { return &Registry{base: base} }

// DefaultPath is $XDG_DATA_HOME/lys-shell/icons or
// ~/.local/share/lys-shell/icons; a relative XDG_DATA_HOME is ignored, as
// the XDG spec says.
func DefaultPath() (string, error) {
	dir, ok := xdg.OS.DataDir(identity.Name)
	if !ok {
		return "", ErrHomeNotSet
	}
	return filepath.Join(dir, rootName), nil
}

// BasePath is the theme root.
func (r *Registry) BasePath() string { return r.base }

// IconsSubdir is where lys-shell's icons live below an icon root.
const IconsSubdir = "hicolor/scalable/actions"

// IconsDir is <base>/hicolor/scalable/actions.
func (r *Registry) IconsDir() string {
	return filepath.Join(r.base, IconsSubdir)
}

// EnsureSetup creates the directory tree and index.theme.
func (r *Registry) EnsureSetup() error {
	dir := r.IconsDir()
	if !exists(dir) {
		if err := os.MkdirAll(dir, dirPerm); err != nil {
			return &DirectoryError{Path: dir, Err: err}
		}
	}
	index := filepath.Join(r.base, "index.theme")
	if !exists(index) {
		if err := os.WriteFile(index, []byte(indexThemeContent), filePerm); err != nil {
			return &WriteError{Path: index, Err: err}
		}
	}
	return nil
}

// IsValid reports the icons dir and index.theme both present.
func (r *Registry) IsValid() bool {
	_, e1 := os.Stat(r.IconsDir())
	_, e2 := os.Stat(filepath.Join(r.base, "index.theme"))
	return e1 == nil && e2 == nil
}

// ThemeSearchPaths is refresh_gtk_theme's icon search path: the user
// root first, then each system root, then the rest of existing in its
// order (without those roots, so a refresh never duplicates them).
func (r *Registry) ThemeSearchPaths(existing []string) []string {
	paths := []string{r.base}
	for _, p := range SystemIconPaths() {
		if !slices.Contains(paths, p) {
			paths = append(paths, p)
		}
	}
	for _, p := range existing {
		if !slices.Contains(paths, p) {
			paths = append(paths, p)
		}
	}
	return paths
}

// Watch runs onChange after each burst of icons appearing in or leaving
// the icons directory (start_watcher), on the watcher's goroutine,
// until stop; once stop returns, onChange never runs again, so stop must
// not be called from onChange. The directory must exist (EnsureSetup).
func (r *Registry) Watch(onChange func()) (stop func(), err error) {
	w, err := fsd.New(fsd.WithBaseDir(r.IconsDir()), fsd.WithPaths("*"), fsd.WithKinds(fsd.Create, fsd.Delete))
	if err != nil {
		return nil, err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		followChanges(w.Events(), w.Errors(), onChange)
	}()
	return func() {
		_ = w.Close()
		<-done
	}, nil
}

func followChanges(events <-chan fsd.Event, errs <-chan error, onChange func()) {
	for {
		select {
		case _, ok := <-events:
			if !ok {
				return
			}
			onChange()
		case err, ok := <-errs:
			if !ok {
				errs = nil
				continue
			}
			if errors.Is(err, fsd.ErrOverflow) {
				onChange()
			}
		}
	}
}

// SystemIconPaths are the system icon roots that exist: lys-shell/icons
// in each system data directory ($XDG_DATA_DIRS, or /usr/local/share
// and /usr/share when it names none), then /usr/share/lys-shell/icons.
func SystemIconPaths() []string {
	return slices.DeleteFunc(systemIconRoots(xdg.OS), func(root string) bool { return !exists(root) })
}

func systemIconRoots(env xdg.Env) []string {
	data := env.DataDirs()
	roots := make([]string, 0, len(data)+1)
	for _, dir := range data {
		roots = append(roots, filepath.Join(dir, identity.Name, rootName))
	}
	if !slices.Contains(roots, systemIconsPath) {
		roots = append(roots, systemIconsPath)
	}
	return roots
}

// exists reports whether p can be stat'ed: any stat failure reads as
// absent.
func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
