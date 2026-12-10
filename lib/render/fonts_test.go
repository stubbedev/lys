package render

import (
	"os"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render/fonttest"
)

func readFonts(t *testing.T, names ...string) [][]byte {
	t.Helper()
	out := make([][]byte, len(names))
	for i, name := range names {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		out[i] = data
	}
	return out
}

// TestLoadFontsReadsEveryFaceOfACollection pins that a collection gives
// each of its faces in order, up to the limit, with the count it holds;
// a single font is a collection of one, and data that is no font, or a
// collection whose face lies past its end, fails.
func TestLoadFontsReadsEveryFaceOfACollection(t *testing.T) {
	fonts := readFonts(t, "Cantarell-Regular.ttf", "Quicksand-VF.ttf", "NotoSansHebrew-Regular.ttf")
	ttc, err := fonttest.Collection(fonts...)
	if err != nil {
		t.Fatal(err)
	}
	families := func(faces []*Typeface) []string {
		out := make([]string, len(faces))
		for i, f := range faces {
			out[i] = f.Family()
		}
		return out
	}
	all := []string{"Cantarell", "Quicksand", "Noto Sans Hebrew"}
	for _, tc := range []struct {
		data  []byte
		limit int
		want  []string
		total int
	}{
		{ttc, 8, all, 3},
		{ttc, 2, all[:2], 3},
		{fonts[1], 8, all[1:2], 1},
	} {
		faces, total, err := LoadFonts(tc.data, tc.limit)
		if err != nil {
			t.Fatalf("LoadFonts(limit %d): %v", tc.limit, err)
		}
		if got := families(faces); !slices.Equal(got, tc.want) || total != tc.total {
			t.Errorf("LoadFonts(limit %d) = %q of %d, want %q of %d", tc.limit, got, total, tc.want, tc.total)
		}
	}
	faces, _, err := LoadFonts(ttc, 8)
	if err != nil {
		t.Fatal(err)
	}
	if got := faces[0].Shape("Specimen", 20).Advance(); got != mustLoad(t, fonts[0]).Shape("Specimen", 20).Advance() {
		t.Errorf("the collection's Cantarell sets %v wide, not as the font alone does", got)
	}
	past := slices.Clone(ttc)
	past[12], past[13], past[14], past[15] = 0x7f, 0, 0, 0
	for name, data := range map[string][]byte{"no font": []byte("not a font at all, though long"), "a face past the end": past} {
		if faces, _, err := LoadFonts(data, 8); err == nil {
			t.Errorf("%s loads as %d faces", name, len(faces))
		}
	}
}

func mustLoad(t *testing.T, data []byte) *Typeface {
	t.Helper()
	tf, err := LoadFont(data)
	if err != nil {
		t.Fatal(err)
	}
	return tf
}

// TestNamedInstances pins a variable face's named instances: the
// font's own names in its order, each setting its coordinates, and
// none for a static face; Style names the default.
func TestNamedInstances(t *testing.T) {
	vf := loadVF(t)
	var names []string
	for i, in := range vf.NamedInstances(8) {
		names = append(names, in.Name)
		if w := 300 + 100*i; vf.WithVariations(in.Variations...) != vf.Weighted(w) {
			t.Errorf("instance %q sets %v, not wght %d", in.Name, in.Variations, w)
		}
	}
	if want := []string{"Light", "Regular", "Medium", "SemiBold", "Bold"}; !slices.Equal(names, want) {
		t.Errorf("Quicksand's named instances are %q, want %q", names, want)
	}
	if vf.Style() != "Light" {
		t.Errorf("Quicksand's default is styled %q, want Light", vf.Style())
	}
	static := mustLoad(t, readFonts(t, "Cantarell-Regular.ttf")[0])
	if got := static.NamedInstances(8); len(got) != 0 || static.Style() != "Regular" {
		t.Errorf("Cantarell Regular, styled %q, has named instances %v", static.Style(), got)
	}
}

// FuzzLoadFonts feeds LoadFonts arbitrary bytes: a font or collection
// either fails or gives faces whose names, named instances and the
// faces made at them read without a panic. It shapes nothing: the
// process-wide shaping cache keeps every face it shaped alive.
func FuzzLoadFonts(f *testing.F) {
	fonts := [][]byte{}
	for _, name := range []string{"Cantarell-Regular.ttf", "Quicksand-VF.ttf"} {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatal(err)
		}
		fonts = append(fonts, data)
	}
	ttc, err := fonttest.Collection(fonts...)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(ttc)
	f.Add(ttc[:200])
	f.Add(fonts[1])
	f.Add([]byte("ttcf\x00\x01\x00\x00\x00\x00\x00\x02"))
	f.Fuzz(func(t *testing.T, data []byte) {
		faces, total, err := LoadFonts(data, 4)
		if err != nil {
			return
		}
		if len(faces) > 4 || len(faces) > total {
			t.Fatalf("%d faces of %d under a limit of 4", len(faces), total)
		}
		for _, face := range faces {
			_, _ = face.Family(), face.Style()
			for _, in := range face.NamedInstances(4) {
				face.WithVariations(in.Variations...).Covers('A')
			}
		}
	})
}
