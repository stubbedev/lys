package settings

import (
	"cmp"
	"slices"
	"strings"
	"sync"

	"github.com/stubbedev/lys/lib/glibclocale"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/stubbedev/lys/settings/internal/locale"
)

func interfaceLanguage() language.Tag {
	if langs := locale.T().Languages(); len(langs) > 0 {
		if tag, err := language.Parse(langs[0].String()); err == nil {
			return tag
		}
	}
	return language.English
}

func localeTag(name string) (language.Tag, bool) {
	base, _, _ := strings.Cut(name, ".")
	base, _, _ = strings.Cut(base, "@")
	tag, err := language.Parse(strings.ReplaceAll(base, "_", "-"))
	return tag, err == nil && base != ""
}

func localeLabel(namer display.Namer, name string) string {
	tag, ok := localeTag(name)
	if !ok {
		return name
	}
	label := namer.Name(tag)
	if label == "" {
		return name
	}
	if strings.Contains(name, ".") && !strings.HasSuffix(strings.ToLower(name), ".utf-8") && !strings.HasSuffix(strings.ToLower(name), ".utf8") {
		return label + " (" + name + ")"
	}
	return label
}

// installedLocales are the locales the system has, in the order of
// their labels, the names they read as in the interface's language.
type installedLocales struct {
	names, labels, normalized []string
}

// listedLocales are the window's one listing of the installed locales,
// which every editor listing them reads: the listing, the interface's
// language its labels read as, and how many listings it ran.
type listedLocales struct {
	src   glibclocale.Source
	mu    sync.Mutex
	lang  language.Tag
	list  installedLocales
	ok    bool
	lists int
}

// get is the installed locales, listed again only when the interface's
// language moved.
func (c *listedLocales) get() (installedLocales, error) {
	lang := interfaceLanguage()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ok && c.lang == lang {
		return c.list, nil
	}
	list, err := readInstalledLocales(c.src)
	if err != nil {
		return installedLocales{}, err
	}
	c.lang, c.list, c.ok, c.lists = lang, list, true, c.lists+1
	return list, nil
}

// locales is the window's one listing of the installed locales.
func (k *kit) locales() *listedLocales {
	if k.listed == nil {
		k.listed = &listedLocales{src: k.host.locales}
	}
	return k.listed
}

// readInstalledLocales lists and labels the system's locales, work for
// the background: each label is a lookup in the language display tables.
func readInstalledLocales(src glibclocale.Source) (installedLocales, error) {
	names, err := listLocales(src)
	if err != nil {
		return installedLocales{}, err
	}
	return labelLocales(names), nil
}

func labelLocales(names []string) installedLocales {
	namer := display.Tags(interfaceLanguage())
	type entry struct{ name, label, key string }
	entries := make([]entry, len(names))
	for i, n := range names {
		label := localeLabel(namer, n)
		entries[i] = entry{n, label, strings.ToLower(label)}
	}
	slices.SortStableFunc(entries, func(a, b entry) int {
		return cmp.Or(cmp.Compare(a.key, b.key), cmp.Compare(a.name, b.name))
	})
	l := installedLocales{names: make([]string, len(entries)), labels: make([]string, len(entries)), normalized: make([]string, len(entries))}
	for i, e := range entries {
		l.names[i], l.labels[i], l.normalized[i] = e.name, e.label, glibclocale.Normalize(e.name)
	}
	return l
}

// index is where the locale name is listed, whatever its codeset is
// spelled as, -1 when it is not.
func (l installedLocales) index(name string) int {
	return slices.Index(l.normalized, glibclocale.Normalize(name))
}
