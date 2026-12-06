package isolation

import (
	"errors"
	"testing"
)

// A test binary is refused unless lib/testhome named its scratch home.
func TestCheckRefusesATestBinaryNotIsolated(t *testing.T) {
	t.Setenv(Env, "")
	if err := Check(); !errors.Is(err, ErrUnisolated) {
		t.Fatalf("an unisolated test binary checks %v, want ErrUnisolated", err)
	}
	t.Setenv(Env, t.TempDir())
	if err := Check(); err != nil {
		t.Fatalf("an isolated test binary checks %v, want nil", err)
	}
}
