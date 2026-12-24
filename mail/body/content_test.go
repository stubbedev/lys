package body

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/filemagic"
	"github.com/stubbedev/lys/lib/mediatype"
)

// tree writes a multipart of kind: a part is its header lines, a blank line
// and its body, or what another tree returned.
func tree(kind, boundary string, parts ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Content-Type: multipart/%s; boundary=%s\n\n", kind, boundary)
	for _, p := range parts {
		fmt.Fprintf(&b, "--%s\n%s\n", boundary, p)
	}
	fmt.Fprintf(&b, "--%s--\n", boundary)
	return b.String()
}

const (
	plainPart       = "Content-Type: text/plain\n\nthe text"
	htmlPart        = "Content-Type: text/html\n\n<p>the page</p>"
	blankHTML       = "Content-Type: text/html\n\n<html><head><title>T</title></head><body>&nbsp;<br></body></html>"
	footer          = "Content-Type: text/html\n\n<style>p{margin:0}</style><p>the footer</p>"
	namedText       = "Content-Type: text/plain; name=log.txt\n\nthe log"
	inlineHTML      = "Content-Type: text/html\nContent-Disposition: inline; filename=report.html\n\n<p>the report</p>"
	picture         = "Content-Type: image/jpeg\nContent-Disposition: inline; filename=a.png\n\n" + filemagic.JPEG
	cidPicture      = "Content-Type: image/jpeg\nContent-ID: <pic@x>\nContent-Disposition: inline; filename=a.png\n\n" + filemagic.JPEG
	attachedPicture = "Content-Type: image/jpeg\nContent-Disposition: attachment; filename=a.png\n\n" + filemagic.JPEG
	pdfPart         = "Content-Type: application/pdf; name=a.pdf\n\npdf"
)

func TestAMessageShowsEveryPartOnceInItsPlace(t *testing.T) {
	for name, c := range map[string]struct {
		raw   string
		shows []string
		lacks []string
		files string
		text  string
	}{
		"versions of one text": {
			tree("alternative", "a", plainPart, htmlPart),
			[]string{"the page"},
			[]string{"the text"},
			"", "the text",
		},
		"a version with a name": {
			tree("alternative", "a", plainPart, "Content-Type: text/html; name=mail.html\n\n<p>the page</p>"),
			[]string{"the page"},
			[]string{"the text"},
			"", "the text",
		},
		"a blank HTML version": {
			tree("alternative", "a", plainPart, blankHTML),
			[]string{"the text"},
			nil, "", "the text",
		},
		"a blank text version": {
			tree("alternative", "a", "Content-Type: text/plain\n\n \n", htmlPart),
			[]string{"the page"},
			nil, "", "the page",
		},
		"a named text after the page": {
			tree("mixed", "m", htmlPart, namedText),
			[]string{"the page"},
			[]string{"the log"},
			"2 log.txt", "the page",
		},
		"a named page after the text": {
			tree("mixed", "m", plainPart, inlineHTML),
			[]string{"the text"},
			[]string{"the report"},
			"2 report.html", "the text",
		},
		"a named text alone": {
			tree("mixed", "m", namedText),
			[]string{"the log"},
			nil, "1 log.txt", "the log",
		},
		"text, picture, text": {
			tree("mixed", "m", plainPart, picture, "Content-Type: text/plain\n\nmore text"),
			[]string{"the text", `<img src="cid:part-2@lys.invalid"`, "more text"},
			nil, "", "the text\nmore text",
		},
		"a list's footer": {
			tree("mixed", "m", tree("alternative", "a", plainPart, htmlPart), footer),
			[]string{"the page", "p{margin:0}", "the footer"},
			[]string{"the text"},
			"", "the text\n the footer ",
		},
		"text and an HTML footer": {
			tree("mixed", "m", plainPart, footer),
			[]string{"the text", "the footer"},
			nil, "", "the text\n the footer ",
		},
		"a picture the page names, beside it": {
			tree("mixed", "m", "Content-Type: text/html\n\n<p>the page</p><img src=\"cid:pic@x\">", cidPicture),
			[]string{`src="cid:pic@x"`},
			[]string{"display:block"},
			"", " the page ",
		},
		"a picture nothing names, beside the page": {
			tree("mixed", "m", htmlPart, cidPicture),
			[]string{"the page", `<img src="cid:pic@x"`},
			nil, "", " the page ",
		},
		"a picture whose name is a word of the page": {
			tree("mixed", "m", htmlPart, strings.Replace(cidPicture, "<pic@x>", "<page>", 1)),
			[]string{"the page", `<img src="cid:page"`},
			nil, "", " the page ",
		},
		"a related whole started by its second part": {
			strings.Replace(tree("related", "r", pdfPart, "Content-ID: <root@x>\n"+htmlPart), "boundary=r", `boundary=r; start="<root@x>"`, 1),
			[]string{"the page"},
			nil, "1 a.pdf", " the page ",
		},
		"a related whole whose first part is a file": {
			tree("related", "r", pdfPart, htmlPart),
			[]string{"the page"},
			nil, "1 a.pdf", " the page ",
		},
		"only a picture": {
			"Content-Type: image/jpeg\n\n" + filemagic.JPEG,
			[]string{`<img src="cid:part-@lys.invalid"`},
			nil, "", "",
		},
		"an attached picture": {
			tree("mixed", "m", plainPart, attachedPicture),
			[]string{"the text"},
			[]string{"<img"},
			"2 a.png", "the text",
		},
		"a picture with a name and no disposition": {
			tree("mixed", "m", plainPart, "Content-Type: image/jpeg; name=a.png\n\n"+filemagic.JPEG),
			[]string{"the text"},
			[]string{"<img"},
			"2 a.png", "the text",
		},
		"a blank page and an attached picture": {
			tree("mixed", "m", blankHTML, attachedPicture),
			[]string{`<img src="cid:part-2@lys.invalid"`},
			nil, "2 a.png", "",
		},
		"only a picture, attached": {
			attachedPicture,
			[]string{`<img src="cid:part-@lys.invalid"`},
			nil, " a.png", "",
		},
		"a blank page and a file": {
			tree("mixed", "m", blankHTML, pdfPart),
			nil,
			[]string{"<img"},
			"2 a.pdf", "",
		},
		"a picture the page names by where it was": {
			tree("mixed", "m", "Content-Type: text/html\n\n<p>the page</p><img src=\"pics/a.jpg\">", "Content-Type: image/jpeg\nContent-Location: pics/a.jpg\n\n"+filemagic.JPEG),
			[]string{`src="cid:part-2@lys.invalid"`},
			[]string{"display:block"},
			"", " the page ",
		},
		"nothing but a blank page": {
			blankHTML,
			nil,
			[]string{"<img"},
			"", "",
		},
	} {
		t.Run(name, func(t *testing.T) {
			raw := []byte(strings.ReplaceAll(c.raw, "\n", "\r\n"))
			d, err := Show(raw, nil)
			if err != nil {
				t.Fatal(err)
			}
			s := readShown(t, d)
			page := s.html + s.text
			at := 0
			for _, want := range c.shows {
				i := strings.Index(page[at:], want)
				if i < 0 {
					t.Fatalf("the page lacks %q after its first %d bytes:\n%s", want, at, page)
				}
				at += i + len(want)
				if strings.Count(page, want) != 1 {
					t.Errorf("the page shows %q %d times:\n%s", want, strings.Count(page, want), page)
				}
			}
			for _, not := range c.lacks {
				if strings.Contains(page, not) {
					t.Errorf("the page shows %q:\n%s", not, page)
				}
			}
			var files []string
			for _, a := range d.Attachments {
				files = append(files, a.Part+" "+a.Name)
			}
			if got := strings.Join(files, ", "); got != c.files {
				t.Errorf("files %q, want %q", got, c.files)
			}
			b, err := Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.ReplaceAll(b.Text, "\r\n", "\n"); strings.Join(strings.Fields(got), " ") != strings.Join(strings.Fields(c.text), " ") {
				t.Errorf("as text it is %q, want %q", got, c.text)
			}
		})
	}
}

func TestAPictureDrawnInItsPlaceTravelsWithTheDisplay(t *testing.T) {
	raw := []byte(strings.ReplaceAll(tree("mixed", "m", plainPart, picture), "\n", "\r\n"))
	d, err := Show(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := readShown(t, d).parts["<part-2@lys.invalid> image/jpeg"]; got != filemagic.JPEG {
		t.Errorf("the picture's bytes are %q", got)
	}
	b, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if want := []Attachment{{Part: "2", Type: mediatype.JPEG, Name: "a.png", Size: 2}}; b.HTML != "" || !slices.Equal(b.Attachments, want) {
		t.Errorf("a message without HTML reads as HTML %q with files %+v, want none and %+v", b.HTML, b.Attachments, want)
	}
}

func TestALaterPageCannotSwallowTheOnesAround(t *testing.T) {
	raw := tree("mixed", "m", "Content-Type: text/html\n\n<table><tr><td>open cell", footer)
	d, err := Show([]byte(strings.ReplaceAll(raw, "\n", "\r\n")), nil)
	if err != nil {
		t.Fatal(err)
	}
	if page := readShown(t, d).html; !strings.Contains(page, "</table><div><style>") {
		t.Errorf("the footer is inside the table left open before it:\n%s", page)
	}
}

func TestTextPastTheLimitIsListedAsAFile(t *testing.T) {
	big := "Content-Type: text/html\n\n<p>" + strings.Repeat("x", MaxHTML)
	raw := tree("mixed", "m", big, "Content-Type: text/plain\n\n"+strings.Repeat("y", MaxText), plainPart)
	b, err := Parse([]byte(strings.ReplaceAll(raw, "\n", "\r\n")))
	if err != nil {
		t.Fatal(err)
	}
	if len(b.HTML) > MaxHTML || len(b.Text) > MaxText {
		t.Errorf("%d bytes of HTML and %d of text", len(b.HTML), len(b.Text))
	}
	if len(b.Attachments) != 1 || b.Attachments[0].Part != "3" {
		t.Errorf("files %+v, want the part no room was left for", b.Attachments)
	}
}

func TestTheTextOfAPageNeedsNoClosedHead(t *testing.T) {
	for name, c := range map[string]struct{ doc, want string }{
		"no end tag":      {"<html><head><title>T</title><body><p>The first line.</p></body>", "The first line."},
		"no start tag":    {"<title>T</title><style>p{}</style><p>The first line.", "The first line."},
		"a script inside": {"<p>one<script>two()</script><p>three<template>four</template>", "one\n\nthree"},
		"a closed break":  {"one<br/>two", "one\ntwo"},
	} {
		if got := Excerpt([]byte("Content-Type: text/html\r\n\r\n" + c.doc)); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
