package onerender

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

func fontFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "render", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// installed is a provider that notes which of its faces were opened.
type installed struct {
	families map[string][]*SystemFace
	fallback *SystemFace
	opened   []string
	failed   []string
}

func (i *installed) Family(name string) []*SystemFace { return i.families[name] }
func (i *installed) Fallback(string) *SystemFace      { return i.fallback }
func (i *installed) Default([]string) string          { return "sans-serif" }

var errGone = errors.New("the file is gone")

// face is an installed face, one whose file cannot be read for no data.
func (i *installed) face(name string, data []byte, o FaceOptions) *SystemFace {
	o.Stretch = 100
	return &SystemFace{
		FaceOptions: o,
		Open: func() ([]byte, error) {
			i.opened = append(i.opened, name)
			if data == nil {
				return nil, errGone
			}
			return data, nil
		},
		Failed: func(err error) { i.failed = append(i.failed, name+": "+err.Error()) },
	}
}

// facesOf lays html out over the provider's fonts and returns the installed
// faces its text is set in, by text.
func facesOf(t *testing.T, sys *installed, html string) map[string]*SystemFace {
	t.Helper()
	doc, err := onehtml.Parse(strings.NewReader(`<!DOCTYPE html><meta charset="utf-8">` + html))
	if err != nil {
		t.Fatal(err)
	}
	fonts := NewFonts()
	fonts.SetGeneric("sans-serif", "Desk")
	fonts.SetSystemFonts(sys)
	p := NewPage(Options{Width: 1000, Height: 100, Fonts: fonts})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	var l DisplayList
	if err := p.Paint(&l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	faces := map[string]*SystemFace{}
	for _, run := range l.runs {
		faces[run.Text] = run.Face.sys
	}
	return faces
}

func deskFamily(t *testing.T) *installed {
	t.Helper()
	latin := fontFixture(t, "Cantarell-Regular.ttf")
	i := &installed{}
	i.families = map[string][]*SystemFace{"desk": {
		i.face("thin", latin, FaceOptions{Weight: 100}),
		i.face("regular", latin, FaceOptions{Weight: 400}),
		i.face("bold", latin, FaceOptions{Weight: 700}),
		i.face("italic", latin, FaceOptions{Weight: 400, Style: FontStyleItalic}),
	}}
	return i
}

func TestOnlyTheFacesTextIsSetInAreOpened(t *testing.T) {
	for _, tc := range []struct {
		name, html string
		opened     []string
	}{
		{"by the generic keyword", `<p style="font-family:sans-serif">plain</p>`, []string{"regular"}},
		{"by name", `<p style="font-family:'DESK'">plain</p>`, []string{"regular"}},
		{"two weights", `<p style="font-family:Desk">plain<b>heavy</b></p>`, []string{"bold", "regular"}},
		{"an italic", `<i style="font-family:Desk">slanted</i>`, []string{"italic", "regular"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sys := deskFamily(t)
			facesOf(t, sys, tc.html)
			if slices.Sort(sys.opened); !slices.Equal(sys.opened, tc.opened) {
				t.Errorf("opened %q, want %q", sys.opened, tc.opened)
			}
		})
	}
}

func TestAFaceIsOpenedOnceForEveryPage(t *testing.T) {
	sys := deskFamily(t)
	for range 3 {
		if got := facesOf(t, sys, `<p style="font-family:Desk">plain</p>`)["plain"]; got != sys.families["desk"][1] {
			t.Fatalf("the text is set in %+v, not the regular face", got)
		}
	}
	if !slices.Equal(sys.opened, []string{"regular"}) {
		t.Errorf("three pages opened %q, want the regular face once", sys.opened)
	}
}

func TestAFaceThatCannotBeReadLeavesItsPlaceToTheNextBest(t *testing.T) {
	latin := fontFixture(t, "Cantarell-Regular.ttf")
	sys := &installed{}
	heavy := sys.face("heavy", latin, FaceOptions{Weight: 800})
	sys.families = map[string][]*SystemFace{"desk": {
		sys.face("gone", nil, FaceOptions{Weight: 700}),
		sys.face("no font", []byte("no font at all"), FaceOptions{Weight: 700}),
		heavy,
	}}
	for range 2 {
		if got := facesOf(t, sys, `<b style="font-family:Desk">text</b>`)["text"]; got != heavy {
			t.Fatalf("the text is set in %+v, not the one face that can be read", got)
		}
	}
	if len(sys.failed) != 2 || !slices.ContainsFunc(sys.failed, func(s string) bool { return s == "gone: "+errGone.Error() }) {
		t.Errorf("the provider was told %q, want each broken face once", sys.failed)
	}
}

func TestAFallbackFaceIsTheFaceOfItsCollection(t *testing.T) {
	sys := deskFamily(t)
	sys.fallback = sys.face("collection", collection(fontFixture(t, "Cantarell-Regular.ttf"), fontFixture(t, "NotoSansHebrew-Regular.ttf")), FaceOptions{Weight: 400})
	sys.fallback.Index = 1
	if got := facesOf(t, sys, `<p style="font-family:Desk">שלום</p>`)["שלום"]; got != sys.fallback {
		t.Errorf("the Hebrew is set in %+v, not the face the provider named", got)
	}
	sys = deskFamily(t)
	sys.fallback = sys.face("without the glyph", fontFixture(t, "Cantarell-Regular.ttf"), FaceOptions{Weight: 400})
	if got := facesOf(t, sys, `<p style="font-family:Desk">שלום</p>`)["שלום"]; got == sys.fallback {
		t.Error("a face without a glyph for the character was taken for it")
	}
}

// collection is a TrueType collection of the fonts.
func collection(fonts ...[]byte) []byte {
	head := []byte("ttcf\x00\x01\x00\x00")
	head = binary.BigEndian.AppendUint32(head, uint32(len(fonts)))
	at := len(head) + 4*len(fonts)
	var body []byte
	for _, f := range fonts {
		head = binary.BigEndian.AppendUint32(head, uint32(at+len(body)))
		moved := slices.Clone(f)
		for i := range int(binary.BigEndian.Uint16(moved[4:])) {
			offset := moved[12+16*i+8:]
			binary.BigEndian.PutUint32(offset, binary.BigEndian.Uint32(offset)+uint32(at+len(body)))
		}
		body = append(body, moved...)
		body = append(body, make([]byte, -len(body)&3)...)
	}
	return append(head, body...)
}
