package icons

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/icons/icontest"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/xdg"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestInstallingTheBundleWritesAnIconOnce(t *testing.T) {
	m := newTestManager(t, icontest.NewCDN(nil))
	names, err := m.InstallBundle()
	if err != nil || len(names) == 0 || slices.ContainsFunc(names, func(name string) bool { return !Bundled(name) || !m.IsInstalled(name) }) {
		t.Fatalf("installed %d icons, %v", len(names), err)
	}
	stat := func(name string) os.FileInfo {
		st, err := os.Stat(filepath.Join(m.Registry().IconsDir(), name+".svg"))
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	kept, changed := stat(names[0]), stat(names[1])
	write(t, filepath.Join(m.Registry().IconsDir(), names[1]+".svg"), "not what lys ships")
	if again, err := m.InstallBundle(); err != nil || !slices.Equal(again, names) {
		t.Errorf("the second time: %d icons, %v", len(again), err)
	}
	if !os.SameFile(kept, stat(names[0])) {
		t.Error("an icon that was there was written again")
	}
	if stat(names[1]).Size() != changed.Size() {
		t.Error("an icon that was changed was left")
	}
}

func TestExportCopiesTheIconsOfEveryRoot(t *testing.T) {
	m := newTestManager(t, icontest.NewCDN(nil))
	data, dir := t.TempDir(), filepath.Join(t.TempDir(), "out")
	t.Setenv(xdg.DataDirsEnv, data)
	if names, err := m.Export(dir); err != nil || len(names) != 0 {
		t.Errorf("with no icons: got %q, %v", names, err)
	}
	if exists(dir) {
		t.Error("a directory was made for no icons")
	}
	system := filepath.Join(data, identity.Name, "icons", IconsSubdir)
	write(t, filepath.Join(system, "tb-both.svg"), "the system's")
	write(t, filepath.Join(system, "tb-system.svg"), "the system's")
	write(t, filepath.Join(m.Registry().IconsDir(), "tb-both.svg"), "the user's")
	names, err := m.Export(dir)
	if err != nil || !slices.Equal(names, []string{"tb-both", "tb-system"}) {
		t.Fatalf("got %q, %v", names, err)
	}
	for name, want := range map[string]string{"tb-both": "the user's", "tb-system": "the system's"} {
		if got := readFile(t, filepath.Join(dir, name+".svg")); got != want {
			t.Errorf("%s is %q, want %q", name, got, want)
		}
	}
}

func TestExportGoesOnPastAnIconItCannotCopy(t *testing.T) {
	m := newTestManager(t, icontest.NewCDN(nil))
	if err := os.MkdirAll(filepath.Join(m.Registry().IconsDir(), "tb-a.svg"), 0o750); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(m.Registry().IconsDir(), "tb-b.svg"), "b")
	names, err := m.Export(t.TempDir())
	var unread *ReadError
	if !slices.Equal(names, []string{"tb-b"}) || !errors.As(err, &unread) {
		t.Errorf("got %q, %v; want tb-b and the failure to read tb-a", names, err)
	}
}

func TestImportTakesAFileWithANameOrADirectory(t *testing.T) {
	m := newTestManager(t, icontest.NewCDN(nil))
	dir := t.TempDir()
	file := filepath.Join(dir, "home.svg")
	write(t, file, homeSVG)
	for _, tc := range []struct {
		path, name, want string
		err              error
	}{
		{path: file, name: "mine", want: "cm-mine-symbolic"},
		{path: file, err: ErrNameRequired},
		{path: dir, want: "cm-home-symbolic"},
	} {
		result, err := m.Import(tc.path, tc.name)
		if !errors.Is(err, tc.err) || (tc.want != "" && !slices.Equal(result.Installed, []string{tc.want})) {
			t.Errorf("import %s as %q: got %+v, %v; want %q, %v", tc.path, tc.name, result, err, tc.want, tc.err)
		}
	}
}

func TestMissingIsWhatTheConfigNamesAndNobodyInstalled(t *testing.T) {
	m := newTestManager(t, icontest.NewCDN(nil))
	write(t, filepath.Join(m.Registry().IconsDir(), "tb-here-symbolic.svg"), homeSVG)
	missing, err := m.Missing(Referenced(map[string]any{"icons": []any{"tb-here-symbolic", "ld-not-here-symbolic", "cm-mine-symbolic", "no icon"}}))
	want := []MissingIcon{
		{Name: "cm-mine-symbolic", From: FromImport, Slug: "mine"},
		{Name: "ld-not-here-symbolic", From: FromCDN, Source: Lucide.CLIName, Slug: "not-here"},
	}
	if err != nil || !slices.Equal(missing, want) {
		t.Errorf("got %+v, %v; want %+v", missing, err, want)
	}
}

func TestRemoveStaysInTheIconsDirectory(t *testing.T) {
	m := newTestManager(t, icontest.NewCDN(nil))
	outside := filepath.Join(m.Registry().BasePath(), "outside.svg")
	write(t, outside, homeSVG)
	if err := os.MkdirAll(m.Registry().IconsDir(), 0o750); err != nil {
		t.Fatal(err)
	}
	var invalid *InvalidIconNameError
	if err := m.Remove("../../../outside"); !errors.As(err, &invalid) || !exists(outside) {
		t.Errorf("got %v, want a refusal", err)
	}
}

func TestTheOriginOfAnIcon(t *testing.T) {
	for name, want := range map[string]string{
		"tb-home-symbolic": Tabler.CLIName, "tbf-home-symbolic": TablerFilled.CLIName, "lys-logo-symbolic": OwnOrigin,
		"cm-mine-symbolic": CustomOrigin, "firefox": "", "zz-home-symbolic": "",
	} {
		if got := Origin(name); got != want {
			t.Errorf("%s is from %q, want %q", name, got, want)
		}
	}
}
