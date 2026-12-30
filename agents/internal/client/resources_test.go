package client

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/agentsapp"
	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/resources/symbolic/symbolictest"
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
	kf := resource(t, agentsapp.AppID+".desktop")
	for group, keys := range map[string]map[string]string{
		desktopentry.DesktopGroup:    {"StartupWMClass": agentsapp.AppID, "Icon": agentsapi.Program, "Exec": agentsapi.Program, "Type": "Application"},
		"Desktop Action new-session": {"Exec": agentsapi.Program + " " + appcli.NewArg},
	} {
		for key, want := range keys {
			if got, _ := kf.String(group, key); got != want {
				t.Errorf("[%s] %s=%q, want %q", group, key, got, want)
			}
		}
	}
	if got := kf.List(desktopentry.DesktopGroup, "Actions"); !slices.Equal(got, []string{"new-session"}) {
		t.Errorf("Actions= lists %v", got)
	}
}

func TestTheActivationFileStartsTheService(t *testing.T) {
	kf := resource(t, agentsapp.Address.Name+".service")
	const group = "D-BUS Service"
	if name, _ := kf.String(group, "Name"); name != agentsapp.Address.Name {
		t.Errorf("Name=%q, want %q", name, agentsapp.Address.Name)
	}
	if exec, _ := kf.String(group, "Exec"); exec != "/usr/bin/"+agentsapi.Program+" "+appcli.ServiceArg {
		t.Errorf("Exec=%q, want /usr/bin/%s %s", exec, agentsapi.Program, appcli.ServiceArg)
	}
}

func TestEveryIconTheClientShowsIsOneItShips(t *testing.T) {
	var sources []string
	for _, dir := range []string{".", filepath.Join("..", "..", "desk")} {
		found, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		sources = append(sources, found...)
	}
	symbolictest.RequireShipped(t, filepath.Join("..", "..", "resources", "icons.txt"), sources...)
}
