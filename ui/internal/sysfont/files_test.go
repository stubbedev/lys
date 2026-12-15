package sysfont

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/assetfile"
	"github.com/stubbedev/lys/ui/internal/uifont"
)

func covers(t *testing.T, data []byte, r rune) bool {
	t.Helper()
	face, err := parseFace(data, "test", 0)
	if err != nil {
		t.Fatalf("a handed-out font file does not parse: %v", err)
	}
	_, ok := face.NominalGlyph(r)
	return ok
}

func TestAnEmbeddedFamilyIsItsEmbeddedFile(t *testing.T) {
	files, err := FamilyFiles(uifont.Family)
	if err != nil || len(files) != 1 || !bytes.Equal(files[0], uifont.Sans) {
		t.Fatalf("%s gave %d files (%v), want its embedded file", uifont.Family, len(files), err)
	}
}

func TestAnInstalledFamilyIsItsFiles(t *testing.T) {
	scannedStore(t)
	family, err := GenericFamily("sans-serif")
	if err != nil {
		t.Skipf("no sans-serif family: %v", err)
	}
	files, err := FamilyFiles(family)
	if err != nil || len(files) == 0 {
		t.Fatalf("%q, the sans-serif family, gave %d files (%v)", family, len(files), err)
	}
	for _, f := range files {
		if !covers(t, f, 'a') {
			t.Errorf("a file of %q has no 'a'", family)
		}
	}
}

func TestAFamilyNotInstalledHasNoFiles(t *testing.T) {
	scannedStore(t)
	files, err := FamilyFiles("No Such Family 7f3a")
	if err != nil || len(files) != 0 {
		t.Fatalf("a family not installed gave %d files (%v), want none and no error", len(files), err)
	}
}

func TestAFallbackFileCoversItsRune(t *testing.T) {
	scannedStore(t)
	for _, r := range []rune{'a', 'ж'} {
		data, err := FallbackFile(r)
		if err != nil || data == nil {
			t.Fatalf("no fallback file for %U (%v)", r, err)
		}
		if !covers(t, data, r) {
			t.Errorf("the fallback file for %U has no glyph for it", r)
		}
	}
}

func TestNoFallbackFileForARuneNoFaceHas(t *testing.T) {
	scannedStore(t)
	const unassigned = rune(0x10FFFD)
	data, err := FallbackFile(unassigned)
	if err != nil || data != nil {
		t.Fatalf("a rune no face has got a %d-byte file (%v), want none", len(data), err)
	}
}

func TestEveryGenericResolvesToAFamily(t *testing.T) {
	scannedStore(t)
	for _, g := range []string{"sans-serif", "serif", "monospace"} {
		family, err := GenericFamily(g)
		if err != nil || family == "" {
			t.Errorf("%s resolves to %q (%v)", g, family, err)
		}
	}
	for _, g := range []string{"", "cursive", "Geist"} {
		if family, err := GenericFamily(g); err == nil {
			t.Errorf("%q, no generic family, resolved to %q", g, family)
		}
	}
}

func TestAFontFileTooLargeOrNotAFileIsRefusedUnread(t *testing.T) {
	dir := t.TempDir()
	huge := filepath.Join(dir, "huge.ttf")
	f, err := os.Create(huge)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(FileLimit + 1); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := readFontFile(huge); !errors.Is(err, assetfile.ErrTooLarge) {
		t.Errorf("a font file past the limit reads with %v, want ErrTooLarge", err)
	}
	pipe := filepath.Join(dir, "pipe.ttf")
	if err := unix.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readFontFile(pipe); !errors.Is(err, assetfile.ErrNotRegular) {
		t.Errorf("a pipe at a font file's path reads with %v, want ErrNotRegular", err)
	}
	if data, err := readFontFile(writeFile(t, dir, "ok.ttf", uifont.Sans)); err != nil || !bytes.Equal(data, uifont.Sans) {
		t.Errorf("a font file within the limit reads %d bytes (%v), want its %d", len(data), err, len(uifont.Sans))
	}
}

func writeFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
