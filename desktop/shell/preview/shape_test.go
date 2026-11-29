package preview

import (
	"bytes"
	"image"
	"image/png"
	"path/filepath"
	"testing"
)

// A picture's shape is its size from its header before it loads; text,
// a folder and a file of no known type are shaped by their kind; a
// picture whose header says nothing is of unknown size; a file that is
// not there is an error.
func TestProbeShapeReadsAPicturesSizeFromItsHeader(t *testing.T) {
	db := testDB(t)
	dir := t.TempDir()
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewGray(image.Rect(0, 0, 300, 100))); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]Shape{
		"wide.png":   {Renderer: Image, Size: image.Pt(300, 100)},
		"broken.png": {Renderer: Image},
		"notes.txt":  {Renderer: Text},
		"blob.thing": {Renderer: Thumbnail},
	} {
		data := map[string][]byte{"wide.png": pic.Bytes(), "broken.png": []byte("not a picture"), "notes.txt": []byte("text\n"), "blob.thing": {0, 1, 2}}[name]
		got, err := ProbeShape(db, writeFile(t, filepath.Join(dir, name), data))
		if err != nil || got.Renderer != want.Renderer || got.Size != want.Size {
			t.Errorf("%s: shape %+v, %v; want %+v", name, got, err, want)
		}
	}
	if got, err := ProbeShape(db, dir); err != nil || got.Renderer != Folder {
		t.Errorf("a folder's shape %+v, %v", got, err)
	}
	if _, err := ProbeShape(db, filepath.Join(dir, "gone.png")); err == nil {
		t.Error("a missing file has a shape")
	}
	if got, err := ProbeShape(db, "sftp://host/photo.png"); err != nil || got.Renderer != Loading {
		t.Errorf("a file on a network location is shaped %+v, %v; want Loading, read by its load alone", got, err)
	}
}

// A shape fits a box as its view will: a picture at its own shape, text
// a page wide, an icon at no size of its own; a picture of unknown size,
// and anything still loading, cannot say yet.
func TestAShapeFitsABoxOnlyOnceItsSizeIsKnown(t *testing.T) {
	box := image.Pt(1000, 600)
	for _, tc := range []struct {
		s     Shape
		want  image.Point
		known bool
	}{
		{Shape{Renderer: Image, Size: image.Pt(4000, 1000)}, image.Pt(1000, 250), true},
		{Shape{Renderer: Video, Size: image.Pt(640, 480)}, image.Pt(640, 480), true},
		{Shape{Renderer: Text}, image.Pt(700, 600), true},
		{Shape{Renderer: Icon}, image.Point{}, true},
		{Shape{Renderer: Image}, image.Point{}, false},
		{Shape{Renderer: Loading}, image.Point{}, false},
	} {
		got, known := tc.s.Fitted(box, 700)
		if got != tc.want || known != tc.known {
			t.Errorf("%+v fits %v %v, want %v %v", tc.s, got, known, tc.want, tc.known)
		}
	}
}
