package schema

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
)

func TestTheCommittedSchemaIsWhatTheConfigTypesGenerate(t *testing.T) {
	if JSON() != config.GenerateSchema() {
		t.Fatal("shell/schema/lys-shell-config.schema.json is out of date: run `just shell::schema`")
	}
}
