package dochelper

import (
	"os"
	"path/filepath"
	"testing"
)

// The protocol's own test binary links no renderer, and a file that is
// no program is an error, not an answer.
func TestLinksRendererReadsTheFunctionTable(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if links, err := LinksRenderer(exe); err != nil || links {
		t.Errorf("dochelper's test binary links the renderer %v, %v", links, err)
	}
	text := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(text, []byte("not a program\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if links, err := LinksRenderer(text); err == nil {
		t.Errorf("a text file links the renderer %v, without an error", links)
	}
}
