package settingspage

import (
	"errors"
	"os/exec"
	"testing"

	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestSettingsThatAreNotInstalledDoNotStart(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if err := Start(Setting{Path: AccountsPath}.Argv(), ""); !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("starting it says %v", err)
	}
}
