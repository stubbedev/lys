package powerbus_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/power/powerbus"
)

func TestOnlyWhatIsNotThereIsAbsent(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want bool
	}{
		{fmt.Errorf("read the profile: %w", dbusx.ErrNotRunning), true},
		{fmt.Errorf("read the profile: %w", dbusx.ErrUnavailable), true},
		{dbusx.ErrRefused, false},
		{errors.New("the reply holds no profile"), false},
		{nil, false},
	} {
		if got := powerbus.Absent(tc.err); got != tc.want {
			t.Errorf("Absent(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}
