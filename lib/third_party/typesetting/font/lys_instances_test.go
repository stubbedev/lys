package font

import (
	"bytes"
	"os"
	"slices"
	"testing"

	ot "github.com/stubbedev/lys/lib/third_party/typesetting/font/opentype"
)

func TestNamedInstancesAreTheFontsOwn(t *testing.T) {
	face, err := ParseTTF(bytes.NewReader(lysQuicksand(t)))
	if err != nil {
		t.Fatalf("parse Quicksand: %v", err)
	}
	wght := ot.MustNewTag("wght")
	got := face.NamedInstances(8)
	want := []NamedInstance{
		{"Light", []Variation{{wght, 300}}}, {"Regular", []Variation{{wght, 400}}}, {"Medium", []Variation{{wght, 500}}},
		{"SemiBold", []Variation{{wght, 600}}}, {"Bold", []Variation{{wght, 700}}},
	}
	same := func(a, b NamedInstance) bool { return a.Name == b.Name && slices.Equal(a.Variations, b.Variations) }
	if !slices.EqualFunc(got, want, same) {
		t.Errorf("Quicksand's named instances are %v, want %v", got, want)
	}
	if first := face.NamedInstances(2); !slices.EqualFunc(first, want[:2], same) {
		t.Errorf("Quicksand's first two named instances are %v, want %v", first, want[:2])
	}
	if style := face.StyleName(); style != "Light" {
		t.Errorf("Quicksand's default face, at wght 300, is styled %q, want Light", style)
	}
}

func TestAStaticFontHasNoNamedInstances(t *testing.T) {
	data, err := os.ReadFile("../../../render/testdata/Cantarell-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	face, err := ParseTTF(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("parse Cantarell: %v", err)
	}
	if got := face.NamedInstances(8); len(got) != 0 {
		t.Errorf("Cantarell Regular, a static font, has named instances %v", got)
	}
	if style := face.StyleName(); style != "Regular" {
		t.Errorf("Cantarell Regular is styled %q", style)
	}
}
