package config

import (
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

// The tables of the tests count too; the package itself builds next to none.
func TestImportingBuildsNoLargeTable(t *testing.T) { testbuild.RequireInitWithin(t, 64<<10) }
