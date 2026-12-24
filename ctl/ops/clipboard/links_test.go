package clipboard

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t, "desktop/identity", "lib/shellbus", "shell/service/clipboardipc")
}
