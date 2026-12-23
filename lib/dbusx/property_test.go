package dbusx_test

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
)

func TestAMomentIsUnixSecondsAndNoneIsZero(t *testing.T) {
	moment := dbusx.Moment("Ends")
	for at, want := range map[time.Time]int64{{}: 0, time.Unix(90, 5): 90} {
		wire := moment.Encode(at)
		back, err := moment.Decode(wire)
		if wire != want || err != nil || !back.Equal(at.Truncate(time.Second)) {
			t.Errorf("%v crosses as %d and comes back as %v, %v; want %d", at, wire, back, err, want)
		}
	}
}

func TestSecondsAreWholeAndSaturate(t *testing.T) {
	length := dbusx.Seconds("Duration")
	for d, want := range map[time.Duration]uint32{0: 0, 1500 * time.Millisecond: 1, -time.Hour: 0, math.MaxInt64: math.MaxUint32} {
		if got := length.Encode(d); got != want {
			t.Errorf("%v crosses as %d, want %d", d, got, want)
		}
	}
	if back, err := length.Decode(90); err != nil || back != 90*time.Second {
		t.Errorf("90 comes back as %v, %v", back, err)
	}
}

func TestAWordIsOneOfThoseDeclared(t *testing.T) {
	state := dbusx.Word("State", "idle", "running")
	if got, err := state.Decode(state.Encode("running")); err != nil || got != "running" {
		t.Errorf("running comes back as %q, %v", got, err)
	}
	if got, err := state.Decode("flying"); err == nil || got != "" {
		t.Errorf("an undeclared word is %q, %v", got, err)
	}
}

func TestANamedErrorIsWordedForItsCase(t *testing.T) {
	none := dbusx.ErrNotFound.Errorf("nothing is recording")
	if none.Error() != "nothing is recording" || !errors.Is(none, dbusx.ErrNotFound) || errors.Is(none, dbusx.ErrBusy) {
		t.Errorf("%v is not the failure it describes", none)
	}
	if e := dbusx.Refuse(none); e.Name != dbusx.NameNotFound || e.Body[0] != "nothing is recording" {
		t.Errorf("refused as %v", e)
	}
}
