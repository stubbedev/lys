package greeterstate

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLastRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "last-session")
	if LoadLast(path) != "" {
		t.Error("a missing state file reads as a value")
	}
	if err := SaveLast(path, "sway"); err != nil {
		t.Fatal(err)
	}
	if LoadLast(path) != "sway" {
		t.Errorf("round trip = %q", LoadLast(path))
	}
	_ = os.WriteFile(path, []byte("  \n"), 0o600)
	if LoadLast(path) != "" {
		t.Error("a blank state file reads as a value")
	}
}
