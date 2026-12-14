package hyprland

import (
	"fmt"
	"strconv"
	"strings"
)

// KeyboardDevice is one entry of j/devices' keyboards array.
type KeyboardDevice struct {
	Address      string `json:"address"`
	Name         string `json:"name"`
	Rules        string `json:"rules"`
	Model        string `json:"model"`
	Layout       string `json:"layout"`
	Variant      string `json:"variant"`
	ActiveKeymap string `json:"active_keymap"`
	Main         bool   `json:"main"`
}

// Devices is j/devices: the compositor's input devices.
type Devices struct {
	Keyboards []KeyboardDevice `json:"keyboards"`
}

// Devices queries the compositor's input devices (j/devices).
func (c *Connection) Devices() (Devices, error) {
	reply, err := c.Command("j/devices")
	if err != nil {
		return Devices{}, err
	}
	return decodeJSON[Devices](reply)
}

// Hyprland's own keyboards and placeholder keymaps: virtual keyboards
// carry the prefix, and "none" and "error" stand in while a keyboard has
// no usable xkb state.
const (
	virtualKeyboardPrefix = "hl-virtual-keyboard-"
	noneKeymap            = "none"
	errorKeymap           = "error"
)

// usable reports whether k is a real keyboard with a real keymap.
func (k KeyboardDevice) usable() bool {
	return !strings.HasPrefix(k.Name, virtualKeyboardPrefix) && k.ActiveKeymap != noneKeymap && k.ActiveKeymap != errorKeymap
}

// MainKeyboard is the keyboard whose layout the session types in: the
// main non-virtual keyboard with a real keymap, else the first
// non-virtual one with a real keymap; false when none qualifies.
func (d Devices) MainKeyboard() (KeyboardDevice, bool) {
	var fallback *KeyboardDevice
	for i, k := range d.Keyboards {
		if !k.usable() {
			continue
		}
		if k.Main {
			return k, true
		}
		if fallback == nil {
			fallback = &d.Keyboards[i]
		}
	}
	if fallback == nil {
		return KeyboardDevice{}, false
	}
	return *fallback, true
}

// Layouts are the layouts configured for k, in the order input:kb_layout
// lists them: the order switchxkblayout's indexes count.
func (k KeyboardDevice) Layouts() []string {
	if k.Layout == "" {
		return nil
	}
	return strings.Split(k.Layout, ",")
}

// SwitchKeyboardLayout moves every keyboard to the layout at index of
// input:kb_layout, counted from 0, as `switchxkblayout all <index>` does,
// and fails on any reply but the ack.
func (c *Connection) SwitchKeyboardLayout(index int) error {
	if index < 0 {
		return fmt.Errorf("hyprland: switch to keyboard layout %d: a layout's index counts from 0", index)
	}
	return c.switchLayout(strconv.Itoa(index))
}
