package preview

import (
	"log"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/ui/fontfiles"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/htmlview"
)

const emlMessage = "From: a@example.com\r\nSubject: Digest\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" +
	`<p style="height:150px">Hello</p><a href="https://example.com/x">x</a>`

func messageFonts(t *testing.T) *htmlview.Fonts {
	return htmlview.NewFonts(fontfiles.Installed{}, func() htmlview.Families { return htmlview.FamiliesOf(config.DefaultsGeneral()) }, log.New(&logtest.Log{}, "", 0))
}

func TestAMessageFileShowsLaidOutAsLysMailShowsMail(t *testing.T) {
	h := newHarness(t)
	h.src.Fonts = messageFonts(t)
	v := h.view(nil)
	h.show(v, writeFile(t, filepath.Join(t.TempDir(), "digest.eml"), []byte(emlMessage)))
	if got := v.Renderer(); got != Message {
		t.Fatalf("a message file shows as %v, want %v", got, Message)
	}
	doc := v.mail.Document()
	if doc == nil || doc.Height() < 150 {
		t.Fatalf("the message shows %v, want its 150 px paragraph laid out", doc)
	}
	if got := doc.Viewport().Width; got != 320 {
		t.Errorf("the message is laid out %v px wide, want the 320 px Text box", got)
	}
}

func TestAMessageFileShowsAsAnyDocumentWithoutFontsOrAScale(t *testing.T) {
	for name, c := range map[string]struct {
		fonts bool
		edit  func(*Config)
	}{
		"no fonts": {false, nil},
		"no scale": {true, func(c *Config) { c.Scale, c.Pages = nil, false }},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			if c.fonts {
				h.src.Fonts = messageFonts(t)
			}
			v := h.view(c.edit)
			h.show(v, writeFile(t, filepath.Join(t.TempDir(), "digest.eml"), []byte(emlMessage)))
			if got := v.Renderer(); got == Message || got == Failed {
				t.Errorf("the message file shows as %v, want it shown as other documents", got)
			}
		})
	}
}
