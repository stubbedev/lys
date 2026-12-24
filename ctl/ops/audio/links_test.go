package audio

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t,
		"desktop/identity",
		"desktop/service/pulse",
		"lib/internal/goroutine",
		"lib/pulse/native",
		"lib/shellbus",
		"lib/xdg",
	)
}
