package contact

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t,
		"contacts/contactsapi",
		"lib/atomicfile",
		"lib/itemsync/standing",
		"lib/shellbus",
	)
}
