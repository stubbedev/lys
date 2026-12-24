package schema

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/settingslocale"
)

func TestTheCommittedSchemaIsWhatTheConfigTypesGenerate(t *testing.T) {
	if JSON() != config.GenerateSchema(settingslocale.English) {
		t.Fatal(File + " is out of date: run `just shell::config-reference`")
	}
}
