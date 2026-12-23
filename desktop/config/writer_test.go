package config

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/waittest"
)

type fakeStore struct {
	refuse  map[string]error
	saveErr error
	entered chan struct{}
	release chan struct{}

	mu    sync.Mutex
	saves [][]string
}

func (s *fakeStore) SaveChanges(changes []Change) ([]error, error) {
	if s.entered != nil {
		s.entered <- struct{}{}
		<-s.release
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	refused := make([]error, len(changes))
	paths := make([]string, len(changes))
	for i, c := range changes {
		refused[i], paths[i] = s.refuse[c.Path], c.Path
	}
	s.saves = append(s.saves, paths)
	return refused, s.saveErr
}

type outcomes struct {
	mu    sync.Mutex
	heard map[string]error
}

func (o *outcomes) of(name string) func(error) {
	return func(err error) {
		o.mu.Lock()
		defer o.mu.Unlock()
		if o.heard == nil {
			o.heard = map[string]error{}
		}
		o.heard[name] = err
	}
}

func TestAWriterSavesToTheFileAndSaysWhatIsRefused(t *testing.T) {
	dir := t.TempDir()
	svc := Load(dir, DiscardDiagnostics)
	w := NewWriter(svc)
	var heard outcomes
	if err := svc.SetByPath("bar.layer", "overlay"); err != nil {
		t.Fatal(err)
	}
	w.Write(nil, heard.of("save"))
	w.Write([]Change{Set("bar.location", "right"), Set(iconPath, "star")}, heard.of("two"))
	w.Write([]Change{Set("bar.location", true)}, heard.of("bad"))
	w.Flush(FlushTimeout)
	if len(heard.heard) != 3 || heard.heard["save"] != nil || heard.heard["two"] != nil {
		t.Errorf("heard %v, want an answer to each and only one refused", heard.heard)
	}
	if err := heard.heard["bad"]; err == nil || !strings.HasPrefix(err.Error(), "config: set bar.location: ") {
		t.Errorf("a value of the wrong type is %v, want the path named", err)
	}
	got := Load(dir, DiscardDiagnostics).Config()
	if got.Bar.Location != LocationRight || got.Dashboard.IconOverride != "star" || got.Bar.Layer != svc.Config().Bar.Layer {
		t.Errorf("saved location %q, icon %q, layer %q", got.Bar.Location, got.Dashboard.IconOverride, got.Bar.Layer)
	}
}

func TestAWriterReportsEachWritesOutcome(t *testing.T) {
	refused, full := errors.New("unknown key"), errors.New("no space left on device")
	for name, tc := range map[string]struct {
		saveErr error
		good    string
	}{
		"saved":     {nil, ""},
		"not saved": {full, "config: save: no space left on device"},
	} {
		w := NewWriter(&fakeStore{refuse: map[string]error{"bad": refused}, saveErr: tc.saveErr})
		var heard outcomes
		for _, path := range []string{"a", "bad", "b"} {
			w.Write([]Change{Set(path, 1)}, heard.of(path))
		}
		w.Flush(FlushTimeout)
		for _, path := range []string{"a", "b"} {
			err, answered := heard.heard[path]
			if !answered || !errors.Is(err, tc.saveErr) || err != nil && err.Error() != tc.good {
				t.Errorf("%s: %s heard %v (%v), want %q", name, path, err, answered, tc.good)
			}
		}
		if err := heard.heard["bad"]; !errors.Is(err, refused) || err.Error() != "config: set bad: unknown key" {
			t.Errorf("%s: the refused change heard %v", name, err)
		}
	}
}

func TestAWriterNeverHoldsItsCallerAndSavesWhatQueuedAtOnce(t *testing.T) {
	store := &fakeStore{entered: make(chan struct{}, 8), release: make(chan struct{})}
	w := NewWriter(store)
	var heard outcomes
	w.Write([]Change{Set("a", 1)}, heard.of("a"))
	waittest.For(t, store.entered, "the first save")
	w.Write([]Change{Set("b", 2)}, heard.of("b"))
	w.Write([]Change{Set("c", 3)}, heard.of("c"))
	w.Flush(time.Nanosecond)
	heard.mu.Lock()
	if len(heard.heard) != 0 {
		t.Errorf("heard %v of a save still under way", heard.heard)
	}
	heard.mu.Unlock()
	close(store.release)
	w.Flush(FlushTimeout)
	if want := [][]string{{"a"}, {"b", "c"}}; !slices.EqualFunc(store.saves, want, slices.Equal[[]string]) {
		t.Errorf("saved %v, want %v", store.saves, want)
	}
	if len(heard.heard) != 3 {
		t.Errorf("heard %v, want three", heard.heard)
	}
}
