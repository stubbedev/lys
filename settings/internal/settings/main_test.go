package settings

import (
	"fmt"
	"os"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/greeterlocale"
	"github.com/stubbedev/lys/desktop/i18n/settingslocale"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/lib/posixlocale"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/settings/internal/locale"
)

const noHostDir = "/nonexistent/lys-settings-test"

var messageLocaleEnv = [...]string{"LANGUAGE", posixlocale.AllEnv, posixlocale.Messages, posixlocale.LangEnv}

// TestMain runs the package against a scratch home and no session:
// building a theme or a config reads, and the shell scaffolds, the
// user's config dir, and a test that wants a compositor starts its own.
// It also fixes the app's language to the en-US fallback before any
// test runs: every loader negotiates the desktop locale once, so a test
// that sets LC_ALL for a time locale would otherwise pick it for the
// rest of the run.
func TestMain(m *testing.M) {
	for _, key := range []string{xdg.ConfigDirsEnv, xdg.DataDirsEnv} {
		if err := os.Setenv(key, noHostDir); err != nil {
			panic(err)
		}
	}
	speakTheFallbackLanguage()
	if err := lyswmtest.Build(); err != nil {
		panic(err)
	}
	testhome.Run(m)
}

func speakTheFallbackLanguage() {
	for _, key := range messageLocaleEnv {
		if err := os.Unsetenv(key); err != nil {
			panic(err)
		}
	}
	for i, l := range messageLoaders() {
		if !speaksOnlyTheFallback(l) {
			panic(fmt.Sprintf("message loader %d negotiated %v with no locale set", i, l.Languages()))
		}
	}
}

func messageLoaders() []*i18n.Loader {
	return []*i18n.Loader{locale.T(), shelllocale.Desktop(), settingslocale.Desktop(), greeterlocale.Desktop()}
}

func speaksOnlyTheFallback(l *i18n.Loader) bool {
	langs := l.Languages()
	return len(langs) == 1 && langs[0].Equal(i18n.Fallback)
}

func TestATestsTimeLocaleLeavesTheAppSpeakingTheFallback(t *testing.T) {
	for _, key := range messageLocaleEnv {
		t.Setenv(key, "de_DE.utf8")
	}
	for i, l := range messageLoaders() {
		if !speaksOnlyTheFallback(l) {
			t.Errorf("message loader %d speaks %v under a German locale, want only %v", i, l.Languages(), i18n.Fallback)
		}
	}
	if got := locale.T().Get("settings-search-placeholder"); got != "Search settings" {
		t.Errorf("the search placeholder under a German locale reads %q", got)
	}
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestTemporaryDirectoriesAreOnATmpfs(t *testing.T) {
	var fs unix.Statfs_t
	dir := t.TempDir()
	if err := unix.Statfs(dir, &fs); err != nil || fs.Type != unix.TMPFS_MAGIC {
		t.Fatalf("%s: statfs %v, type %#x, want a tmpfs", dir, err, fs.Type)
	}
}

// inLanguage has the app speak lang until t ends.
func inLanguage(t *testing.T, lang string) {
	t.Helper()
	tr, err := i18n.Select(locale.Assets(), []i18n.LangID{i18n.MustLangID(lang)})
	if err != nil {
		t.Fatalf("select %s: %v", lang, err)
	}
	spoken := locale.T
	locale.T = func() *i18n.Loader { return tr }
	t.Cleanup(func() { locale.T = spoken })
}
