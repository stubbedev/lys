package bodyview

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/htmlview"

	"github.com/stubbedev/lys/mail/body"
)

var look = htmlview.Look{Paper: htmlview.RGB{R: 1}, TextPx: 14}

func TestAnHTMLMessageIsItsMarkupAndPictures(t *testing.T) {
	pics := map[string][]byte{"cid:a": {1}}
	src, err := Source(body.Markup{HTML: []byte("<p>hi</p>"), Pictures: pics}, look)
	if err != nil || string(src.HTML) != "<p>hi</p>" || len(src.Resources) != 1 || src.Look != look {
		t.Errorf("the markup became %+v, %v", src, err)
	}
}

func TestAPlainMessageIsItsEscapedTextAndColoursNothing(t *testing.T) {
	src, err := Source(body.Text{Text: []byte("a <b> & c")}, look)
	if err != nil {
		t.Fatal(err)
	}
	page := string(src.HTML)
	if !strings.Contains(page, "a &lt;b&gt; &amp; c") || strings.Contains(page, "<b>") {
		t.Errorf("the text is not escaped in %q", page)
	}
	if strings.Contains(page, "color") || strings.Contains(page, "background") {
		t.Errorf("the page colours itself: %q", page)
	}
	if src.Look != look {
		t.Errorf("the look %+v, want %+v", src.Look, look)
	}
}

func TestAnythingElseIsRefused(t *testing.T) {
	if _, err := Source(nil, look); err == nil {
		t.Error("no message was shown")
	}
}
