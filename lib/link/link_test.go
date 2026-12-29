package link

import (
	"errors"
	"testing"
	"time"
)

func TestAnAddressIsReadAsItIsWritten(t *testing.T) {
	for uri, want := range map[string]Address{
		"lys:note/work/plan.md":            {Kind: Note, ID: "work/plan.md"},
		"lys:note/a%20b%20%28c%29%3A1.md":  {Kind: Note, ID: "a b (c):1.md"},
		"lys:note/%C3%A9t%C3%A9%23%3F%25":  {Kind: Note, ID: "été#?%"},
		"lys:message/work/a/b+c@x.org":     {Kind: Message, ID: "work/a/b+c@x.org"},
		"lys:contact/b7/a%3A1":             {Kind: Contact, ID: "b7/a:1"},
		"lys:note/plan.md#Ask%20Ana%23":    {Kind: Note, ID: "plan.md", At: "Ask Ana#"},
		"lys:event/20261215T0930Z@lys.dev": {Kind: "event", ID: "20261215T0930Z@lys.dev"},
	} {
		got, err := Parse(uri)
		if err != nil || got != want {
			t.Errorf("%s is %+v, %v, want %+v", uri, got, err, want)
		}
		if got := want.String(); got != uri {
			t.Errorf("%+v is written %s, want %s", want, got, uri)
		}
	}
	if got, err := Parse("LYS:note/a.md"); err != nil || got != (Address{Kind: Note, ID: "a.md"}) {
		t.Errorf("in capitals the scheme makes it %+v, %v", got, err)
	}
}

func TestWhatIsNoAddressIsRefused(t *testing.T) {
	for _, uri := range []string{"", "lys:", "lys:note", "lys:note/", "lys:/a.md", "lys:Note/a.md", "lys:no te/a.md", "lys:note/%zz", "lys:note/a.md#%zz", "lys:#a", "https://note/a.md", "work/plan.md"} {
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

func TestADayIsAnAddress(t *testing.T) {
	day := time.Date(2026, 12, 30, 23, 30, 0, 0, time.FixedZone("", 3600))
	a := DayOf(day)
	if got := a.String(); got != "lys:day/2026-12-30" {
		t.Errorf("the day is %s", got)
	}
	if got, err := a.Date(); err != nil || !got.Equal(time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("read back it is %v, %v", got, err)
	}
	for _, not := range []Address{{Kind: Day, ID: "2026-02-30"}, {Kind: Day, ID: "tomorrow"}, {Kind: Note, ID: "2026-12-30"}} {
		if got, err := not.Date(); !errors.Is(err, ErrNone) {
			t.Errorf("%s is the day %v, %v", not, got, err)
		}
	}
}
