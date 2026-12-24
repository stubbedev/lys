package gpa

import (
	"encoding/xml"
	"testing"
)

const head = `<svg xmlns:gpa='` + Namespace + `' `

func TestIsStateful(t *testing.T) {
	for _, tc := range []struct {
		name string
		svg  string
		want bool
	}{
		{"states of the root", head + `gpa:version='1' gpa:state-names='low high'><path d='M0 0'/></svg>`, true},
		{"states of a path", head + `gpa:version='1'><path d='M0 0' gpa:states='low'/></svg>`, true},
		{"attachment only", head + `gpa:version='1'><path id='a' d='M0 0h4'/><path d='M0 0h1' gpa:attach-to='a'/></svg>`, true},
		{"version 3", head + `gpa:version='3' gpa:state='1'><path d='M0 0' gpa:fill='foreground'/></svg>`, false},
		{"no version", head + `gpa:state='1'><path d='M0 0'/></svg>`, false},
		{"version 1 without states", head + `gpa:version='1'><path d='M0 0' gpa:fill='foreground'/></svg>`, false},
		{"attributes of another namespace", head + `gpa:version='1' state='1'><path d='M0 0'/></svg>`, false},
		{"plain svg", `<svg><path d='M0 0'/></svg>`, false},
		{"no svg", Namespace, false},
	} {
		if got := IsStateful([]byte(tc.svg)); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestCheckVersionNamesTheOneItGot(t *testing.T) {
	declared := func(v string) []xml.Attr {
		return []xml.Attr{{Name: xml.Name{Space: Namespace, Local: "version"}, Value: v}}
	}
	if err := CheckVersion(declared(version)); err != nil {
		t.Error(err)
	}
	if err := CheckVersion(declared("3")); err == nil || err.Error() != `gpa:version is "3", want "1"` {
		t.Errorf("got %v", err)
	}
}
