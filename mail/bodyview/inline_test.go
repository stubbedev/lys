package bodyview

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"maps"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/mail/body"
)

// An inline picture shows from a message file, and from a message
// lys-mail made safe to show once already, as Quick Look shows the ones
// it shelves, its fetched remote pictures with it; a message file's
// remote pictures, which nothing fetches, do not.
func TestInlinePicturesShowFromAFileAndFromWhatLysMailShelved(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := range 16 {
		img.Set(i%4, i/4, color.NRGBA{R: 255, A: 255})
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	pic := base64.StdEncoding.EncodeToString(b.Bytes())
	raw := "From: a@x\r\nSubject: s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/related; boundary=B\r\n\r\n--B\r\nContent-Type: text/html\r\n\r\n<img src=\"cid:pic@x\"><img src=\"https://example.com/r.png\">\r\n--B\r\nContent-Type: image/png\r\nContent-ID: <pic@x>\r\nContent-Transfer-Encoding: base64\r\n\r\n" + pic + "\r\n--B--\r\n"
	once, err := body.Show([]byte(raw))
	if err == nil {
		once, err = once.WithRemote([]body.Resource{{URL: "https://example.com/r.png", Type: mediatype.PNG, Data: b.Bytes()}})
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		msg  []byte
		want []string
	}{
		{"a message file", []byte(raw), []string{"cid:pic@x"}},
		{"a shelved message", once.Message, []string{"cid:pic@x", body.RemotePicture(0)}},
	} {
		name, msg := c.name, c.msg
		twice, err := body.Show(msg)
		if err != nil {
			t.Fatal(name, err)
		}
		shown, err := body.ReadDisplay(twice.Message)
		if err != nil {
			t.Fatal(name, err)
		}
		m, ok := shown.(body.Markup)
		if !ok {
			t.Fatalf("%s shows as %T", name, shown)
		}
		if got := slices.Sorted(maps.Keys(m.Pictures)); !slices.Equal(got, c.want) {
			t.Errorf("%s shows the pictures %q, want %q", name, got, c.want)
		}
		for _, url := range c.want {
			if !bytes.Contains(m.HTML, []byte(`src="`+url+`"`)) {
				t.Errorf("%s's markup names no %s: %s", name, url, m.HTML)
			}
		}
	}
}
