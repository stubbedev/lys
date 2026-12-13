// Package mime is the system's shared-mime-info database in pure Go: a
// file's mimetype from its name (g_content_type_guess with no data) or
// from its name and contents (the spec's glob and magic checking order),
// the generic icon for a type (g_content_type_get_generic_icon_name),
// and its aliases, parents and description.
package mime

import (
	"bufio"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/stubbedev/lys/lib/xdg"
)

// Unknown is what a name no glob claims guesses as.
const Unknown = "application/octet-stream"

// glob is one globs2 line.
type glob struct {
	weight        int
	mime          string
	pattern       string
	caseSensitive bool
}

// Database is a loaded shared-mime-info glob table plus the generic
// icon map.
type Database struct {
	literal map[string]glob
	globs   globIndex
	icons   map[string]string
	// aliases maps an alias to its canonical type; parents a type to
	// the types it subclasses.
	aliases map[string]string
	parents map[string][]string
	// dirs are the data directories loaded, which Comment reads the
	// per-type files of; comments caches what it read.
	dirs      []string
	comments  sync.Map
	magicOnce sync.Once
	magic     magicTable
}

var (
	systemOnce sync.Once
	system     *Database
)

// System loads the database from the XDG data directories, DataDirs,
// once. A missing database guesses Unknown for everything.
func System() *Database {
	systemOnce.Do(func() { system = Load(DataDirs()) })
	return system
}

// DataDirs is the XDG data directory search order of the process
// environment, [xdg.Env.DataSearchPath].
func DataDirs() []string { return xdg.OS.DataSearchPath() }

// Load reads mime/globs2, generic-icons, aliases and subclasses from
// each data dir, an earlier directory's entry for the same pattern
// winning; the magic is read on the first content sniff.
func Load(dirs []string) *Database {
	db := &Database{
		literal: map[string]glob{}, icons: map[string]string{},
		aliases: map[string]string{}, parents: map[string][]string{},
		dirs: dirs,
	}
	seen := map[string]bool{}
	globs := db.parseGlobs(strings.NewReader(lysGlobs), seen, nil)
	for _, dir := range dirs {
		globs = db.readGlobs(filepath.Join(dir, "mime", "globs2"), seen, globs)
		db.readIcons(filepath.Join(dir, "mime", "generic-icons"))
		db.readPairs(filepath.Join(dir, "mime", "aliases"), func(alias, canonical string) {
			if _, ok := db.aliases[alias]; !ok {
				db.aliases[alias] = canonical
			}
		})
		db.readPairs(filepath.Join(dir, "mime", "subclasses"), func(child, parent string) {
			db.parents[child] = append(db.parents[child], parent)
		})
	}
	db.globs = indexGlobs(globs)
	return db
}

func (db *Database) readGlobs(path string, seen map[string]bool, globs []glob) []glob {
	f, err := os.Open(path) //nolint:gosec // a system data file
	if err != nil {
		return globs
	}
	defer func() { _ = f.Close() }()
	return db.parseGlobs(f, seen, globs)
}

func (db *Database) parseGlobs(r io.Reader, seen map[string]bool, globs []glob) []glob {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(line, ":")
		if len(parts) < 3 {
			continue
		}
		weight, err := strconv.Atoi(parts[0])
		if err != nil {
			continue
		}
		g := glob{weight: weight, mime: parts[1], pattern: parts[2]}
		if len(parts) > 3 {
			for flag := range strings.SplitSeq(parts[3], ",") {
				if flag == "cs" {
					g.caseSensitive = true
				}
			}
		}
		key := g.pattern + "\x00" + g.mime
		if seen[key] {
			continue
		}
		seen[key] = true
		if !strings.ContainsAny(g.pattern, "*?[") {
			if _, ok := db.literal[g.pattern]; !ok {
				db.literal[g.pattern] = g
			}
			continue
		}
		if !g.caseSensitive {
			g.pattern = strings.ToLower(g.pattern)
		}
		globs = append(globs, g)
	}
	return globs
}

func (db *Database) readIcons(path string) {
	f, err := os.Open(path) //nolint:gosec // a system data file
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		mime, icon, ok := strings.Cut(sc.Text(), ":")
		if !ok || strings.HasPrefix(mime, "#") {
			continue
		}
		if _, exists := db.icons[mime]; !exists {
			db.icons[mime] = icon
		}
	}
}

// TypeByName guesses the mimetype of a file from its base name: a
// literal name first, then the heaviest matching glob (the longest on a
// tie), else Unknown.
func (db *Database) TypeByName(path string) string {
	types := db.globTypes(filepath.Base(path))
	if len(types) == 0 {
		return Unknown
	}
	return types[0]
}

// globTypes is every type name's best glob match claims: the literal
// name's one type, else the distinct types of the heaviest, then
// longest, matching globs, in database order.
func (db *Database) globTypes(name string) []string {
	if g, ok := db.literal[name]; ok {
		return []string{g.mime}
	}
	var types []string
	var best glob
	for _, i := range db.globs.matching(name) {
		g := db.globs.all[i]
		switch {
		case len(types) == 0 || g.weight > best.weight || (g.weight == best.weight && len(g.pattern) > len(best.pattern)):
			best, types = g, append(types[:0], g.mime)
		case g.weight == best.weight && len(g.pattern) == len(best.pattern) && !slices.Contains(types, g.mime):
			types = append(types, g.mime)
		}
	}
	return types
}

// fileGlyphs maps the freedesktop generic icons shared-mime-info names
// onto lys-shell's Lucide file glyphs.
var fileGlyphs = map[string]string{
	"application-x-addon":      "ld-file-box-symbolic",
	"application-x-executable": "ld-file-terminal-symbolic",
	"audio-x-generic":          "ld-file-music-symbolic",
	"emblem-mail":              "ld-mail-symbolic",
	"emblem-symbolic-link":     "ld-file-symlink-symbolic",
	"folder":                   "ld-folder-symbolic",
	"font-x-generic":           "ld-file-type-symbolic",
	"image-x-generic":          "ld-file-image-symbolic",
	"media-floppy":             "ld-save-symbolic",
	"media-optical":            "ld-disc-3-symbolic",
	"package-x-generic":        "ld-file-archive-symbolic",
	"security-high":            "ld-file-key-symbolic",
	"text-html":                "ld-file-code-symbolic",
	"text-x-generic":           "ld-file-text-symbolic",
	"text-x-generic-template":  "ld-file-text-symbolic",
	"text-x-script":            "ld-file-code-symbolic",
	"user-home":                "ld-house-symbolic",
	"video-x-generic":          "ld-file-play-symbolic",
	"x-office-address-book":    "ld-file-user-symbolic",
	"x-office-calendar":        "ld-calendar-symbolic",
	"x-office-document":        "ld-file-text-symbolic",
	"x-office-presentation":    "ld-presentation-symbolic",
	"x-office-spreadsheet":     "ld-file-spreadsheet-symbolic",
}

// plainFileGlyph is the file glyph for a generic icon fileGlyphs lacks.
const plainFileGlyph = "ld-file-symbolic"

// FileIcon names the Lucide glyph for a file of mimeType: the glyph of
// its generic icon, the plain file for a generic icon without one.
func (db *Database) FileIcon(mimeType string) string {
	if glyph, ok := fileGlyphs[db.genericIcon(mimeType)]; ok {
		return glyph
	}
	return plainFileGlyph
}

// genericIcon names the generic icon for a mimetype: the database's
// generic-icons entry, else `<media>-x-generic` (image-x-generic,
// text-x-generic), which is gio's rule; empty for a malformed type.
func (db *Database) genericIcon(mimeType string) string {
	if icon, ok := db.icons[mimeType]; ok {
		return icon
	}
	media, _, ok := strings.Cut(mimeType, "/")
	if !ok || media == "" {
		return ""
	}
	return media + "-x-generic"
}

// readPairs feeds each "a b" line of a two-column mime file to add.
func (db *Database) readPairs(path string, add func(a, b string)) {
	f, err := os.Open(path) //nolint:gosec // a system data file
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		a, b, ok := strings.Cut(sc.Text(), " ")
		if ok && !strings.HasPrefix(a, "#") {
			add(a, b)
		}
	}
}

// Canonical is mimeType with its alias resolved: the type itself when it
// is no alias.
func (db *Database) Canonical(mimeType string) string {
	if c, ok := db.aliases[mimeType]; ok {
		return c
	}
	return mimeType
}

// IsA reports whether mimeType is base or a subtype of it, with
// aliases resolved: g_content_type_is_a, shared-mime-info's
// is_subclass. Beyond the subclasses file every text/* is a
// text/plain and every non-inode type an application/octet-stream.
func (db *Database) IsA(mimeType, base string) bool {
	mimeType, base = db.Canonical(mimeType), db.Canonical(base)
	seen := map[string]bool{}
	var walk func(t string) bool
	walk = func(t string) bool {
		if t == base {
			return true
		}
		if seen[t] {
			return false
		}
		seen[t] = true
		if base == "text/plain" && strings.HasPrefix(t, "text/") {
			return true
		}
		if base == "application/octet-stream" && !strings.HasPrefix(t, "inode/") {
			return true
		}
		for _, p := range db.parents[t] {
			if walk(db.Canonical(p)) {
				return true
			}
		}
		return false
	}
	return walk(mimeType)
}

// Comment is mimeType's description in English ("JPEG image"), from
// the first data directory whose mime/<type>.xml has one; "" for a type
// none describes. Each type's file is read once.
func (db *Database) Comment(mimeType string) string { return db.CommentIn(mimeType, nil) }

// CommentIn is mimeType's description in the first of langs the file
// translates it to, each tried as written ("pt_BR") and then as its
// language alone ("pt"), else in English.
func (db *Database) CommentIn(mimeType string, langs []string) string {
	comments := db.commentsOf(db.Canonical(mimeType))
	for _, lang := range langs {
		lang = strings.ReplaceAll(lang, "-", "_")
		if c, ok := comments[lang]; ok {
			return c
		}
		base, _, _ := strings.Cut(lang, "_")
		if c, ok := comments[base]; ok {
			return c
		}
	}
	return comments[""]
}

func (db *Database) commentsOf(mimeType string) map[string]string {
	if c, ok := db.comments.Load(mimeType); ok {
		return c.(map[string]string) //nolint:errcheck // only comment maps are stored
	}
	comments := map[string]string{}
	for _, dir := range db.dirs {
		if c, ok := readComments(filepath.Join(dir, "mime", mimeType+".xml")); ok {
			comments = c
			break
		}
	}
	db.comments.Store(mimeType, comments)
	return comments
}

// readComments is every <comment> of a per-type file that
// update-mime-database wrote, by its xml:lang ("" for the untranslated
// one); false when the file cannot be read or holds no untranslated one.
func readComments(path string) (map[string]string, bool) {
	f, err := os.Open(path) //nolint:gosec // a shared-mime-info file in a data directory
	if err != nil {
		return nil, false
	}
	defer func() { _ = f.Close() }()
	out := map[string]string{}
	dec := xml.NewDecoder(f)
	for {
		tok, err := dec.Token()
		if err != nil {
			_, ok := out[""]
			return out, ok
		}
		start, ok := tok.(xml.StartElement)
		if !ok || start.Name.Local != "comment" {
			continue
		}
		lang := ""
		for _, a := range start.Attr {
			if a.Name.Local == "lang" {
				lang = a.Value
			}
		}
		var text string
		if err := dec.DecodeElement(&text, &start); err != nil {
			return nil, false
		}
		out[lang] = text
	}
}

// Lineage is mimeType with its alias resolved, then every type it
// subclasses, nearest first, each text/* type reaching PlainText: the
// types an app can open it as, most specific first. Unlike IsA it does
// not end in Unknown, which every file is.
func (db *Database) Lineage(mimeType string) []string {
	lineage := []string{db.Canonical(mimeType)}
	for i := 0; i < len(lineage); i++ {
		for _, p := range db.parents[lineage[i]] {
			if p = db.Canonical(p); !slices.Contains(lineage, p) {
				lineage = append(lineage, p)
			}
		}
	}
	if !slices.Contains(lineage, PlainText) && slices.ContainsFunc(lineage, func(t string) bool { return strings.HasPrefix(t, "text/") }) {
		lineage = append(lineage, PlainText)
	}
	return lineage
}
