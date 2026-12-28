package accountsbus_test

import (
	"testing"

	"github.com/stubbedev/lys/lib/testhome"
)

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }
