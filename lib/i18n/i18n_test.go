package i18n

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
)

func catalogs(t *testing.T) map[string]*Catalog {
	t.Helper()
	out := map[string]*Catalog{}
	for name, parse := range map[string]func([]byte) (*Catalog, error){
		"pl.po": ParsePO, "pl.le.mo": ParseMO, "pl.be.mo": ParseMO,
	} {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		c, err := parse(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out[name] = c
	}
	return out
}

func TestCatalogsTranslatePluralsContextsAndContinuations(t *testing.T) {
	for name, c := range catalogs(t) {
		if got := c.Get("Open"); got != "Otwórz" {
			t.Errorf("%s: Get(Open) = %q", name, got)
		}
		if got := c.GetCtx("menu", "Open"); got != "Otwórz…" {
			t.Errorf("%s: GetCtx(menu, Open) = %q", name, got)
		}
		for n, want := range map[int]string{1: "%d plik", 2: "%d pliki", 4: "%d pliki", 5: "%d plików", 12: "%d plików", 22: "%d pliki", 0: "%d plików"} {
			if got := c.GetN("%d file", "%d files", n); got != want {
				t.Errorf("%s: GetN(%d) = %q, want %q", name, n, got, want)
			}
		}
		if got := c.Get("Close"); got != "Close" {
			t.Errorf("%s: a fuzzy entry translated: %q", name, got)
		}
		if got := c.Get("Line one"); got != "Linia pierwsza\ndruga \"cytat\"" {
			t.Errorf("%s: continuation = %q", name, got)
		}
		if got := c.Get("Missing"); got != "Missing" {
			t.Errorf("%s: an unknown id = %q", name, got)
		}
		if got := c.GetN("%d apple", "%d apples", 3); got != "%d apples" {
			t.Errorf("%s: an unknown plural = %q", name, got)
		}
	}
}

func TestZeroCatalogIsTheIdentity(t *testing.T) {
	var c Catalog
	if c.Get("x") != "x" || c.GetN("a", "as", 2) != "as" || c.GetCtx("k", "y") != "y" {
		t.Error("the zero catalog translated")
	}
}

func TestPluralExpressions(t *testing.T) {
	for src, cases := range map[string]map[uint64]uint64{
		"(n != 1)": {0: 1, 1: 0, 2: 1},
		"n>1":      {0: 0, 1: 0, 2: 1},
		"0":        {5: 0},
		"n%10==1 && n%100!=11 ? 0 : n != 0 ? 1 : 2": {1: 0, 11: 1, 21: 0, 0: 2},
		"!(n==1)": {1: 0, 3: 1},
		"n/0":     {7: 0},
	} {
		f, err := compilePlural(src)
		if err != nil {
			t.Fatalf("%q: %v", src, err)
		}
		for n, want := range cases {
			if got := f(n); got != want {
				t.Errorf("%q at n=%d = %d, want %d", src, n, got, want)
			}
		}
	}
	for _, bad := range []string{"", "n ==", "(n", "n ? 1", "x", "n == 1;"} {
		if _, err := compilePlural(bad); err == nil {
			t.Errorf("%q compiled", bad)
		}
	}
}

func TestLanguagesPutLANGUAGEBeforeTheMessageLocale(t *testing.T) {
	env := map[string]string{"LANGUAGE": "de:fr_CA::de", "LANG": "en_US.UTF-8"}
	want := []string{"de", "fr_CA", "en_US.UTF-8"}
	if got := Languages(func(k string) string { return env[k] }); !slices.Equal(got, want) {
		t.Errorf("Languages(%v) = %v, want %v", env, got, want)
	}
}

func TestLanguagesWithoutLANGUAGETakeTheFirstSetCategory(t *testing.T) {
	for _, c := range []struct {
		env  map[string]string
		want []string
	}{
		{map[string]string{"LC_ALL": "fr_FR", "LC_MESSAGES": "de_DE", "LANG": "en_US"}, []string{"fr_FR"}},
		{map[string]string{"LC_ALL": "", "LC_MESSAGES": "de_DE.UTF-8@euro", "LANG": "en_US"}, []string{"de_DE.UTF-8@euro"}},
		{map[string]string{"LANG": "en_GB.UTF-8"}, []string{"en_GB.UTF-8"}},
		{map[string]string{}, nil},
	} {
		if got := Languages(func(k string) string { return c.env[k] }); !slices.Equal(got, c.want) {
			t.Errorf("Languages(%v) = %v, want %v", c.env, got, c.want)
		}
	}
}

func TestLanguagesDropTheLocalesNamingNoLanguage(t *testing.T) {
	for _, c := range []struct {
		env  map[string]string
		want []string
	}{
		{map[string]string{"LANG": "C"}, nil},
		{map[string]string{"LANG": "C.UTF-8"}, nil},
		{map[string]string{"LANG": "POSIX"}, nil},
		{map[string]string{"LC_ALL": "C", "LANG": "de_DE.UTF-8"}, nil},
		{map[string]string{"LANGUAGE": "C:POSIX.UTF-8:nl", "LANG": "C.UTF-8"}, []string{"nl"}},
	} {
		if got := Languages(func(k string) string { return c.env[k] }); !slices.Equal(got, c.want) {
			t.Errorf("Languages(%v) = %v, want %v", c.env, got, c.want)
		}
	}
}

func TestLocalesExpandFromTheEnvironment(t *testing.T) {
	env := map[string]string{"LANGUAGE": "nb_NO:de", "LC_MESSAGES": "fr_FR.UTF-8@euro", "LANG": "en_US.UTF-8"}
	getenv := func(k string) string { return env[k] }
	want := []string{"nb_NO", "nb", "de", "fr_FR@euro", "fr_FR", "fr@euro", "fr"}
	if got := LocalesOf(Languages(getenv)); !slices.Equal(got, want) {
		t.Errorf("LocalesOf(Languages(%v)) = %v, want %v", env, got, want)
	}
	env = map[string]string{"LC_MESSAGES": "C.UTF-8", "LANG": "en_US.UTF-8"}
	if got := LocalesOf(Languages(getenv)); len(got) != 0 {
		t.Errorf("the C locale gave %v", got)
	}
}

// The locales of languages named outright are those of the environment
// naming them, a repeat kept once, and none for none.
func TestLocalesOfLanguagesNamedOutright(t *testing.T) {
	want := []string{"nb_NO", "nb", "de_AT@euro", "de_AT", "de@euro", "de"}
	if got := LocalesOf([]string{"nb_NO", "de_AT.UTF-8@euro", "nb"}); !slices.Equal(got, want) {
		t.Errorf("LocalesOf = %v, want %v", got, want)
	}
	if got := LocalesOf(nil); len(got) != 0 {
		t.Errorf("no languages gave %v", got)
	}
}

func TestLoadPicksTheFirstLocaleWithACatalog(t *testing.T) {
	po, err := os.ReadFile("testdata/pl.po")
	if err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{"pl/LC_MESSAGES/app.po": {Data: po}, "xx/LC_MESSAGES/app.mo": {Data: []byte("junk")}}
	c, err := Load(fsys, "app", []string{"de", "pl_PL", "pl"})
	if err != nil || c.Get("Open") != "Otwórz" {
		t.Fatalf("Load = %v, %v", c, err)
	}
	if c, err := Load(fsys, "app", []string{"de"}); err != nil || c.Get("Open") != "Open" {
		t.Errorf("no catalog: %v, %v", c, err)
	}
	if _, err := Load(fsys, "app", []string{"xx"}); err == nil {
		t.Error("a corrupt catalog loaded")
	}
}

func TestLoadSystemSearchesTheDataHomeBeforeTheSystemDataDirs(t *testing.T) {
	user, err := os.ReadFile("testdata/pl.po")
	if err != nil {
		t.Fatal(err)
	}
	write := func(dataDir string, po []byte) {
		t.Helper()
		dir := filepath.Join(dataDir, "locale", "pl", "LC_MESSAGES")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "app.po"), po, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	home, empty, system := t.TempDir(), t.TempDir(), t.TempDir()
	write(home, user)
	write(system, []byte("msgid \"Open\"\nmsgstr \"System\"\n"))
	for _, c := range []struct{ dataHome, want string }{
		{home, "Otwórz"},
		{empty, "System"},
		{"relative", "System"},
	} {
		env := map[string]string{"XDG_DATA_DIRS": "relative:" + empty + ":" + system, "XDG_DATA_HOME": c.dataHome, "HOME": empty}
		cat, err := LoadSystem(func(name string) string { return env[name] }, "app", []string{"pl"})
		if err != nil {
			t.Fatalf("XDG_DATA_HOME=%s: %v", c.dataHome, err)
		}
		if got := cat.Get("Open"); got != c.want {
			t.Errorf("XDG_DATA_HOME=%s: Get(Open) = %q, want %q", c.dataHome, got, c.want)
		}
	}
}
