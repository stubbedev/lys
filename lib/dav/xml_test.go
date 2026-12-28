package dav

import (
	"net/url"
	"strings"
	"testing"
)

func mustURL(t testing.TB, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestTheSameResourceHasTheSameHrefHoweverItIsWritten(t *testing.T) {
	base := mustURL(t, "https://dav.example.org/calendars/ada/")
	for _, tc := range []struct {
		written []string
		want    Href
	}{
		{[]string{"/a@b/x y.ics", "/a%40b/x%20y.ics", "https://dav.example.org/a%40b/x%20y.ics", " /a@b/x%20y.ics\n"}, "/a@b/x%20y.ics"},
		{[]string{"/%c3%a9.ics", "/é.ics", "/%C3%A9.ics"}, "/%C3%A9.ics"},
		{[]string{"/a%2Fb", "/a%2fb"}, "/a%2Fb"},
		{[]string{"/a/b"}, "/a/b"},
		{[]string{"x.ics", "/calendars/ada/x.ics", "./x.ics"}, "/calendars/ada/x.ics"},
		{[]string{"/x?a=b"}, "/x?a=b"},
	} {
		for _, w := range tc.written {
			u, err := Response{Href: w, base: base}.URL()
			if err != nil || HrefOf(u) != tc.want {
				t.Errorf("%q: %v, %v; want %s", w, u, err, tc.want)
				continue
			}
			back, err := tc.want.resolve(base)
			if err != nil || HrefOf(back) != tc.want {
				t.Errorf("%s read back: %v, %v", tc.want, back, err)
			}
		}
	}
	if u, err := (Response{Href: "%zz", base: base}).URL(); err == nil {
		t.Errorf("%%zz is taken as %v", u)
	}
	for _, h := range []Href{"https://evil.example/x", "//evil.example/x", "x.ics", ""} {
		if u, err := h.resolve(base); err == nil {
			t.Errorf("the href %q leads to %v", h, u)
		}
	}
}

func TestAMultistatusTellsWhatWasFoundAndWhatWasNot(t *testing.T) {
	const doc = `<?xml version="1.0"?><multistatus xmlns="DAV:" xmlns:x="urn:x"><!-- c -->
<response><href>/a</href><href>/b</href><status>HTTP/1.1 404 Not Found</status></response>
<response><href>/c</href>
 <propstat><prop><getetag>"1"</getetag><x:y>t<![CDATA[<&]]></x:y></prop><status>HTTP/1.1 200 OK</status></propstat>
 <propstat><prop><displayname/></prop><status>HTTP/1.1 404 Not Found</status></propstat></response>
<sync-token> tok </sync-token></multistatus>`
	ms, err := ReadMultistatus(strings.NewReader(doc), mustURL(t, "https://dav.example.org/"))
	if err != nil {
		t.Fatal(err)
	}
	if ms.SyncToken != "tok" || len(ms.Responses) != 3 || ms.Responses[0].Status != 404 || ms.Responses[1].Href != "/b" {
		t.Fatalf("%+v", ms)
	}
	c := ms.Responses[2]
	y, _ := c.Prop(Named(PropETag)[0].XMLName)
	if y.Text != `"1"` || len(c.Props) != 2 || c.Props[1].Text != "t<&" || len(c.Refused) != 1 || c.Refused[0] != 404 {
		t.Fatalf("%+v", c)
	}
	if _, ok := c.Prop(PropDisplayName); ok {
		t.Fatal("a property the server did not find is there")
	}
}

func TestADocumentThatIsNoMultistatusIsAnError(t *testing.T) {
	base := mustURL(t, "https://dav.example.org/")
	for _, doc := range []string{
		"", "<html></html>", `<multistatus/>`, `<multistatus xmlns="DAV:">`,
		`<multistatus xmlns="DAV:"><response><href>/a</href><status>fine</status></response></multistatus>`,
		`<multistatus xmlns="DAV:"><response><href>/a</href><propstat><prop/></propstat></response></multistatus>`,
	} {
		if ms, err := ReadMultistatus(strings.NewReader(doc), base); err == nil {
			t.Errorf("%q: %+v", doc, ms)
		}
	}
}

func TestAnElementIsReadBackAsItWasWritten(t *testing.T) {
	in := Node(ElemPropfind, Node(ElemProp, Leaf(PropCalendarData, "BEGIN:VCALENDAR\r\n<&>\"é\r\n"), Leaf(PropCTag, "1")))
	doc, err := in.Encode()
	if err != nil {
		t.Fatal(err)
	}
	out, err := Decode(strings.NewReader(string(doc)), ElemPropfind)
	if err != nil {
		t.Fatal(err)
	}
	prop, _ := out.Child(ElemProp)
	data, _ := prop.Child(PropCalendarData)
	if data.Text != "BEGIN:VCALENDAR\r\n<&>\"é\r\n" || !prop.Has(PropCTag) {
		t.Fatalf("%s read back as %+v", doc, out)
	}
	if _, err := Decode(strings.NewReader(string(doc)), ElemMultistatus); err == nil {
		t.Fatal("a <propfind> was read as a <multistatus>")
	}
}

func FuzzReadMultistatus(f *testing.F) {
	f.Add(`<multistatus xmlns="DAV:"><response><href>/a</href><propstat><prop><getetag>"1"</getetag></prop><status>HTTP/1.1 200 OK</status></propstat></response></multistatus>`)
	f.Add(`<D:multistatus xmlns:D="DAV:"><D:response><D:href>%zz</D:href><D:status>HTTP/1.1 507</D:status></D:response></D:multistatus>`)
	base := mustURL(f, "https://dav.example.org/c/")
	f.Fuzz(func(t *testing.T, doc string) {
		ms, err := ReadMultistatus(strings.NewReader(doc), base)
		if err != nil {
			return
		}
		for _, r := range ms.Responses {
			u, err := r.URL()
			if err != nil {
				continue
			}
			h := HrefOf(u)
			back, err := h.resolve(base)
			if err != nil {
				t.Fatalf("%q gives the href %q: %v", r.Href, h, err)
			}
			if again := HrefOf(back); again != h {
				t.Fatalf("%q gives %q, then %q", r.Href, h, again)
			}
		}
	})
}
