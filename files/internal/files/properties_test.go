package files

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/mime/mimetest"
	"github.com/stubbedev/lys/lib/mediatype"
)

func TestPropertiesTypeAFontCollectionNamedOtcOrDfontAsOne(t *testing.T) {
	db := mime.Load([]string{mimetest.Dir(t, nil)})
	dir := t.TempDir()
	for name, data := range map[string]string{
		"Fonts.otc":   "ttcf\x00\x01\x00\x00",
		"Fonts.dfont": "\x00\x00\x01\x00\x00\x00\x02\x00",
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		ft, err := readFacts(db, []string{path})
		if err != nil || ft.mimeType != mediatype.FontCollection {
			t.Errorf("the properties of %s read it as %s (%v), want %s", name, ft.mimeType, err, mediatype.FontCollection)
		}
	}
}
