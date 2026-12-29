package authchallenge

import (
	"reflect"
	"testing"
)

func TestChallengesAreParsed(t *testing.T) {
	for in, want := range map[string][]Challenge{
		"":      nil,
		"Basic": {{"Basic", map[string]string{}}},
		`Basic realm="a, \"b\"" , Digest nonce = x,qop="auth"`: {
			{"Basic", map[string]string{"realm": `a, "b"`}}, {"Digest", map[string]string{"nonce": "x", "qop": "auth"}},
		},
		`Digest realm="cut`: {{"Digest", map[string]string{"realm": "cut"}}},
	} {
		if got := Parse([]string{in}); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %v, want %v", in, got, want)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{`Basic realm="a"`, `Digest a=b, c="d\`, "=", `"`, ",,x=,="} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		for _, c := range Parse([]string{s}) {
			if c.Scheme == "" || c.Params == nil {
				t.Fatalf("%q: %+v", s, c)
			}
		}
	})
}
