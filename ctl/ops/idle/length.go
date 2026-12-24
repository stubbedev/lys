package idle

import (
	"context"
	"strconv"
	"time"

	"github.com/stubbedev/lys/ctl/locale"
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
		return locale.Fail("idle-error-length", locale.Str("value", strconv.Quote(s)), locale.Str("forever", forever))
	}
	parsed, err := inhibitduration.Lasting(lasting)
	*l = length{parsed}
	return err
}

func lengthArg(into **length, help locale.Text) op.Param {
	return op.OptionalArg("duration", into, help).Completing(func(context.Context) ([]op.Candidate, error) {
		return []op.Candidate{{Value: forever, Help: locale.Key("idle-until-off")}}, nil
	})
}
