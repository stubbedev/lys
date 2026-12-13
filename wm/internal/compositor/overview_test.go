package compositor

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/wm/internal/wm"
)

func TestEveryOverviewScopeHasRules(t *testing.T) {
	for s := range wm.OverviewScope(len(overviewScopes)) {
		if overviewScopes[s].places == nil {
			t.Errorf("the %v overview scope gathers no windows", s)
		}
	}
	if past := wm.OverviewScope(len(overviewScopes)); !strings.HasPrefix(past.String(), "OverviewScope(") {
		t.Errorf("the %v overview scope has no rules", past)
	}
}
