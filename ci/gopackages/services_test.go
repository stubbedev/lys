package main

import (
	"os"
	"slices"
	"testing"

	"github.com/stubbedev/lys/ci/internal/gograph"
)

func TestAServiceHasNoneOfTheWindowToolkit(t *testing.T) {
	const list, toolkit = "../../nix/go-packages.json", "ui/widget"
	data, err := os.ReadFile(list)
	if err != nil {
		t.Fatal(err)
	}
	packages, err := gograph.Parse(list, data)
	if err != nil {
		t.Fatal(err)
	}
	var way func(from string, seen map[string]bool) []string
	way = func(from string, seen map[string]bool) []string {
		if from == toolkit {
			return []string{from}
		}
		seen[from] = true
		for _, next := range packages[from].Imports {
			if seen[next] {
				continue
			}
			if rest := way(next, seen); rest != nil {
				return append([]string{from}, rest...)
			}
		}
		return nil
	}
	for _, service := range []string{
		"accounts/cmd/lys-accounts", "agents/cmd/lys-agentd", "calendar/cmd/lys-calendar", "contacts/cmd/lys-contacts",
		"mail/cmd/lys-mail", "notes/cmd/lys-notes", "power/cmd/lys-power", "secrets/cmd/lys-secrets",
	} {
		if _, there := packages[service]; !there {
			t.Errorf("there is no %s", service)
		}
		if found := way(service, map[string]bool{}); found != nil {
			t.Errorf("%s has the window toolkit by %q", service, found)
		}
	}
	if window := "calendar/cmd/lys-calendar-client"; !slices.Contains(way(window, map[string]bool{}), toolkit) {
		t.Errorf("%s has no window toolkit, so this looks for the wrong package", window)
	}
}
