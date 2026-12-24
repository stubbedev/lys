package body

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"mime/multipart"
	"net/mail"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/stubbedev/lys/lib/filemagic"
	"github.com/stubbedev/lys/lib/mailheader"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/mail/body/bodytest"
	"github.com/stubbedev/lys/mail/transfer"
)

const hostile = "From: Grace <grace@navy.example>\r\n" +
	"To: ada@example.org\r\n" +
	"Subject: =?utf-8?q?Caf=C3=A9?=\r\n" +
	"Date: Mon, 2 Mar 2026 09:00:00 +0000\r\n" +
	"X-Secret: not shown\r\n" +
	"Content-Type: multipart/related; boundary=r\r\n\r\n" +
	"--r\r\n" +
	"Content-Type: text/html; charset=utf-8\r\n\r\n" +
	`<html><head><style>@import url(https://track.example/a.css); body{background:url('https://track.example/bg.png')}</style>` +
	`<meta http-equiv="refresh" content="0;url=https://evil.example"><base href="https://evil.example/"></head>` +
	`<body onload="steal()"><p onclick="x()">Hello <a href="https://example.org/doc">doc</a> <a href="javascript:alert(1)">bad</a></p>` +
	`<img src="https://track.example/pixel.gif" width="1"><img src="//cdn.example/logo.png"><img src="cid:logo@x">` +
	`<img src="file:///etc/passwd"><img srcset="https://track.example/2x.png 2x">` +
	`<iframe src="https://evil.example/frame"></iframe><script>steal()</script><svg><image href="https://track.example/svg.png"/></svg>` +
	`<form action="https://evil.example/post"><input name="password"><p>inside the form</p></form>` +
	`<div style="background-image:url(https://track.example/div.png)">styled</div><!-- https://track.example/comment.png --></body></html>` + "\r\n" +
	"--r\r\n" +
	"Content-Type: image/png\r\n" +
	"Content-ID: <logo@x>\r\n" +
	"Content-Transfer-Encoding: base64\r\n\r\n" +
	"iVBORw0KGgo=\r\n" +
	"--r--\r\n"

type shown struct {
	header mail.Header
	html   string
	text   string
	parts  map[string]string
}

func readShown(t *testing.T, d Display) shown {
	t.Helper()
	msg, err := mail.ReadMessage(bytes.NewReader(d.Message))
	if err != nil {
		t.Fatalf("the message to show does not read: %v\n%s", err, d.Message)
	}
	out := shown{header: msg.Header, parts: map[string]string{}}
	media, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	if media == mediatype.Text {
		b, err := io.ReadAll(transferReader(t, msg.Header.Get("Content-Transfer-Encoding"), msg.Body))
		if err != nil {
			t.Fatal(err)
		}
		out.text = string(b)
		return out
	}
	if media != mediatype.Related {
		t.Fatalf("a message to show of type %s", media)
	}
	mr := multipart.NewReader(msg.Body, params["boundary"])
	for i := 0; ; i++ {
		p, err := mr.NextRawPart()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(transferReader(t, p.Header.Get("Content-Transfer-Encoding"), p))
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			out.html = string(b)
			continue
		}
		out.parts[p.Header.Get("Content-ID")+" "+p.Header.Get("Content-Type")] = string(b)
	}
}

func transferReader(t *testing.T, encoding string, r io.Reader) io.Reader {
	t.Helper()
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if encoding != unencoded {
		t.Fatalf("a part encoded %q, want %s", encoding, unencoded)
	}
	return bytes.NewReader(transfer.Decoded(encoding, b))
}

func TestShowSanitisesTheHTMLAndBlocksItsRemoteContent(t *testing.T) {
	d, err := Show([]byte(hostile))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(d.Remote, hostileRemote) {
		t.Errorf("remote %q, want %q", d.Remote, hostileRemote)
	}
	s := readShown(t, d)
	for _, gone := range []string{"<script", "steal", "onload", "onclick", "javascript:", "<iframe", "<meta", "<base", "@import", "track.example", "evil.example", urischeme.AnyFile, "srcset", "<form", "comment.png"} {
		if strings.Contains(s.html, gone) {
			t.Errorf("the HTML shown holds %q:\n%s", gone, s.html)
		}
	}
	for _, kept := range []string{`<a href="https://example.org/doc">doc</a>`, `src="cid:logo@x"`, "inside the form", "styled", "Hello"} {
		if !strings.Contains(s.html, kept) {
			t.Errorf("the HTML shown lacks %q:\n%s", kept, s.html)
		}
	}
	if len(d.Attachments) != 0 {
		t.Errorf("attachments %+v, want none: the picture the HTML draws inline is no attachment", d.Attachments)
	}
	if got := s.parts["<logo@x> image/png"]; got != "\x89PNG\r\n\x1a\n" {
		t.Errorf("the inline picture %q, parts %v", got, s.parts)
	}
	if s.header.Get("Subject") != "=?utf-8?q?Caf=C3=A9?=" || s.header.Get("From") != "Grace <grace@navy.example>" || s.header.Get("X-Secret") != "" {
		t.Errorf("header %v", s.header)
	}
}

func TestShowKeepsTheColourSchemesAMessageNamesAndNoOtherMeta(t *testing.T) {
	const raw = "From: a@x\r\nSubject: s\r\nContent-Type: text/html\r\n\r\n" +
		`<head><meta http-equiv="refresh" content="0;url=https://evil.example/"><meta name="viewport" content="width=device-width">` +
		`<META NAME="Color-Scheme" CONTENT="light dark" http-equiv="refresh" onload="steal()"></head><body>Hello</body>`
	d, err := Show([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	s := readShown(t, d)
	if !strings.Contains(s.html, `<meta name="Color-Scheme" content="light dark"/>`) {
		t.Errorf("the HTML shown does not say which colour schemes the message is written for:\n%s", s.html)
	}
	for _, gone := range []string{"refresh", "viewport", "evil.example", "onload"} {
		if strings.Contains(s.html, gone) {
			t.Errorf("the HTML shown holds %q:\n%s", gone, s.html)
		}
	}
}

func TestShowKeepsASizedBlockedPictureAndAPhoneLink(t *testing.T) {
	const raw = "From: a@x\r\nSubject: s\r\nContent-Type: text/html\r\n\r\n" +
		`<body><img src="https://track.example/logo.png" alt="Logo" width="100" height="40"><a href="tel:+4512345678">call</a></body>`
	d, err := Show([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	s := readShown(t, d)
	if strings.Contains(s.html, "track.example") {
		t.Errorf("the blocked picture's URL stayed in the HTML: %s", s.html)
	}
	if !strings.Contains(s.html, `<img src="`+RemotePicture(0)+`" alt="Logo" width="100" height="40"/>`) {
		t.Errorf("a blocked picture lost its size or its text: %s", s.html)
	}
	if !strings.Contains(s.html, `href="tel:+4512345678"`) {
		t.Errorf("the phone link was dropped: %s", s.html)
	}
}

// hostileRemote are the pictures hostile asks for, in the order it does.
var hostileRemote = []string{"https://track.example/bg.png", "https://track.example/pixel.gif", "https://cdn.example/logo.png", "https://track.example/2x.png", "https://track.example/div.png"}

func TestAMessageNamesItsRemotePicturesAndTheFetchedOnesGoInIt(t *testing.T) {
	gif := []byte("GIF89a")
	blocked, err := Show([]byte(hostile))
	if err != nil {
		t.Fatal(err)
	}
	fetched := []Resource{
		{URL: hostileRemote[2], Type: mediatype.PNG, Data: []byte(filemagic.PNG)},
		{URL: hostileRemote[1], Type: mediatype.GIF, Data: gif},
	}
	d, err := blocked.WithRemote(fetched)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{hostileRemote[0], hostileRemote[3], hostileRemote[4]}; !slices.Equal(d.Remote, want) {
		t.Errorf("remote still blocked %q, want %q", d.Remote, want)
	}
	before, after := readShown(t, blocked), readShown(t, d)
	for _, ref := range []string{`src="` + RemotePicture(1) + `"`, `src="` + RemotePicture(2) + `"`} {
		if !strings.Contains(before.html, ref) {
			t.Errorf("the HTML shown lacks %s:\n%s", ref, before.html)
		}
	}
	if before.html != after.html || fmt.Sprint(before.header) != fmt.Sprint(after.header) {
		t.Errorf("with its pictures the message shows as\n%v\n%s\nwant\n%v\n%s", after.header, after.html, before.header, before.html)
	}
	if len(after.parts) != len(before.parts)+2 || after.parts["<remote-2@lys.invalid> image/gif"] != string(gif) || after.parts["<remote-3@lys.invalid> image/png"] != filemagic.PNG {
		t.Errorf("parts %v", after.parts)
	}
	form, err := RemotePictures(hostileRemote, fetched)
	if err != nil {
		t.Fatal(err)
	}
	alone, err := ReadPictures(form)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string][]byte{RemotePicture(1): gif, RemotePicture(2): []byte(filemagic.PNG)}; !maps.EqualFunc(alone, want, bytes.Equal) {
		t.Errorf("the pictures by themselves read %q, want %q", alone, want)
	}
}

func TestAPictureAMessageAsksForTwiceIsListedOnce(t *testing.T) {
	d, err := Show([]byte("Content-Type: text/html\r\n\r\n" + `<img src="https://x.example/a.png"><img src="https://x.example/b.png"><img src=" https://x.example/a.png">`))
	if err != nil {
		t.Fatal(err)
	}
	html := readShown(t, d).html
	if want := []string{"https://x.example/a.png", "https://x.example/b.png"}; !slices.Equal(d.Remote, want) || strings.Count(html, RemotePicture(0)) != 2 || strings.Count(html, RemotePicture(1)) != 1 {
		t.Errorf("remote %q of\n%s", d.Remote, html)
	}
}

func TestAMessageNamesNoMoreRemotePicturesThanAreFetched(t *testing.T) {
	var html strings.Builder
	for i := range MaxRemote + 2 {
		fmt.Fprintf(&html, `<img src="https://x.example/%d.png">`, i)
	}
	html.WriteString(`<img src="https://x.example/0.png">`)
	d, err := Show([]byte("Content-Type: text/html\r\n\r\n" + html.String()))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(readShown(t, d).html, "src="); len(d.Remote) != MaxRemote || got != MaxRemote+1 {
		t.Errorf("%d pictures are listed and %d named, want %d and %d", len(d.Remote), got, MaxRemote, MaxRemote+1)
	}
}

func TestResourcesAMessageDidNotAskForAreRefused(t *testing.T) {
	ok := Resource{URL: "https://x.example/a.png", Type: mediatype.PNG, Data: []byte(filemagic.PNG)}
	var huge []Resource
	var addresses []string
	for i := range MaxResources/MaxResource + 1 {
		addresses = append(addresses, fmt.Sprintf("https://x.example/%d.png", i))
		huge = append(huge, Resource{URL: addresses[i], Type: ok.Type, Data: append([]byte(filemagic.PNG), make([]byte, MaxResource-len(filemagic.PNG))...)})
	}
	for name, c := range map[string]struct {
		remote  []string
		fetched []Resource
	}{
		"svg":                    {[]string{ok.URL}, []Resource{{URL: ok.URL, Type: mediatype.SVG, Data: []byte("<svg/>")}}},
		"too big":                {[]string{ok.URL}, []Resource{{URL: ok.URL, Type: ok.Type, Data: append([]byte(filemagic.PNG), make([]byte, MaxResource)...)}}},
		"too much":               {addresses, huge},
		"another":                {[]string{"https://x.example/b.png"}, []Resource{ok}},
		"one twice":              {[]string{ok.URL}, []Resource{ok, ok}},
		"too many":               {make([]string, MaxRemote+1), nil},
		"a file":                 {[]string{"file:///etc/passwd"}, nil},
		"a user":                 {[]string{"https://me:pw@x.example/a.png"}, nil},
		"no host":                {[]string{"https:///a.png"}, nil},
		"an address of no fetch": {[]string{"ftp://x.example/a.png"}, nil},
	} {
		if _, err := RemotePictures(c.remote, c.fetched); err == nil {
			t.Errorf("%s: written", name)
		}
	}
	d, err := Show([]byte(hostile))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.WithRemote([]Resource{ok}); err == nil {
		t.Error("a message took a picture it does not ask for")
	}
}

func TestShowAPlainMessageAsItsText(t *testing.T) {
	d, err := Show([]byte("From: a@x\r\nSubject: one\r\n\ttwo\r\n\r\nplain <b>text</b>\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	s := readShown(t, d)
	if s.text != "plain <b>text</b>\r\n" || len(d.Remote) != 0 || d.Remote == nil || d.Attachments == nil || len(d.Attachments) != 0 {
		t.Fatalf("plain message shown as %q, remote %v", s.text, d.Remote)
	}
	if got := s.header.Get("Subject"); got != "one two" {
		t.Fatalf("a folded subject reads %q", got)
	}
	if _, err := Show(bodytest.Damaged()); !errors.Is(err, ErrDamaged) {
		t.Fatalf("a damaged message: %v", err)
	}
}

func TestPartIsTheDecodedBytesOfThePartNamed(t *testing.T) {
	pdf, err := Part([]byte(alternative), "2")
	if err != nil || string(pdf) != "%PDF-1.4\n" {
		t.Fatalf("part 2 %q %v", pdf, err)
	}
	html, err := Part([]byte(alternative), "1.2")
	if err != nil || string(html) != "<p>café</p>" {
		t.Fatalf("part 1.2 %q %v", html, err)
	}
	whole, err := Part([]byte("Content-Type: application/pdf\r\nContent-Transfer-Encoding: base64\r\n\r\nJVBERi0xLjQK"), "")
	if err != nil || string(whole) != "%PDF-1.4\n" {
		t.Fatalf("the part of a message of one part %q %v", whole, err)
	}
	for _, part := range []string{"9", "1.9", "2.1"} {
		if _, err := Part([]byte(alternative), part); !errors.Is(err, ErrNoPart) {
			t.Errorf("part %s: %v, want ErrNoPart", part, err)
		}
	}
	for _, part := range []string{"a", "0", "1..2", "01", "-1", ".1"} {
		if _, err := Part([]byte(alternative), part); err == nil || errors.Is(err, ErrNoPart) {
			t.Errorf("part %q: %v, want it refused", part, err)
		}
	}
}

func TestTheHelperShowsAMessageAndReadsAPart(t *testing.T) {
	p := parser(t, DefaultMemory)
	ctx := context.Background()
	d, err := p.Display(ctx, []byte(hostile))
	if err != nil {
		t.Fatal(err)
	}
	if s := readShown(t, d); !strings.Contains(s.html, RemotePicture(0)) || !slices.Equal(d.Remote, hostileRemote) {
		t.Fatalf("shown %q, remote %v", s.html, d.Remote)
	}
	pdf, err := p.Part(ctx, []byte(alternative), "2")
	if err != nil || string(pdf) != "%PDF-1.4\n" {
		t.Fatalf("part %q %v", pdf, err)
	}
	if _, err := p.Part(ctx, []byte(alternative), "7"); !errors.Is(err, ErrNoPart) {
		t.Fatalf("a missing part through the helper: %v", err)
	}
}

// located writes a page of HTML that is at base, and a picture that is at
// location, both left out where "".
func located(html, base, location string) []byte {
	at := func(v string) string {
		if v == "" {
			return ""
		}
		return "Content-Location: " + v + "\r\n"
	}
	return []byte("Content-Type: multipart/related; boundary=r\r\n\r\n--r\r\n" +
		"Content-Type: text/html\r\n" + at(base) + "\r\n" + html + "\r\n--r\r\n" +
		"Content-Type: image/png\r\n" + at(location) + "\r\n" + filemagic.PNG + "\r\n--r--\r\n")
}

func TestAPictureIsShownWhereTheHTMLNamesItsLocation(t *testing.T) {
	for name, c := range map[string]struct {
		html, base, location string
		shown                bool
	}{
		"the same address":             {`<img src="https://x.example/a.png">`, "", "https://x.example/a.png", true},
		"a folded address":             {`<img src="https://x.example/a.png">`, "", "https://x.example/\r\n a.png", true},
		"relative to the page":         {`<img src="a.png">`, "https://x.example/d/p.html", "https://x.example/d/a.png", true},
		"both relative":                {`<img src="a.png">`, "", "a.png", true},
		"relative to a base element":   {`<base href="https://x.example/e/"><img src="a.png">`, "", "https://x.example/e/a.png", true},
		"a style":                      {`<p style="background:url(a.png)">x</p>`, "", "a.png", true},
		"a cell's background":          {`<table><tr><td background="a.png">x</table>`, "", "a.png", true},
		"another address":              {`<img src="https://x.example/b.png">`, "", "https://x.example/a.png", false},
		"a location that is no URL":    {`<img src="a.png">`, "", "%zz", false},
		"a picture without a location": {`<img src="a.png">`, "https://x.example/p.html", "", false},
	} {
		d, err := Show(located(c.html, c.base, c.location))
		if err != nil {
			t.Fatal(err)
		}
		s := readShown(t, d)
		if got := s.parts["<part-2@lys.invalid> image/png"] == filemagic.PNG && strings.Contains(s.html, "cid:part-2@lys.invalid"); got != c.shown {
			t.Errorf("%s: the picture is shown %v, want %v in %s", name, got, c.shown, s.html)
		}
		if c.shown && len(d.Remote) != 0 {
			t.Errorf("%s: %q is to be fetched, though the message has it", name, d.Remote)
		}
	}
}

func TestABackgroundAttributeNamesNothingButAPictureOfTheMessage(t *testing.T) {
	const tracker = "https://track.example/bg.png"
	for address, remote := range map[string][]string{
		tracker:                        {tracker},
		"//track.example/bg.png":       {tracker},
		urischeme.AnyFile + "/etc/x":   nil,
		"javascript:steal()":           nil,
		"x);background:url(" + tracker: nil,
	} {
		for _, element := range []string{"table", "tr", "td", "body"} {
			html := `<table><tr><td>x</table>`
			if element == "body" {
				html = "<body>x"
			}
			html = strings.Replace(html, "<"+element, "<"+element+` background="`+address+`"`, 1)
			d, err := Show([]byte("Content-Type: text/html\r\n\r\n" + html))
			if err != nil {
				t.Fatal(err)
			}
			if s := readShown(t, d); strings.Contains(s.html, address) || strings.Contains(s.html, "background=") != (remote != nil) {
				t.Errorf("%s of <%s> is shown in %s", address, element, s.html)
			}
			if !slices.Equal(d.Remote, remote) {
				t.Errorf("%s of <%s> asks for %q, want %q", address, element, d.Remote, remote)
			}
		}
	}
}

func TestAPictureTheHTMLNamesIsKnownByItsBytes(t *testing.T) {
	bmp := filemagic.BMP + "\x3a\x00\x00\x00\x00\x00\x00\x00\x36\x00\x00\x00\x28\x00\x00\x00"
	for name, c := range map[string]struct{ declared, data, shown string }{
		"image/jpg":                {"image/jpg", filemagic.JPEG, mediatype.JPEG},
		"image/pjpeg":              {"image/pjpeg", filemagic.JPEG, mediatype.JPEG},
		"image/x-png":              {"image/x-png", filemagic.PNG, mediatype.PNG},
		"bytes":                    {"application/octet-stream; name=a.png", filemagic.PNG, mediatype.PNG},
		"another picture's type":   {mediatype.PNG, "GIF89a", mediatype.GIF},
		"BMP":                      {mediatype.BMP, bmp, mediatype.BMP},
		"SVG":                      {mediatype.SVG, `<svg xmlns="http://www.w3.org/2000/svg"/>`, mediatype.SVG},
		"an SVG too large to draw": {mediatype.SVG, "<svg>" + strings.Repeat(" ", maxSVG) + "</svg>", ""},
		"text called a picture":    {"image/png; name=x.png", "just text", ""},
		"a page called one":        {mediatype.PNG, "<html><script>x</script></html>", ""},
	} {
		raw := "Content-Type: multipart/related; boundary=r\r\n\r\n--r\r\nContent-Type: text/html\r\n\r\n<img src=\"cid:pic@x\">\r\n--r\r\n" +
			"Content-Type: " + c.declared + "\r\nContent-ID: <pic@x>\r\n\r\n" + c.data + "\r\n--r--\r\n"
		d, err := Show([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		parts := readShown(t, d).parts
		want := 0
		if c.shown != "" {
			want = 1
			if got := parts["<pic@x> "+c.shown]; got != c.data {
				t.Errorf("%s: %q goes with the page as %s, want %q", name, got, c.shown, c.data)
			}
		}
		if len(parts) != want || len(d.Attachments) != 1-want {
			t.Errorf("%s: %d pictures go with the page and %d files are listed, want %d and %d", name, len(parts), len(d.Attachments), want, 1-want)
		}
	}
}

func FuzzShow(f *testing.F) {
	f.Add([]byte(hostile))
	f.Add([]byte(alternative))
	f.Add([]byte("Content-Type: text/html\r\n\r\n<img src=//x/y style=\"background:url(http://z)\">"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		d, err := Show(raw)
		if err != nil {
			if !errors.Is(err, ErrDamaged) && !errors.Is(err, ErrTooLarge) {
				t.Fatalf("an error that is neither damaged nor too large: %v", err)
			}
			return
		}
		if len(d.Remote) > MaxRemote {
			t.Fatalf("%d remote resources", len(d.Remote))
		}
		for _, u := range d.Remote {
			if _, err := RemoteURL(u); err != nil {
				t.Fatalf("a remote resource that cannot be fetched: %v", err)
			}
		}
		var fetched []Resource
		for _, u := range d.Remote {
			fetched = append(fetched, Resource{URL: u, Type: mediatype.PNG, Data: []byte(filemagic.PNG)})
		}
		if d, err = d.WithRemote(fetched); err != nil || len(d.Remote) != 0 {
			t.Fatalf("the remote pictures do not go in the message: %v, still blocked %q", err, d.Remote)
		}
		msg, err := mail.ReadMessage(bytes.NewReader(d.Message))
		if err != nil {
			t.Fatalf("the message to show does not read: %v", err)
		}
		for _, name := range []string{"From", "To", "Cc", "Date", "Subject"} {
			if v := msg.Header.Get(name); strings.ContainsAny(v, "\r\n") || !utf8.ValidString(v) && utf8.ValidString(string(raw)) {
				t.Fatalf("header %s %q", name, v)
			}
		}
		page := pageOf(t, d)
		doc, err := html.Parse(bytes.NewReader(page))
		if err != nil {
			t.Fatal(err)
		}
		for n := range doc.Descendants() {
			if n.DataAtom == atom.Script || n.DataAtom == atom.Iframe {
				t.Fatalf("the page shown holds a %s: %s", n.Data, page)
			}
		}
	})
}

// pageOf is the page d is drawn as.
func pageOf(t *testing.T, d Display) []byte {
	t.Helper()
	shown, err := ReadDisplay(d.Message)
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := shown.(Markup); ok {
		return m.HTML
	}
	page, err := TextPage(shown.(Text).Text)
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func TestTheSanitiserKeepsWhatShowsAndNothingThatActs(t *testing.T) {
	const remote = "https://x.example/r"
	for name, c := range map[string]struct {
		html, want string
		remote     []string
	}{
		"a button": {
			`<form action="` + remote + `"><button name="b" type="submit" formaction="` + remote + `" onclick="x()" style="color:red">Confirm <b>address</b></button></form>`,
			`<button type="submit" style="color:red" disabled="">Confirm <b>address</b></button>`, nil,
		},
		"a checkbox": {
			`<input type="checkbox" name="n" checked autofocus> done`,
			`<input type="checkbox" checked="" disabled=""/> done`, nil,
		},
		"a choice":        {`<select name="s"><option selected>one</option></select>`, `<select disabled=""><option selected="">one</option></select>`, nil},
		"a text field":    {`<textarea name="t" disabled>some</textarea>`, `<textarea disabled="">some</textarea>`, nil},
		"no script":       {`<noscript><p>text</p><img src="` + remote + `"></noscript>`, `<p>text</p><img src="` + RemotePicture(0) + `"/>`, []string{remote}},
		"a film":          {`<video poster="` + remote + `" src="` + remote + `"><source src="` + remote + `"><track src="x">no film</video>`, `no film`, nil},
		"an object":       {`<object data="` + remote + `"><param name="x" value="` + remote + `">no object</object>`, `no object`, nil},
		"a formula":       {`<math><semantics><mrow><mi>E</mi><mo>=</mo><mi>m</mi></mrow><annotation encoding="x">E=m latex</annotation></semantics></math>`, `E=m`, nil},
		"a frame":         {`a<iframe src="` + remote + `">b</iframe>c`, `ac`, nil},
		"only a set":      {`<img srcset="` + remote + ` 2x, x 1x">`, `<img src="` + RemotePicture(0) + `"/>`, []string{remote}},
		"a set beside it": {`<img src="cid:a" srcset="` + remote + ` 2x">`, `<img src="cid:a"/>`, nil},
		"a drawing": {
			`<svg viewBox="0 0 9 9" onload="x()"><linearGradient id="g"/><path d="M0 0h9" fill="url(#g)" style="stroke:url(#g);mask:url(` + remote + `)" onclick="x()"/><use xlink:href="#g"/></svg>`,
			`<svg viewBox="0 0 9 9"><linearGradient id="g"></linearGradient><path d="M0 0h9" fill="url(#g)" style="stroke:url(#g);mask:url(&#34;` + RemotePicture(0) + `&#34;)"></path><use xlink:href="#g"></use></svg>`,
			[]string{remote},
		},
		"what a drawing may not": {
			`<svg><script>x()</script><foreignObject><p>html</p></foreignObject><image href="` + remote + `"/><use href="` + remote + `#a"/><animate attributeName="x"/><set/><title><b>x</b></title><a xlink:href="javascript:x()"><text>t</text></a></svg>`,
			`<svg><use></use><a><text>t</text></a></svg>`, nil,
		},
		"a drawing's style":                 {`<svg><style>path{fill:url(` + remote + `)}@import "` + remote + `";</style></svg>`, `<svg><style>path{fill:url(&#34;` + RemotePicture(0) + `&#34;)}</style></svg>`, []string{remote}},
		"a drawing's style that breaks out": {`<svg><style>&lt;/style&gt;&lt;script&gt;x()</style></svg>`, `<svg></svg>`, nil},
	} {
		s, err := sanitize([]byte(c.html), locationsOf(&walker{}), "")
		if err != nil {
			t.Fatal(err)
		}
		_, got, _ := strings.Cut(strings.TrimSuffix(string(s.markup), "</body></html>"), "<body>")
		if got != c.want {
			t.Errorf("%s is\n%s\nwant\n%s", name, got, c.want)
		}
		if !slices.Equal(s.remote, c.remote) {
			t.Errorf("%s: %q can be fetched, want %q", name, s.remote, c.remote)
		}
	}
}

func TestALinkOpensWhatItsAddressSays(t *testing.T) {
	for name, c := range map[string]struct{ base, at, href, want string }{
		"web":                               {"", "", "https://x.example/a", "https://x.example/a"},
		"mail":                              {"", "", " mailto:a@x.example ", "mailto:a@x.example"},
		"a text message":                    {"", "", "sms:+4512345678", "sms:+4512345678"},
		"a calendar":                        {"", "", "WEBCAL://x.example/a.ics", "WEBCAL://x.example/a.ics"},
		"a part of the message":             {"https://x.example/", "", "#top", "#top"},
		"a host without its scheme":         {"", "", "www.x.example/a?b=1", "https://www.x.example/a?b=1"},
		"without its scheme":                {"", "", "//x.example/a", "https://x.example/a"},
		"relative to the base":              {"https://x.example/d/e", "", "page?a=1", "https://x.example/d/page?a=1"},
		"up from the base":                  {"http://x.example/d/e", "", "../page", "http://x.example/page"},
		"relative to where the message was": {"", "https://x.example/d/", "page", "https://x.example/d/page"},
		"relative to nothing":               {"", "", "page", ""},
		"relative to a script":              {"javascript:x()//", "", "page", ""},
		"relative to a file":                {"file:///etc/", "", "passwd", ""},
		"a script":                          {"https://x.example/", "", "javascript:alert(1)", ""},
		"a script behind a tab":             {"https://x.example/", "", "java\tscript:alert(1)", ""},
		"a file":                            {"https://x.example/", "", "file:///etc/passwd", ""},
		"data":                              {"https://x.example/", "", "data:text/html,x", ""},
		"nothing":                           {"", "", "", ""},
	} {
		s, err := sanitize([]byte(`<base href="`+c.base+`"><a href="`+c.href+`">x</a>`), locationsOf(&walker{base: c.at}), "")
		if err != nil {
			t.Fatal(err)
		}
		want := `<a href="` + c.want + `">x</a>`
		if c.want == "" {
			want = `<a>x</a>`
		}
		if !strings.Contains(string(s.markup), want) {
			t.Errorf("%s: %s, want %s", name, s.markup, want)
		}
	}
}

func TestOnlyPictureDataStaysInline(t *testing.T) {
	s, err := sanitize([]byte(`<img src="DATA:image/PNG;base64,iVBO"><img src="data:text/html;base64,PHNjcmlwdD4="><img src=" data:image/webp;base64,UklG">`), locationsOf(&walker{}), "")
	if err != nil {
		t.Fatal(err)
	}
	html, remote := string(s.markup), s.remote
	for _, kept := range []string{"DATA:image/PNG;base64,iVBO", "data:image/webp;base64,UklG"} {
		if !strings.Contains(html, kept) {
			t.Errorf("the picture data %q was dropped:\n%s", kept, html)
		}
	}
	if strings.Contains(html, mediatype.HTML) || len(remote) != 0 {
		t.Errorf("data that is no picture stayed, remote %q:\n%s", remote, html)
	}
}

func TestShowShowsAMessageOfAnyRFC5322FieldName(t *testing.T) {
	d, err := Show([]byte(ftextNames))
	if err != nil {
		t.Fatal(err)
	}
	s := readShown(t, d)
	if s.header.Get("From") != "a@x" || s.header.Get("Subject") != "hi" || s.text != "the body\r\n" {
		t.Errorf("shown From %q, Subject %q, text %q, want a@x, hi and the body", s.header.Get("From"), s.header.Get("Subject"), s.text)
	}
	if d.Skipped == nil || len(d.Skipped) != 0 {
		t.Errorf("skipped %#v, want none", d.Skipped)
	}
}

func TestShowReportsTheHeaderLinesThatAreNoField(t *testing.T) {
	d, err := Show([]byte("From: a@x\r\nno colon\r\nSubject: hi\r\n\r\nthe body"))
	if err != nil {
		t.Fatal(err)
	}
	s := readShown(t, d)
	if s.header.Get("From") != "a@x" || s.header.Get("Subject") != "hi" || s.text != "the body" {
		t.Errorf("shown From %q, Subject %q, text %q, want a@x, hi and the body", s.header.Get("From"), s.header.Get("Subject"), s.text)
	}
	if want := []string{"no colon"}; !slices.Equal(d.Skipped, want) {
		t.Errorf("skipped %q, want %q", d.Skipped, want)
	}
	if _, err := Show([]byte("X: " + strings.Repeat("a", mailheader.Max) + "\r\n\r\nbody")); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a header past %d bytes shows with %v, want ErrTooLarge", mailheader.Max, err)
	}
}

func relatedPicture(html, disposition string) []byte {
	return []byte("From: a@example.org\r\n" +
		"Content-Type: multipart/related; boundary=r\r\n\r\n" +
		"--r\r\n" +
		"Content-Type: text/html; charset=utf-8\r\n\r\n" +
		html + "\r\n" +
		"--r\r\n" +
		"Content-Type: image/png\r\n" +
		"Content-ID: <pic@x>\r\n" +
		disposition +
		"Content-Transfer-Encoding: base64\r\n\r\n" +
		"iVBORw0KGgo=\r\n" +
		"--r--\r\n")
}

func TestShowListsAPictureAsAnAttachmentUnlessTheHTMLDrawsItInline(t *testing.T) {
	picture := []Attachment{{Part: "2", Type: mediatype.PNG, Size: 8, ContentID: "pic@x"}}
	named := []Attachment{{Part: "2", Type: mediatype.PNG, Name: "pic.png", Size: 8, ContentID: "pic@x"}}
	for name, c := range map[string]struct {
		raw    []byte
		listed []Attachment
		drawn  bool
	}{
		"drawn inline":                {relatedPicture(`<img src="cid:pic@x">`, ""), nil, true},
		"drawn by a style":            {relatedPicture(`<div style="background:url(cid:pic@x)">x</div>`, ""), nil, true},
		"never referenced":            {relatedPicture(`<p>no picture</p>`, ""), picture, false},
		"disposed as attachment":      {relatedPicture(`<img src="cid:pic@x">`, "Content-Disposition: attachment; filename=pic.png\r\n"), named, true},
		"inline in a message of text": {[]byte("From: a@example.org\r\nContent-Type: multipart/related; boundary=r\r\n\r\n--r\r\nContent-Type: text/plain\r\n\r\nhi\r\n--r\r\nContent-Type: image/png\r\nContent-ID: <pic@x>\r\nContent-Transfer-Encoding: base64\r\n\r\niVBORw0KGgo=\r\n--r--\r\n"), picture, false},
	} {
		t.Run(name, func(t *testing.T) {
			d, err := Show(c.raw)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(d.Attachments, c.listed) && (len(c.listed) != 0 || len(d.Attachments) != 0) {
				t.Errorf("attachments %+v, want %+v", d.Attachments, c.listed)
			}
			if d.Attachments == nil {
				t.Error("attachments are nil, want a list")
			}
			_, embedded := readShown(t, d).parts["<pic@x> image/png"]
			if embedded != c.drawn {
				t.Errorf("the picture is embedded %v, want %v", embedded, c.drawn)
			}
		})
	}
}
