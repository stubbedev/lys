package idle

import (
	"context"
	"fmt"
	"time"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/service/idleinhibit/inhibitduration"
)

// forever is the length without an end.
const forever = "forever"

// length is how long to keep the desktop awake.
type length struct{ inhibitduration.Duration }

// UnmarshalText reads forever, a length such as 1h30m, or whole minutes.
func (l *length) UnmarshalText(text []byte) error {
	s := string(text)
	if s == forever {
		*l = length{}
		return nil
	}
	lasting, err := time.ParseDuration(s)
	if err != nil {
		lasting, err = time.ParseDuration(s + "m")
	}
	if err != nil {
		return fmt.Errorf("%q is neither a length such as 90, 30m or 1h30m nor %s", s, forever)
	}
	parsed, err := inhibitduration.Lasting(lasting)
	*l = length{parsed}
	return err
}

func lengthArg(into **length, help string) op.Param {
	return op.OptionalArg("duration", into, help).Completing(func(context.Context) ([]op.Candidate, error) {
		return []op.Candidate{{Value: forever, Help: "until it is turned off"}}, nil
	})
}
