package output

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func TestLinksOnlyItsClients(t *testing.T) {
	opstest.RequireLinks(t,
		"desktop/identity",
		"lib/shellbus",
		"power/autobrightness",
		"power/powerbus",
		"shell/service/brightnessipc",
		"shell/service/nightlightipc",
	)
}
