package shell

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t, "lib/procwait", "lib/shellbus", "shell/service/shellipc")
}
