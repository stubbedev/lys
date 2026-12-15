package spell

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/xdg"
)

// env is an environment of vars alone.
func env(vars map[string]string) xdg.Env { return func(name string) string { return vars[name] } }

func TestSearchDirsLookUnderTheDataDirectoriesThenTheSystemOnes(t *testing.T) {
	got := SearchDirs(env(map[string]string{"HOME": "/home/u", "XDG_DATA_DIRS": "/run/current-system/sw/share:relative:/usr/share"}))
	want := []string{
		"/home/u/.local/share/hunspell", "/run/current-system/sw/share/hunspell", "/usr/share/hunspell",
		"/usr/share/myspell", "/usr/share/myspell/dicts",
	}
	if !slices.Equal(got, want) {
		t.Errorf("SearchDirs = %q, want %q", got, want)
	}
	got = SearchDirs(env(map[string]string{"XDG_DATA_HOME": "/data", "HOME": "/home/u"}))
	want = []string{"/data/hunspell", "/usr/local/share/hunspell", "/usr/share/hunspell", "/usr/share/myspell", "/usr/share/myspell/dicts"}
	if !slices.Equal(got, want) {
		t.Errorf("without XDG_DATA_DIRS, SearchDirs = %q, want %q", got, want)
	}
	got = SearchDirs(env(map[string]string{"HOME": "relative"}))
	if slices.ContainsFunc(got, func(d string) bool { return !filepath.IsAbs(d) }) {
		t.Errorf("SearchDirs kept a relative directory: %q", got)
	}
}

func TestListFindsWordListsWithTheirAffixFiles(t *testing.T) {
	root := t.TempDir()
	first, second, gone := filepath.Join(root, "first"), filepath.Join(root, "second"), filepath.Join(root, "gone")
	for _, f := range []string{"first/en_US.dic", "first/en_US.aff", "first/lonely.dic", "first/notes.txt", "second/en_US.dic", "second/en_US.aff", "second/de_DE.dic", "second/de_DE.aff"} {
		write(t, filepath.Join(root, f), "1\nx\n")
	}
	if err := os.MkdirAll(filepath.Join(root, "store"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "store", "fr.dic"), "1\nx\n")
	write(t, filepath.Join(root, "store", "fr.aff"), "")
	for _, f := range []string{"fr.dic", "fr.aff"} {
		if err := os.Symlink(filepath.Join(root, "store", f), filepath.Join(second, f)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(second, "dir.dic"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := List([]string{gone, first, second})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []Installed{
		{Name: "de_DE", Dic: filepath.Join(second, "de_DE.dic"), Aff: filepath.Join(second, "de_DE.aff")},
		{Name: "en_US", Dic: filepath.Join(first, "en_US.dic"), Aff: filepath.Join(first, "en_US.aff")},
		{Name: "fr", Dic: filepath.Join(second, "fr.dic"), Aff: filepath.Join(second, "fr.aff")},
	}
	if !slices.Equal(got, want) {
		t.Errorf("List = %+v, want %+v", got, want)
	}
}

func TestListSaysWhatItCouldNotReadAndKeepsTheRest(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "ok", "en_US.dic"), "1\nx\n")
	write(t, filepath.Join(root, "ok", "en_US.aff"), "")
	notDir := filepath.Join(root, "file")
	write(t, notDir, "")
	got, err := List([]string{notDir, filepath.Join(root, "ok")})
	if err == nil {
		t.Error("a directory that is a file was read without an error")
	}
	if len(got) != 1 || got[0].Name != "en_US" {
		t.Errorf("List = %+v, want en_US still listed", got)
	}
}

func TestFindPicksADictionaryPerLanguage(t *testing.T) {
	installed := []Installed{{Name: "de_AT"}, {Name: "de_DE"}, {Name: "en_GB"}, {Name: "en_US"}, {Name: "pt_BR"}}
	for _, c := range []struct {
		langs []string
		want  []string
	}{
		{[]string{"en-US"}, []string{"en_US"}},
		{[]string{"en_US.UTF-8"}, []string{"en_US"}},
		{[]string{"de"}, []string{"de_AT"}},
		{[]string{"pt_BR", "pt"}, []string{"pt_BR"}},
		{[]string{"en_US", "en", "de_DE"}, []string{"en_US", "en_GB", "de_DE"}},
		{[]string{"fr", "", "e"}, nil},
		{[]string{"en_US", "en_US"}, []string{"en_US"}},
	} {
		var got []string
		for _, d := range Find(installed, c.langs) {
			got = append(got, d.Name)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("Find(%q) = %q, want %q", c.langs, got, c.want)
		}
	}
}
