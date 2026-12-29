package note

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t,
		"lib/link",
		"lib/shellbus",
		"lib/urischeme",
		"notes/notesapi",
	)
}
