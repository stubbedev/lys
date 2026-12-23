package system

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsReader(t *testing.T) {
	opstest.RequireLinks(t, "lib/intconv", "lib/procstat", "shell/service/sysinfo")
}
