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
	for key, want := range map[string]string{"StartupWMClass": mailapi.AppID, "Icon": mailapi.ClientProgram, "Exec": mailapi.ClientProgram + " %u", "Type": "Application"} {
		if got, _ := kf.String(desktopentry.DesktopGroup, key); got != want {
			t.Errorf("%s=%q, want %q", key, got, want)
		}
	}
	if got := kf.List(desktopentry.DesktopGroup, "Categories"); !slices.Contains(got, "Email") {
		t.Errorf("Categories= lists %v, want Email among them", got)
	}
	if got := kf.List(desktopentry.DesktopGroup, "MimeType"); !slices.Equal(got, []string{mediatype.MailtoLink, mediatype.MessageLink}) {
		t.Errorf("MimeType= lists %v, want the handlers of mailto: and of links to messages alone", got)
	}
}

func TestTheActivationFileStartsTheService(t *testing.T) {
	kf := resource(t, mailapi.AppAddress.Name+".service")
	const group = "D-BUS Service"
	if name, _ := kf.String(group, "Name"); name != mailapi.AppAddress.Name {
		t.Errorf("Name=%q, want %q", name, mailapi.AppAddress.Name)
	}
	if exec, _ := kf.String(group, "Exec"); exec != "/usr/bin/"+mailapi.ClientProgram+" "+appcli.ServiceArg {
		t.Errorf("Exec=%q, want /usr/bin/%s %s", exec, mailapi.ClientProgram, appcli.ServiceArg)
	}
}

func TestEveryIconTheClientShowsIsOneItShips(t *testing.T) {
	repo := filepath.Join("..", "..", "..")
	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	sources = append(sources, filepath.Join(repo, "desktop", "shell", "preview", "view.go"), filepath.Join(repo, "desktop", "mime", "mime.go"),
		filepath.Join(repo, "contacts", "personcard", "personcard.go"))
	symbolictest.RequireShipped(t, filepath.Join("..", "..", "resources", "icons.txt"), sources...)
}
