package wmconfig

import (
	"maps"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/formercommand"
)

// ExecAction is the action of lys-wm that runs a command line.
const ExecAction = "exec"

// withoutFormerCommands is the overrides over with what took over in the
// place of each command this program wrote into an action and that lys no
// longer has, and the top-level keys that changed.
func withoutFormerCommands(over map[string]any) (map[string]any, []string) {
	out := maps.Clone(over)
	var changed []string
	for _, key := range slices.Sorted(maps.Keys(over)) {
		if v, ok := currentActions(over[key]); ok {
			out[key], changed = v, append(changed, key)
		}
	}
	return out, changed
}

func currentActions(v any) (any, bool) {
	changed := false
	switch v := v.(type) {
	case string:
		if line, ok := strings.CutPrefix(v, ExecAction+" "); ok {
			if current, ok := formercommand.Rewrite(line); ok {
				return ExecAction + " " + current, true
			}
		}
	case []any:
		out := slices.Clone(v)
		for i := range out {
			if item, ok := currentActions(out[i]); ok {
				out[i], changed = item, true
			}
		}
		return out, changed
	case map[string]any:
		out := maps.Clone(v)
		for key := range v {
			if item, ok := currentActions(v[key]); ok {
				out[key], changed = item, true
			}
		}
		return out, changed
	}
	return v, false
}
