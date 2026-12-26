package main

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/stubbedev/lys/lib/srcroot"
)

const installNix = "cachix/install-nix-action@"

// nixConfigs are the settings each step under node that installs Nix gives it.
func nixConfigs(node any) []string {
	var out []string
	switch node := node.(type) {
	case []any:
		for _, n := range node {
			out = append(out, nixConfigs(n)...)
		}
	case map[string]any:
		if uses, _ := node["uses"].(string); strings.HasPrefix(uses, installNix) {
			with, _ := node["with"].(map[string]any)
			config, _ := with["extra_nix_config"].(string)
			return []string{config}
		}
		for _, n := range node {
			out = append(out, nixConfigs(n)...)
		}
	}
	return out
}

func withoutRegistry(config string) bool {
	return slices.ContainsFunc(strings.Split(config, "\n"), func(line string) bool {
		name, value, set := strings.Cut(line, "=")
		return set && strings.TrimSpace(name) == "flake-registry" && strings.TrimSpace(value) == ""
	})
}

// Nix fetches the global flake registry from channels.nixos.org even for a
// flake it takes from --inputs-from, so a job of a runner that keeps that
// registry fails while the site is down.
func TestNoRunnerAsksForTheGlobalFlakeRegistry(t *testing.T) {
	root, _, err := srcroot.Module(".")
	if err != nil {
		t.Fatal(err)
	}
	installs := 0
	if err := fs.WalkDir(os.DirFS(filepath.Join(root, ".github")), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(name) != ".yml" {
			return err
		}
		data, err := os.ReadFile(filepath.Join(root, ".github", name))
		if err != nil {
			return err
		}
		var doc any
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return err
		}
		for _, config := range nixConfigs(doc) {
			installs++
			if !withoutRegistry(config) {
				t.Errorf("%s installs Nix with the global flake registry on:\n%s", name, config)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if installs == 0 {
		t.Fatalf("nothing under .github uses %s", installNix)
	}
}

func TestOnlyAnEmptyFlakeRegistryIsNone(t *testing.T) {
	for config, want := range map[string]bool{
		"flake-registry =":                  true,
		"max-jobs = 0\nflake-registry = \n": true,
		"":                                  false,
		"max-jobs = 0":                      false,
		"flake-registry = https://example.org/r.json": false,
	} {
		if got := withoutRegistry(config); got != want {
			t.Errorf("%q asks for no registry: %v, want %v", config, got, want)
		}
	}
}
