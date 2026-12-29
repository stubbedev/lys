package client

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/ui/transfer"
)

const pictured = "---\npinned: true\n---\n# Bay\n\nThe **tide** was out.\n\n![Morning](bay.png)\n\n![Not ours](away.png)\n"

// bay is a note with a picture beside it, and one that a link leads out to.
func bay(t *testing.T) func(*served) {
	return func(s *served) {
		outside := filepath.Join(t.TempDir(), "secret.png")
		for _, at := range []string{outside, filepath.Join(s.Dir, "bay.png")} {
			if err := os.WriteFile(at, photo(t, 60, 24), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(outside, filepath.Join(s.Dir, "away.png")); err != nil {
			t.Fatal(err)
		}
		s.written(t, "bay.md", pictured, time.Hour)
	}
}

func (hs *harness) copied(mime string) string {
	hs.t.Helper()
	data, err := hs.Copied.Bytes(mime)
	if err != nil {
		hs.t.Fatal(err)
	}
	return string(data)
}

func TestANoteIsCopiedAsMarkdownAndFormatted(t *testing.T) {
	hs := newHarness(t, bay(t), setup{})
	hs.lay(windowWidth, windowHeight)
	hs.Do(func() { hs.c.page.more.OnClick() })
	hs.surface.Choose(locale.T().Get("notes-copy-markdown"))
	if got := hs.copied(transfer.TextMimes()[0]); got != pictured {
		t.Errorf("as Markdown it is %q", got)
	}
	hs.Do(func() { hs.c.page.more.OnClick() })
	hs.surface.Choose(locale.T().Get("notes-copy-formatted"))
	hs.Settle()
	html := hs.copied(mediatype.HTML)
	if !strings.Contains(html, "<b>tide</b>") || strings.Contains(html, "pinned") {
		t.Errorf("formatted it is %s", html)
	}
	if n := strings.Count(html, "data:image/png;base64,"); n != 1 {
		t.Errorf("%d pictures are in it, want the one of the folder", n)
	}
	if strings.Contains(html, "Not ours") {
		t.Errorf("a picture from outside is in %s", html)
	}
	if got := hs.copied(transfer.TextMimes()[0]); !strings.Contains(got, "The tide was out.") {
		t.Errorf("as plain text it is %q", got)
	}
}

func TestANoteIsExported(t *testing.T) {
	hs := newHarness(t, bay(t), setup{})
	hs.lay(windowWidth, windowHeight)
	dir := t.TempDir()
	for _, c := range []struct {
		action, name string
		holds        []string
	}{
		{"notes-export-markdown", "bay.md", []string{pictured}},
		{"notes-export-page", "bay.html", []string{"<!DOCTYPE html>", "<title>Bay</title>", "<b>tide</b>", "data:image/png;base64,"}},
		{"notes-export-pdf", "bay.pdf", []string{"%PDF-", "%%EOF"}},
	} {
		hs.Do(func() { hs.Savings, hs.Offers, hs.inFiles = nil, nil, nil })
		hs.Do(func() { hs.c.page.more.OnClick() })
		hs.surface.Choose(locale.T().Get(c.action))
		if len(hs.Savings) != 1 || hs.Savings[0].Name != c.name {
			t.Fatalf("%s asks %+v", c.action, hs.Savings)
		}
		at := filepath.Join(dir, c.name)
		hs.Do(func() { hs.Savings[0].Chose(at) })
		hs.Settle()
		data, err := os.ReadFile(at)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range c.holds {
			if !strings.Contains(string(data), want) {
				t.Errorf("%s does not hold %q", c.name, want)
			}
		}
		hs.Do(hs.Said().Do)
		if len(hs.inFiles) != 1 || hs.inFiles[0] != at {
			t.Errorf("%s: Files shows %q", c.name, hs.inFiles)
		}
	}
}

func TestAnExportThatFailsIsOfferedAgain(t *testing.T) {
	hs := newHarness(t, bay(t), setup{})
	hs.lay(windowWidth, windowHeight)
	at := filepath.Join(t.TempDir(), "gone", "bay.html")
	hs.Do(func() { hs.c.export(webPage) })
	hs.Do(func() { hs.Savings[0].Chose(at) })
	hs.Settle()
	said := hs.Said()
	if said.Text != locale.T().Get("notes-export-failed") || said.Label != locale.T().Get("notes-try-again") {
		t.Fatalf("it says %+v", said)
	}
	if _, err := os.Stat(at); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("there is %v", err)
	}
	if err := os.Mkdir(filepath.Dir(at), 0o700); err != nil {
		t.Fatal(err)
	}
	hs.Do(said.Do)
	hs.Settle()
	if _, err := os.Stat(at); err != nil {
		t.Error(err)
	}
}
