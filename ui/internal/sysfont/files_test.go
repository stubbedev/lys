package sysfont

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/assetfile"
	"github.com/stubbedev/lys/lib/render/fonttest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font/opentype"
	"github.com/stubbedev/lys/lib/third_party/typesetting/fontscan"
	"github.com/stubbedev/lys/ui/internal/uifont"
)

func covers(t *testing.T, f Face, r rune) bool {
	t.Helper()
	data, err := f.Data()
	if err != nil {
		t.Fatal(err)
	}
	face, err := parseFace(data, f.Location.File, f.Location.Index)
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
	if got := faces[0].Aspect; got != (font.Aspect{Style: font.StyleNormal, Weight: font.WeightNormal, Stretch: font.StretchNormal}) {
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
			t.Errorf("face %d of %s of %q has no 'a'", f.Location.Index, f.Location.File, family)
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

// fixtureStore is a store of the fixture fonts written to files, the first
// preferred, and installed under the families they state.
func fixtureStore(t *testing.T, fonts ...[]byte) *store {
	t.Helper()
	dir := t.TempDir()
	return newStore(func(context.Context) (scanned, error) {
		db := scanned{fm: fontscan.NewFontMap(quietLogger{}), installed: map[string][]Face{}}
		for i, data := range fonts {
			path := writeFile(t, dir, fmt.Sprintf("%d.ttf", i), data)
			if err := db.fm.AddFont(opentype.NewMapped(data), path, ""); err != nil {
				return scanned{}, err
			}
			ld, err := opentype.NewLoader(opentype.NewMapped(data))
			if err != nil {
				return scanned{}, err
			}
			desc, _ := font.Describe(ld, nil)
			family := font.NormalizeFamily(desc.Family)
			db.installed[family] = append(db.installed[family], Face{Location: fontscan.Location{File: path}, Aspect: desc.Aspect})
		}
		return db, nil
	}, func(context.Context) ([]fontscan.Footprint, error) { return nil, nil })
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// checkFallback checks that s draws cluster with the face of the file want,
// and with none for no file.
func checkFallback(t *testing.T, s *store, name, cluster string, want []byte) {
	t.Helper()
	face, ok, err := s.coveringFace(cluster)
	if err != nil || ok != (want != nil) {
		t.Errorf("%s: a face %v (%v), want one %v", name, ok, err, want != nil)
		return
	}
	if !ok {
		return
	}
	if got, err := face.Data(); err != nil || !bytes.Equal(got, want) {
		t.Errorf("%s: a face of a %d-byte file (%v), want the %d-byte one", name, len(got), err, len(want))
	}
}

func TestAFallbackFaceDrawsAsMuchOfAClusterAsAnyDoes(t *testing.T) {
	letters, marks := fixture(t, "Cantarell-Regular.ttf"), fixture(t, "Quicksand-VF.ttf")
	s := fixtureStore(t, letters, marks)
	for _, c := range []struct {
		name, cluster string
		want          []byte
	}{
		{"a letter both have", "l", letters},
		{"a letter with a mark one has", "l\u0306", marks},
		{"a letter with a mark one draws composed", "e\u0301", letters},
		{"a letter with a mark none has", "l\u0351", letters},
		{"a mark of its own", "\u0306", marks},
		{"a letter with a selector", "l\ufe0f", letters},
		{"a character none has", "\u4e2d", nil},
	} {
		checkFallback(t, s, c.name, c.cluster, c.want)
	}
	if _, _, err := s.coveringFace(""); err == nil {
		t.Error("an empty cluster has a fallback")
	}
}

func TestAFallbackFaceIsOfThePresentationAskedFor(t *testing.T) {
	symbols, err := fonttest.Recoded(fixture(t, "Cantarell-Regular.ttf"), map[rune]rune{'\U0001f601': 'o', '\u263a': 'c', '\u2764': 'v'})
	if err != nil {
		t.Fatal(err)
	}
	emoji := fixture(t, filepath.Join("..", "..", "..", "..", "lib", "render", "testdata", "color", "twemoji_smiley-sbix.ttf"))
	for _, s := range []*store{fixtureStore(t, symbols, emoji), fixtureStore(t, emoji, symbols)} {
		for _, c := range []struct {
			name, cluster string
			want          []byte
		}{
			{"an emoji", "\U0001f601", emoji},
			{"an emoji with the text selector", "\U0001f601\ufe0e", symbols},
			{"a smile, text by default", "\u263a", symbols},
			{"a smile with the emoji selector", "\u263a\ufe0f", emoji},
			{"a heart for an emoji the emoji font lacks", "\u2764\ufe0f", symbols},
		} {
			checkFallback(t, s, c.name, c.cluster, c.want)
		}
	}
}

func TestAFallbackFaceCoversItsRune(t *testing.T) {
	scannedStore(t)
	for _, r := range []rune{'a', 'ж'} {
		face, ok, err := FallbackFace(string(r))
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
	if face, ok, err := FallbackFace(string(unassigned)); err != nil || ok {
		t.Fatalf("a rune no face has got %v (%v), want none", face, err)
	}
}

func TestTheFacesOfAFileShareOneMapping(t *testing.T) {
	path := writeFile(t, t.TempDir(), "shared.ttf", uifont.Sans)
	first, err := Face{Location: fontscan.Location{File: path}}.Data()
	if err != nil {
		t.Fatal(err)
	}
	if !isMapped(t, path) {
		t.Error("the file was read, not mapped")
	}
	var again []byte
	if n := testbuild.AllocsPerRun(10, func() { again, err = Face{Location: fontscan.Location{File: path, Index: 1}}.Data() }); n != 0 || err != nil {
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
