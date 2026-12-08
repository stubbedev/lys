package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/stubbedev/lys/shell/internal/gvariant"
)

const testFile = `# group: Smileys & Emotion
1F600                                                  ; fully-qualified     # 😀 E1.0 grinning face
# group: People & Body
1F44B                                                  ; fully-qualified     # 👋 E0.6 waving hand
1F44B 1F3FB                                            ; fully-qualified     # 👋🏻 E1.0 waving hand: light skin tone
1F44B 1F3FF                                            ; fully-qualified     # 👋🏿 E1.0 waving hand: dark skin tone
261D FE0F                                              ; fully-qualified     # ☝️ E0.6 index pointing up
261D                                                   ; unqualified         # ☝ E0.6 index pointing up
261D 1F3FB                                             ; fully-qualified     # ☝🏻 E1.0 index pointing up: light skin tone
# group: Component
1F3FB                                                  ; fully-qualified     # 🏻 E1.0 light skin tone
`

const testAnnotations = `<ldml><annotations>
<annotation cp="😀">face | grin</annotation>
<annotation cp="😀" type="tts">grinning face</annotation>
<annotation cp="☝">point | up</annotation>
<annotation cp="☝" type="tts">index pointing up</annotation>
</annotations></ldml>`

// The table holds each emoji of no skin tone once, as its lightest
// toned form where it has one, a tone's place marked, its CLDR name and
// keywords with the name's words, and its group; a component, an
// unqualified form and a toned variant are not rows, and an emoji CLDR
// does not name keeps emoji-test.txt's name.
func TestTheTableComesFromUnicodesData(t *testing.T) {
	dir := t.TempDir()
	test := filepath.Join(dir, "emoji-test.txt")
	cldr := filepath.Join(dir, "common")
	for path, data := range map[string]string{
		test: testFile,
		filepath.Join(cldr, "annotations", "en.xml"):        testAnnotations,
		filepath.Join(cldr, "annotationsDerived", "en.xml"): "<ldml><annotations></annotations></ldml>",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	emojis, err := readTest(test)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]annotation{}
	for _, f := range []string{"annotations/en.xml", "annotationsDerived/en.xml"} {
		if err := readAnnotations(filepath.Join(cldr, f), names); err != nil {
			t.Fatal(err)
		}
	}
	data, err := table(emojis, names)
	if err != nil {
		t.Fatal(err)
	}
	v, err := gvariant.New("a(aussasasu)", data)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := v.Elements()
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		codes    []uint32
		name     string
		keywords []string
		group    uint32
	}
	var got []row
	for _, r := range rows {
		f, err := r.Fields()
		if err != nil {
			t.Fatal(err)
		}
		codes, _ := f[0].Uint32s()
		name, _ := f[1].Str()
		keywords, _ := f[3].Strs()
		group, _ := f[5].Uint32()
		got = append(got, row{codes, name, keywords, group})
	}
	want := []row{
		{[]uint32{0x1f600}, "grinning face", []string{"face", "grin", "grinning"}, 0},
		{[]uint32{0x1f44b, 0x1f3fb}, "waving hand", []string{"hand", "waving"}, 1},
		{[]uint32{0x261d, 0x1f3fb}, "index pointing up", []string{"index", "point", "pointing", "up"}, 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the rows are\n%v\nwant\n%v", got, want)
	}
	if _, err := table(nil, names); err == nil {
		t.Error("a table of no emoji is written")
	}
}
