package ops

import (
	"path/filepath"
	"testing"

	ctlidentity "github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/desktop/dochelper"
	shellidentity "github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/login/program"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/mailapi"
	mcpidentity "github.com/stubbedev/lys/mcp/identity"
	"github.com/stubbedev/lys/polkit/retained"
	"github.com/stubbedev/lys/power/powerbus"
	"github.com/stubbedev/lys/secrets/secretbus"
)

func TestEveryProgramNameIsACommandOfTheRepository(t *testing.T) {
	for _, name := range []string{
		ctlidentity.Name, shellidentity.Name, wmipc.Program, settingspage.Program, dochelper.Program, mcpidentity.Name,
		program.Login, program.Daemon, mailapi.Program, mailapi.ClientProgram, body.Program, retained.Program, powerbus.Program, secretbus.Program,
	} {
		if found, err := filepath.Glob(filepath.Join("..", "..", "*", "cmd", name, "main.go")); err != nil || len(found) != 1 {
			t.Errorf("%s is the command %q, %v, want one", name, found, err)
		}
	}
}
