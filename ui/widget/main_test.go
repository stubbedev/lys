package widget

import (
	"fmt"
	"os"
	"testing"

	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) {
	os.Exit(testhome.Main(func() int {
		code := m.Run()
		if code != 0 {
			return code
		}
		if left := len(scopedSheets); left > 0 {
			fmt.Fprintf(os.Stderr, "widget: the tests left %d stylesheets attached, whose selectors every later test's trees restyle for\n", left)
			return 1
		}
		return 0
	}))
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }
