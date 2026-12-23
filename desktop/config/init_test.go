package config

import (
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

// The enums register themselves and a few small tables are built, but
// not what only the schema and lys-settings read.
func TestImportingBuildsNoLargeTable(t *testing.T) { testbuild.RequireInitWithin(t, 100<<10) }
