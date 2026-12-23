package config

import (
	"testing"

	"github.com/stubbedev/lys/desktop/resources/symbolic/symbolictest"
)

func TestTheSchemaDocsNameBundledIcons(t *testing.T) {
	for _, doc := range schemaDocs {
		if missing := symbolictest.Unbundled(doc.text); len(missing) > 0 {
			t.Errorf("%s names %q, which are not bundled", doc.key, missing)
		}
	}
}
