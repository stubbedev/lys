package body

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/testbuild"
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
		"other type":         "Content-Type: text/html\r\nContent-Transfer-Encoding: binary\r\n\r\nhi",
		"encoded":            "Content-Type: text/plain\r\nContent-Transfer-Encoding: base64\r\n\r\naGk=",
		"no encoding":        "Content-Type: text/plain\r\n\r\nhi",
		"no parts":           "Content-Type: multipart/related; boundary=b\r\n\r\n--b--\r\n",
		"cut":                "Content-Type: multipart/related; boundary=b\r\n\r\n--b\r\nContent-Transfer-Encoding: binary\r\n\r\nhi\r\n",
		"picture with no id": "Content-Type: multipart/related; boundary=b\r\n\r\n--b\r\nContent-Transfer-Encoding: binary\r\n\r\nhi\r\n--b\r\nContent-Transfer-Encoding: binary\r\n\r\nhi\r\n--b--\r\n",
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

func withPicture(data []byte) []byte {
	return fmt.Appendf(nil, "Content-Type: multipart/related; boundary=r\r\n\r\n--r\r\nContent-Type: text/html\r\n\r\n<img src=\"cid:pic@x\">\r\n--r\r\n"+
		"Content-Type: image/png\r\nContent-ID: <pic@x>\r\nContent-Transfer-Encoding: base64\r\n\r\n%s\r\n--r--\r\n", base64.StdEncoding.EncodeToString(data))
}

func readPicture(t *testing.T, message []byte) []byte {
	t.Helper()
	got, err := ReadDisplay(message)
	if err != nil {
		t.Fatal(err)
	}
	return got.(Markup).Pictures["cid:pic@x"]
}

const png = "\x89PNG\r\n\x1a\n"

// Every byte of a picture arrives, whatever of the message around it the
// picture holds.
func TestAPictureShowsAsItIsWhateverIsInIt(t *testing.T) {
	first, err := Show(withPicture([]byte(png+"\r\n--"+displayParts+"--\r\n")), nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"line ends":             "\r\n\r\n\n\r",
		"the usual boundary":    "\r\n--" + displayParts + "\r\nContent-Type: text/html\r\n\r\n<script>",
		"its end":               "\r\n--" + displayParts + "--\r\n",
		"many like it":          strings.Repeat("\r\n--"+displayParts+"-", 100),
		"another message whole": string(first.Message),
	} {
		d, err := Show(withPicture([]byte(png+data)), nil)
		if err != nil {
			t.Fatal(name, err)
		}
		if got := readPicture(t, d.Message); string(got) != png+data {
			t.Errorf("%s: the picture reads %q", name, got)
		}
	}
}

// A picture is copied into the message to show once, and out of it never.
func TestAMessageToShowIsReadWithoutCopyingItsPictures(t *testing.T) {
	const size = 4 << 20
	raw := withPicture(append([]byte(png), make([]byte, size)...))
	var d Display
	var err error
	if got := testbuild.Allocated(func() { d, err = Show(raw, nil) }).Bytes; err != nil || got > 3*size {
		t.Errorf("a picture of %d bytes allocates %d, %v", size, got, err)
	}
	var data []byte
	if got := testbuild.Allocated(func() { data = readPicture(t, d.Message) }).Bytes; got > size/64 {
		t.Errorf("reading a picture of %d bytes allocates %d", len(data), got)
	}
}
