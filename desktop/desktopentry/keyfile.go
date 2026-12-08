// Package desktopentry reads freedesktop desktop entries the way gio
// does (GKeyFile + GDesktopAppInfo): the key-file grammar with its
// escapes and localized keys, the application directories and desktop
// ids, visibility (NoDisplay, Hidden, OnlyShowIn/NotShowIn, TryExec),
// Exec field-code expansion, and launching - pure Go, no gio.
package desktopentry

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
)

// DesktopGroup is the main group of a desktop entry.
const DesktopGroup = "Desktop Entry"

// KeyFile is a parsed key file: groups of key=value lines, with the
// localized variants (Name[de]) kept under their full key.
type KeyFile struct {
	groups map[string]map[string]string
	// languages is the locale fallback list LocaleString tries.
	languages []string
}

// ErrMalformed is a key file that does not parse.
var ErrMalformed = errors.New("desktopentry: malformed key file")

// ParseKeyFile parses a key file whose localized keys are read for
// locales, most specific first (i18n.Locales at a program's edge, or
// i18n.LocalesOf); none reads each key's own value. Blank lines and #
// comments are skipped; a key before any [group] or a line without '='
// is malformed, as GKeyFile refuses them.
func ParseKeyFile(data []byte, locales []string) (*KeyFile, error) {
	kf := &KeyFile{groups: map[string]map[string]string{}, languages: slices.Clone(locales)}
	var group map[string]string
	line := 0
	for raw := range strings.SplitSeq(string(data), "\n") {
		line++
		text := strings.TrimLeft(strings.TrimSuffix(raw, "\r"), " \t")
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		if strings.HasPrefix(text, "[") {
			name, ok := strings.CutSuffix(strings.TrimRight(text, " \t"), "]")
			if !ok {
				return nil, fmt.Errorf("%w: line %d: unterminated group", ErrMalformed, line)
			}
			name = name[1:]
			if _, dup := kf.groups[name]; !dup {
				kf.groups[name] = map[string]string{}
			}
			group = kf.groups[name]
			continue
		}
		key, value, ok := strings.Cut(text, "=")
		if !ok || group == nil {
			return nil, fmt.Errorf("%w: line %d", ErrMalformed, line)
		}
		key = strings.TrimRight(key, " \t")
		// A repeated key keeps the last value, as GKeyFile does.
		group[key] = strings.TrimLeft(value, " \t")
	}
	return kf, nil
}

// LoadKeyFile reads and parses a key file from disk, its localized keys
// read for locales (ParseKeyFile).
func LoadKeyFile(path string, locales []string) (*KeyFile, error) {
	data, err := os.ReadFile(path) //nolint:gosec // a desktop entry path the caller resolved
	if err != nil {
		return nil, err
	}
	return ParseKeyFile(data, locales)
}

// HasGroup reports whether the group exists.
func (kf *KeyFile) HasGroup(group string) bool {
	_, ok := kf.groups[group]
	return ok
}

// Keys is every key of the group, sorted.
func (kf *KeyFile) Keys(group string) []string {
	return slices.Sorted(maps.Keys(kf.groups[group]))
}

// Raw returns a key's value with no unescaping.
func (kf *KeyFile) Raw(group, key string) (string, bool) {
	v, ok := kf.groups[group][key]
	return v, ok
}

// String returns a key's value with the string escapes (\s \n \t \r
// \\) decoded.
func (kf *KeyFile) String(group, key string) (string, bool) {
	v, ok := kf.Raw(group, key)
	if !ok {
		return "", false
	}
	return unescape(v), true
}

// LocaleString returns the best localized variant of a key
// (Name[de_DE], Name[de], ...), else the plain key, as Localized has it
// for the key file's languages.
func (kf *KeyFile) LocaleString(group, key string) (string, bool) {
	return Localized(kf.groups[group], key, kf.languages)
}

// Localized is the value of key among a group's entries, as a key file
// holds them, for the first of locales, most specific first (de_DE, de,
// as i18n.LocalesOf has them), it has a variant for (key[de_DE],
// key[de]), else key's own, its escapes decoded; false for neither.
func Localized(entries map[string]string, key string, locales []string) (string, bool) {
	v, ok := localizedRaw(entries, key, locales)
	if !ok {
		return "", false
	}
	return unescape(v), true
}

// localizedRaw is Localized's value with its escapes kept.
func localizedRaw(entries map[string]string, key string, locales []string) (string, bool) {
	for _, locale := range locales {
		if v, ok := entries[key+"["+locale+"]"]; ok {
			return v, true
		}
	}
	v, ok := entries[key]
	return v, ok
}

// Bool reads a boolean key: exactly "true" or "false" (GKeyFile also
// takes 1 and 0); absent or anything else is false.
func (kf *KeyFile) Bool(group, key string) bool {
	v, ok := kf.Raw(group, key)
	if !ok {
		return false
	}
	switch strings.TrimSpace(v) {
	case "true", "1":
		return true
	}
	return false
}

// List reads a ;-separated list, escapes decoded and \; kept literal.
func (kf *KeyFile) List(group, key string) []string {
	v, ok := kf.Raw(group, key)
	if !ok {
		return nil
	}
	return splitList(v)
}

// LocaleList is List over the best localized variant.
func (kf *KeyFile) LocaleList(group, key string) []string {
	v, ok := localizedRaw(kf.groups[group], key, kf.languages)
	if !ok {
		return nil
	}
	return splitList(v)
}

func splitList(v string) []string {
	var out []string
	var cur strings.Builder
	for i := 0; i < len(v); i++ {
		switch {
		case v[i] == '\\' && i+1 < len(v) && v[i+1] == ';':
			cur.WriteByte(';')
			i++
		case v[i] == '\\' && i+1 < len(v):
			cur.WriteString(unescape(v[i : i+2]))
			i++
		case v[i] == ';':
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(v[i])
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func unescape(v string) string {
	if !strings.Contains(v, `\`) {
		return v
	}
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		if v[i] != '\\' || i+1 >= len(v) {
			b.WriteByte(v[i])
			continue
		}
		i++
		switch v[i] {
		case 's':
			b.WriteByte(' ')
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case '\\':
			b.WriteByte('\\')
		default:
			b.WriteByte('\\')
			b.WriteByte(v[i])
		}
	}
	return b.String()
}
