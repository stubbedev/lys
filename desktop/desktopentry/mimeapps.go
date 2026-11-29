package desktopentry

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/xdg"
)

// The mimeapps.list file name and groups (the XDG mime-apps spec).
const (
	MimeAppsList = "mimeapps.list"

	DefaultApplications = "Default Applications"
	AddedAssociations   = "Added Associations"
	RemovedAssociations = "Removed Associations"
)

// MimeTypes is the entry's MimeType list.
func (a App) MimeTypes() []string { return a.file.List(DesktopGroup, "MimeType") }

// SetDefault is g_app_info_set_as_default_for_type: id becomes the
// default for mimeType in the user's mimeapps.list and the first of
// its added associations; the rest of the file is kept.
func SetDefault(id, mimeType string) error { return SetDefaults(id, []string{mimeType}) }

// SetDefaults makes id the default for every one of mimeTypes, as
// SetDefault does for one, in one atomic replacement of the user's
// mimeapps.list: other groups, keys and comments are kept byte for byte,
// and a desktop-specific list is never written. It
// is an error when the user has no configuration directory.
func SetDefaults(id string, mimeTypes []string) error {
	path, data, err := readUserList()
	if err != nil {
		return fmt.Errorf("desktopentry: making %s the default for %s: %w", id, strings.Join(mimeTypes, ", "), err)
	}
	lines := splitLines(data)
	kf, parseErr := ParseKeyFile(data)
	for _, mimeType := range mimeTypes {
		lines = setListKey(lines, DefaultApplications, mimeType, []string{id})
		var added []string
		if parseErr == nil {
			added = kf.List(AddedAssociations, mimeType)
		}
		added = append([]string{id}, slices.DeleteFunc(added, func(s string) bool { return s == id })...)
		lines = setListKey(lines, AddedAssociations, mimeType, added)
	}
	return writeUserList(path, lines)
}

// ResetTypeAssociations is g_app_info_reset_type_associations for each
// of mimeTypes: the user's mimeapps.list forgets its default, added and
// removed associations for them, so the system's lists and the
// installed apps decide again. The rest of the file is kept byte for
// byte, and a file that names none of them is left untouched.
func ResetTypeAssociations(mimeTypes []string) error {
	path, data, err := readUserList()
	if err != nil {
		return fmt.Errorf("desktopentry: resetting the associations of %s: %w", strings.Join(mimeTypes, ", "), err)
	}
	lines := splitLines(data)
	kept := lines
	for _, mimeType := range mimeTypes {
		for _, group := range userGroups {
			kept = deleteKey(kept, group, mimeType)
		}
	}
	if len(kept) == len(lines) {
		return nil
	}
	return writeUserList(path, kept)
}

var userGroups = []string{DefaultApplications, AddedAssociations, RemovedAssociations}

// UserAssociations is what the user's own mimeapps.list says about
// types, read once.
type UserAssociations struct{ file *KeyFile }

// ReadUserAssociations reads the user's mimeapps.list; a user without
// one, or without a configuration directory, has none.
func ReadUserAssociations() (UserAssociations, error) {
	config, ok := xdg.OS.ConfigHome()
	if !ok {
		return UserAssociations{}, nil
	}
	kf, err := LoadKeyFile(filepath.Join(config, MimeAppsList))
	switch {
	case os.IsNotExist(err):
		return UserAssociations{}, nil
	case err != nil:
		return UserAssociations{}, fmt.Errorf("desktopentry: reading the user's %s: %w", MimeAppsList, err)
	}
	return UserAssociations{file: kf}, nil
}

// Overrides reports whether the user's list associates any of
// mimeTypes, which ResetTypeAssociations undoes.
func (u UserAssociations) Overrides(mimeTypes []string) bool {
	if u.file == nil {
		return false
	}
	return slices.ContainsFunc(mimeTypes, func(t string) bool {
		return slices.ContainsFunc(userGroups, func(g string) bool {
			_, ok := u.file.Raw(g, t)
			return ok
		})
	})
}

func readUserList() (string, []byte, error) {
	config, ok := xdg.OS.ConfigHome()
	if !ok {
		return "", nil, errors.New("neither XDG_CONFIG_HOME nor HOME is an absolute path")
	}
	path := filepath.Join(config, MimeAppsList)
	data, err := os.ReadFile(path) //nolint:gosec // the user's own mimeapps.list
	if err != nil && !os.IsNotExist(err) {
		return "", nil, err
	}
	return path, data, nil
}

func writeUserList(path string, lines []string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // ~/.config, readable as any config dir
		return err
	}
	return atomicfile.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

func splitLines(data []byte) []string {
	text := strings.TrimSuffix(string(data), "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// SetKey is data, a key file, with key=value in group: the key's line
// replaced, or added at the end of its group, or the group added at the
// end; every other line is kept byte for byte.
func SetKey(data []byte, group, key, value string) []byte {
	return []byte(strings.Join(setKey(splitLines(data), group, key, value), "\n") + "\n")
}

func setListKey(lines []string, group, key string, values []string) []string {
	return setKey(lines, group, key, strings.Join(values, ";")+";")
}

func groupSpan(lines []string, group string) (start, end int) {
	start, end = -1, len(lines)
	for i, l := range lines {
		trimmed := strings.TrimSpace(l)
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			if start >= 0 {
				return start, i
			}
			if trimmed == "["+group+"]" {
				start = i
			}
		}
	}
	return start, end
}

func isKey(line, key string) bool {
	k, _, ok := strings.Cut(line, "=")
	return ok && strings.TrimSpace(k) == key
}

func deleteKey(lines []string, group, key string) []string {
	start, end := groupSpan(lines, group)
	if start < 0 {
		return lines
	}
	kept := slices.DeleteFunc(slices.Clone(lines[start+1:end]), func(l string) bool { return isKey(l, key) })
	return slices.Concat(lines[:start+1], kept, lines[end:])
}

func setKey(lines []string, group, key, value string) []string {
	entry := key + "=" + value
	start, end := groupSpan(lines, group)
	if start < 0 {
		if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
			lines = append(lines, "")
		}
		return append(lines, "["+group+"]", entry)
	}
	for i := start + 1; i < end; i++ {
		if isKey(lines[i], key) {
			lines[i] = entry
			return lines
		}
	}
	// After the group's last non-blank line.
	at := end
	for at > start+1 && strings.TrimSpace(lines[at-1]) == "" {
		at--
	}
	return slices.Insert(lines, at, entry)
}
