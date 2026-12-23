package client

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/icons"
	"github.com/stubbedev/lys/desktop/resources"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/mail/mailapi"
)

func resource(t *testing.T, name string) *desktopentry.KeyFile {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "resources", name))
	if err != nil {
		t.Fatal(err)
	}
	kf, err := desktopentry.ParseKeyFile(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	return kf
}

func TestTheDesktopFileStartsTheClientMatchedToItsWindow(t *testing.T) {
	kf := resource(t, mailapi.AppID+".desktop")
	for key, want := range map[string]string{"StartupWMClass": mailapi.AppID, "Icon": Program, "Exec": Program + " %u", "Type": "Application"} {
		if got, _ := kf.String(desktopentry.DesktopGroup, key); got != want {
			t.Errorf("%s=%q, want %q", key, got, want)
		}
	}
	if got := kf.List(desktopentry.DesktopGroup, "Categories"); !slices.Contains(got, "Email") {
		t.Errorf("Categories= lists %v, want Email among them", got)
	}
	if got := kf.List(desktopentry.DesktopGroup, "MimeType"); !slices.Equal(got, []string{mediatype.MailtoLink}) {
		t.Errorf("MimeType= lists %v, want the mailto: handler alone", got)
	}
}

func TestTheActivationFileStartsTheService(t *testing.T) {
	kf := resource(t, mailapi.AppAddress.Name+".service")
	const group = "D-BUS Service"
	if name, _ := kf.String(group, "Name"); name != mailapi.AppAddress.Name {
		t.Errorf("Name=%q, want %q", name, mailapi.AppAddress.Name)
	}
	if exec, _ := kf.String(group, "Exec"); exec != "/usr/bin/"+Program+" "+ServiceArg {
		t.Errorf("Exec=%q, want /usr/bin/%s %s", exec, Program, ServiceArg)
	}
}

func TestEveryIconTheClientShowsIsOneItShips(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "resources", "icons.txt"))
	if err != nil {
		t.Fatal(err)
	}
	listed := strings.Fields(string(data))
	repo := filepath.Join("..", "..", "..")
	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	sources = append(sources, filepath.Join(repo, "desktop", "shell", "preview", "view.go"), filepath.Join(repo, "desktop", "mime", "mime.go"))
	named := map[string]bool{}
	for _, f := range sources {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, icon := range icons.QuotedNames(string(data)) {
			named[icon] = true
			if !slices.Contains(listed, icon) {
				t.Errorf("%s names %s, which resources/icons.txt does not list", f, icon)
			}
		}
	}
	if !named["ld-mail-symbolic"] || !named["ld-eye-symbolic"] || !named["ld-folder-symbolic"] {
		t.Fatalf("found %v, so the pattern or the sources are wrong", named)
	}
	for _, icon := range listed {
		if !named[icon] {
			t.Errorf("resources/icons.txt lists %s, which nothing the client shows names", icon)
		}
		if _, err := fs.Stat(resources.Icons, path.Join(resources.IconsDir, icon+".svg")); err != nil {
			t.Errorf("resources/icons.txt lists %s, which the bundle does not hold", icon)
		}
	}
}
