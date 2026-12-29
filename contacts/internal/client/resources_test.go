package client

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/desktop/desktopentry"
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

func TestTheDesktopFileStartsTheClientMatchedToItsWindow(t *testing.T) {
	kf := resource(t, contactsapi.AppID+".desktop")
	for group, keys := range map[string]map[string]string{
		desktopentry.DesktopGroup:    {"StartupWMClass": contactsapi.AppID, "Icon": contactsapi.ClientProgram, "Exec": contactsapi.ClientProgram + " %U", "Type": "Application"},
		"Desktop Action new-contact": {"Exec": contactsapi.ClientProgram + " " + appcli.NewArg},
	} {
		for key, want := range keys {
			if got, _ := kf.String(group, key); got != want {
				t.Errorf("[%s] %s=%q, want %q", group, key, got, want)
			}
		}
	}
	if got := kf.List(desktopentry.DesktopGroup, "MimeType"); !slices.Equal(got, []string{mediatype.VCard, mediatype.ContactLink}) {
		t.Errorf("MimeType= lists %v", got)
	}
}

func TestTheActivationFileStartsTheService(t *testing.T) {
	kf := resource(t, contactsapi.AppAddress.Name+".service")
	const group = "D-BUS Service"
	if name, _ := kf.String(group, "Name"); name != contactsapi.AppAddress.Name {
		t.Errorf("Name=%q, want %q", name, contactsapi.AppAddress.Name)
	}
	if exec, _ := kf.String(group, "Exec"); exec != "/usr/bin/"+contactsapi.ClientProgram+" "+appcli.ServiceArg {
		t.Errorf("Exec=%q, want /usr/bin/%s %s", exec, contactsapi.ClientProgram, appcli.ServiceArg)
	}
}

func TestEveryIconTheClientShowsIsOneItShips(t *testing.T) {
	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	sources = append(sources, filepath.Join("..", "..", "..", "desktop", "shell", "keymap", "button.go"))
	symbolictest.RequireShipped(t, filepath.Join("..", "..", "resources", "icons.txt"), sources...)
}
