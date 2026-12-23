package mail

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t,
		"mail/mailapi",
		"mail/mailto",
		"mail/shelf",
	)
}
