package sysfont

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/uifont"
)

func isMapped(t *testing.T, path string) bool {
	t.Helper()
	maps, err := os.ReadFile("/proc/self/maps")
	if err != nil {
		t.Fatal(err)
	}
	return strings.Contains(string(maps), path)
}

func loadFace(t *testing.T, path string) *render.Typeface {
	t.Helper()
	if err := LoadFaceFile(path); err != nil {
		t.Fatal(err)
	}
	tf, ok := PeekFaceFile(path)
	if !ok {
		t.Fatalf("%s loaded and is not there to peek at", path)
	}
	return tf
}

func TestAFontFileStaysMappedAsItsFaceReadsIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "geist.ttf")
	if err := os.WriteFile(path, uifont.Sans, 0o600); err != nil {
		t.Fatal(err)
	}
	if tf := loadFace(t, path); tf == nil {
		t.Fatal("no typeface")
	}
	if !isMapped(t, path) {
		t.Error("the font file is not mapped: its tables were copied")
	}
}

func TestAFileThatIsNoFontIsAnErrorAndStaysUnmapped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not-a-font.ttf")
	if err := os.WriteFile(path, []byte("definitely not a font file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := LoadFaceFile(path); err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("error = %v, want one naming %s", err, path)
	}
	if isMapped(t, path) {
		t.Error("a file that failed to parse stayed mapped")
	}
}

func TestAMissingFontFileIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.ttf")
	if err := LoadFaceFile(path); err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("error = %v, want one naming %s", err, path)
	}
}

func TestAFontFileMapsOncePerPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "once.ttf")
	if err := os.WriteFile(path, uifont.Sans, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := PeekFaceFile(path); ok {
		t.Fatal("nothing has loaded it")
	}
	first := loadFace(t, path)
	for range 8 {
		if loadFace(t, path) != first {
			t.Fatal("a second load made a second typeface")
		}
	}
	maps, err := os.ReadFile("/proc/self/maps")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(maps), path); n != 1 {
		t.Errorf("mapped %d times, want once", n)
	}
}

func TestAFontFileThatFailedIsTriedAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "late.ttf")
	if err := LoadFaceFile(path); err == nil {
		t.Fatal("a missing file loaded")
	}
	if err := os.WriteFile(path, uifont.Sans, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := LoadFaceFile(path); err != nil {
		t.Errorf("the file that arrived later: %v", err)
	}
}
