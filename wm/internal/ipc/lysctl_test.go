package ipc

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops"
	"github.com/stubbedev/lys/lib/jsontype"
	"github.com/stubbedev/lys/lib/wmipc"
)

// samples is a value for each parameter that takes more than a few words.
var samples = map[string]string{
	"action": "nextlayout", "app": "^foot$", "command": "foot -e htop", "delay": "300ms",
	"first": "DP-1", "height": "-20", "key": "opacity", "layout": "0", "mode": "800x600", "name": "tablet",
	"output": "DP-1", "scale": "2", "scratchpad": "term", "second": "next", "shown": "eDP-1", "size": "32",
	"submap": "resize", "tab": "next", "to": "2", "value": "0.8", "width": "30", "window": "3", "workspace": "e+1",
}

// other is the value of the parameters whose name means something else in
// this command.
var other = map[string]string{
	"window column-width WIDTH":   "50%",
	"workspace set-layout LAYOUT": `{"workspace":1,"output":"DP-1"}`,
}

// elsewhere is the commands that wait for a person or a new lys-wm, and
// those that another program answers.
var elsewhere = []string{
	"window pick", "compositor upgrade",
	"output brightness", "output resume-auto-brightness", "output night-light", "output preview-night-light",
}

func commandLines(t *testing.T, operation op.Operation) [][]string {
	t.Helper()
	path := strings.Join(operation.Path(), " ")
	call := operation.Call()
	lines := [][]string{operation.Path()}
	if operation.Confirms {
		lines[0] = append(lines[0], "--yes")
	}
	for i := range call.Params {
		p := &call.Params[i]
		values := p.Values
		if p.Type == jsontype.Boolean {
			values = []string{"true"}
		}
		if values == nil {
			value, ok := other[path+" "+p.Label()]
			if !ok {
				value, ok = samples[p.Name]
			}
			if !ok {
				t.Fatalf("%s: there is no sample of %s", path, p.Label())
			}
			values = []string{value}
		}
		var longer [][]string
		for _, line := range lines {
			for _, value := range values {
				if !p.Positional {
					value = "--" + p.Name + "=" + value
				}
				longer = append(longer, append(slices.Clone(line), value))
			}
		}
		if p.Required {
			lines = longer
		} else {
			lines = append(lines, longer...)
		}
	}
	return lines
}

// TestEveryActionOfLysctlIsOne holds the words of lysctl's commands to
// the actions and requests lys-wm reads.
func TestEveryActionOfLysctlIsOne(t *testing.T) {
	r := start(t)
	t.Setenv(wmipc.SocketEnv, r.path)
	for _, noun := range ops.Nouns(dial.New()) {
		if noun.Area != op.Compositor {
			continue
		}
		for _, operation := range noun.Operations() {
			path := strings.Join(operation.Path(), " ")
			if operation.Streams || slices.Contains(elsewhere, path) {
				continue
			}
			for _, line := range commandLines(t, operation) {
				var out, errs bytes.Buffer
				streams := cli.Streams{In: strings.NewReader(""), Out: cli.Screen{Writer: &out}, Err: cli.Screen{Writer: &errs}}
				if status := cli.Run(t.Context(), cli.Program{Name: identity.Name, Nouns: []op.Noun{noun}, Words: locale.English()}, streams, line); status == int(op.Misused) {
					t.Errorf("%q: %s", line, errs.String())
				}
			}
		}
	}
}
