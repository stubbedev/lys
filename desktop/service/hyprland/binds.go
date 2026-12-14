package hyprland

import (
	"strconv"
	"strings"
)

// Bind is the subset of one entry of j/binds the shell consumes.
// Dispatcher is a legacy dispatcher's name, or the Lua function a bind
// of a Lua configuration calls, which no request can run.
type Bind struct {
	Mouse       bool   `json:"mouse"`
	Modmask     uint32 `json:"modmask"`
	Submap      string `json:"submap"`
	Key         string `json:"key"`
	Keycode     int    `json:"keycode"`
	CatchAll    bool   `json:"catch_all"`
	Description string `json:"description"`
	Dispatcher  string `json:"dispatcher"`
	Arg         string `json:"arg"`
}

// Binds lists the instance's binds (j/binds).
func (c *Connection) Binds() ([]Bind, error) {
	reply, err := c.Command("j/binds")
	if err != nil {
		return nil, err
	}
	return decodeJSON[[]Bind](reply)
}

// luaFunction starts what j/binds lists as the dispatcher of a bind that
// calls a Lua function.
const luaFunction = "function"

// Dispatchable reports whether a request can run the bind's action: a
// legacy dispatcher bound to keys, neither a Lua function nor a mouse
// drag.
func (b Bind) Dispatchable() bool {
	return !b.Mouse && b.Dispatcher != "" && !strings.HasPrefix(b.Dispatcher, luaFunction)
}

// modifiers are the modmask bits, in the order a chord names them.
var modifiers = []struct {
	bit  uint32
	name string
}{
	{64, "SUPER"}, {4, "CTRL"}, {8, "ALT"}, {1, "SHIFT"}, {2, "CAPS"}, {16, "MOD2"}, {32, "MOD3"}, {128, "MOD5"},
}

// Chord is the bind's modifiers and key joined by " + ", as lys-wm
// writes a chord: the keycode where no key name is listed, nothing for a
// catch-all.
func (b Bind) Chord() string {
	parts := make([]string, 0, len(modifiers)+1)
	for _, m := range modifiers {
		if b.Modmask&m.bit != 0 {
			parts = append(parts, m.name)
		}
	}
	switch {
	case b.CatchAll:
	case b.Key != "":
		parts = append(parts, b.Key)
	case b.Keycode != 0:
		parts = append(parts, "code:"+strconv.Itoa(b.Keycode))
	}
	return strings.Join(parts, " + ")
}
