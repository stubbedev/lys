package client

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/docrender"
	"github.com/stubbedev/lys/desktop/i18n"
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
		{"notes-export-markdown", "bay.md", []string{"---\npinned: true\n---\n# Bay\n\nThe **tide** was out.\n\n![Morning](bay/bay.png)\n\n![Not ours](away.png)\n"}},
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
		if without := "Not ours"; !strings.Contains(hs.Said().Text, without) && !strings.Contains(hs.Said().Text, "away.png") {
			t.Errorf("%s says %q, not that %s is left out", c.name, hs.Said().Text, without)
		}
		hs.Do(hs.Said().Do)
		if len(hs.inFiles) != 1 || hs.inFiles[0] != at {
			t.Errorf("%s: Files shows %q", c.name, hs.inFiles)
		}
	}
}

func TestMarkdownTakesItsPicturesAlongAndReplacesNoOthers(t *testing.T) {
	first, second := photo(t, 60, 24), photo(t, 24, 60)
	hs := newHarness(t, func(s *served) {
		s.written(t, "trip/plan.md", "# Plan\n\n![](bay.png)\n\nOne ![among](../bay.png) text, and ![again](bay.png), ![the web](https://example.org/a.png)\n", time.Hour)
		for at, data := range map[string][]byte{"trip/bay.png": first, "bay.png": second} {
			if err := os.WriteFile(filepath.Join(s.Dir, at), data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}, setup{})
	hs.lay(windowWidth, windowHeight)
	hs.Do(func() { hs.c.Open("trip/plan.md") })
	hs.Settle()
	dir := t.TempDir()
	at, folder := filepath.Join(dir, "My Plan.md"), filepath.Join(dir, "My Plan")
	holds := func(path string, want []byte) {
		t.Helper()
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s holds %d bytes, want %d: %v", path, len(got), len(want), err)
		}
	}
	const moved = "# Plan\n\n![](My%20Plan/bay.png)\n\nOne ![among](My%20Plan/bay%202.png) text, and ![again](My%20Plan/bay.png), ![the web](https://example.org/a.png)\n"
	export := func() {
		hs.Do(func() { hs.Savings, hs.Offers = nil, nil; hs.c.export(markdownFile) })
		hs.Do(func() { hs.Savings[0].Chose(at) })
		hs.Settle()
	}
	for range 2 {
		export()
		if want := locale.T().Get("notes-exported", i18n.Str("name", "My Plan.md")); hs.Said().Text != want {
			t.Fatalf("it says %q, want %q", hs.Said().Text, want)
		}
		holds(at, []byte(moved))
		holds(filepath.Join(folder, "bay.png"), first)
		holds(filepath.Join(folder, "bay 2.png"), second)
	}
	other := []byte("another")
	for _, path := range []string{at, filepath.Join(folder, "bay.png")} {
		if err := os.WriteFile(path, other, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	export()
	if said := hs.Said(); said.Text != locale.T().Get("notes-export-taken", i18n.Str("folder", "My Plan")) || said.Label != locale.T().Get("notes-replace") {
		t.Fatalf("it says %+v", said)
	}
	holds(at, other)
	holds(filepath.Join(folder, "bay.png"), other)
	hs.Do(hs.Said().Do)
	hs.Settle()
	holds(at, []byte(moved))
	holds(filepath.Join(folder, "bay.png"), first)
}

func TestAnExportedPDFIsReadAndItsLinksLead(t *testing.T) {
	hs := newHarness(t, func(s *served) {
		s.written(t, "way.md", "# Über die Berge\n\nThe [map](https://example.org/map) of the 🏔 and [the plan](plan.md).\n", time.Hour)
	}, setup{})
	hs.lay(windowWidth, windowHeight)
	at := filepath.Join(t.TempDir(), "way.pdf")
	hs.Do(func() { hs.c.export(pdfFile) })
	hs.Do(func() { hs.Savings[0].Chose(at) })
	hs.Settle()
	options, err := docrender.Options(time.UTC, nil)
	if err != nil {
		t.Fatal(err)
	}
	d, err := docrender.Open(at, options)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	text, err := d.Text(0)
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, l := range text.Lines {
		var line strings.Builder
		for _, c := range l.Chars {
			line.WriteRune(c.Rune)
		}
		said = append(said, line.String())
	}
	if got := strings.Join(said, "\n"); got != "Über die Berge\nThe map of the 🏔 and the plan." {
		t.Errorf("it reads %q", got)
	}
	links, err := d.Links(0)
	if err != nil || len(links) != 1 || links[0].URI != "https://example.org/map" {
		t.Errorf("it links to %+v, %v", links, err)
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
