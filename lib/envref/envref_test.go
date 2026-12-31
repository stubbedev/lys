package envref

import (
	"slices"
	"testing"
)

func TestExpandReplacesWhatIsNamedInBraces(t *testing.T) {
	env := map[string]string{"KEY": "s3cret", "HOST": "wiki.example", "EMPTY": ""}
	for text, want := range map[string]struct {
		out     string
		missing []string
	}{
		"":                           {},
		"literal":                    {out: "literal"},
		"${KEY}":                     {out: "s3cret"},
		"Bearer ${KEY}":              {out: "Bearer s3cret"},
		"https://${HOST}/${PATH:-x}": {out: "https://wiki.example/x"},
		"${EMPTY:-text}":             {out: "text"},
		"${NONE:-}":                  {},
		"$KEY":                       {out: "$KEY"},
		"${1}${KEY":                  {out: "${1}${KEY"},
		"a${NONE}b${EMPTY}":          {out: "ab", missing: []string{"NONE", "EMPTY"}},
	} {
		out, missing := Expand(text, func(name string) string { return env[name] })
		if out != want.out || !slices.Equal(missing, want.missing) {
			t.Errorf("Expand(%q) = %q, missing %v; want %q, missing %v", text, out, missing, want.out, want.missing)
		}
	}
}

func TestAloneIsAVariableAndNothingElse(t *testing.T) {
	for text, want := range map[string]bool{
		"${KEY}": true, "": false, "literal": false, "$KEY": false, "Bearer ${KEY}": false, "${KEY}${KEY}": false, "${KEY:-s3cret}": false,
	} {
		if got := Alone(text); got != want {
			t.Errorf("Alone(%q) = %v, want %v", text, got, want)
		}
	}
}
