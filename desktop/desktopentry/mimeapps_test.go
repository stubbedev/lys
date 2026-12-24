package desktopentry

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdg"
)

func TestSetDefaultKeepsTheFile(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv(xdg.ConfigHomeEnv, cfg)
	t.Setenv(xdg.CurrentDesktopEnv, "")
	path := filepath.Join(cfg, "mimeapps.list")
	_ = os.WriteFile(path, []byte("# mine\n[Default Applications]\ntext/plain=old.desktop;\nimage/png=keep.desktop;\n\n[Added Associations]\nimage/png=a.desktop;b.desktop;\n"), 0o600)
	if err := SetDefaults("b.desktop", []string{mediatype.PNG}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	want := "# mine\n[Default Applications]\ntext/plain=old.desktop;\nimage/png=b.desktop;\n\n[Added Associations]\nimage/png=b.desktop;a.desktop;\n"
	if string(data) != want {
		t.Errorf("mimeapps.list =\n%s\nwant\n%s", data, want)
	}
	// A fresh file gets both groups.
	_ = os.Remove(path)
	if err := SetDefaults("x.desktop", []string{mediatype.MP4}); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(path)
	if s := string(data); !strings.Contains(s, "[Default Applications]\nvideo/mp4=x.desktop;\n") || !strings.Contains(s, "[Added Associations]\nvideo/mp4=x.desktop;\n") {
		t.Errorf("fresh file =\n%s", s)
	}
}

func TestSetDefaultsWritesEveryTypeAndLeavesTheRestByteForByte(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv(xdg.ConfigHomeEnv, cfg)
	t.Setenv(xdg.CurrentDesktopEnv, wmipc.Program)
	path := filepath.Join(cfg, "mimeapps.list")
	before := "# my associations\n[Added Associations]\nimage/png=imv.desktop;\n\n[Default Applications]\n# browsers\ntext/html=old.desktop;\nimage/png=imv.desktop;\n\n\n"
	_ = os.WriteFile(path, []byte(before), 0o600)
	if err := SetDefaults("firefox.desktop", []string{"x-scheme-handler/http", "x-scheme-handler/https", mediatype.HTML}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	got := string(data)
	for _, keep := range []string{"# my associations\n[Added Associations]\nimage/png=imv.desktop;\n", "# browsers\ntext/html=firefox.desktop;\nimage/png=imv.desktop;\n"} {
		if !strings.Contains(got, keep) {
			t.Errorf("lost %q:\n%s", keep, got)
		}
	}
	for _, key := range []string{"x-scheme-handler/http=firefox.desktop;", "x-scheme-handler/https=firefox.desktop;"} {
		if strings.Count(got, key) != 2 {
			t.Errorf("%s is not both the default and the first added association:\n%s", key, got)
		}
	}
	if _, err := os.Stat(filepath.Join(cfg, "lys-wm-mimeapps.list")); !os.IsNotExist(err) {
		t.Errorf("the desktop-specific list was written: %v", err)
	}
	entries, _ := os.ReadDir(cfg)
	if len(entries) != 1 {
		t.Errorf("a temporary file was left: %v", entries)
	}
}

func TestSetKeyReplacesOrAddsOneLine(t *testing.T) {
	in := "# keep\n[Desktop Entry]\nName=Foot\nHidden=false\n\n[Desktop Action new]\nName=New\n"
	if got := string(SetKey([]byte(in), "Desktop Entry", "Hidden", "true")); got != "# keep\n[Desktop Entry]\nName=Foot\nHidden=true\n\n[Desktop Action new]\nName=New\n" {
		t.Errorf("replace: %q", got)
	}
	if got := string(SetKey([]byte("[Desktop Entry]\nName=Foot\n\n[Desktop Action new]\nName=New\n"), "Desktop Entry", "Hidden", "true")); got != "[Desktop Entry]\nName=Foot\nHidden=true\n\n[Desktop Action new]\nName=New\n" {
		t.Errorf("add to the group: %q", got)
	}
	if got := string(SetKey(nil, "Desktop Entry", "Hidden", "true")); got != "[Desktop Entry]\nHidden=true\n" {
		t.Errorf("new group: %q", got)
	}
}

func TestSetDefaultWithoutAConfigHomeWritesNoSystemList(t *testing.T) {
	system := t.TempDir()
	t.Setenv("HOME", "")
	t.Setenv(xdg.ConfigHomeEnv, "")
	t.Setenv(xdg.ConfigDirsEnv, system)
	t.Setenv(xdg.CurrentDesktopEnv, "")
	err := SetDefaults("b.desktop", []string{mediatype.PNG})
	if err == nil || !strings.Contains(err.Error(), "b.desktop") || !strings.Contains(err.Error(), mediatype.PNG) {
		t.Errorf("SetDefault without a config home: err = %v, want one naming the app and the type", err)
	}
	if entries, _ := os.ReadDir(system); len(entries) != 0 {
		t.Errorf("the system config dir was written: %v", entries)
	}
}

func TestResetForgetsTheUsersAssociationsOfTheTypesAndNothingElse(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv(xdg.ConfigHomeEnv, cfg)
	path := filepath.Join(cfg, "mimeapps.list")
	before := "# mine\n[Default Applications]\ntext/html=firefox.desktop;\nimage/png=imv.desktop;\n\n[Added Associations]\ntext/html=firefox.desktop;\n\n[Removed Associations]\ntext/html=old.desktop;\n"
	_ = os.WriteFile(path, []byte(before), 0o600)
	user, err := ReadUserAssociations()
	if err != nil || !user.Overrides([]string{"x-scheme-handler/http", mediatype.HTML}) || user.Overrides([]string{mediatype.Text}) {
		t.Fatalf("the user's list overrides text/html %v and not text/plain (%v)", user.Overrides([]string{mediatype.HTML}), err)
	}
	if err := ResetTypeAssociations([]string{"x-scheme-handler/http", mediatype.HTML}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	want := "# mine\n[Default Applications]\nimage/png=imv.desktop;\n\n[Added Associations]\n\n[Removed Associations]\n"
	if string(data) != want {
		t.Fatalf("after the reset the list reads\n%q\nwant\n%q", data, want)
	}
	if user, _ := ReadUserAssociations(); user.Overrides([]string{mediatype.HTML}) || !user.Overrides([]string{mediatype.PNG}) {
		t.Error("the reset type is still overridden, or the other one no longer is")
	}
	info, _ := os.Stat(path)
	if err := ResetTypeAssociations([]string{mediatype.HTML}); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.Stat(path); !again.ModTime().Equal(info.ModTime()) {
		t.Error("resetting a type the list does not name rewrote it")
	}
}

func TestWithoutAUserListNothingIsOverriddenAndResetNeedsAConfigHome(t *testing.T) {
	t.Setenv(xdg.ConfigHomeEnv, t.TempDir())
	user, err := ReadUserAssociations()
	if err != nil || user.Overrides([]string{mediatype.HTML}) {
		t.Fatalf("without a list text/html is overridden %v (%v)", user.Overrides([]string{mediatype.HTML}), err)
	}
	t.Setenv("HOME", "")
	t.Setenv(xdg.ConfigHomeEnv, "")
	if err := ResetTypeAssociations([]string{mediatype.HTML}); err == nil || !strings.Contains(err.Error(), mediatype.HTML) {
		t.Errorf("a reset without a config home: %v, want an error naming the type", err)
	}
}

func TestAMalformedUserListIsAnError(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv(xdg.ConfigHomeEnv, cfg)
	_ = os.WriteFile(filepath.Join(cfg, "mimeapps.list"), []byte("text/html=firefox.desktop;\n"), 0o600)
	if _, err := ReadUserAssociations(); !errors.Is(err, ErrMalformed) {
		t.Errorf("a key before any group read as %v, want ErrMalformed", err)
	}
}
