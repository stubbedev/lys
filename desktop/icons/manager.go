package icons

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/icons/usvg"
	"github.com/stubbedev/lys/desktop/resources"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/icons/iconname"
)

// This file installs icons from a CDN, removes, lists, and imports
// local SVGs.

// dirPerm and filePerm are the requested modes; the umask trims them.
const (
	dirPerm  os.FileMode = 0o777
	filePerm os.FileMode = 0o666
)

// FetchTimeout bounds one icon's fetch, its body included.
const FetchTimeout = 30 * time.Second

// InstallFailure is one icon that did not install.
type InstallFailure struct {
	Slug  string
	Error string
}

// InstallResult is a batch outcome.
type InstallResult struct {
	Installed []string
	Failed    []InstallFailure
}

// Manager installs and removes icons under a registry.
type Manager struct {
	registry *Registry
	client   *http.Client
}

// NewManager uses the default registry, fetching through client.
func NewManager(client *http.Client) (*Manager, error) {
	r, err := NewRegistry()
	if err != nil {
		return nil, err
	}
	return NewManagerWith(r, client), nil
}

// NewManagerWith uses the given registry and client.
func NewManagerWith(r *Registry, client *http.Client) *Manager {
	return &Manager{registry: r, client: client}
}

// Registry is the manager's registry.
func (m *Manager) Registry() *Registry { return m.registry }

// Install fetches slugs from source concurrently; per-icon failures are
// collected, and only an uncreatable icons directory is an error.
func (m *Manager) Install(ctx context.Context, source Source, slugs []string) (InstallResult, error) {
	dir := m.registry.IconsDir()
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return InstallResult{}, &DirectoryError{Path: dir, Err: err}
	}
	type outcome struct {
		slug, name string
		err        error
	}
	outcomes := make([]outcome, len(slugs))
	var wg sync.WaitGroup
	for i, slug := range slugs {
		wg.Go(func() {
			name, err := m.fetchAndSave(ctx, source, slug, dir)
			outcomes[i] = outcome{slug, name, err}
		})
	}
	wg.Wait()
	var result InstallResult
	for _, o := range outcomes {
		if o.err != nil {
			result.Failed = append(result.Failed, InstallFailure{Slug: o.slug, Error: o.err.Error()})
			continue
		}
		result.Installed = append(result.Installed, o.name)
	}
	return result, nil
}

func (m *Manager) fetchAndSave(ctx context.Context, source Source, slug, dir string) (string, error) {
	url := source.CDNURL(slug)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", fmt.Errorf("build the request for icon '%s': %w", slug, err)
	}
	resp, err := m.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch icon '%s': %w", slug, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", &FetchError{Slug: slug, Source: "cdn", Status: resp.StatusCode}
	}
	if err := validateIconName(source.IconName(slug)); err != nil {
		return "", err
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read icon '%s' from %s: %w", slug, url, err)
	}
	content := strings.ToValidUTF8(string(body), "�")
	if _, err := usvg.Parse(content); err != nil {
		return "", &InvalidSVGError{Slug: slug, Reason: err.Error()}
	}
	transformed, ok := ToSymbolic(content)
	if !ok {
		return "", &InvalidSVGError{Slug: slug, Reason: reasonNoPaths}
	}
	name := source.InstalledName(slug)
	path := filepath.Join(dir, name+".svg")
	if err := os.WriteFile(path, []byte(transformed), filePerm); err != nil {
		return "", &WriteError{Path: path, Err: err}
	}
	return name, nil
}

// InstallBundled copies the bundled icon name into the icons directory.
func (m *Manager) InstallBundled(name string) error {
	dir := m.registry.IconsDir()
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return &DirectoryError{Path: dir, Err: err}
	}
	return installBundled(name, dir)
}

// InstallBundle copies every bundled icon into the icons directory and
// returns their names. One that is there already is not written again.
func (m *Manager) InstallBundle() ([]string, error) {
	dir := m.registry.IconsDir()
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return nil, &DirectoryError{Path: dir, Err: err}
	}
	entries, err := fs.ReadDir(resources.Icons, resources.IconsDir)
	if err != nil {
		return nil, fmt.Errorf("read the bundled icons: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		name, ok := svgStem(e.Name())
		if !ok {
			continue
		}
		if err := installBundled(name, dir); err != nil {
			return names, err
		}
		names = append(names, name)
	}
	return names, nil
}

func installBundled(name, dir string) error {
	data, err := fs.ReadFile(resources.Icons, bundledPath(name))
	if err != nil {
		return fmt.Errorf("read the bundled icon %s: %w", name, err)
	}
	target := filepath.Join(dir, name+".svg")
	if held, err := os.ReadFile(target); err == nil && bytes.Equal(held, data) { //nolint:gosec // a bundled icon's name inside the icons directory
		return nil
	}
	if err := atomicfile.WriteFile(target, data, filePerm); err != nil {
		return &WriteError{Path: target, Err: err}
	}
	return nil
}

// Remove deletes <name>.svg from the icons directory.
func (m *Manager) Remove(name string) error {
	if err := validateIconName(name); err != nil {
		return err
	}
	path := filepath.Join(m.registry.IconsDir(), name+".svg")
	if !exists(path) {
		return &NotFoundError{Name: name}
	}
	if err := os.Remove(path); err != nil {
		return &DeleteError{Name: name, Err: err}
	}
	return nil
}

// List is every installed icon name, the user's and the system's
// lys-shell roots', sorted (List over those roots).
func (m *Manager) List() ([]string, error) { return List(m.roots()) }

func (m *Manager) roots() []string {
	return append([]string{m.registry.BasePath()}, SystemIconPaths()...)
}

// List is every icon name the theme roots offer under
// hicolor/scalable/actions, where lys-shell's icons live (the user's
// registry, the packaged ones under a data dir's icons), deduplicated
// and sorted. A root without that directory offers none; one that
// cannot be read is an error naming it, returned alongside the names
// the other roots offer.
func List(roots []string) ([]string, error) {
	files, err := filesIn(roots)
	return slices.Sorted(maps.Keys(files)), err
}

// filesIn is the file of every icon the theme roots offer by its name,
// that of the first root which has it.
func filesIn(roots []string) (map[string]string, error) {
	files := map[string]string{}
	var errs []error
	for _, root := range roots {
		dir := filepath.Join(root, IconsSubdir)
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("list icons in %s: %w", dir, err))
			continue
		}
		for _, e := range entries {
			name, ok := svgStem(e.Name())
			if _, known := files[name]; ok && !known {
				files[name] = filepath.Join(dir, e.Name())
			}
		}
	}
	return files, errors.Join(errs...)
}

// Export copies every installed icon to dir, which it makes, and
// returns the names of those it copied: a failure to copy one stops
// none of the others.
func (m *Manager) Export(dir string) ([]string, error) {
	files, err := filesIn(m.roots())
	if err != nil || len(files) == 0 {
		return nil, err
	}
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return nil, &DirectoryError{Path: dir, Err: err}
	}
	exported := make([]string, 0, len(files))
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if err := copyIcon(files[name], filepath.Join(dir, name+".svg")); err != nil {
			errs = append(errs, err)
			continue
		}
		exported = append(exported, name)
	}
	return exported, errors.Join(errs...)
}

func copyIcon(from, to string) error {
	data, err := os.ReadFile(from) //nolint:gosec // a file of an icon directory
	if err != nil {
		return &ReadError{Path: from, Err: err}
	}
	if err := atomicfile.WriteFile(to, data, filePerm); err != nil {
		return &WriteError{Path: to, Err: err}
	}
	return nil
}

// svgStem is name without its extension, for a file whose extension is
// exactly "svg" (a leading-dot name like ".svg" has no extension).
func svgStem(name string) (string, bool) {
	ext := filepath.Ext(name)
	if ext != ".svg" || name == ext {
		return "", false
	}
	return strings.TrimSuffix(name, ext), true
}

// IsInstalled reports <name>.svg in the icons directory.
func (m *Manager) IsInstalled(name string) bool {
	return exists(filepath.Join(m.registry.IconsDir(), name+".svg"))
}

// readUTF8 reads path as text: invalid UTF-8 is an error.
func readUTF8(path string) (string, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the user names the file to import
	if err != nil {
		return "", err
	}
	if !utf8.Valid(data) {
		return "", errInvalidUTF8
	}
	return string(data), nil
}

type invalidDataError struct{}

func (invalidDataError) Error() string { return "stream did not contain valid UTF-8" }

var errInvalidUTF8 error = invalidDataError{}

// ErrNameRequired is an import of one file without a name for it.
var ErrNameRequired = errors.New("name required when importing a single file")

// Import imports the SVG at path as name, or every one in it when it is
// a directory, whose icons are named after their files.
func (m *Manager) Import(path, name string) (InstallResult, error) {
	if st, err := os.Stat(path); err == nil && st.IsDir() {
		return m.ImportDir(path)
	}
	if name == "" {
		return InstallResult{}, ErrNameRequired
	}
	imported, err := m.ImportLocal(path, name)
	if err != nil {
		return InstallResult{}, err
	}
	return InstallResult{Installed: []string{imported}}, nil
}

// ImportLocal imports one SVG as cm-<name>-symbolic.
func (m *Manager) ImportLocal(path, name string) (string, error) {
	if err := validateIconName(name); err != nil {
		return "", err
	}
	if !exists(path) {
		return "", &NotFoundError{Name: path}
	}
	content, err := readUTF8(path)
	if err != nil {
		return "", &ReadError{Path: path, Err: err}
	}
	if _, err := usvg.Parse(content); err != nil {
		return "", &InvalidSVGError{Slug: name, Reason: err.Error()}
	}
	dir := m.registry.IconsDir()
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return "", &DirectoryError{Path: dir, Err: err}
	}
	transformed, ok := ToSymbolic(content)
	if !ok {
		return "", &InvalidSVGError{Slug: name, Reason: reasonNoPaths}
	}
	iconName := iconname.Symbolic(CustomPrefix + "-" + name)
	dest := filepath.Join(dir, iconName+".svg")
	if err := os.WriteFile(dest, []byte(transformed), filePerm); err != nil {
		return "", &WriteError{Path: dest, Err: err}
	}
	return iconName, nil
}

// ImportDir imports every *.svg in dir, keeping names that carry a
// known prefix and adding cm- to the rest.
func (m *Manager) ImportDir(dir string) (InstallResult, error) {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return InstallResult{}, &NotFoundError{Name: dir}
	}
	icons := m.registry.IconsDir()
	if err := os.MkdirAll(icons, dirPerm); err != nil {
		return InstallResult{}, &DirectoryError{Path: icons, Err: err}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return InstallResult{}, &ReadError{Path: dir, Err: err}
	}
	prefixes := AllPrefixes()
	var result InstallResult
	for _, e := range entries {
		if _, ok := svgStem(e.Name()); !ok {
			continue
		}
		path := filepath.Join(dir, e.Name())
		name, err := importSingleFile(path, icons, prefixes)
		if err != nil {
			result.Failed = append(result.Failed, InstallFailure{Slug: e.Name(), Error: err.Error()})
			continue
		}
		result.Installed = append(result.Installed, name)
	}
	return result, nil
}

func importSingleFile(path, icons string, prefixes []string) (string, error) {
	stem, ok := svgStem(filepath.Base(path))
	if !ok {
		return "", &NotFoundError{Name: path}
	}
	base, _ := iconname.CutSymbolic(stem)
	hasPrefix := slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(base, p+"-") })
	if err := validateIconName(base); err != nil {
		return "", err
	}
	iconName := iconname.Symbolic(CustomPrefix + "-" + base)
	if hasPrefix {
		iconName = iconname.Symbolic(base)
	}
	content, err := readUTF8(path)
	if err != nil {
		return "", &ReadError{Path: path, Err: err}
	}
	if _, err := usvg.Parse(content); err != nil {
		return "", &InvalidSVGError{Slug: base, Reason: err.Error()}
	}
	transformed, ok := ToSymbolic(content)
	if !ok {
		return "", &InvalidSVGError{Slug: base, Reason: reasonNoPaths}
	}
	dest := filepath.Join(icons, iconName+".svg")
	if err := os.WriteFile(dest, []byte(transformed), filePerm); err != nil {
		return "", &WriteError{Path: dest, Err: err}
	}
	return iconName, nil
}

func validateIconName(name string) error {
	if name == "" || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return &InvalidIconNameError{Name: name}
	}
	return nil
}
