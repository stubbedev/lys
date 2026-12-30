package apptheme

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/posixlocale"
	"github.com/stubbedev/lys/lib/xdg"
)

func TestAnAppsIconsJoinTheSearchPathFromItsShareDirectory(t *testing.T) {
	t.Parallel()
	f := &fakeIconSearch{paths: []string{"/usr/share/icons"}}
	shipIcons("an-app", func() (string, error) { return "/opt/lys/bin/an-app", nil }, f.search())
	if want := []string{"/usr/share/icons", "/opt/lys/share/an-app/icons"}; !slices.Equal(f.paths, want) {
		t.Errorf("the search path is %q, want %q", f.paths, want)
	}
}

func TestAnAppThatCannotFindItselfKeepsTheSearchPath(t *testing.T) {
	t.Parallel()
	f := &fakeIconSearch{paths: []string{"/usr/share/icons"}}
	shipIcons("an-app", func() (string, error) { return "", errors.New("no /proc") }, f.search())
	if want := []string{"/usr/share/icons"}; !slices.Equal(f.paths, want) {
		t.Errorf("the search path is %q, want %q", f.paths, want)
	}
}

func TestAnAppIsCalledAsItsDesktopEntryDoes(t *testing.T) {
	t.Parallel()
	data := t.TempDir()
	entries := filepath.Join(data, "applications")
	if err := os.Mkdir(entries, 0o700); err != nil {
		t.Fatal(err)
	}
	const entry = "[Desktop Entry]\nType=Application\nName=An App\nName[de]=Eine App\nExec=/bin/sh\n"
	if err := os.WriteFile(filepath.Join(entries, "org.example.app.desktop"), []byte(entry), 0o600); err != nil {
		t.Fatal(err)
	}
	env := func(lang string) xdg.Env {
		vars := map[string]string{xdg.DataHomeEnv: data, xdg.DataDirsEnv: data, posixlocale.LangEnv: lang}
		return func(k string) string { return vars[k] }
	}
	for _, tc := range []struct{ id, lang, want string }{
		{"org.example.app", "en_US.UTF-8", "An App"},
		{"org.example.app", "de_DE.UTF-8", "Eine App"},
		{"org.example.other", "en_US.UTF-8", "an-app"},
	} {
		if got := (App{Program: "an-app", ID: tc.id}).name(env(tc.lang)); got != tc.want {
			t.Errorf("%s in %s is called %q, want %q", tc.id, tc.lang, got, tc.want)
		}
	}
}
