package fontscan

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestFontconfigPathIsSearchedBeforeTheDefault(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(second, "fonts.conf"), []byte("<fontconfig/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FONTCONFIG_FILE", "")
	if err := os.Unsetenv("FONTCONFIG_FILE"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FONTCONFIG_PATH", first+string(os.PathListSeparator)+second)
	vars := fcVarsFromEnv()
	vars.deps = &fcDeps{seen: map[string]bool{}}
	if want := []string{first, second, defaultFontconfigDir}; !slices.Equal(vars.paths, want) {
		t.Errorf("paths %q, want %q", vars.paths, want)
	}
	if got, want := vars.resolveRoot(discardLogger{}), filepath.Join(second, "fonts.conf"); got != want {
		t.Errorf("root %q, want %q", got, want)
	}
}

func TestFontconfigSearchPath(t *testing.T) {
	sep := string(os.PathListSeparator)
	for env, want := range map[string][]string{
		"":                      {defaultFontconfigDir},
		"/a":                    {"/a", defaultFontconfigDir},
		sep + "/a" + sep:        {"/a", defaultFontconfigDir},
		"/a" + sep + sep + "/b": {"/a", "/b", defaultFontconfigDir},
	} {
		if got := fontconfigSearchPath(env); !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", env, got, want)
		}
	}
}

func TestAChangedFontconfigPathIsNotServedTheCachedConfiguration(t *testing.T) {
	t.Setenv("FONTCONFIG_PATH", "/a")
	before := fcVarsFromEnv().environmentKey()
	t.Setenv("FONTCONFIG_PATH", "/b")
	if fcVarsFromEnv().environmentKey() == before {
		t.Error("two values of FONTCONFIG_PATH share a cached configuration")
	}
}

// An include marked ignore_missing="yes" that is not there is passed over
// in silence, as fontconfig does; a missing include without the mark is
// logged.
func TestOnlyARequiredMissingIncludeIsLogged(t *testing.T) {
	dir := t.TempDir()
	conf := filepath.Join(dir, "fonts.conf")
	body := `<fontconfig>
<include ignore_missing="yes">local.conf</include>
<include ignore_missing="yes">` + filepath.Join(dir, "absent-optional.conf") + `</include>
<include>required-relative.conf</include>
<include>` + filepath.Join(dir, "absent-required.conf") + `</include>
</fontconfig>`
	if err := os.WriteFile(conf, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FONTCONFIG_FILE", conf)
	t.Setenv("FONTCONFIG_PATH", dir)
	var logged recordingLogger
	if _, err := fcVarsFromEnv().parseFcConfig(&logged, time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(logged.lines, "\n")
	if strings.Contains(joined, "local.conf") || strings.Contains(joined, "absent-optional.conf") {
		t.Errorf("an optional include was logged:\n%s", joined)
	}
	if !strings.Contains(joined, "required-relative.conf") || !strings.Contains(joined, "absent-required.conf") {
		t.Errorf("a required missing include was not logged:\n%s", joined)
	}
}
