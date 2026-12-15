package main

import (
	"strings"
	"testing"
)

func formatterConfig(extra string) []byte {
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
        - localmodule
  exclusions:
    generated: lax
` + extra)
}

func TestRootAndComponentsAgree(t *testing.T) {
	err := disagreement(map[string][]byte{
		".golangci.yml":   formatterConfig("    paths:\n      - third_party/\n"),
		"a/.golangci.yml": formatterConfig("    paths:\n      - third_party/\n"),
		"b/.golangci.yml": formatterConfig("    paths:\n      - third_party/\n"),
	})
	if err != nil {
		t.Fatalf("disagreement = %v, want none", err)
	}
}

func TestTheRepositorysConfigsAgree(t *testing.T) {
	t.Chdir("..")
	if err := run(); err != nil {
		t.Fatal(err)
	}
}

func TestDisagreementsAreNamed(t *testing.T) {
	base := formatterConfig("    paths:\n      - third_party/\n")
	for _, tc := range []struct {
		name    string
		configs map[string][]byte
		want    []string
	}{
		{
			name: "a formatter one component enables",
			configs: map[string][]byte{
				"a/.golangci.yml": base,
				"b/.golangci.yml": []byte(strings.Replace(string(base), "    - gci\n", "    - gci\n    - golines\n", 1)),
			},
			want: []string{"b/.golangci.yml formats differently from a/.golangci.yml", "golines"},
		},
		{
			name: "a formatter setting one component changes",
			configs: map[string][]byte{
				"a/.golangci.yml": base,
				"b/.golangci.yml": []byte(strings.Replace(string(base), "generated: lax", "generated: strict", 1)),
			},
			want: []string{"b/.golangci.yml formats differently from a/.golangci.yml", "strict"},
		},
		{
			name: "the root's gci sections",
			configs: map[string][]byte{
				".golangci.yml":   base,
				"a/.golangci.yml": []byte(strings.Replace(string(base), "        - localmodule\n", "        - prefix(example.com/repo/a)\n", 1)),
			},
			want: []string{"a/.golangci.yml formats differently from .golangci.yml", "prefix(example.com/repo/a)"},
		},
		{
			name: "an exclusion only one component makes",
			configs: map[string][]byte{
				".golangci.yml":   base,
				"a/.golangci.yml": []byte(strings.Replace(string(base), "      - third_party/\n", "      - internal/\n", 1)),
			},
			want: []string{"a/.golangci.yml formats differently from .golangci.yml", "internal/"},
		},
		{
			name: "the root disagrees with the components",
			configs: map[string][]byte{
				".golangci.yml":   []byte(strings.Replace(string(base), "generated: lax", "generated: strict", 1)),
				"a/.golangci.yml": base,
				"b/.golangci.yml": base,
			},
			want: []string{"a/.golangci.yml formats differently from .golangci.yml", "strict"},
		},
		{
			name: "no formatters section",
			configs: map[string][]byte{
				".golangci.yml":   base,
				"a/.golangci.yml": []byte("version: \"2\"\n"),
			},
			want: []string{"a/.golangci.yml: has no formatters section"},
		},
		{
			name:    "no config",
			configs: map[string][]byte{},
			want:    []string{"no .golangci.yml"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := disagreement(tc.configs)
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
