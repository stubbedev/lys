package mime

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/mime/mimetest"
	"github.com/stubbedev/lys/lib/mediatype"
)

// TestTheMediaTypesAreThoseOfTheDatabase holds the constants of
// lib/mediatype to the types that shared-mime-info has globs for, but for
// the ones that no file name has.
func TestTheMediaTypesAreThoseOfTheDatabase(t *testing.T) {
	nameless := []string{
		mediatype.Directory, mediatype.Fifo, mediatype.Socket, mediatype.CharDevice, mediatype.BlockDevice,
		mediatype.UTF8Text, mediatype.X11UTF8Text, mediatype.URIList, mediatype.AnyImage, mediatype.Bytes, mediatype.Form, mediatype.IPP, mediatype.Alternative, mediatype.Related, mediatype.MailtoLink, mediatype.WebcalLink, mediatype.NoteLink, mediatype.ContactLink, mediatype.MessageLink, mediatype.EventLink, mediatype.TodoLink, mediatype.DayLink, mediatype.TitledLink, mediatype.Executable,
		mediatype.Opus, mediatype.WebMAudio,
		// The names these had before, which are aliases there.
		mediatype.TextXML, mediatype.AVI, mediatype.Matroska, mediatype.SMIMESignatureX, mediatype.SMIMEMessageX,
		mediatype.XMP3, mediatype.WAV, mediatype.XFLAC, mediatype.XWAV,
	}
	globs, err := os.ReadFile(filepath.Join(mimetest.Dir(t, nil), "mime", "globs2"))
	if err != nil {
		t.Fatal(err)
	}
	var known []string
	for line := range strings.Lines(string(globs)) {
		if _, rest, ok := strings.Cut(line, ":"); ok {
			name, _, _ := strings.Cut(rest, ":")
			known = append(known, name)
		}
	}
	source, err := parser.ParseFile(token.NewFileSet(), "../../lib/mediatype/mediatype.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	ast.Inspect(source, func(n ast.Node) bool {
		constant, ok := n.(*ast.ValueSpec)
		if !ok {
			return true
		}
		value, err := strconv.Unquote(constant.Values[0].(*ast.BasicLit).Value)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		if slices.Contains(known, value) == slices.Contains(nameless, value) {
			t.Errorf("%s is %q: the database knows it: %t", constant.Names[0], value, slices.Contains(known, value))
		}
		return true
	})
	if checked < len(nameless) {
		t.Errorf("checked %d constants", checked)
	}
}
