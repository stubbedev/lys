package shell

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t, "desktop/identity", "lib/procwait", "lib/shellbus", "shell/service/shellipc")
}
