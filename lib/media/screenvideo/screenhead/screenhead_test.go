package screenhead_test

import (
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/media/screenvideo/screenhead"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func TestParse(t *testing.T) {
	for _, c := range []struct {
		name   string
		packet []byte
		want   screenhead.Head
		fails  bool
	}{
		{name: "smallest", packet: []byte{0x00, 0x01, 0x00, 0x01}, want: screenhead.Head{Width: 1, Height: 1, BlockWidth: 16, BlockHeight: 16}},
		{name: "largest", packet: []byte{0xff, 0xff, 0xff, 0xff}, want: screenhead.Head{Width: 4095, Height: 4095, BlockWidth: 256, BlockHeight: 256}},
		{name: "blocks before it", packet: []byte{0x32, 0x80, 0x11, 0xe0, 9, 9}, want: screenhead.Head{Width: 640, Height: 480, BlockWidth: 64, BlockHeight: 32}},
		{name: "empty", fails: true},
		{name: "cut short", packet: []byte{0x32, 0x80, 0x11}, fails: true},
		{name: "no width", packet: []byte{0x30, 0x00, 0x11, 0xe0}, fails: true},
		{name: "no height", packet: []byte{0x32, 0x80, 0x10, 0x00}, fails: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := screenhead.Parse(c.packet)
			if c.fails != errors.Is(err, screenhead.ErrInvalid) || got != c.want {
				t.Errorf("Parse(% x) = %+v, %v, want %+v, fails %v", c.packet, got, err, c.want, c.fails)
			}
		})
	}
}
