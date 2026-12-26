// Package autobrightness is lys-power's session-bus contract for automatic
// backlight: the State property of dev.stubbe.lys.AutoBrightness1, its
// PropertiesChanged, and Resume. The service is on the bus only while
// automatic brightness is enabled.
package autobrightness

import (
	"fmt"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	ServiceName  = "dev.stubbe.lys.AutoBrightness1"
	ServicePath  = dbus.ObjectPath("/dev/stubbe/lys/AutoBrightness")
	Interface    = ServiceName
	Property     = "State"
	ResumeMethod = "Resume"
)

type State uint8

const (
	Following State = iota + 1
	Paused
)

var stateNames = [...]string{Following: "following", Paused: "paused"}

func (s State) known() bool { return s >= Following && s <= Paused }

func (s State) String() string {
	if !s.known() {
		return fmt.Sprintf("State(%d)", uint8(s))
	}
	return stateNames[s]
}

func ParseState(wire string) (State, error) {
	for s := Following; s <= Paused; s++ {
		if stateNames[s] == wire {
			return s, nil
		}
	}
	return 0, fmt.Errorf("auto-brightness state %q: want following or paused", wire)
}
