package urischeme

import (
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
)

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
		"https://lys.dev": true, "HTTP://lys.dev": true, "https://lys.dev/a?b=c#d": true, "webcal://lys.dev/moon.ics": true, "WebCal://lys.dev": true,
		"mailto:a@b": true, "MAILTO:a@b?subject=c": true, "tel:+4512345678": true, "SMS:+4512345678": true,
		"file:///etc/hosts": false, "FILE:///etc/hosts": false, "file://host/share": false, "smb://host/share": false,
		"javascript:alert(1)": false, "JavaScript:alert(1)": false, "data:text/html,hello": false, "steam://run/1": false,
		"//host": false, "/bin/true": false, "lys.dev": false, "": false,
		"https:": false, "https://": false, "https:///etc/hosts": false, "https://:443": false, "https:lys.dev": false, "webcal:///moon.ics": false,
		"mailto:": false, "tel:": false, "tel://host": false, " https://lys.dev": false, "https://lys.dev/\nfile:///": false,
	} {
		if FromStranger(link) != want {
			t.Errorf("FromStranger(%q) is not %t", link, want)
		}
	}
}

func TestADataURLHoldsWhatItIsOf(t *testing.T) {
	if got, want := DataURL(mediatype.PNG, []byte{0, 1, 255}), "data:image/png;base64,AAH/"; got != want {
		t.Errorf("it is %q, want %q", got, want)
	}
}
