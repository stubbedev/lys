// Package opstest holds a noun of ctl/ops to what it costs lysctl: every
// command pays for the packages of every noun when it starts.
package opstest

import (
	"bytes"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

const module = "github.com/stubbedev/lys/"

// foundation is what every noun links.
var foundation = []string{"ctl/op", "ctl/dial"}

// Links is every package that the packages patterns name link, tests
// left out, as the go command run in the test's directory lists them.
func Links(t testing.TB, patterns ...string) []string {
	t.Helper()
	list := exec.CommandContext(t.Context(), "go", append([]string{"list", "-deps"}, patterns...)...) //nolint:gosec // the go command on the patterns a test names
	list.Env = append(os.Environ(), "CGO_ENABLED=0")
	var stderr bytes.Buffer
	list.Stderr = &stderr
	out, err := list.Output()
	if err != nil {
		t.Fatalf("go list -deps %v: %v\n%s", patterns, err, stderr.Bytes())
	}
	return strings.Fields(string(out))
}

// Ours is the packages of lys among links, without the module's path.
func Ours(links []string) []string {
	var ours []string
	for _, link := range links {
		if dir, ok := strings.CutPrefix(link, module); ok {
			ours = append(ours, dir)
		}
	}
	return ours
}

// RequireLinks fails unless the lys packages that the noun under test
// links, beside those every noun does, are want.
func RequireLinks(t *testing.T, want ...string) {
	t.Helper()
	patterns := make([]string, len(foundation))
	for i, dir := range foundation {
		patterns[i] = module + dir
	}
	shared := Links(t, patterns...)
	got := Ours(slices.DeleteFunc(Links(t, "."), func(link string) bool { return slices.Contains(shared, link) }))
	got = slices.DeleteFunc(got, func(dir string) bool { return strings.HasPrefix(dir, "ctl/ops/") })
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("the noun links %q, want %q", got, want)
	}
}
