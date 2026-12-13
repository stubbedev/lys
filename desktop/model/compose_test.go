package model

import (
	"errors"
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/dochelper"
)

// usdaTriangle is a USDA mesh prim of one triangle at x, its display
// colour col, with what extra adds inside it.
func usdaTriangle(name string, x float64, col [3]float64, extra string) string {
	return fmt.Sprintf(`def Mesh %q
{
    point3f[] points = [(%g, 0, 0), (%g, 0, 0), (%g, 1, 0)]
    int[] faceVertexCounts = [3]
    int[] faceVertexIndices = [0, 1, 2]
    color3f[] primvars:displayColor = [(%g, %g, %g)]
%s}
`, name, x, x+1, x, col[0], col[1], col[2], extra)
}

// triangleColours are the colours m's triangles are drawn in, by the
// x of their first vertex.
func triangleColours(m *Mesh) map[float32]rgb {
	out := make(map[float32]rgb)
	for i, t := range m.tris {
		out[m.pos[t.v[0]][0]] = colorsOf(m)[i]
	}
	return out
}

// A layer's sublayers add their prims, weaker than its own opinions: a
// mesh a sublayer defines is drawn in the colour the root layer's over
// gives it, and a prim only the sublayer defines is drawn as it says.
func TestASublayersPrimsComposeUnderTheRootsOpinions(t *testing.T) {
	root := "#usda 1.0\n(\n    subLayers = [@./sub.usda@]\n)\nover \"A\"\n{\n    color3f[] primvars:displayColor = [(0, 0, 1)]\n}\n"
	sub := "#usda 1.0\n" + usdaTriangle("A", 0, [3]float64{1, 0, 0}, "") + usdaTriangle("B", 5, [3]float64{0, 1, 0}, "")
	m := read(t, dochelper.USD, []byte(root), files(map[string][]byte{"sub.usda": []byte(sub)}))
	got := triangleColours(m)
	if !near(got[0], rgb{0, 0, 1}) || !near(got[5], rgb{0, 1, 0}) || len(got) != 2 {
		t.Errorf("the colours are %v, want A blue and B green", got)
	}
}

// A reference adds the prim it names in another layer under the
// referencing prim's path and transform: the prims it holds are drawn
// moved, its material bindings follow it to its new path, the
// referencing prim's own opinions are stronger, a reference with no
// prim path takes the layer's default prim, a payload composes alike,
// and a reference within the layer names a prim of it.
func TestAReferenceComposesThePrimItNames(t *testing.T) {
	asset := `#usda 1.0
(
    defaultPrim = "Asset"
)
def Xform "Asset"
{
` + usdaTriangle("Tri", 0, [3]float64{1, 1, 1}, "        rel material:binding = </Asset/Looks/Red>\n") + `
    def Scope "Looks"
    {
        def Material "Red"
        {
            token outputs:surface.connect = <Surface.outputs:surface>
            def Shader "Surface"
            {
                uniform token info:id = "UsdPreviewSurface"
                color3f inputs:diffuseColor = (1, 0, 0)
            }
        }
    }
}
`
	root := `#usda 1.0
def Xform "Named" (
    prepend references = @./asset.usda@</Asset>
)
{
    double3 xformOp:translate = (10, 0, 0)
    uniform token[] xformOpOrder = ["xformOp:translate"]
}
def Xform "Default" (
    references = @./asset.usda@ (offset = 2)
)
{
    double3 xformOp:translate = (20, 0, 0)
    uniform token[] xformOpOrder = ["xformOp:translate"]
}
def Xform "Loaded" (
    payload = @./asset.usda@</Asset>
)
{
    double3 xformOp:translate = (30, 0, 0)
    uniform token[] xformOpOrder = ["xformOp:translate"]
}
class "Proto"
{
` + usdaTriangle("Tri", 40, [3]float64{0, 1, 0}, "") + `}
def Xform "Inner" (
    references = </Proto>
)
{
}
def "Overridden" (
    references = @./asset.usda@</Asset>
)
{
    over "Tri"
    {
        rel material:binding = None
        color3f[] primvars:displayColor = [(0, 0, 1)]
    }
}
`
	m := read(t, dochelper.USD, []byte(root), files(map[string][]byte{"asset.usda": []byte(asset)}))
	got := triangleColours(m)
	for _, x := range []float32{10, 20, 30} {
		if !near(got[x], rgb{1, 0, 0}) {
			t.Errorf("the referenced triangle at %v is %v, want the bound red material", x, got[x])
		}
	}
	if !near(got[40], rgb{0, 1, 0}) || len(got) != 5 {
		t.Errorf("the colours are %v, want the class's triangle once, through the reference to it", got)
	}
	if !near(got[0], rgb{0, 0, 1}) {
		t.Errorf("the overridden triangle is %v, want its own opinion's blue", got[0])
	}
	if len(m.LeftOut()) != 0 {
		t.Errorf("left out %v", m.LeftOut())
	}
}

// A variant set adds what its selected variant holds, the strongest
// selection winning, and nothing for a set nothing selects.
func TestASelectedVariantComposes(t *testing.T) {
	root := `#usda 1.0
def Xform "A" (
    variants = {
        string shape = "big"
        string colour = "blue"
    }
    prepend variantSets = ["shape", "colour"]
)
{
    variantSet "shape" = {
        "big" {
` + usdaTriangle("Big", 0, [3]float64{1, 1, 1}, "") + `
        }
        "small" (
            doc = "not selected"
        ) {
` + usdaTriangle("Small", 5, [3]float64{1, 1, 1}, "") + `
        }
    }
    variantSet "colour" = {
        "blue" {
            over "Big"
            {
                color3f[] primvars:displayColor = [(0, 0, 1)]
            }
        }
    }
    variantSet "unselected" = {
        "x" {
` + usdaTriangle("Never", 9, [3]float64{1, 1, 1}, "") + `
        }
    }
}
`
	m := read(t, dochelper.USD, []byte(root), NoFiles)
	got := triangleColours(m)
	if len(got) != 1 || !near(got[0], rgb{0, 0, 1}) {
		t.Errorf("the colours are %v, want the big variant's triangle, blue", got)
	}
}

// Composition ends: layers that reference or sublayer each other, a
// prim that references itself, and a chain of references past the arcs
// followed, each read with what it cannot follow left out; a layer that
// is not there is left out while the rest draws.
func TestCompositionCyclesAndDepthAreBounded(t *testing.T) {
	a := "#usda 1.0\n(\n    subLayers = [@b.usda@]\n)\n" + usdaTriangle("A", 0, [3]float64{1, 1, 1}, "") +
		"def \"Loop\" (\n    references = @b.usda@</Back>\n)\n{\n}\ndef \"Self\" (\n    references = </Self>\n)\n{\n}\n" +
		"def \"Missing\" (\n    references = @gone.usda@</X>\n)\n{\n}\n"
	b := "#usda 1.0\n(\n    subLayers = [@a.usda@]\n)\ndef \"Back\" (\n    references = @a.usda@</Loop>\n)\n{\n}\n"
	m := read(t, dochelper.USD, []byte(a), files(map[string][]byte{"a.usda": []byte(a), "b.usda": []byte(b)}))
	if m.Triangles() != 1 || len(m.LeftOut()) == 0 {
		t.Errorf("%d triangles, left out %v; want the one triangle and the cycles and missing layer left out", m.Triangles(), m.LeftOut())
	}
	chain := map[string][]byte{}
	for i := range maxUSDArcDepth + 4 {
		chain[fmt.Sprintf("l%d.usda", i)] = fmt.Appendf(nil, "#usda 1.0\ndef \"P\" (\n    references = @l%d.usda@</P>\n)\n{\n}\n", i+1)
	}
	chain[fmt.Sprintf("l%d.usda", maxUSDArcDepth+4)] = []byte("#usda 1.0\n" + usdaTriangle("P", 0, [3]float64{1, 1, 1}, ""))
	_, err := Read(dochelper.USD, chain["l0.usda"], files(chain))
	if !errors.Is(err, ErrEmpty) {
		t.Errorf("a chain past %d arcs: %v, want nothing to draw past its depth", maxUSDArcDepth, err)
	}
}

// A reference inside a USDZ package reads the layer it names from the
// package.
func TestAUSDZReferenceReadsFromThePackage(t *testing.T) {
	root := "#usda 1.0\ndef \"R\" (\n    references = @parts/part.usda@</Tri>\n)\n{\n}\n"
	part := "#usda 1.0\n" + usdaTriangle("Tri", 0, [3]float64{1, 0, 0}, "")
	z := zipOf(t, []string{"root.usda", "parts/part.usda"}, [][]byte{[]byte(root), []byte(part)})
	if m := read(t, dochelper.USDZ, z, NoFiles); m.Triangles() != 1 || len(m.LeftOut()) != 0 {
		t.Errorf("%d triangles, left out %v", m.Triangles(), m.LeftOut())
	}
}

// A model on disk reads the layers it references from beside it, never
// from outside its directory.
func TestAReferenceOnDiskStaysInItsDirectory(t *testing.T) {
	dir := t.TempDir()
	model := filepath.Join(dir, "model")
	if err := os.Mkdir(model, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"model/root.usda":   "#usda 1.0\ndef \"In\" (\n    references = @./sub/in.usda@</Tri>\n)\n{\n}\ndef \"Out\" (\n    references = @../out.usda@</Tri>\n)\n{\n}\n",
		"model/sub/in.usda": "#usda 1.0\n" + usdaTriangle("Tri", 0, [3]float64{1, 0, 0}, ""),
		"out.usda":          "#usda 1.0\n" + usdaTriangle("Tri", 5, [3]float64{1, 0, 0}, ""),
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	m, err := ReadFile(filepath.Join(model, "root.usda"), dochelper.USD)
	if err != nil {
		t.Fatal(err)
	}
	if m.Triangles() != 1 || m.pos[0][0] != 0 || len(m.LeftOut()) != 1 {
		t.Errorf("%d triangles from x %v, left out %v; want the one beside it and the one outside left out", m.Triangles(), m.pos[0][0], m.LeftOut())
	}
}

// The gprims draw tessellated at the sizes their attributes give, along
// the axis they name: a cube of its size, a sphere of its radius, a
// cylinder, cone and capsule about their axis, each in its display
// colour; one of no size is damaged.
func TestGprimsTessellate(t *testing.T) {
	extent := func(m *Mesh) (vec3, vec3) {
		lo, hi := vec3{math.Inf(1), math.Inf(1), math.Inf(1)}, vec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for _, p := range m.pos {
			for k := range 3 {
				lo[k], hi[k] = math.Min(lo[k], float64(p[k])), math.Max(hi[k], float64(p[k]))
			}
		}
		return lo, hi
	}
	for name, c := range map[string]struct {
		src    string
		lo, hi vec3
	}{
		"cube":     {"def Cube \"C\" { double size = 4 }", vec3{-2, -2, -2}, vec3{2, 2, 2}},
		"sphere":   {"def Sphere \"S\" { double radius = 2 }", vec3{-2, -2, -2}, vec3{2, 2, 2}},
		"cylinder": {"def Cylinder \"C\" { double height = 6 uniform token axis = \"X\" }", vec3{-3, -1, -1}, vec3{3, 1, 1}},
		"cone":     {"def Cone \"C\" { uniform token axis = \"Y\" }", vec3{-1, -1, -1}, vec3{1, 1, 1}},
		"capsule":  {"def Capsule \"C\" { color3f[] primvars:displayColor = [(1, 0, 0)] }", vec3{-0.5, -0.5, -1}, vec3{0.5, 0.5, 1}},
	} {
		m := read(t, dochelper.USD, []byte("#usda 1.0\n"+c.src+"\n"), NoFiles)
		lo, hi := extent(m)
		for k := range 3 {
			if math.Abs(lo[k]-c.lo[k]) > 1e-5 || math.Abs(hi[k]-c.hi[k]) > 1e-5 {
				t.Errorf("%s spans %v to %v, want %v to %v", name, lo, hi, c.lo, c.hi)
				break
			}
		}
		if name == "capsule" && !near(colorsOf(m)[0], rgb{1, 0, 0}) {
			t.Errorf("the capsule is %v, want its display colour", colorsOf(m)[0])
		}
		if name == "sphere" && m.normal[len(m.normal)/2] == ([3]float32{}) {
			t.Error("the sphere is not lit smooth")
		}
	}
	if _, err := Read(dochelper.USD, []byte("#usda 1.0\ndef Sphere \"S\" { double radius = -1 }\n"), NoFiles); !errors.Is(err, ErrDamaged) {
		t.Errorf("a sphere of negative radius: %v, want damaged", err)
	}
}

// An inherits arc adds the class it names, weaker than the inheriting
// prim's own opinions and stronger than its references; a specializes
// arc adds its base weaker than everything else, references among
// them; a class a referenced asset inherits takes the stage's own
// opinions of it first; and a prim inheriting itself or a class not
// there ends, the latter left out.
func TestInheritsAndSpecializesCompose(t *testing.T) {
	asset := "#usda 1.0\n(\n    defaultPrim = \"Asset\"\n)\nclass \"_class_Asset\"\n{\n    color3f[] primvars:displayColor = [(1, 0, 0)]\n}\n" +
		"def Mesh \"Asset\" (\n    inherits = </_class_Asset>\n)\n{\n" + strings.TrimPrefix(strings.TrimSuffix(usdaTriangle("x", 30, [3]float64{0, 0, 0}, ""), "}\n"), "def Mesh \"x\"\n{\n") +
		"}\n"
	asset = strings.Replace(asset, "    color3f[] primvars:displayColor = [(0, 0, 0)]\n", "", 1)
	root := `#usda 1.0
class "_class_Tri"
{
    color3f[] primvars:displayColor = [(1, 0, 0)]
}
class "_class_Asset"
{
    color3f[] primvars:displayColor = [(0, 0, 1)]
}
class "Base"
{
    color3f[] primvars:displayColor = [(0, 1, 0)]
}
` + strings.Replace(strings.Replace(usdaTriangle("Inherits", 0, [3]float64{1, 1, 1}, ""), "    color3f[] primvars:displayColor = [(1, 1, 1)]\n", "", 1), `"Inherits"`, "\"Inherits\" (\n    inherits = </_class_Tri>\n)", 1) +
		strings.Replace(strings.Replace(usdaTriangle("Own", 10, [3]float64{1, 1, 1}, ""), "    color3f[] primvars:displayColor = [(1, 1, 1)]\n", "", 1), `"Own"`, "\"Own\" (\n    specializes = </Base>\n)", 1) +
		strings.Replace(usdaTriangle("Strong", 20, [3]float64{1, 1, 0}, ""), `"Strong"`, "\"Strong\" (\n    inherits = </_class_Tri>\n)", 1) +
		"def \"Referenced\" (\n    references = @asset.usda@\n    specializes = </Base>\n)\n{\n}\n" +
		"def \"Self\" (\n    inherits = </Self>\n)\n{\n}\ndef \"Missing\" (\n    inherits = </Gone>\n)\n{\n}\n"
	m := read(t, dochelper.USD, []byte(root), files(map[string][]byte{"asset.usda": []byte(asset)}))
	got := triangleColours(m)
	for x, want := range map[float32]rgb{0: {1, 0, 0}, 10: {0, 1, 0}, 20: {1, 1, 0}, 30: {0, 0, 1}} {
		if !near(got[x], want) {
			t.Errorf("the triangle at %v is %v, want %v", x, got[x], want)
		}
	}
	if len(got) != 4 || len(m.LeftOut()) != 1 {
		t.Errorf("the colours are %v, left out %v; want four triangles and the missing class", got, m.LeftOut())
	}
}

// A reference into a package beside the model reads the layer its path
// in the package names, or the package's root layer for none, and the
// textures that layer names from the package.
func TestAReferenceIntoAPackageReadsFromIt(t *testing.T) {
	tex := pngOf(t, checker(4, color.NRGBA{255, 255, 0, 255}, color.NRGBA{0, 0, 0, 255}))
	inner := "#usda 1.0\n(\n    defaultPrim = \"Tri\"\n)\n" + usdaTriangle("Tri", 0, [3]float64{1, 1, 1}, "")
	textured := string(usdaCube([3]float64{1, 1, 1}, "tex/check.png"))
	pkg := zipOf(t, []string{"main.usda", "parts/cube.usda", "parts/tex/check.png"}, [][]byte{[]byte(inner), []byte(textured), tex})
	root := "#usda 1.0\ndef \"ByPath\" (\n    references = @./pkg.usdz[parts/cube.usda]@</Root>\n)\n{\n}\ndef \"ByRoot\" (\n    references = @pkg.usdz@\n)\n{\n}\n" +
		"def \"Nested\" (\n    references = @pkg.usdz[a.usdz[b.usda]]@</X>\n)\n{\n}\n"
	m := read(t, dochelper.USD, []byte(root), files(map[string][]byte{"pkg.usdz": pkg}))
	if m.Triangles() != 13 || len(m.textures) != 1 || len(m.LeftOut()) != 1 {
		t.Errorf("%d triangles, %d textures, left out %v; want the cube's twelve and its texture, the root layer's one, and the nested path left out", m.Triangles(), len(m.textures), m.LeftOut())
	}
}
