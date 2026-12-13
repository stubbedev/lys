package model

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"

	"github.com/stubbedev/lys/desktop/dochelper"
)

// goldenSide is the long side of the pictures goldens pin.
const goldenSide = 96

func render(t *testing.T, m *Mesh, side int) *image.NRGBA {
	t.Helper()
	img, err := Render(m, side, dochelper.ModelView{})
	if err != nil {
		t.Fatalf("drawing the model: %v", err)
	}
	return img
}

// opaqueBounds is the box of img's pixels that are drawn at all.
func opaqueBounds(img *image.NRGBA) image.Rectangle {
	var r image.Rectangle
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			if img.NRGBAAt(x, y).A != 0 {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}

// sphere is a UV sphere of radius 1 in PLY, its vertices' normals its
// own and their colours a red to blue sweep from top to bottom.
func sphere(rings, segments int) []byte {
	var b strings.Builder
	nv := (rings + 1) * segments
	fmt.Fprintf(&b, "ply\nformat ascii 1.0\nelement vertex %d\nproperty float x\nproperty float y\nproperty float z\nproperty float nx\nproperty float ny\nproperty float nz\n", nv)
	fmt.Fprintf(&b, "property uchar red\nproperty uchar green\nproperty uchar blue\nelement face %d\nproperty list uchar int vertex_indices\nend_header\n", rings*segments)
	for r := 0; r <= rings; r++ {
		theta := math.Pi * float64(r) / float64(rings)
		for s := range segments {
			phi := 2 * math.Pi * float64(s) / float64(segments)
			x, y, z := math.Sin(theta)*math.Cos(phi), math.Cos(theta), math.Sin(theta)*math.Sin(phi)
			red := uint8(255 * float64(rings-r) / float64(rings))
			fmt.Fprintf(&b, "%.6f %.6f %.6f %.6f %.6f %.6f %d 64 %d\n", x, y, z, x, y, z, red, 255-red)
		}
	}
	for r := range rings {
		for s := range segments {
			a, c := r*segments+s, r*segments+(s+1)%segments
			fmt.Fprintf(&b, "4 %d %d %d %d\n", a, c, c+segments, a+segments)
		}
	}
	return []byte(b.String())
}

// The pictures each renderer's model draws as are pinned: an OBJ cube
// lit flat in its MTL colours, a PLY sphere lit smooth in its vertices'
// colours, a GLB square in its checkered texture, and the USD gprims
// tessellated in a row, each in its display colour.
func TestModelsDrawAsTheirGoldens(t *testing.T) {
	tex := pngOf(t, checker(8, color.NRGBA{230, 40, 40, 255}, color.NRGBA{240, 240, 240, 255}))
	for name, m := range map[string]*Mesh{
		"obj-cube":     read(t, dochelper.OBJ, objCube(), files(map[string][]byte{"cube.mtl": []byte(cubeMTL)})),
		"ply-sphere":   read(t, dochelper.PLY, sphere(12, 16), NoFiles),
		"glb-textured": read(t, dochelper.GLTF, newGLTFQuad(tex).glb(t), NoFiles),
		"usd-gprims":   read(t, dochelper.USD, []byte(usdGprimScene), NoFiles),
	} {
		golden.Check(t, "testdata/golden", name, render(t, m, goldenSide), golden.Tolerance{})
	}
}

// A model is framed whole: its longer side is the picture's, less the
// margin, both sides within the picture, the ground around it clear.
func TestAModelIsFramedWhole(t *testing.T) {
	m := read(t, dochelper.OBJ, objCube(), NoFiles)
	img := render(t, m, 200)
	if long := max(img.Rect.Dx(), img.Rect.Dy()); long != 200 {
		t.Fatalf("the picture is %v, want a long side of 200", img.Rect.Size())
	}
	drawn := opaqueBounds(img)
	margin := int(frameMargin * 200)
	if long := max(drawn.Dx(), drawn.Dy()); long < 200-2*margin-2 || !drawn.In(img.Rect.Inset(margin-2)) {
		t.Errorf("the cube covers %v of %v, want its long side %d within the margin", drawn, img.Rect, 200-2*margin)
	}
	if img.NRGBAAt(0, 0).A != 0 {
		t.Errorf("the corner is %v, want the ground clear", img.NRGBAAt(0, 0))
	}
}

// A model held Z up stands up: a box tall along Z in an STL file draws
// taller than wide, and so does one tall along Y in an OBJ file; the
// STL one laid on Y draws wider than tall.
func TestAModelStandsOnItsUpAxis(t *testing.T) {
	box := func(sx, sy, sz float64) [][3]vec3 {
		var out [][3]vec3
		for _, tri := range cubeTriangles() {
			for i := range tri {
				tri[i] = vec3{tri[i][0] * sx, tri[i][1] * sy, tri[i][2] * sz}
			}
			out = append(out, tri)
		}
		return out
	}
	none := func(int) uint16 { return 0 }
	tall := render(t, read(t, dochelper.STL, stlBinary("", box(0.3, 0.3, 2), none), NoFiles), 100)
	flat := render(t, read(t, dochelper.STL, stlBinary("", box(0.3, 2, 0.3), none), NoFiles), 100)
	if tall.Rect.Dy() <= tall.Rect.Dx() || flat.Rect.Dy() >= flat.Rect.Dx() {
		t.Errorf("the STL box tall on Z draws %v, laid on Y %v", tall.Rect.Size(), flat.Rect.Size())
	}
	var obj strings.Builder
	for _, tri := range box(0.3, 2, 0.3) {
		for _, p := range tri {
			fmt.Fprintf(&obj, "v %g %g %g\n", p[0], p[1], p[2])
		}
		obj.WriteString("f -3 -2 -1\n")
	}
	if img := render(t, read(t, dochelper.OBJ, []byte(obj.String()), NoFiles), 100); img.Rect.Dy() <= img.Rect.Dx() {
		t.Errorf("the OBJ box tall on Y draws %v", img.Rect.Size())
	}
}

// What is nearer hides what is behind: a red square in front of a
// larger blue one shows red at the centre, blue around it, whichever is
// drawn first; and a triangle seen from behind is drawn lit all the
// same.
func TestTheNearerHidesTheFartherAndBacksAreDrawn(t *testing.T) {
	square := func(z, s float64, mtl string) string {
		return fmt.Sprintf("usemtl %s\nv %g %g %g\nv %g %g %g\nv %g %g %g\nv %g %g %g\nf -4 -3 -2 -1\n", mtl, -s, -s, z, s, -s, z, s, s, z, -s, s, z)
	}
	lib := files(map[string][]byte{"m.mtl": []byte("newmtl R\nKd 1 0 0\nnewmtl B\nKd 0 0 1\n")})
	for name, src := range map[string]string{
		"near first": "mtllib m.mtl\n" + square(0.1, 0.5, "R") + square(-0.1, 1, "B"),
		"far first":  "mtllib m.mtl\n" + square(-0.1, 1, "B") + square(0.1, 0.5, "R"),
	} {
		img := render(t, read(t, dochelper.OBJ, []byte(src), lib), 100)
		b := opaqueBounds(img)
		mid := img.NRGBAAt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2)
		edge := img.NRGBAAt(b.Min.X+3, (b.Min.Y+b.Max.Y)/2)
		if mid.R < 100 || mid.B > 20 || edge.B < 100 || edge.R > 20 {
			t.Errorf("%s: the centre is %v and the edge %v, want red and blue", name, mid, edge)
		}
	}
	back := render(t, read(t, dochelper.OBJ, []byte("v 0 0 0\nv 0 1 0\nv 1 0 0\nf 1 2 3\n"), NoFiles), 50)
	b := opaqueBounds(back)
	if c := back.NRGBAAt(b.Min.X+b.Dx()/3, b.Min.Y+b.Dy()*2/3); c.A != 255 || c.R < 60 {
		t.Errorf("a triangle seen from behind draws %v, want it lit", c)
	}
}

// A flat face lit flat is one colour across, so the three faces of a
// cube in sight are three colours but for the pixels their edges
// cross, and a sphere lit smooth shades across its face.
func TestFlatFacesAreEvenAndSmoothOnesShade(t *testing.T) {
	m := read(t, dochelper.STL, stlBinary("", cubeTriangles(), func(int) uint16 { return 0 }), NoFiles)
	img := render(t, m, 120)
	seen := map[color.NRGBA]int{}
	whole := 0
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			if c := img.NRGBAAt(x, y); c.A == 255 {
				seen[c]++
				whole++
			}
		}
	}
	counts := slices.Sorted(maps.Values(seen))
	if faces := counts[len(counts)-1] + counts[len(counts)-2] + counts[len(counts)-3]; faces < whole*95/100 {
		t.Errorf("the flat cube's three commonest colours are %d of its %d whole pixels", faces, whole)
	}
	s := render(t, read(t, dochelper.PLY, sphere(12, 16), NoFiles), 120)
	b := opaqueBounds(s)
	cy := (b.Min.Y + b.Max.Y) / 2
	left, right := s.NRGBAAt(b.Min.X+b.Dx()/5, cy), s.NRGBAAt(b.Max.X-b.Dx()/5, cy)
	if left == right {
		t.Errorf("the smooth sphere is %v on both sides", left)
	}
}

// A model of no extent, a point, has nothing to draw, and a picture of
// no pixels is refused.
func TestAModelOfNoExtentDoesNotDraw(t *testing.T) {
	m := read(t, dochelper.OBJ, []byte("v 1 1 1\nf 1 1 1\n"), NoFiles)
	if _, err := Render(m, 64, dochelper.ModelView{}); !errors.Is(err, ErrEmpty) {
		t.Errorf("a point draws with %v, want nothing to draw", err)
	}
	if _, err := Render(read(t, dochelper.OBJ, objCube(), NoFiles), 0, dochelper.ModelView{}); err == nil {
		t.Error("a picture of no pixels draws")
	}
}

// A model past what it may hold is too large: more vertices,
// triangles or bytes than allowed, or textures of more pixels, which
// are left out, its material drawn in its colour.
func TestAModelPastItsLimitsIsTooLarge(t *testing.T) {
	stl := stlBinary("", cubeTriangles(), func(int) uint16 { return 0 })
	lim := defaultLimits
	for name, l := range map[string]limits{
		"vertices":  {input: lim.input, vertices: 35, triangles: lim.triangles, texels: lim.texels},
		"triangles": {input: lim.input, vertices: lim.vertices, triangles: 11, texels: lim.texels},
		"bytes":     {input: int64(len(stl) - 1), vertices: lim.vertices, triangles: lim.triangles, texels: lim.texels},
	} {
		if _, err := readWithin(dochelper.STL, stl, NoFiles, l); !errors.Is(err, ErrTooLarge) {
			t.Errorf("%s: %v, want too large", name, err)
		}
	}
	if _, err := readWithin(dochelper.STL, stl, NoFiles, limits{input: int64(len(stl)), vertices: 36, triangles: 12}); err != nil {
		t.Errorf("a cube of exactly the limits: %v", err)
	}
	q := newGLTFQuad(pngOf(t, checker(4, color.NRGBA{A: 255}, color.NRGBA{R: 255, A: 255})))
	m, err := readWithin(dochelper.GLTF, q.glb(t), NoFiles, limits{input: lim.input, vertices: lim.vertices, triangles: lim.triangles, texels: 15})
	if err != nil || len(m.textures) != 0 || len(m.LeftOut()) != 1 || !errors.Is(m.LeftOut()[0], ErrTooLarge) {
		t.Errorf("a texture past the pixels allowed: %v, %d textures, left out %v", err, len(m.textures), m.LeftOut())
	}
}

// usdGprimScene is each USD gprim in a row along X, in its own colour.
const usdGprimScene = `#usda 1.0
def Cube "Cube" {
    color3f[] primvars:displayColor = [(0.8, 0.2, 0.2)]
    double3 xformOp:translate = (-6, 0, 0)
    uniform token[] xformOpOrder = ["xformOp:translate"]
}
def Sphere "Sphere" {
    color3f[] primvars:displayColor = [(0.2, 0.8, 0.2)]
    double3 xformOp:translate = (-3, 0, 0)
    uniform token[] xformOpOrder = ["xformOp:translate"]
}
def Cylinder "Cylinder" {
    uniform token axis = "Y"
    color3f[] primvars:displayColor = [(0.2, 0.2, 0.8)]
}
def Cone "Cone" {
    uniform token axis = "Y"
    color3f[] primvars:displayColor = [(0.8, 0.8, 0.2)]
    double3 xformOp:translate = (3, 0, 0)
    uniform token[] xformOpOrder = ["xformOp:translate"]
}
def Capsule "Capsule" {
    uniform token axis = "Y"
    double radius = 0.8
    color3f[] primvars:displayColor = [(0.8, 0.2, 0.8)]
    double3 xformOp:translate = (6, 0, 0)
    uniform token[] xformOpOrder = ["xformOp:translate"]
}
`

// A view turns the camera about the model: a box long along X, seen
// from the front at first, shows as wide, turned a quarter about its up
// axis as narrow, and looked at from straight above as wide and deep;
// a pitch past the poles stops short of them.
func TestAViewTurnsTheCamera(t *testing.T) {
	var obj strings.Builder
	for _, tri := range cubeTriangles() {
		for _, p := range tri {
			fmt.Fprintf(&obj, "v %g %g %g\n", p[0]*3, p[1]*0.5, p[2]*0.5)
		}
		obj.WriteString("f -3 -2 -1\n")
	}
	m := read(t, dochelper.OBJ, []byte(obj.String()), NoFiles)
	aspect := func(v dochelper.ModelView) float64 {
		img, err := Render(m, 100, v)
		if err != nil {
			t.Fatal(err)
		}
		return float64(img.Rect.Dx()) / float64(img.Rect.Dy())
	}
	front, turned := aspect(dochelper.ModelView{Yaw: -viewAzimuth}), aspect(dochelper.ModelView{Yaw: 90 - viewAzimuth})
	if front <= 2 || turned >= 1 {
		t.Errorf("the box seen from the front is %.2f wide for its height, turned a quarter %.2f", front, turned)
	}
	if over, past := aspect(dochelper.ModelView{Pitch: 90}), aspect(dochelper.ModelView{Pitch: 1000}); over != past || over <= 1 {
		t.Errorf("seen from above the box is %.2f, from past the pole %.2f", over, past)
	}
}
