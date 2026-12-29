package link

import (
	"errors"
	"testing"
)

func TestAnAddressIsReadAsItIsWritten(t *testing.T) {
	for uri, want := range map[string]Address{
		"lys:note/work/plan.md":            {Note, "work/plan.md"},
		"lys:note/a%20b%20%28c%29%3A1.md":  {Note, "a b (c):1.md"},
		"lys:note/%C3%A9t%C3%A9%23%3F%25":  {Note, "été#?%"},
		"lys:message/work/a/b+c@x.org":     {Message, "work/a/b+c@x.org"},
		"lys:contact/b7/a%3A1":             {Contact, "b7/a:1"},
		"lys:event/20261215T0930Z@lys.dev": {"event", "20261215T0930Z@lys.dev"},
	} {
		got, err := Parse(uri)
		if err != nil || got != want {
			t.Errorf("%s is %+v, %v, want %+v", uri, got, err, want)
		}
		if got := want.String(); got != uri {
			t.Errorf("%+v is written %s, want %s", want, got, uri)
		}
	}
	if got, err := Parse("LYS:note/a.md"); err != nil || got != (Address{Note, "a.md"}) {
		t.Errorf("in capitals the scheme makes it %+v, %v", got, err)
	}
}

func TestWhatIsNoAddressIsRefused(t *testing.T) {
	for _, uri := range []string{"", "lys:", "lys:note", "lys:note/", "lys:/a.md", "lys:Note/a.md", "lys:no te/a.md", "lys:note/%zz", "https://note/a.md", "work/plan.md"} {
		if got, err := Parse(uri); !errors.Is(err, ErrNone) {
			t.Errorf("%q is %+v, %v", uri, got, err)
		}
	}
}

func TestOnlyWhatStartsNothingIsSafe(t *testing.T) {
	for uri, want := range map[string]bool{
		"lys:message/work/a@x": true, "https://example.org/": true, "mailto:ada@example.org": true,
		"lys:": false, "file:///usr/bin/true": false, "javascript:alert(1)": false, "": false,
	} {
		if got := Safe(uri); got != want {
			t.Errorf("%q is safe: %t", uri, got)
		}
	}
}
