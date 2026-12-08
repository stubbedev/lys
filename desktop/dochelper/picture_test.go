package dochelper

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
)

// A picture request reads back as written; one without its paths, or of
// pixels or memory out of range, is refused; a thumbnail request is no
// picture request.
func TestAPictureRequestReadsBackOrIsRefused(t *testing.T) {
	want := PictureRequest{Input: "-in.psd", Output: "/tmp/out", MaxPixels: 1 << 20, Memory: PictureMemory}
	got, ok, err := ParsePicture(want.Args())
	if !ok || err != nil || got != want {
		t.Fatalf("ParsePicture(%q) = %+v, %v, %v", want.Args(), got, ok, err)
	}
	for name, r := range map[string]PictureRequest{
		"no input":  {Output: "out", MaxPixels: 1, Memory: 1},
		"no pixels": {Input: "in", Output: "out", Memory: 1},
		"too many":  {Input: "in", Output: "out", MaxPixels: MaxPictureBytes/4 + 1, Memory: 1},
		"no memory": {Input: "in", Output: "out", MaxPixels: 1},
	} {
		if _, ok, err := ParsePicture(r.Args()); !ok || err == nil {
			t.Errorf("%s: %q = %v, %v, want refused", name, r.Args(), ok, err)
		}
	}
	if _, ok, _ := ParsePicture(Request{Input: "in", Output: "out", Size: 1, Memory: 1, Now: reading}.Args()); ok {
		t.Error("a thumbnail request read as a picture request")
	}
}

// Pixels written read back as they were; a file of more pixels than
// allowed, of no magic, cut short or with bytes after its pixels is a
// protocol error.
func TestPixelsReadBackOrAreRefused(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	img.SetNRGBA(2, 1, color.NRGBA{1, 2, 3, 4})
	var b bytes.Buffer
	if err := WritePixels(&b, img); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	got, err := ReadPixels(write("good", b.Bytes()), 6)
	if err != nil || got.NRGBAAt(2, 1) != img.NRGBAAt(2, 1) || got.Bounds() != img.Bounds() {
		t.Fatalf("the pixels read back as %v, %v", got, err)
	}
	for name, data := range map[string][]byte{
		"no magic": append([]byte("lyspix\x00\x02"), b.Bytes()[8:]...),
		"short":    b.Bytes()[:b.Len()-1],
		"long":     append(bytes.Clone(b.Bytes()), 0),
	} {
		if _, err := ReadPixels(write(name, data), 6); !errors.Is(err, errProtocol) {
			t.Errorf("%s = %v, want a protocol error", name, err)
		}
	}
	if _, err := ReadPixels(write("big", b.Bytes()), 5); !errors.Is(err, errProtocol) {
		t.Errorf("6 pixels allowed 5 = %v, want a protocol error", err)
	}
}
