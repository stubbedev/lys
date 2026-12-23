package bar

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/fakeclock"
)

func TestKeptValuesAreLetGoOnceNobodyAsks(t *testing.T) {
	clock := fakeclock.New()
	shelf := kept[*int]{clock: clock}
	opened := 0
	ask := func(key string) *int {
		return shelf.get(key, func() *int {
			opened++
			value := opened
			return &value
		})
	}
	steps := []struct {
		name   string
		wait   time.Duration
		key    string
		opened int
	}{
		{"the first asker opens it", 0, "en", 1},
		{"the next finds it", shelfLife - time.Second, "en", 1},
		{"asking keeps it for another while", shelfLife - time.Second, "en", 1},
		{"another key opens another", 0, "da", 2},
		{"which is kept as long", shelfLife - time.Second, "da", 2},
		{"and let go when nobody asked", shelfLife, "da", 3},
	}
	for _, s := range steps {
		clock.Advance(s.wait)
		if got := *ask(s.key); got != s.opened || opened != s.opened {
			t.Errorf("%s: opened %d times and got number %d, want %d", s.name, opened, got, s.opened)
		}
		if n := clock.Armed(); n != 1 {
			t.Errorf("%s: %d timers wait, want 1", s.name, n)
		}
	}
	reading := ask("da")
	clock.Advance(shelfLife)
	if shelf.value != nil || shelf.lease != nil {
		t.Error("the value is held after its shelf life")
	}
	if n := clock.Armed(); n != 0 {
		t.Errorf("%d timers wait with nothing held", n)
	}
	if *reading != 3 {
		t.Errorf("what an asker still reads became %d", *reading)
	}
}
