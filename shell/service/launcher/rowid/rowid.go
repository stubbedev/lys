// Package rowid names a row of the launcher's search panel across
// sessions and processes: `<source>/<entry id>`, the form the config
// keeps, and its reference, the form a global shortcut and a
// `lys-launcher://` link carry it in.
package rowid

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
)

// ID names a row of the root: the source it comes from, as
// launcher.search.providers names it, and its entry's ID, as
// `<source>/<entry id>`.
type ID string

// separator parts an ID's source from its entry's ID.
const separator = "/"

// AppEntry comes before the desktop id of an app in the entry's ID of its
// row, which SearchApps lists.
const AppEntry = "app:"

// The entries' IDs of SearchSystem.
const (
	SystemLock       = "system:lock"
	SystemSwitchUser = "system:switch-user"
	SystemSuspend    = "system:suspend"
	SystemLogout     = "system:logout"
	SystemReboot     = "system:reboot"
	SystemShutdown   = "system:shutdown"
)

// NoteOnWallpaper is the entry's ID of SearchNotes that has a note chosen for the
// wallpaper.
const NoteOnWallpaper = "note-wallpaper"

// Scheme is the URL scheme of a link that runs a row.
const Scheme = "lys-launcher"

// runHost is the host of a link that runs a row.
const runHost = "run"

// New is the ID of the entry id of source.
func New(source config.LauncherSearchProvider, entry string) ID {
	return ID(string(source) + separator + entry)
}

// Split is the source and the entry's ID id names; false for text that
// names no source and entry.
func (id ID) Split() (config.LauncherSearchProvider, string, bool) {
	source, entry, ok := strings.Cut(string(id), separator)
	return config.LauncherSearchProvider(source), entry, ok && source != "" && entry != ""
}

// Parse reads s as an ID: a known source and an entry's ID.
func Parse(s string) (ID, error) {
	source, entry, ok := ID(s).Split()
	if !ok {
		return "", fmt.Errorf("%q is not <source>/<row>", s)
	}
	if _, err := config.ParseLauncherSearchProvider(string(source)); err != nil {
		return "", fmt.Errorf("row %q: %w", s, err)
	}
	return New(source, entry), nil
}

// ParseTarget reads what a user or a program names a row to run by: an ID
// or a link to run one.
func ParseTarget(s string) (ID, error) {
	if strings.HasPrefix(s, Scheme+":") {
		return ParseURL(s)
	}
	return Parse(s)
}

// Ref is id as one word: its source, the separator and its entry's ID
// escaped, so it holds no space and no second separator. A global
// shortcut is registered by it and a link carries it.
func (id ID) Ref() string {
	source, entry, _ := strings.Cut(string(id), separator)
	return source + separator + url.PathEscape(entry)
}

// ParseRef reads ref, an ID's Ref, back into the ID.
func ParseRef(ref string) (ID, error) {
	source, escaped, ok := strings.Cut(ref, separator)
	if !ok {
		return "", fmt.Errorf("%q is not <source>/<row>", ref)
	}
	entry, err := url.PathUnescape(escaped)
	if err != nil {
		return "", fmt.Errorf("row %q: %w", ref, err)
	}
	if strings.Contains(escaped, separator) {
		return "", fmt.Errorf("row %q: its entry is not escaped", ref)
	}
	return Parse(source + separator + entry)
}

// URL is the link that runs id: lys-launcher://run/<ref>.
func (id ID) URL() string { return Scheme + "://" + runHost + separator + id.Ref() }

// errNotRunLink is a URL that is no link to run a row.
var errNotRunLink = errors.New("not a " + Scheme + "://" + runHost + "/<source>/<row> link")

// ParseURL reads a link to run a row: the scheme, the run host and the
// row's Ref as its path, and nothing else.
func ParseURL(raw string) (ID, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%q: %w", raw, err)
	}
	if u.Scheme != Scheme || u.Host != runHost || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return "", fmt.Errorf("%q: %w", raw, errNotRunLink)
	}
	ref, ok := strings.CutPrefix(u.EscapedPath(), separator)
	if !ok {
		return "", fmt.Errorf("%q: %w", raw, errNotRunLink)
	}
	id, err := ParseRef(ref)
	if err != nil {
		return "", fmt.Errorf("%q: %w", raw, err)
	}
	return id, nil
}
