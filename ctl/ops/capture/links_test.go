package capture

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

// TestLinksOnlyItsClients leaves out what the configuration links, which
// lysctl has for the config noun and which names the modes and formats.
func TestLinksOnlyItsClients(t *testing.T) {
	const module = "github.com/stubbedev/lys/"
	base := opstest.Links(t, module+"desktop/config", module+"ctl/dial")
	got := opstest.Ours(slices.DeleteFunc(opstest.Links(t, "."), func(link string) bool {
		return slices.Contains(base, link) || strings.HasPrefix(link, module+"ctl/ops/")
	}))
	slices.Sort(got)
	if want := []string{"lib/portaldialogs", "lib/shellbus", "shell/service/recorderipc", "shell/service/screenshotipc"}; !slices.Equal(got, want) {
		t.Errorf("the noun links %q beside the configuration, want %q", got, want)
	}
}
