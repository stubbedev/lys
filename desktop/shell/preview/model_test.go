package preview

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/desktop/dochelper/dochelpertest"
	"github.com/stubbedev/lys/desktop/thumbnail"
)

// modelUSDA is a USDA layer of one red triangle, two units wide and one
// high, in the plane z = 0.
const modelUSDA = `#usda 1.0
def Mesh "Tri"
{
    point3f[] points = [(-1, 0, 0), (1, 0, 0), (0, 1, 0)]
    int[] faceVertexCounts = [3]
    int[] faceVertexIndices = [0, 1, 2]
    color3f[] primvars:displayColor = [(1, 0, 0)]
}
`

// modelGLTF is the triangle as a glTF document, its buffer a data URI.
func modelGLTF(t *testing.T) []byte {
	t.Helper()
	var bin []byte
	for _, v := range []float32{-1, 0, 0, 1, 0, 0, 0, 1, 0} {
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
	}
	doc, err := json.Marshal(map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"nodes":       []any{map[string]any{"mesh": 0}},
		"meshes":      []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0}}}}},
		"accessors":   []any{map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteLength": len(bin)}},
		"buffers":     []any{map[string]any{"byteLength": len(bin), "uri": "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(bin)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// usdzOf is a USDZ archive of the layer named name.
func usdzOf(t *testing.T, name string, layer []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
	if err == nil {
		_, err = w.Write(layer)
	}
	if err == nil {
		err = z.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// A 3D model in every format lys-docthumb draws shows as the picture
// it draws, the triangle wider than tall, framed in its own shape, its
// detail line giving no pixel size; whether the MIME database types
// the format or not.
func TestA3DModelShowsAsThePictureTheHelperDraws(t *testing.T) {
	h := newHarness(t)
	h.src.Thumbnails = thumbnail.New(thumbnail.Config{DocumentHelper: dochelpertest.Installed(t), MIME: h.src.MIME})
	dir := t.TempDir()
	for name, data := range map[string][]byte{
		"tri.obj":  []byte("v -1 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n"),
		"tri.stl":  []byte("solid t\nfacet normal 0 0 1\nouter loop\nvertex -1 0 0\nvertex 1 0 0\nvertex 0 1 0\nendloop\nendfacet\nendsolid t\n"),
		"tri.ply":  []byte("ply\nformat ascii 1.0\nelement vertex 3\nproperty float x\nproperty float y\nproperty float z\nelement face 1\nproperty list uchar int vertex_indices\nend_header\n-1 0 0\n1 0 0\n0 1 0\n3 0 1 2\n"),
		"tri.gltf": modelGLTF(t),
		"tri.usda": []byte(modelUSDA),
		"tri.usdz": usdzOf(t, "tri.usda", []byte(modelUSDA)),
	} {
		path := writeFile(t, filepath.Join(dir, name), data)
		v := h.view(nil)
		h.show(v, path)
		size := v.Shape().Size
		if v.Renderer() != Image || size.X <= size.Y || size.Y == 0 {
			t.Errorf("%s shows as %v of %v, want a picture wider than tall (%v)", name, v.Renderer(), size, v.shown.err)
		}
		if d := detail(name, v.shown); strings.Contains(d, "×") {
			t.Errorf("%s says %q, a pixel size among it", name, d)
		}
		v.Close()
	}
}

// A model that does not read, damaged or a crate layer cut short, shows
// why in place of a picture, and without a helper to draw it a model
// does not show.
func TestA3DModelThatDoesNotReadSaysSo(t *testing.T) {
	h := newHarness(t)
	h.src.Thumbnails = thumbnail.New(thumbnail.Config{DocumentHelper: dochelpertest.Installed(t), MIME: h.src.MIME})
	dir := t.TempDir()
	for name, data := range map[string][]byte{
		"broken.obj":  []byte("v 0 0 0\nf 1 2 3\n"),
		"crate.usdc":  []byte("PXR-USDC\x00\x08\x00"),
		"nothing.ply": []byte("ply\nformat ascii 1.0\nend_header\n"),
	} {
		v := h.view(nil)
		h.show(v, writeFile(t, filepath.Join(dir, name), data))
		if v.Renderer() != Failed || v.shown.failure != Undecodable {
			t.Errorf("%s shows as %v (%v), want it undecodable", name, v.Renderer(), v.shown.failure)
		}
		v.Close()
	}
	h.src.Thumbnails = nil
	bare := h.view(nil)
	h.show(bare, writeFile(t, filepath.Join(dir, "tri.obj"), []byte("v -1 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n")))
	if bare.Renderer() != Failed || bare.shown.failure != Undecodable {
		t.Errorf("with no helper a model shows as %v (%v), want it undecodable", bare.Renderer(), bare.shown.failure)
	}
}

// The model types the MIME database has show as pictures.
func TestModelTypesShowAsPictures(t *testing.T) {
	db := testDB(t)
	for _, mimeType := range []string{"model/obj", "model/stl", "model/gltf-binary", "model/gltf+json"} {
		if got := RendererFor(db, mimeType); got != Image {
			t.Errorf("RendererFor(%s) = %v, want image", mimeType, got)
		}
	}
}

// A model past what lys-docthumb draws says so as a model, not as a
// picture too large: here a USDZ archive whose layer says it is past
// the bytes a model may be read from.
func TestA3DModelPastTheHelpersLimitsSaysSo(t *testing.T) {
	h := newHarness(t)
	h.src.Thumbnails = thumbnail.New(thumbnail.Config{DocumentHelper: dochelpertest.Installed(t), MIME: h.src.MIME})
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, err := z.CreateRaw(&zip.FileHeader{Name: "huge.usda", Method: zip.Deflate, CompressedSize64: 4, UncompressedSize64: 3 << 30})
	if err == nil {
		_, err = w.Write([]byte{3, 0, 0, 0})
	}
	if err == nil {
		err = z.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	v := h.view(nil)
	h.show(v, writeFile(t, filepath.Join(t.TempDir(), "huge.usdz"), b.Bytes()))
	if v.Renderer() != Failed || v.shown.failure != ModelTooLarge {
		t.Fatalf("the model shows as %v (%v), want it a model too large", v.Renderer(), v.shown.failure)
	}
	if got := v.message.Text(); got != message(ModelTooLarge) || got == message(TooLarge) {
		t.Errorf("the model says %q, want the model's message, not the picture's", got)
	}
}

// A 3D model turns as the pointer drags over it: its drawing is asked of
// the helper again in the view the drag reaches, one drawing at a time,
// the last view the one drawn, the drawing shown staying meanwhile; a
// release ends the drag, and the arrow keys turn it too, as they do no
// picture that is no model.
func TestA3DModelTurnsAsItIsDragged(t *testing.T) {
	h := newHarness(t)
	h.src.Thumbnails = thumbnail.New(thumbnail.Config{DocumentHelper: dochelpertest.Installed(t), MIME: h.src.MIME})
	var obj strings.Builder
	for _, x := range []float64{-3, 3} {
		for _, y := range []float64{-0.5, 0.5} {
			for _, z := range []float64{-0.5, 0.5} {
				fmt.Fprintf(&obj, "v %g %g %g\n", x, y, z)
			}
		}
	}
	obj.WriteString("f 1 2 4 3\nf 5 6 8 7\nf 1 2 6 5\nf 3 4 8 7\nf 1 3 7 5\nf 2 4 8 6\n")
	v := h.view(nil)
	h.show(v, writeFile(t, filepath.Join(t.TempDir(), "bar.obj"), []byte(obj.String())))
	if v.Renderer() != Image || v.shown.model == nil {
		t.Fatalf("the model shows as %v", v.Renderer())
	}
	aspect := func() float64 {
		b := v.shown.picture.img.Bounds()
		return float64(b.Dx()) / float64(b.Dy())
	}
	first, before := v.shown.picture.img, aspect()
	h.mu.Lock()
	loads := h.loads
	hold := make(chan struct{})
	h.hold = hold
	h.mu.Unlock()
	slot := v.rotation.slot
	slot.SetPressed(true)
	slot.PressAt(widget.Point{X: 200, Y: 100})
	for _, x := range []int{170, 120, 80} {
		slot.DragMove(widget.Point{X: x, Y: 100})
	}
	started := func() int {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.loads - loads
	}
	h.until("a drawing asked", func() bool { return started() > 0 })
	h.drain()
	h.mu.Lock()
	inFlight := h.loads - loads
	h.hold = nil
	h.mu.Unlock()
	if inFlight != 1 || v.shown.picture.img != first || slot.CursorName() != "grabbing" {
		t.Errorf("%d drawings asked while one was held, the drawing shown changed %v, cursor %q; want one, the first showing", inFlight, v.shown.picture.img != first, slot.CursorName())
	}
	close(hold)
	h.until("the last view drawn", func() bool { return !v.rotation.drawing && v.shown.model.view == v.rotation.want })
	if got := v.shown.model.view; got.Yaw != 60 || got.Pitch != 0 {
		t.Errorf("the model is drawn at %+v, want the drag's last, yaw 60", got)
	}
	h.mu.Lock()
	total := h.loads - loads
	h.mu.Unlock()
	if total != 2 || aspect() >= before {
		t.Errorf("%d drawings made, the bar %.2f wide for its height after %.2f; want two, narrower turned", total, aspect(), before)
	}
	slot.SetPressed(false)
	slot.DragMove(widget.Point{X: 0, Y: 0})
	if v.rotation.want.Yaw != 60 {
		t.Errorf("a drag after the release turned the model to %+v", v.rotation.want)
	}
	if !v.Key(xkb.KeyLeft) {
		t.Fatal("an arrow key does not turn the model")
	}
	h.until("the arrow's view drawn", func() bool { return !v.rotation.drawing && v.shown.model.view.Yaw == 60+arrowDegrees })
	pic := h.view(nil)
	h.show(pic, writeFile(t, filepath.Join(t.TempDir(), "plain.png"), pngData(t, gradient(8, 8))))
	if pic.Key(xkb.KeyLeft) {
		t.Error("an arrow key turned a picture that is no model")
	}
}
