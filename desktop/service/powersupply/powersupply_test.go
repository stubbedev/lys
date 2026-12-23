package powersupply

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTheClassIsNotReadHere pins that the package takes the sample from
// UPower alone, so a second reader of the embedded controller cannot appear
// here unnoticed.
func TestTheClassIsNotReadHere(t *testing.T) {
	t.Parallel()
	entries, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(entry)
		if err != nil {
			t.Fatal(err)
		}
		for _, read := range []string{`"os"`, "udevmonitor", "capacity", "status", "energy_now", "charge_now", "cycle_count"} {
			if strings.Contains(string(raw), read) {
				t.Errorf("%s names %q: the sample is UPower's", entry, read)
			}
		}
	}
}
