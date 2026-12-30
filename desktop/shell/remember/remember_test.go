package remember

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type width struct{ Px int }

func (w width) Valid() error {
	if w.Px < 0 {
		return errors.New("below zero")
	}
	return nil
}

func TestAFileHasWhatItWasGiven(t *testing.T) {
	f := In[width](filepath.Join(t.TempDir(), "state"))
	if _, err := f.Recall(); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("before anything was kept: %v", err)
	}
	if err := f.Keep(width{7}); err != nil {
		t.Fatal(err)
	}
	if got, err := f.Recall(); err != nil || got.Px != 7 {
		t.Fatalf("recalled %+v, %v", got, err)
	}
}

func TestAFileThatIsNotValidIsRefused(t *testing.T) {
	for _, data := range []string{"{", `{"Px": -1}`} {
		f := In[width](t.TempDir())
		if err := os.WriteFile(f.Path, []byte(data), FileMode); err != nil {
			t.Fatal(err)
		}
		if got, err := f.Recall(); err == nil || !strings.Contains(err.Error(), f.Path) || got.Px != 0 {
			t.Errorf("%s: recalled %+v, %v", data, got, err)
		}
	}
}

type counted struct{ kept []int }

func (c *counted) Recall() (width, error) { return width{1}, nil }

func (c *counted) Keep(w width) error {
	c.kept = append(c.kept, w.Px)
	return nil
}

func TestAKeeperWritesOnceForChangesTogether(t *testing.T) {
	var due []func()
	mem := &counted{}
	k := Recalled(mem, func(_ time.Duration, fn func()) func() {
		due = append(due, fn)
		return func() {}
	}, log.New(&strings.Builder{}, "", 0))
	k.Change(func(w *width) { w.Px = 1 })
	if len(due) != 0 {
		t.Fatal("what did not change is to be written")
	}
	k.Change(func(w *width) { w.Px = 2 })
	k.Change(func(w *width) { w.Px = 3 })
	if len(due) != 1 || len(mem.kept) != 0 {
		t.Fatalf("%d writes wait and %v is written", len(due), mem.kept)
	}
	k.Flush()
	k.Flush()
	if len(mem.kept) != 1 || mem.kept[0] != 3 {
		t.Errorf("wrote %v, want 3 once", mem.kept)
	}
}

func TestANameReadsBackAndAnotherIsRefused(t *testing.T) {
	names := []string{"off", "on"}
	text, err := Text(uint8(1), names, "the lamp")
	if err != nil || string(text) != "on" {
		t.Fatalf("%q, %v", text, err)
	}
	var v uint8
	if err := Parse(text, names, "the lamp", &v); err != nil || v != 1 {
		t.Fatalf("%d, %v", v, err)
	}
	if err := Parse([]byte("dim"), names, "the lamp", &v); err == nil {
		t.Error("a name there is none of was read")
	}
	if _, err := Text(uint8(2), names, "the lamp"); err == nil {
		t.Error("a value without a name was written")
	}
}

func TestOnlyAMemoryThatIsThereAndCannotBeReadIsLogged(t *testing.T) {
	never := func(time.Duration, func()) func() { return func() {} }
	for name, c := range map[string]struct {
		data   string
		logged bool
	}{
		"the first start": {"", false},
		"a broken file":   {"{", true},
	} {
		f := In[width](t.TempDir())
		if c.data != "" {
			if err := os.WriteFile(f.Path, []byte(c.data), FileMode); err != nil {
				t.Fatal(err)
			}
		}
		var logged strings.Builder
		if k := Recalled(f, never, log.New(&logged, "", 0)); k.Value() != (width{}) {
			t.Errorf("%s: remembers %+v", name, k.Value())
		}
		if (logged.Len() > 0) != c.logged {
			t.Errorf("%s: logged %q", name, logged.String())
		}
	}
}
