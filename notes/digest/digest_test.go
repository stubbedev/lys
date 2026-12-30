package digest

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/notes/notesapi"
)

func TestOf(t *testing.T) {
	for _, tc := range []struct {
		name, note string
		want       Digest
	}{
		{"empty", "", Digest{}},
		{"only space", " \n\n\t\n", Digest{}},
		{"a line", "call the bank\n", Digest{Title: "call the bank", Words: "call the bank"}},
		{"lines without marks", "Shopping\nmilk\neggs\n", Digest{Title: "Shopping", Excerpt: "milk eggs", Words: "Shopping milk eggs"}},
		{"a heading and marks", "## **Trip** to `Rome`\r\n\r\n- [ ] tickets\r\n", Digest{Title: "Trip to Rome", Excerpt: "tickets", Words: "Trip to Rome\ntickets"}},
		{"a rule and a fence first", "---\n\n```\ncode #no\n```\n", Digest{Title: "code #no", Words: "code #no"}},
		{"a quote", "> said\n\nyes", Digest{Title: "said", Excerpt: "yes", Words: "said\nyes"}},
		{
			"front matter", "---\ntitle: The plan\ntags: [Work, \"#home\"]\npinned: true\n---\n# First\n#now",
			Digest{Title: "The plan", Tags: []string{"home", "now", "work"}, Pinned: true, Words: "The plan\nWork #home\nFirst\n#now"},
		},
		{"an icon", "---\nicon: \"🚀\"\n---\nx", Digest{Title: "x", Icon: "🚀", Words: "x"}},
		{"tags on a line", "---\ntags: a, b c\n---\nx", Digest{Title: "x", Tags: []string{"a", "b", "c"}, Words: "a b c\nx"}},
		{"broken front matter", "---\npinned: [true\n---\nx", Digest{Title: "x", Words: "x"}},
		{"front matter of another kind", "---\npinned: maybe\ntitle: [1]\n---\nx", Digest{Title: "x", Words: "x"}},
		{
			"tags", "x (#a) #B/c-d. #æø #12 #2026-q1 a#no `#no` [#no](http://a.example) \\#yes #a",
			Digest{
				Title: "x (#a) #B/c-d. #æø #12 #2026-q1 a#no #no #no #yes #a", Tags: []string{"2026-q1", "a", "b/c-d", "yes", "æø"},
				Words: "x (#a) #B/c-d. #æø #12 #2026-q1 a#no #no #no #yes #a",
			},
		},
		{"a picture among text", "Hi ![](a.png) and ![b](b.png)", Digest{Title: "Hi and b", Picture: "a.png", Words: "Hi  and b"}},
		{"pictures", "Cats\n\n![A cat](cat.png)\n\n![dog](dog.png)", Digest{Title: "Cats", Picture: "cat.png", Words: "Cats\nA cat\ndog"}},
		{"a later heading", "# Bay\n\nThe tide is out. #travel #sea\n\n## Morning\n\nFog", Digest{Title: "Bay", Excerpt: "The tide is out.", Tags: []string{"sea", "travel"}, Words: "Bay\nThe tide is out. #travel #sea\nMorning\nFog"}},
		{"a heading right after the title", "# Bay\n\n## Morning\n\nFog\n\n- salt", Digest{Title: "Bay", Excerpt: "Fog\nsalt", Words: "Bay\nMorning\nFog\nsalt"}},
		{"tags alone and in a sentence", "Tea\n\n#home #green\n\nwater and #salt", Digest{Title: "Tea", Excerpt: "water and #salt", Tags: []string{"green", "home", "salt"}, Words: "Tea\n#home #green\nwater and #salt"}},
		{"the title again", "# Tea\n\nTea is hot", Digest{Title: "Tea", Excerpt: "Tea is hot", Words: "Tea\nTea is hot"}},
		{"HTML", "Hi\n\n<!-- secret -->\n\nthere", Digest{Title: "Hi", Excerpt: "there", Words: "Hi\n<!-- secret -->\nthere"}},
		{"no text", "a\xff\n\xfe", Digest{Title: "a\ufffd", Excerpt: "\ufffd", Words: "a\ufffd \ufffd"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Of([]byte(tc.note))
			got.Links = nil
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Of(%q)\n got %#v\nwant %#v", tc.note, got, tc.want)
			}
		})
	}
}

func TestPicturesAreThoseTheNoteShows(t *testing.T) {
	note := "---\ntitle: x\n---\n![a](a.png) and ![b](sub/b%20c.png)\n\n![again](a.png)\n\n`![no](no.png)`\n\n[link](l.png)\n"
	if got, want := Pictures([]byte(note)), []string{"a.png", "sub/b%20c.png"}; !slices.Equal(got, want) {
		t.Errorf("Pictures() = %q, want %q", got, want)
	}
}

func TestALongNoteIsCut(t *testing.T) {
	got := Of([]byte("# " + strings.Repeat("ø", 1000) + "\n\n" + strings.Repeat("å ", 1000)))
	if n := utf8.RuneCountInString(got.Title); n != maxTitle {
		t.Errorf("the title has %d runes", n)
	}
	if n := utf8.RuneCountInString(got.Excerpt); n > maxExcerpt || n < maxExcerpt-1 || !strings.HasPrefix(got.Excerpt, "å å") {
		t.Errorf("the excerpt has %d runes", n)
	}
}

func FuzzOf(f *testing.F) {
	f.Add([]byte("---\ntags: [a]\n---\n# T\n\n#b ![c](d)"))
	f.Fuzz(func(t *testing.T, note []byte) {
		if len(note) > 4<<10 {
			t.Skip()
		}
		d := Of(note)
		for _, s := range append(d.Tags, d.Title, d.Excerpt, d.Picture, d.Words) {
			if !utf8.ValidString(s) {
				t.Errorf("%q of %q is no UTF-8", s, note)
			}
		}
	})
}

func TestTheLinksThatMayBeToNotes(t *testing.T) {
	d := Of([]byte("[[Tea]] [a](../b.md) [a](../b.md) [e](lys:event/1) [n](lys:note/x/y.md) [w](https://example.org/a.md) [f](a.pdf) ![](p.md) `[[no]]`\n"))
	var got []notesapi.Link
	for _, l := range d.Links {
		if to, ok := Leads(l, "work/a.md"); ok {
			got = append(got, to)
		}
	}
	if want := []notesapi.Link{notesapi.LinkNamed("Tea"), notesapi.LinkTo("b.md"), notesapi.LinkTo("x/y.md")}; !slices.Equal(got, want) {
		t.Errorf("they are %+v, want %+v", got, want)
	}
}

func TestAnIconIsSetAndTakenAway(t *testing.T) {
	for _, tc := range []struct{ text, icon, want string }{
		{"# Trip\n", "🚀", "---\nicon: \"🚀\"\n---\n# Trip\n"},
		{"---\ntitle: a\nicon: tree\n---\nx", "rocket", "---\ntitle: a\nicon: \"rocket\"\n---\nx"},
		{"---\nicon: rocket\n---\nx", "", "x"},
		{"x", "", "x"},
		{"x", " \n ", "x"},
	} {
		if got := string(SetIcon([]byte(tc.text), tc.icon)); got != tc.want {
			t.Errorf("%q with %q is %q, want %q", tc.text, tc.icon, got, tc.want)
		}
	}
}

func TestOnlyWhatTheNotesSetIsApartFromTheText(t *testing.T) {
	for _, tc := range []struct{ text, front, body string }{
		{"x", "", "x"},
		{"---\npinned: true\nicon: \"🚀\"\n---\n# Trip\n", "---\npinned: true\nicon: \"🚀\"\n---\n", "# Trip\n"},
		{"---\r\npinned: true\r\n---\r\nx", "---\r\npinned: true\r\n---\r\n", "x"},
		{"---\npinned: true\ntags: a\n---\nx", "", "---\npinned: true\ntags: a\n---\nx"},
		{"---\npinned: true\n# mine\n---\nx", "", "---\npinned: true\n# mine\n---\nx"},
		{"---\n\ntext\n", "", "---\n\ntext\n"},
	} {
		if front, body := Apart(tc.text); front != tc.front || body != tc.body {
			t.Errorf("%q is %q and %q", tc.text, front, body)
		}
	}
}

func TestTagsStandWhereTheyAreWritten(t *testing.T) {
	const text = "æ #home, (#b/c-) a#no #12 #ø"
	var got []string
	for _, at := range Tags(text) {
		got = append(got, string([]rune(text)[at.Start:at.End]))
	}
	if want := []string{"#home", "#b/c", "#ø"}; !slices.Equal(got, want) {
		t.Errorf("the tags are %q, want %q", got, want)
	}
}

func TestWhatFollowsTheTitle(t *testing.T) {
	for note, want := range map[string]string{
		"":                                     "",
		"# Cabin":                              "",
		"# Cabin\n\nWax the skis\n":            "Wax the skis\n",
		"\n\nCabin\nWax the skis":              "Wax the skis",
		"Cabin\n=====\nWax the skis":           "Wax the skis",
		"---\npinned: true\n---\n# Cabin\nWax": "Wax",
		"---\ntitle: Cabin\n---\n# Skis\nWax":  "# Skis\nWax",
		"- milk\n- bread":                      "- milk\n- bread",
		"- [ ] milk\n- [x] bread":              "- [ ] milk\n- [x] bread",
		"> milk\n\nbread":                      "> milk\n\nbread",
		"```go\nmain()\n```":                   "```go\nmain()\n```",
		"![](hut.png)\nCabin":                  "![](hut.png)\nCabin",
	} {
		if got := Following(note); got != want {
			t.Errorf("after the title of %q comes %q, want %q", note, got, want)
		}
	}
}

func TestANoteIsNamedAsItsDigestSays(t *testing.T) {
	for _, note := range []string{
		"",
		"# Plans\n\nand more",
		"---\ntitle: Set\nicon: \"🌱\"\n---\n\n# Written",
		"---\nicon: star\n---\n\nfirst *line*\nsecond",
		"---\ntitle: [no\n---\ntext",
		strings.Repeat("a long title ", 100),
	} {
		is := Of([]byte(note))
		if got, want := NameOf([]byte(note)), (Name{Title: is.Title, Icon: is.Icon}); got != want {
			t.Errorf("NameOf(%.40q) = %+v, want %+v", note, got, want)
		}
	}
}

func TestNamingANoteDoesNotReadItWhole(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	name := func(paragraphs int) float64 {
		note := []byte("# Plans\n\n" + strings.Repeat("some *words* and more\n\n", paragraphs))
		return testbuild.AllocsPerRun(20, func() { NameOf(note) })
	}
	if one, many := name(1), name(1000); many > one {
		t.Errorf("a note of 1000 paragraphs takes %v allocations to name, and one of 1 %v", many, one)
	}
}
