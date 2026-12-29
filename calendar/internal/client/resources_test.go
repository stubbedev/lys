package client

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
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
	kf := resource(t, calendarapi.AppID+".desktop")
	for key, want := range map[string]string{"StartupWMClass": calendarapi.AppID, "Icon": calendarapi.ClientProgram, "Exec": calendarapi.ClientProgram + " %U", "Type": "Application"} {
		if got, _ := kf.String(desktopentry.DesktopGroup, key); got != want {
			t.Errorf("%s=%q, want %q", key, got, want)
		}
	}
	if got := kf.List(desktopentry.DesktopGroup, "Categories"); !slices.Contains(got, "Calendar") {
		t.Errorf("Categories= lists %v, want Calendar among them", got)
	}
	if got := kf.List(desktopentry.DesktopGroup, "MimeType"); !slices.Equal(got, []string{mediatype.Calendar, mediatype.WebcalLink, mediatype.EventLink, mediatype.TodoLink, mediatype.DayLink}) {
		t.Errorf("MimeType= lists %v, want calendars, their addresses and links to what is in them", got)
	}
}

func TestTheActivationFileStartsTheService(t *testing.T) {
	kf := resource(t, calendarapi.AppAddress.Name+".service")
	const group = "D-BUS Service"
	if name, _ := kf.String(group, "Name"); name != calendarapi.AppAddress.Name {
		t.Errorf("Name=%q, want %q", name, calendarapi.AppAddress.Name)
	}
	if exec, _ := kf.String(group, "Exec"); exec != "/usr/bin/"+calendarapi.ClientProgram+" "+appcli.ServiceArg {
		t.Errorf("Exec=%q, want /usr/bin/%s %s", exec, calendarapi.ClientProgram, appcli.ServiceArg)
	}
}

func TestEveryIconTheClientShowsIsOneItShips(t *testing.T) {
	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join("..", "..", "..")
	sources = append(sources, filepath.Join(repo, "desktop", "shell", "keymap", "button.go"), filepath.Join(repo, "contacts", "personcard", "personcard.go"))
	symbolictest.RequireShipped(t, filepath.Join("..", "..", "resources", "icons.txt"), sources...)
}
