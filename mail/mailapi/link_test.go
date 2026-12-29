package mailapi

import "testing"

func TestTheLinkOfAMessageLeadsBackToIt(t *testing.T) {
	for _, tc := range []struct {
		envelope Envelope
		uri      string
	}{
		{Envelope{Account: "work", MessageID: "CAF+1$x@mail.example.org"}, "lys:message/work/CAF+1$x@mail.example.org"},
		{Envelope{Account: "home-2", MessageID: "a/b//c%d#e?f:g@x"}, "lys:message/home-2/a/b//c%25d%23e%3Ff%3Ag@x"},
		{Envelope{Account: "work", MessageID: "été@x"}, "lys:message/work/%C3%A9t%C3%A9@x"},
	} {
		l, ok := tc.envelope.Link()
		if !ok || l.String() != tc.uri {
			t.Errorf("%+v has the link %s, %t, want %s", l, l, ok, tc.uri)
		}
		if got, err := ParseLink(tc.uri); err != nil || got != l {
			t.Errorf("%s leads to %+v, %v, want %+v", tc.uri, got, err, l)
		}
	}
}

func TestWhatIsNoLinkOfAMessageIsRefused(t *testing.T) {
	if l, ok := (Envelope{Account: "work"}).Link(); ok {
		t.Errorf("without a Message-ID it has the link %s", l)
	}
	for _, uri := range []string{"", "mailto:ada@example.org", "lys:note/work/a@x", "lys:message/work", "lys:message/work/", "lys:message//a@x", "lys:message/work/a%20b@x", "lys:message/work/%3C%3E"} {
		if l, err := ParseLink(uri); err == nil {
			t.Errorf("%q leads to %+v", uri, l)
		}
	}
}
