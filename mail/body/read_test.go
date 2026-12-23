package body

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
)

func TestReadDisplayGivesTheHTMLAndEveryPictureByItsURL(t *testing.T) {
	gif := []byte("GIF89a")
	d, err := Show([]byte(hostile), []Resource{{URL: "https://track.example/pixel.gif", Type: mediatype.GIF, Data: gif}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadDisplay(d.Message)
	if err != nil {
		t.Fatal(err)
	}
	m, ok := got.(Markup)
	if !ok {
		t.Fatalf("an HTML message reads as %T", got)
	}
	if want := readShown(t, d).html; string(m.HTML) != want {
		t.Errorf("the HTML reads\n%s\nwant\n%s", m.HTML, want)
	}
	for url, want := range map[string][]byte{"cid:logo@x": []byte("\x89PNG\r\n\x1a\n"), "cid:remote-1@lys.invalid": gif} {
		if !bytes.Equal(m.Pictures[url], want) {
			t.Errorf("%s reads %q, want %q", url, m.Pictures[url], want)
		}
		if !strings.Contains(string(m.HTML), `src="`+url+`"`) {
			t.Errorf("the HTML does not name %s", url)
		}
	}
	if len(m.Pictures) != 2 {
		t.Errorf("pictures %v, want the two parts", m.Pictures)
	}
}

func TestReadDisplayGivesAPlainMessagesText(t *testing.T) {
	d, err := Show([]byte("From: a@x\r\n\r\nplain <b>text</b>\r\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadDisplay(d.Message)
	if err != nil {
		t.Fatal(err)
	}
	if text, ok := got.(Text); !ok || string(text.Text) != "plain <b>text</b>\r\n" {
		t.Fatalf("a plain message reads as %#v", got)
	}
}

func TestReadDisplayRefusesWhatShowDoesNotWrite(t *testing.T) {
	for name, msg := range map[string]string{
		"no type":            "From: a@x\r\n\r\nhi",
		"other type":         "Content-Type: text/html\r\nContent-Transfer-Encoding: base64\r\n\r\naGk=",
		"not base64":         "Content-Type: text/plain\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\nhi",
		"broken base64":      "Content-Type: text/plain\r\nContent-Transfer-Encoding: base64\r\n\r\n!!!",
		"no parts":           "Content-Type: multipart/related; boundary=b\r\n\r\n--b--\r\n",
		"cut":                "Content-Type: multipart/related; boundary=b\r\n\r\n--b\r\nContent-Transfer-Encoding: base64\r\n\r\naGk=\r\n",
		"picture with no id": "Content-Type: multipart/related; boundary=b\r\n\r\n--b\r\nContent-Transfer-Encoding: base64\r\n\r\naGk=\r\n--b\r\nContent-Transfer-Encoding: base64\r\n\r\naGk=\r\n--b--\r\n",
	} {
		if _, err := ReadDisplay([]byte(msg)); !errors.Is(err, ErrNoDisplay) {
			t.Errorf("%s: %v, want ErrNoDisplay", name, err)
		}
	}
}

func TestTheSanitiserNamesAPartByOneURLHoweverTheMailWroteIt(t *testing.T) {
	msg := "Content-Type: text/html\r\n\r\n" + `<img src="CID:logo%40x"><img src=" cid:logo@x"><img src="cid:%zz">`
	d, err := Show([]byte(msg), nil)
	if err != nil {
		t.Fatal(err)
	}
	html := readShown(t, d).html
	if n := strings.Count(html, `src="cid:logo@x"`); n != 2 {
		t.Errorf("the HTML names cid:logo@x %d times, want 2:\n%s", n, html)
	}
	if strings.Contains(html, "%zz") {
		t.Errorf("a cid URL that does not unescape was kept:\n%s", html)
	}
}
