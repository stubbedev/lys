package urischeme

import "testing"

func TestCutTakesASchemeInAnyCaseAlone(t *testing.T) {
	for _, c := range []struct {
		uri, rest string
		ok        bool
	}{
		{"mailto:a@b", "a@b", true},
		{"MAILTO:a@b", "a@b", true},
		{"mailto:", "", true},
		{"mailt", "mailt", false},
		{"tel:1", "tel:1", false},
		{"", "", false},
	} {
		if rest, ok := Cut(c.uri, Mailto); rest != c.rest || ok != c.ok {
			t.Errorf("%q is %q, %t; want %q, %t", c.uri, rest, ok, c.rest, c.ok)
		}
	}
}

func TestALinkOfAStrangerOpensNoFileAndNoProgram(t *testing.T) {
	for link, want := range map[string]bool{
		"https://lys.dev": true, "HTTP://lys.dev": true, "mailto:a@b": true,
		"file:///etc/hosts": false, "/bin/true": false, "tel:1": false, "webcal://a": false, "": false,
	} {
		if FromStranger(link) != want {
			t.Errorf("FromStranger(%q) is not %t", link, want)
		}
	}
}
