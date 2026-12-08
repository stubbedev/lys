package html

import (
	"os"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/folio/font"
)

// TestMain keeps the machine's fonts out of the font search before any
// look-up, so text falls back to the bundled faces and a page draws the
// same on every host, as its golden needs: a host with fonts where
// folio looks for them (a CI runner's /usr/share/fonts) drew the charts'
// labels in its own.
func TestMain(m *testing.M) {
	font.SearchSystemDirs(nil)
	os.Exit(m.Run())
}
