package op

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Switch turns something on or off, or to the other of the two.
type Switch string

// The values of a Switch.
const (
	On     Switch = "on"
	Off    Switch = "off"
	Toggle Switch = "toggle"
)

// Values is every value of a Switch.
func (Switch) Values() []string { return []string{string(On), string(Off), string(Toggle)} }

// Level is a percentage to set, or a step from the current one.
type Level struct {
	// Percent is the level to set, from 0 to 100, or the signed step.
	Percent  float64
	Relative bool
}

// UnmarshalText reads "50" as a level and "+5" and "-10" as steps, each
// with or without a percent sign.
func (l *Level) UnmarshalText(text []byte) error {
	s := string(text)
	percent, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
	if err != nil || percent < -100 || percent > 100 || math.IsNaN(percent) {
		return fmt.Errorf("%q is neither a level from 0 to 100 nor a step such as +5 or -10", s)
	}
	*l = Level{Percent: percent, Relative: s[0] == '+' || s[0] == '-'}
	return nil
}

// Secret is a value nobody else may read, such as a passphrase. A command
// line never holds it: it is typed unseen or read from standard input. As
// text it is empty, so that no message, log or result repeats it; the
// service that needs it takes string(secret).
type Secret string

func (Secret) String() string { return "" }

// GoString keeps %#v from showing the secret.
func (Secret) GoString() string { return "op.Secret" }

// MarshalText writes nothing.
func (Secret) MarshalText() ([]byte, error) { return nil, nil }

// UnmarshalText takes the secret as it is.
func (s *Secret) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		return errors.New("it is empty")
	}
	*s = Secret(text)
	return nil
}
