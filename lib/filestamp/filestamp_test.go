package filestamp

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOf(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a")
	at := time.Unix(1_700_000_000, 5)
	stampOf := func(path string) string {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return Of(info)
	}
	put := func(path, text string, at time.Time) {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	put(path, "one", at)
	first := stampOf(path)
	moved := path + "-moved"
	if err := os.Rename(path, moved); err != nil {
		t.Fatal(err)
	}
	if got := stampOf(moved); got != first {
		t.Errorf("moved it is %s, was %s", got, first)
	}
	put(path, "one", at)
	if got := stampOf(path); got == first {
		t.Error("another file in its place has the same stamp")
	}
	put(moved, "more", at)
	if got := stampOf(moved); got == first {
		t.Error("longer it has the same stamp")
	}
	put(moved, "one", at.Add(1))
	if got := stampOf(moved); got == first {
		t.Error("written later it has the same stamp")
	}
}
