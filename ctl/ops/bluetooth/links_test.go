package bluetooth

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t,
		"desktop/feed",
		"desktop/resources/symbolic",
		"desktop/service/bluetooth",
		"desktop/service/bluetooth/internal/bluez",
	)
}
