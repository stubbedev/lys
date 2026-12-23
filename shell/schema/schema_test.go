package schema

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
)

func TestTheCommittedSchemaIsWhatTheConfigTypesGenerate(t *testing.T) {
	if JSON() != config.GenerateSchema(i18n.EnglishSetting) {
		t.Fatal("shell/schema/lys-shell-config.schema.json is out of date: run `just shell::schema`")
	}
}
