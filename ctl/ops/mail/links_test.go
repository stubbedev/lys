package mail

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t,
		"accounts/accountsapi",
		"lib/link",
		"lib/mediatype",
		"lib/urischeme",
		"mail/answer",
		"mail/header",
		"mail/mailapi",
		"mail/mailto",
		"mail/shelf",
	)
}
