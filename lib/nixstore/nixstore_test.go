package nixstore_test

import (
	"testing"

	"github.com/stubbedev/lys/lib/nixstore"
)

func TestHoldsOnlyWhatIsInTheStore(t *testing.T) {
	for path, want := range map[string]bool{
		"/nix/store/abc-icons/share": true,
		"/nix/store":                 false,
		"/nix/stores/abc":            false,
		"/home/ann/nix/store/abc":    false,
		"":                           false,
	} {
		if got := nixstore.Holds(path); got != want {
			t.Errorf("Holds(%q) = %v, want %v", path, got, want)
		}
	}
}
