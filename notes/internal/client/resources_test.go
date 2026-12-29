package client

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/resources/symbolic/symbolictest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/notes/notesapi"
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
	kf := resource(t, notesapi.AppID+".desktop")
	for group, keys := range map[string]map[string]string{
		desktopentry.DesktopGroup:   {"StartupWMClass": notesapi.AppID, "Icon": notesapi.ClientProgram, "Exec": notesapi.ClientProgram + " %u", "Type": "Application"},
		"Desktop Action new-note":   {"Exec": notesapi.ClientProgram + " " + appcli.NewArg},
		"Desktop Action quick-note": {"Exec": notesapi.ClientProgram + " " + SmallArg},
	} {
		for key, want := range keys {
			if got, _ := kf.String(group, key); got != want {
				t.Errorf("[%s] %s=%q, want %q", group, key, got, want)
			}
		}
	}
	if got := kf.List(desktopentry.DesktopGroup, "MimeType"); !slices.Equal(got, []string{mediatype.NoteLink}) {
		t.Errorf("MimeType= lists %v", got)
	}
	if got := kf.List(desktopentry.DesktopGroup, "Actions"); !slices.Equal(got, []string{"new-note", "quick-note"}) {
		t.Errorf("Actions= lists %v", got)
	}
}

func TestTheActivationFileStartsTheService(t *testing.T) {
	kf := resource(t, notesapi.AppAddress.Name+".service")
	const group = "D-BUS Service"
	if name, _ := kf.String(group, "Name"); name != notesapi.AppAddress.Name {
		t.Errorf("Name=%q, want %q", name, notesapi.AppAddress.Name)
	}
	if exec, _ := kf.String(group, "Exec"); exec != "/usr/bin/"+notesapi.ClientProgram+" "+appcli.ServiceArg {
		t.Errorf("Exec=%q, want /usr/bin/%s %s", exec, notesapi.ClientProgram, appcli.ServiceArg)
	}
}

func TestEveryIconTheClientShowsIsOneItShips(t *testing.T) {
	var sources []string
	for _, in := range []string{"*.go", filepath.Join("editing", "*.go"), filepath.Join("..", "..", "..", "desktop", "shell", "widgets", "blocks.go"), filepath.Join("..", "..", "..", "desktop", "shell", "keymap", "button.go"), filepath.Join("..", "..", "..", "desktop", "shell", "iconpicker", "iconpicker.go")} {
		found, err := filepath.Glob(in)
		if err != nil {
			t.Fatal(err)
		}
		sources = append(sources, found...)
	}
	symbolictest.RequireShipped(t, filepath.Join("..", "..", "resources", "icons.txt"), sources...)
}
