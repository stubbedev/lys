package quicklook

import (
	"log"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/lib/logtest"
)

const eml = "From: a@example.com\r\nSubject: Digest\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<p>Hello</p>"

func TestAMessageFileShowsAsTheMailClientShowsIt(t *testing.T) {
	fonts := htmlview.DesktopFonts(config.DefaultsGeneral, log.New(&logtest.Log{}, "", 0))
	h := newHarness(t, options{fonts: fonts})
	h.open(h.write("digest.eml", []byte(eml)))
	if got := h.q.View().Renderer(); got != preview.Message {
		t.Errorf("with the desktop's fonts a message file shows as %v, want %v", got, preview.Message)
	}
}

func TestAMessageFileWithoutFontsShowsAsOtherDocuments(t *testing.T) {
	h := newHarness(t, options{})
	h.open(h.write("digest.eml", []byte(eml)))
	if got := h.q.View().Renderer(); got == preview.Message {
		t.Errorf("without fonts a message file shows as %v", got)
	}
}
