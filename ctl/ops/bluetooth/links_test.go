package bluetooth

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t,
		"desktop/feed",
		"desktop/service/bluetooth",
		"desktop/service/bluetooth/internal/bluez",
	)
}
