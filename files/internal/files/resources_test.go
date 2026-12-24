package files

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/filemanager"
	"github.com/stubbedev/lys/desktop/resources/symbolic/symbolictest"
	"github.com/stubbedev/lys/lib/mediatype"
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

// The desktop entry makes lys-files the app for folders, launched with
// the folders' URIs and matched to the window by its app id.
func TestTheDesktopFileClaimsFolders(t *testing.T) {
	kf := resource(t, AppID+".desktop")
	if got := kf.List(desktopentry.DesktopGroup, "MimeType"); !slices.Equal(got, []string{mediatype.Directory, "x-scheme-handler/mtp", "x-scheme-handler/trash"}) {
		t.Errorf("MimeType= lists %v, want folders and the mtp and trash schemes", got)
	}
	for key, want := range map[string]string{"StartupWMClass": AppID, "Icon": Program, "Exec": "lys-files %U", "Type": "Application"} {
		if got, _ := kf.String(desktopentry.DesktopGroup, key); got != want {
			t.Errorf("%s=%q, want %q", key, got, want)
		}
	}
}

// The D-Bus activation file starts lys-files as the service that owns
// FileManager1's name.
func TestTheActivationFileStartsTheService(t *testing.T) {
	kf := resource(t, filemanager.BusName+".service")
	const group = "D-BUS Service"
	if name, _ := kf.String(group, "Name"); name != filemanager.BusName {
		t.Errorf("Name=%q, want %q", name, filemanager.BusName)
	}
	if exec, _ := kf.String(group, "Exec"); exec != "/usr/bin/lys-files "+appcli.ServiceArg {
		t.Errorf("Exec=%q, want /usr/bin/lys-files %s", exec, appcli.ServiceArg)
	}
}

// Every icon the window shows, the browser's and the preview's
// included, is one resources/icons.txt ships, and it ships no other.
func TestEveryIconTheFileManagerShowsIsOneItShips(t *testing.T) {
	repo := filepath.Join("..", "..", "..")
	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	browser, err := filepath.Glob(filepath.Join(repo, "shell", "shell", "filebrowser", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	sources = append(sources, browser...)
	sources = append(sources, filepath.Join(repo, "desktop", "shell", "preview", "view.go"), filepath.Join(repo, "desktop", "mime", "mime.go"))
	symbolictest.RequireShipped(t, filepath.Join("..", "..", "resources", "icons.txt"), sources...)
}
