package quicklook

import (
	"testing"

	"github.com/stubbedev/lys/desktop/dochelper/dochelpertest"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) {
	dochelpertest.RunIfServing()
	testhome.Run(m)
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }
