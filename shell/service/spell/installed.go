package spell

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/xdg"
)

// Installed is one installed Hunspell dictionary: Name is its file stem
// ("en_US"), Aff and Dic the absolute paths of its two files.
type Installed struct{ Name, Aff, Dic string }

// hunspellDir is the directory under a data directory dictionaries are
// installed in.
const hunspellDir = "hunspell"

// systemDirs are where distributions install dictionaries beside the
// XDG data directories.
var systemDirs = []string{"/usr/share/hunspell", "/usr/share/myspell", "/usr/share/myspell/dicts"}

// The file suffixes of a dictionary's word list and affix file.
const (
	dicSuffix = ".dic"
	affSuffix = ".aff"
)

// SearchDirs are the directories dictionaries are looked for in, most
// important first: hunspell under the XDG data home, then under each
// XDG data directory, then the distributions' own; absolute ones only,
// each once.
func SearchDirs(env xdg.Env) []string {
	data := env.DataSearchPath()
	out := make([]string, 0, len(data)+len(systemDirs))
	for _, dir := range data {
		out = append(out, filepath.Join(dir, hunspellDir))
	}
	out = append(out, systemDirs...)
	kept := out[:0]
	for _, dir := range out {
		if filepath.IsAbs(dir) && !slices.Contains(kept, dir) {
			kept = append(kept, dir)
		}
	}
	return kept
}

// List is every dictionary in dirs, a word list with its affix file
// beside it, the first directory winning a name, sorted by name. A
// directory that does not exist is passed over; one that cannot be read
// is in the error, with what the others hold still listed.
func List(dirs []string) ([]Installed, error) {
	var found []Installed
	var errs []error
	for _, dir := range dirs {
		abs, err := filepath.Abs(dir)
		if err != nil {
			errs = append(errs, fmt.Errorf("spell: dictionaries in %s: %w", dir, err))
			continue
		}
		entries, err := os.ReadDir(abs)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("spell: dictionaries in %s: %w", abs, err))
			continue
		}
		for _, e := range entries {
			name, ok := strings.CutSuffix(e.Name(), dicSuffix)
			if !ok || name == "" || slices.ContainsFunc(found, func(i Installed) bool { return i.Name == name }) {
				continue
			}
			d := Installed{Name: name, Dic: filepath.Join(abs, e.Name()), Aff: filepath.Join(abs, name+affSuffix)}
			if regular(d.Dic) && regular(d.Aff) {
				found = append(found, d)
			}
		}
	}
	slices.SortFunc(found, func(a, b Installed) int { return strings.Compare(a.Name, b.Name) })
	return found, errors.Join(errs...)
}

// regular reports path, its links followed, as a regular file.
func regular(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// Find is the dictionary installed for each language of langs, each
// once: the one named as the tag is (`en-US` read as `en_US`), else the
// first whose name is the language and a region (`de` finds `de_DE`).
// A language with no dictionary is passed over.
func Find(installed []Installed, langs []string) []Installed {
	var out []Installed
	for _, lang := range langs {
		tag := languageTag(lang)
		if tag == "" {
			continue
		}
		at := slices.IndexFunc(installed, func(i Installed) bool { return i.Name == tag })
		if at < 0 {
			at = slices.IndexFunc(installed, func(i Installed) bool { return strings.HasPrefix(i.Name, tag+"_") })
		}
		if at >= 0 && !slices.Contains(out, installed[at]) {
			out = append(out, installed[at])
		}
	}
	return out
}

// languageTag is lang as a dictionary names it: `_` between language
// and region, without a locale's encoding or modifier.
func languageTag(lang string) string {
	lang, _, _ = strings.Cut(lang, ".")
	lang, _, _ = strings.Cut(lang, "@")
	return strings.ReplaceAll(strings.TrimSpace(lang), "-", "_")
}
