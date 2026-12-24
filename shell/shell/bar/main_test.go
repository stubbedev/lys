package bar

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/ui/widget"
)

const quietWindow = 200 * time.Millisecond

// TestMain runs the package against a scratch home: building a theme
// or a config reads, and the shell scaffolds, the user's config dir.
// The scratch home reads en-US whatever the host's locale is, so a
// test's English holds on any desktop. The package fails if the tests
// leave lys-ui's process-wide widget theme installed, which every later
// test's widgets read.
func TestMain(m *testing.M) {
	os.Exit(testhome.Main(func() int {
		code := m.Run()
		if *widget.Current() != *widget.DarkTheme() {
			fmt.Fprintln(os.Stderr, "bar: the tests left a widget theme installed; build themes through newAppTheme")
			return 1
		}
		return code
	}))
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestTheTestsReadTheShellInEnglishWhateverTheHostSpeaks(t *testing.T) {
	if langs := shelllocale.Desktop().Languages(); len(langs) == 0 || !langs[0].Equal(i18n.Fallback) {
		t.Errorf("the shell reads %v, want %s first", langs, i18n.Fallback)
	}
	if got := shelllocale.Desktop().ByteSize(1536); got != "1.5 KiB" {
		t.Errorf("a byte size reads %q, want en-US's 1.5 KiB", got)
	}
}
