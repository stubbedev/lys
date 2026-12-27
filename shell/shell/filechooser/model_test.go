package filechooser

import (
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/shell/service/filechooseripc"
	"github.com/stubbedev/lys/shell/shell/filebrowser/browsertest"
)

func TestMatchesFilterHandlesGlobsMIMEAndBounds(t *testing.T) {
	db := browsertest.MIME(t)
	filters := []filechooseripc.Filter{
		{Name: "Images", Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleGlob, Value: "*.png"}, {Kind: filechooseripc.RuleGlob, Value: "*.jpg"}}},
		{Name: "Text", Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleGlob, Value: "*.txt"}}},
	}
	check := func(name string, fs []filechooseripc.Filter, active int, want bool) {
		t.Helper()
		if got := MatchesFilter(db, name, fs, active); got != want {
			t.Errorf("MatchesFilter(%q, %d) = %v, want %v", name, active, got, want)
		}
	}
	check("a.png", filters, 0, true)
	check("a.jpg", filters, 0, true)
	check("a.txt", filters, 0, false)
	check("a.txt", filters, 1, true)
	check("a.png", filters, 1, false)
	check("anything", nil, 0, true)
	check("x.bin", []filechooseripc.Filter{{Name: "All", Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleGlob, Value: "*"}}}}, 0, true)
	exact := []filechooseripc.Filter{{Name: "Make", Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleGlob, Value: "Makefile"}}}}
	check("Makefile", exact, 0, true)
	check("makefile", exact, 0, true)
	check("Makefile.old", exact, 0, false)
	mimeOnly := []filechooseripc.Filter{{Name: "Img", Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleMIME, Value: mediatype.PNG}}}}
	check("photo.png", mimeOnly, 0, true)
	check("notes.txt", mimeOnly, 0, false)
	images := []filechooseripc.Filter{{Name: "Images", Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleMIME, Value: mediatype.AnyImage}}}}
	check("a.png", images, 0, true)
	check("a.jpg", images, 0, true)
	check("a.txt", images, 0, false)
	// A MIME rule takes subtypes: svg is xml is text.
	check("drawing.svg", []filechooseripc.Filter{{Name: "Text", Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleMIME, Value: mediatype.Text}}}}, 0, true)
	check("x.bin", []filechooseripc.Filter{{Name: "Any", Rules: nil}}, 0, true)
	check("x", filters, 99, true)
	check("x", filters, -1, true)
}

func TestGTK4SuffixFiltersMatchInAnyCase(t *testing.T) {
	db := browsertest.MIME(t)
	gtk4 := []filechooseripc.Filter{{Name: "Images", Rules: []filechooseripc.Rule{
		{Kind: filechooseripc.RuleGlob, Value: "*.[pP][nN][gG]"},
		{Kind: filechooseripc.RuleGlob, Value: "*.[jJ][pP][gG]"},
		{Kind: filechooseripc.RuleGlob, Value: "*.gif"},
		{Kind: filechooseripc.RuleMIME, Value: mediatype.WebP},
	}}}
	for _, name := range []string{"photo.png", "Photo.PNG", "photo.PnG", "shot.jpg", "SHOT.JPG", "anim.gif", "ANIM.GIF", "sticker.webp"} {
		if !MatchesFilter(db, name, gtk4, 0) {
			t.Errorf("%s should match", name)
		}
	}
	for _, name := range []string{"photo.txt", "notes.md", "png", "photo.png.bak"} {
		if MatchesFilter(db, name, gtk4, 0) {
			t.Errorf("%s should not match", name)
		}
	}
}

func TestGlobMatcherHandlesWildcardsClassesAndNegation(t *testing.T) {
	for _, c := range []struct {
		name, glob string
		want       bool
	}{
		{"archive.tar.gz", "*.tar.*", true},
		{"archive.zip", "*.tar.*", false},
		{"image_1.png", "image_?.png", true},
		{"image_10.png", "image_?.png", false},
		{"1file", "[!a-z]*", true},
		{"afile", "[!a-z]*", false},
		{"report_2024.pdf", "report_*.pdf", true},
		// Unparseable degrades to an exact, case-insensitive compare.
		{"[oops", "[oops", true},
		{"[OOPS", "[oops", true},
		{"other", "[oops", false},
	} {
		if got := matchGlob(c.name, c.glob); got != c.want {
			t.Errorf("matchGlob(%q, %q) = %v, want %v", c.name, c.glob, got, c.want)
		}
	}
}

func TestMimeExtCoversCommonTypes(t *testing.T) {
	for mimeType, want := range map[string]string{
		mediatype.PNG: "png", mediatype.JPEG: "jpg", mediatype.SVG: "svg", mediatype.GIF: "gif",
		mediatype.WebP: "webp", mediatype.MP4: "mp4", mediatype.Matroska: "mkv",
		mediatype.PDF: "pdf", mediatype.Zip: "zip", mediatype.JSON: "json",
		mediatype.Text: "txt", mediatype.CSV: "csv", mediatype.HTML: "html",
		mediatype.DOCX: "docx",
		mediatype.MP3:  "mp3", mediatype.FLAC: "flac", mediatype.AAC: "aac", mediatype.QuickTime: "mov",
	} {
		if got := mimeExt(mimeType); got != want {
			t.Errorf("mimeExt(%s) = %q, want %q", mimeType, got, want)
		}
	}
	for _, unknown := range []string{mediatype.AnyImage, "application/x-made-up"} {
		if got := mimeExt(unknown); got != "" {
			t.Errorf("mimeExt(%s) = %q, want none", unknown, got)
		}
	}
}

func TestFilterLabelPrefersNameFallsBackToPatterns(t *testing.T) {
	for _, c := range []struct {
		f    filechooseripc.Filter
		want string
	}{
		{filechooseripc.Filter{Name: "Images", Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleGlob, Value: "*.png"}, {Kind: filechooseripc.RuleGlob, Value: "*.[Jj][Pp][Gg]"}}}, "Images"},
		{filechooseripc.Filter{Name: "", Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleGlob, Value: "*.png"}, {Kind: filechooseripc.RuleMIME, Value: mediatype.PNG}}}, "*.png"},
		{filechooseripc.Filter{Name: " ", Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleMIME, Value: mediatype.JPEG}}}, "*.jpg"},
		{filechooseripc.Filter{Name: "", Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleMIME, Value: mediatype.AnyImage}}}, mediatype.AnyImage},
	} {
		if got := FilterLabel(c.f); got != c.want {
			t.Errorf("FilterLabel(%+v) = %q, want %q", c.f, got, c.want)
		}
	}
}

func TestWithAllFilesAddsTheEscapeHatchOnce(t *testing.T) {
	images := []filechooseripc.Filter{{Name: "Images", Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleGlob, Value: "*.png"}}}}
	got := withAllFiles(images)
	if len(got) != 2 || got[1].Name != "All Files" {
		t.Fatalf("restrictive filters = %+v, want All Files appended", got)
	}
	if len(images) != 1 {
		t.Error("appending mutated the request's filters")
	}
	for _, catchAll := range []string{"*", "*.*"} {
		fs := []filechooseripc.Filter{{Name: "Any", Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleGlob, Value: catchAll}}}}
		if got := withAllFiles(fs); len(got) != 1 {
			t.Errorf("a %q filter got All Files appended", catchAll)
		}
	}
	if got := withAllFiles(nil); len(got) != 0 {
		t.Errorf("no filters = %+v, want still none", got)
	}
}

// The appended All Files must not land in the caller's spare capacity,
// where the caller's next append would overwrite it.
func TestWithAllFilesDoesNotAliasTheRequest(t *testing.T) {
	request := make([]filechooseripc.Filter, 1, 4)
	request[0] = filechooseripc.Filter{Name: "Images", Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleGlob, Value: "*.png"}}}
	got := withAllFiles(request)
	_ = append(request, filechooseripc.Filter{Name: "Clobber"})
	if got[1].Name != "All Files" {
		t.Errorf("All Files became %q through the request's backing array", got[1].Name)
	}
}

// A filter names an extension when it is one *.ext glob (case classes
// read back) or one MIME type with a canonical one.
func TestFilterExt(t *testing.T) {
	for _, tc := range []struct {
		f    filechooseripc.Filter
		want string
	}{
		{filechooseripc.Filter{Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleGlob, Value: "*.txt"}}}, "txt"},
		{filechooseripc.Filter{Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleGlob, Value: "*.[pP][nN][gG]"}}}, "png"},
		{filechooseripc.Filter{Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleMIME, Value: mediatype.PDF}}}, "pdf"},
		{filechooseripc.Filter{Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleGlob, Value: "*"}}}, ""},
		{filechooseripc.Filter{Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleGlob, Value: "*.tar.*"}}}, ""},
		{filechooseripc.Filter{Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleGlob, Value: "*.png"}, {Kind: filechooseripc.RuleGlob, Value: "*.jpg"}}}, ""},
		{filechooseripc.Filter{Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleMIME, Value: mediatype.AnyImage}}}, ""},
	} {
		if got := filterExt(tc.f); got != tc.want {
			t.Errorf("filterExt(%v) = %q, want %q", tc.f.Rules, got, tc.want)
		}
	}
	if got := withExtension("notes.md", filechooseripc.Filter{Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleGlob, Value: "*.txt"}}}); got != "notes.txt" {
		t.Errorf("withExtension = %q", got)
	}
	if got := withExtension("", filechooseripc.Filter{Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleGlob, Value: "*.txt"}}}); got != "" {
		t.Errorf("an empty name took %q", got)
	}
}
