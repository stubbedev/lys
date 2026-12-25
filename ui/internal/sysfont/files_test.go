package sysfont

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/assetfile"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
	"github.com/stubbedev/lys/lib/third_party/typesetting/fontscan"
	"github.com/stubbedev/lys/ui/internal/uifont"
)

func covers(t *testing.T, f Face, r rune) bool {
	t.Helper()
	data, err := f.Data()
	if err != nil {
		t.Fatal(err)
	}
	face, err := parseFace(data, f.loc.File, f.loc.Index)
	if err != nil {
		t.Fatalf("a face handed out does not parse: %v", err)
	}
	_, ok := face.NominalGlyph(r)
	return ok
}

func TestAnEmbeddedFamilyIsItsEmbeddedFace(t *testing.T) {
	faces, err := FamilyFaces(uifont.Family)
	if err != nil || len(faces) != 1 {
		t.Fatalf("%s has %d faces (%v), want its embedded one", uifont.Family, len(faces), err)
	}
	if data, err := faces[0].Data(); err != nil || !bytes.Equal(data, uifont.Sans) {
		t.Errorf("its face is %d bytes (%v), want the embedded file", len(data), err)
	}
	if got := faces[0].Aspect(); got != (font.Aspect{Style: font.StyleNormal, Weight: font.WeightNormal, Stretch: font.StretchNormal}) {
		t.Errorf("its aspect is %+v, want a regular one", got)
	}
}

func TestAnInstalledFamilyIsItsFaces(t *testing.T) {
	scannedStore(t)
	family, err := GenericFamily("sans-serif")
	if err != nil {
		t.Skipf("no sans-serif family: %v", err)
	}
	faces, err := FamilyFaces(family)
	if err != nil || len(faces) == 0 {
		t.Fatalf("%q, the sans-serif family, has %d faces (%v)", family, len(faces), err)
	}
	for _, f := range faces {
		if !covers(t, f, 'a') {
			t.Errorf("face %d of %s of %q has no 'a'", f.loc.Index, f.loc.File, family)
		}
	}
}

func TestAFamilyNotInstalledHasNoFaces(t *testing.T) {
	scannedStore(t)
	faces, err := FamilyFaces("No Such Family 7f3a")
	if err != nil || len(faces) != 0 {
		t.Fatalf("a family not installed has %d faces (%v), want none and no error", len(faces), err)
	}
}

func TestAFallbackFaceCoversItsRune(t *testing.T) {
	scannedStore(t)
	for _, r := range []rune{'a', 'ж'} {
		face, ok, err := FallbackFace(r)
		if err != nil || !ok {
			t.Fatalf("no fallback face for %U (%v)", r, err)
		}
		if !covers(t, face, r) {
			t.Errorf("the fallback face for %U has no glyph for it", r)
		}
	}
}

func TestNoFallbackFaceForARuneNoFaceHas(t *testing.T) {
	scannedStore(t)
	const unassigned = rune(0x10FFFD)
	if face, ok, err := FallbackFace(unassigned); err != nil || ok {
		t.Fatalf("a rune no face has got %v (%v), want none", face, err)
	}
}

func TestTheFacesOfAFileShareOneMapping(t *testing.T) {
	path := writeFile(t, t.TempDir(), "shared.ttf", uifont.Sans)
	first, err := Face{loc: fontscan.Location{File: path}}.Data()
	if err != nil {
		t.Fatal(err)
	}
	if !isMapped(t, path) {
		t.Error("the file was read, not mapped")
	}
	var again []byte
	if n := testing.AllocsPerRun(10, func() { again, err = Face{loc: fontscan.Location{File: path, Index: 1}}.Data() }); n != 0 || err != nil {
		t.Errorf("asking again costs %v allocations (%v), want none", n, err)
	}
	if &first[0] != &again[0] {
		t.Error("another face of the file has the file a second time")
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
	if _, err := files.data(huge); !errors.Is(err, assetfile.ErrTooLarge) {
		t.Errorf("a font file past the limit reads with %v, want ErrTooLarge", err)
	}
	pipe := filepath.Join(dir, "pipe.ttf")
	if err := unix.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := files.data(pipe); !errors.Is(err, assetfile.ErrNotRegular) {
		t.Errorf("a pipe at a font file's path reads with %v, want ErrNotRegular", err)
	}
	if data, err := files.data(writeFile(t, dir, "ok.ttf", uifont.Sans)); err != nil || !bytes.Equal(data, uifont.Sans) {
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
