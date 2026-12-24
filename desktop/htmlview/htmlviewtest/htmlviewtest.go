// Package htmlviewtest holds what the tests of htmlview, and of what
// shows its documents, lay documents out with: one font family drawn the
// same on every host, and the documents and colours they look for.
package htmlviewtest

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
	"github.com/stubbedev/lys/lib/third_party/typesetting/fontscan"
	"github.com/stubbedev/lys/ui/fontfiles"
)

// Family is the family Geist hands out: lys-ui's own, which it embeds.
const Family = fontfiles.EmbeddedFamily

// Geist hands out Family alone, for every generic keyword, and no face
// for a cluster Family does not draw.
type Geist struct{}

// Face is data, a font file, as an installed regular face.
func Face(t testing.TB, data []byte) fontfiles.Face {
	t.Helper()
	path := filepath.Join(t.TempDir(), "font")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	var regular font.Aspect
	regular.SetDefaults()
	return fontfiles.Face{Location: fontscan.Location{File: path}, Aspect: regular}
}

// Family implements htmlview.FontFiles.
func (Geist) Family(name string) ([]fontfiles.Face, error) {
	if !strings.EqualFold(name, Family) {
		return nil, nil
	}
	return fontfiles.Installed{}.Family(name)
}

// Fallback implements htmlview.FontFiles.
func (Geist) Fallback(string) (fontfiles.Face, bool, error) { return fontfiles.Face{}, false, nil }

// Class implements htmlview.FontFiles.
func (Geist) Class(string) (string, bool) { return "", false }

// Generic implements htmlview.FontFiles.
func (Geist) Generic(string) (string, error) { return Family, nil }

// The colours the test documents draw their boxes in.
var (
	Red  = color.RGBA{R: 0xff, A: 0xff}
	Blue = color.RGBA{B: 0xff, A: 0xff}
)

// Wide is a document wider than a view 200 px wide: a red box 400 px
// wide and 40 tall, over a blue link to https://example.com/far 100 px
// wide, 300 px in.
const Wide = `<body style="margin:0"><div style="width:400px;height:40px;background:#f00"></div><a href="https://example.com/far" style="display:block;margin-left:300px;width:100px;height:40px;background:#00f"></a>`
