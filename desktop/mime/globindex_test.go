package mime

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/mime/mimetest"
	"github.com/stubbedev/lys/lib/mediatype"
)

func linearGlobTypes(db *Database, name string) []string {
	if g, ok := db.literal[name]; ok {
		return []string{g.mime}
	}
	lower := strings.ToLower(name)
	var types []string
	var best glob
	for _, g := range db.globs.all {
		candidate := lower
		if g.caseSensitive {
			candidate = name
		}
		if ok, _ := filepath.Match(g.pattern, candidate); !ok {
			continue
		}
		switch {
		case len(types) == 0 || g.weight > best.weight || (g.weight == best.weight && len(g.pattern) > len(best.pattern)):
			best, types = g, append(types[:0], g.mime)
		case g.weight == best.weight && len(g.pattern) == len(best.pattern) && !slices.Contains(types, g.mime):
			types = append(types, g.mime)
		}
	}
	return types
}

func nameFor(pattern string) string {
	var b strings.Builder
	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '*':
			b.WriteString("file")
		case '?':
			b.WriteByte('q')
		case '[':
			end := strings.IndexByte(pattern[i:], ']')
			b.WriteByte(pattern[i+1])
			i += end
		default:
			b.WriteByte(pattern[i])
		}
	}
	return b.String()
}

func realDatabase(t *testing.T) *Database {
	t.Helper()
	return Load([]string{mimetest.Dir(t, nil)})
}

func TestGlobIndexMatchesTheLinearScanOverARealDatabase(t *testing.T) {
	db := realDatabase(t)
	if len(db.globs.all) < 1000 {
		t.Fatalf("the real globs2 loaded %d globs, want over 1000", len(db.globs.all))
	}
	names := []string{
		"", ".", "noext", "Makefile", "makefile", "MAKEFILE", "makefile.am", "README", "readme.md", "README.MD",
		"archive.tar.gz", "ARCHIVE.TAR.GZ", "archive.tar.bz2", "a.b.c.d.jpg", ".hidden.png", ".png", "png",
		"code.c", "code.C", "code.cc", "x.gs", "x.GS", "perf.data", "core", "Core", "libfoo.so.1.2", "libfoo.so",
		"page.1", "page.10", "001.vdr", "0001.vdr", "a.anim1", "a.animj", "file~", "file,v", "file%", "Dockerfile.dev",
		"IMG_0001.jpg", "IMG_0001.JPG", "IMG_0001.Jpg", "report.pdf", "nothing.unknownxx", "trailing.", "ünïcödé.PNG",
	}
	variants := []func(string) string{
		func(n string) string { return n },
		strings.ToUpper,
		func(n string) string { return "Pre." + n },
		func(n string) string { return n + ".post" },
	}
	for i, g := range db.globs.all {
		names = append(names, variants[i%len(variants)](nameFor(g.pattern)))
	}
	for p := range db.literal {
		names = append(names, p, strings.ToUpper(p))
	}
	for _, name := range names {
		if got, want := db.globTypes(name), linearGlobTypes(db, name); !slices.Equal(got, want) {
			t.Errorf("globTypes(%q) = %q, the linear scan %q", name, got, want)
		}
	}
}

func TestTypeByNameOfANameNoGlobClaimsIsUnknown(t *testing.T) {
	db := realDatabase(t)
	for _, name := range []string{"nothing.unknownxx", "noext", "", "trailing.", "x.JPGX"} {
		if got := db.TypeByName(name); got != Unknown {
			t.Errorf("TypeByName(%q) = %q, want %q", name, got, Unknown)
		}
	}
}

func TestOnlyGlobsBeyondALiteralSuffixArePatternMatched(t *testing.T) {
	db := realDatabase(t)
	var complex []string
	for _, i := range db.globs.complex {
		complex = append(complex, db.globs.all[i].pattern)
	}
	slices.Sort(complex)
	want := []string{"*.[1-9]", "*.anim[1-9j]", "*.so.[0-9]*", "[0-9][0-9][0-9].vdr", "dockerfile.*", "makefile.*", "readme*", "sconscript.*"}
	if !slices.Equal(complex, want) {
		t.Errorf("pattern-matched globs = %q, want %q", complex, want)
	}
	if got := db.TypeByName("IMG_0001.JPG"); got != mediatype.JPEG {
		t.Errorf("TypeByName(IMG_0001.JPG) = %q, want image/jpeg", got)
	}
}

func TestTiedGlobsKeepDatabaseOrder(t *testing.T) {
	db := writeDB(t, map[string]string{"globs2": "50:text/x-wild:*.?y\n50:text/x-suffix:*.xy\n" +
		"50:text/x-cased:*.Xz:cs\n50:text/x-folded:*.xz\n40:text/x-light:*.xy\n50:text/x-shorter:*y\n"})
	for name, want := range map[string][]string{
		"a.xy": {"text/x-wild", "text/x-suffix"},
		"a.Xz": {"text/x-cased", "text/x-folded"},
		"a.xz": {"text/x-folded"},
		"a.zz": nil,
	} {
		if got := db.globTypes(name); !slices.Equal(got, want) {
			t.Errorf("globTypes(%q) = %q, want %q", name, got, want)
		}
	}
}
