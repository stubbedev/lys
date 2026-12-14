package main

import (
	"strings"
	"testing"
)

const module = "example.com/repo"

func formatterConfig(prefix, extra string) []byte {
	return []byte(`version: "2"
linters:
  default: standard
formatters:
  enable:
    - gofumpt
    - gci
  settings:
    gci:
      sections:
        - standard
        - default
        - prefix(` + prefix + `)
  exclusions:
    generated: lax
` + extra)
}

func TestComponentsWithTheirOwnPrefixAndUpstreamExclusionsAgree(t *testing.T) {
	err := disagreement(module, map[string][]byte{
		"a": formatterConfig(module+"/a", ""),
		"b": formatterConfig(module+"/b", "    paths:\n      - third_party/\n"),
		"c": formatterConfig(module+"/c", "    paths:\n      - third_party/fourier/\n"),
	})
	if err != nil {
		t.Fatalf("disagreement = %v, want none", err)
	}
}

func TestTheRepositorysComponentsAgree(t *testing.T) {
	t.Chdir("..")
	if err := run(); err != nil {
		t.Fatal(err)
	}
}

func TestDisagreementsAreNamed(t *testing.T) {
	for _, tc := range []struct {
		name    string
		configs map[string][]byte
		want    []string
	}{
		{
			name: "a formatter one component enables",
			configs: map[string][]byte{
				"a": formatterConfig(module+"/a", ""),
				"b": []byte(strings.Replace(string(formatterConfig(module+"/b", "")), "    - gci\n", "    - gci\n    - golines\n", 1)),
			},
			want: []string{"b/.golangci.yml formats differently from a/.golangci.yml", "golines"},
		},
		{
			name: "a formatter setting one component changes",
			configs: map[string][]byte{
				"a": formatterConfig(module+"/a", ""),
				"b": []byte(strings.Replace(string(formatterConfig(module+"/b", "")), "generated: lax", "generated: strict", 1)),
			},
			want: []string{"b/.golangci.yml formats differently from a/.golangci.yml", "strict"},
		},
		{
			name: "another component's prefix",
			configs: map[string][]byte{
				"a": formatterConfig(module+"/a", ""),
				"b": formatterConfig(module+"/a", ""),
			},
			want: []string{"b/.golangci.yml: gci's sections", "have no prefix(" + module + "/b)"},
		},
		{
			name: "an exclusion of the component's own code",
			configs: map[string][]byte{
				"a": formatterConfig(module+"/a", ""),
				"b": formatterConfig(module+"/b", "    paths:\n      - internal/\n"),
			},
			want: []string{"b/.golangci.yml: formatters exclude internal/, which is no upstream code under third_party/"},
		},
		{
			name: "no formatters section",
			configs: map[string][]byte{
				"a": formatterConfig(module+"/a", ""),
				"b": []byte("version: \"2\"\n"),
			},
			want: []string{"b/.golangci.yml: has no formatters section"},
		},
		{
			name:    "no component",
			configs: map[string][]byte{},
			want:    []string{"no component carries a .golangci.yml"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := disagreement(module, tc.configs)
			if err == nil {
				t.Fatal("disagreement = nil, want an error")
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("disagreement = %q, want it to name %q", err, want)
				}
			}
		})
	}
}
