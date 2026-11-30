package helper_test

import (
	"testing"

	"github.com/stubbedev/lys/lib/testhome"

	"github.com/stubbedev/lys/polkit/internal/helper/helpertest"
)

func TestMain(m *testing.M) {
	helpertest.MaybeRun()
	testhome.Run(m)
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }
