package dochelper

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/lib/mediatype"
)

// A model's format is known by its name's extension, in any case, and
// a name of no model format's is none.
func TestAModelsFormatIsKnownByItsName(t *testing.T) {
	for name, want := range map[string]ModelFormat{
		"a.obj": OBJ, "A.STL": STL, "scan.ply": PLY, "x.gltf": GLTF, "x.glb": GLTF,
		"l.usd": USD, "l.usda": USD, "l.usdc": USD, "pkg.usdz": USDZ, "scene.DAE": DAE, "shot.abc": ABC,
	} {
		if got, ok := ModelFormatOf(name); !ok || got != want {
			t.Errorf("ModelFormatOf(%s) = %v, %v, want %v", name, got, ok, want)
		}
	}
	for _, name := range []string{"a.mtl", "obj", "a.png", "a.obj.txt"} {
		if got, ok := ModelFormatOf(name); ok {
			t.Errorf("ModelFormatOf(%s) = %v, want none", name, got)
		}
	}
	if OBJ.String() != "OBJ" || ModelFormat(99).String() != "model format 99" {
		t.Errorf("the formats are named %q and %q", OBJ.String(), ModelFormat(99).String())
	}
}

// A file is a model the helper draws when its name is a model format's
// and its type is that format's, a subtype of it, or one the MIME
// database gives what it can say no more of (a zip archive for USDZ);
// a file of a model's name and another type, or of a model's type and
// another name, is not.
func TestAModelFileIsKnownByItsNameAndType(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "mime"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mime", "subclasses"), []byte("model/x.stl-binary model/stl\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	db := mime.Load([]string{dir})
	for _, c := range []struct {
		path, mimeType string
		want           bool
	}{
		{"cube.obj", "model/obj", true},
		{"cube.stl", "model/x.stl-binary", true},
		{"cube.glb", "model/gltf-binary", true},
		{"cube.gltf", "model/gltf+json", true},
		{"scan.ply", mediatype.Text, true},
		{"scan.ply", mime.Unknown, true},
		{"layer.usda", mediatype.Text, true},
		{"layer.usdc", mime.Unknown, true},
		{"pkg.usdz", mediatype.Zip, true},
		{"pkg.usdz", "model/vnd.usdz+zip", true},
		{"scene.dae", mediatype.XML, true},
		{"scene.dae", "model/vnd.collada+xml", true},
		{"scene.dae", mediatype.PNG, false},
		{"shot.abc", mime.Unknown, true},
		{"tune.abc", "text/vnd.abc", false},
		{"cube.obj", "application/x-object", false},
		{"layer.usda", mediatype.Zip, false},
		{"cube.png", "model/obj", false},
		{"cube", "model/obj", false},
	} {
		if got := ModelFile(db, c.path, c.mimeType); got != c.want {
			t.Errorf("ModelFile(%s, %s) = %v, want %v", c.path, c.mimeType, got, c.want)
		}
	}
	for mimeType, want := range map[string]bool{"model/obj": true, "model/x.stl-binary": true, "model/vnd.usdz+zip": true, "model/mtl": false, mediatype.Text: false} {
		if got := IsModel(db, mimeType); got != want {
			t.Errorf("IsModel(%s) = %v, want %v", mimeType, got, want)
		}
	}
}
