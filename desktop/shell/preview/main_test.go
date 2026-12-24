package preview

import (
	"os"
	"testing"

	"github.com/stubbedev/lys/desktop/dochelper/dochelpertest"
	"github.com/stubbedev/lys/desktop/thumbnail/thumbnailtest"
	"github.com/stubbedev/lys/lib/posixlocale"
	"github.com/stubbedev/lys/lib/testhome"
)

// TestMain runs the package against a scratch home, with times in UTC
// and numbers and dates formatted as en-US, so the detail lines the
// goldens show read the same on any host. Started as the fake
// lys-docthumb, or as lys-docthumb serving documents, the test binary
// is one instead.
func TestMain(m *testing.M) {
	dochelpertest.RunIfServing()
	thumbnailtest.RunIfFake()
	for _, kv := range [][2]string{{"TZ", "UTC"}, {posixlocale.AllEnv, "en_US.UTF-8"}} {
		if err := os.Setenv(kv[0], kv[1]); err != nil {
			panic(err)
		}
	}
	testhome.Run(m)
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }
