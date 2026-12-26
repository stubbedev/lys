package config

import (
	"fmt"

	"github.com/stubbedev/lys/lib/hexcolor"
	"github.com/stubbedev/lys/lib/jsontype"
)

// HexColor is a validated GTK4 CSS hex color: #rgb, #rgba, #rrggbb, or
// #rrggbbaa. Construct it through
// ParseHexColor or config decoding; the zero value reads as opaque black.
type HexColor struct {
	s string
}

// ParseHexColor validates a hex color string as hexcolor.Parse reads
// one: a missing '#', a digit count other than 3, 4, 6, or 8, or a
// non-hex character is an error.
func ParseHexColor(s string) (HexColor, error) {
	if _, ok := hexcolor.Parse(s); !ok {
		return HexColor{}, fmt.Errorf("hex color must be #rgb, #rgba, #rrggbb or #rrggbbaa, got %q", s)
	}
	return HexColor{s: s}, nil
}

// mustHex builds a schema-default color; the literal is a programming
// constant, so a bad one panics at init.
func mustHex(s string) HexColor {
	c, err := ParseHexColor(s)
	if err != nil {
		panic(err)
	}
	return c
}

// String returns the color as written.
func (c HexColor) String() string { return c.s }

// RGBA expands the color to straight-alpha 8-bit channels; the short
// forms double each digit (#abc is #aabbcc) and a missing alpha is
// opaque.
func (c HexColor) RGBA() (r, g, b, a uint8) {
	if c.s == "" {
		return 0, 0, 0, 0xFF
	}
	color, _ := hexcolor.Parse(c.s)
	return color[0], color[1], color[2], color[3]
}

// UnmarshalConfig implements Unmarshaler.
func (c *HexColor) UnmarshalConfig(v any) error {
	s, ok := v.(string)
	if !ok {
		return invalidType(v, "a string")
	}
	parsed, err := ParseHexColor(s)
	if err != nil {
		return err
	}
	*c = parsed
	return nil
}

// MarshalConfig implements Marshaler.
func (c HexColor) MarshalConfig() any { return c.s }

func (HexColor) configSchema(*schemaGen) Schema {
	return Schema{
		Description: "GTK4 CSS hex color (#rgb, #rgba, #rrggbb, or #rrggbbaa)",
		Type:        jsontype.String,
		Pattern:     "^#([0-9a-fA-F]{3}|[0-9a-fA-F]{4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$",
	}
}
