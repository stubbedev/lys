package librawcolor_test

import (
	"testing"

	"github.com/stubbedev/lys/lib/third_party/librawcolor"
)

// A camera is found by its maker and the longest model the table lists
// first, case aside, with LibRaw's numbers; another maker's model, or a
// model the table lacks, is not.
func TestCamerasAreFoundAsLibRawFindsThem(t *testing.T) {
	for _, c := range []struct {
		maker, model string
		want         librawcolor.Camera
	}{
		{"Sony", "ILCE-7M3", librawcolor.Camera{Maker: "Sony", Prefix: "ILCE-7M3", XYZ: [12]int32{7374, -2389, -551, -5435, 13162, 2519, -1006, 1795, 6552}}},
		{"Sony", "ilce-7m3", librawcolor.Camera{Maker: "Sony", Prefix: "ILCE-7M3", XYZ: [12]int32{7374, -2389, -551, -5435, 13162, 2519, -1006, 1795, 6552}}},
		{"Broadcom", "RPi IMX219", librawcolor.Camera{Maker: "Broadcom", Prefix: "RPi IMX219", Black: 66, Maximum: 0x3ff, XYZ: [12]int32{5302, 1083, -728, -5320, 14112, 1699, -863, 2371, 5136}}},
	} {
		got, ok := librawcolor.Lookup(c.maker, c.model)
		if !ok || got != c.want {
			t.Errorf("%s %s is %+v, %v; want %+v", c.maker, c.model, got, ok, c.want)
		}
		if got.Colours() != 3 {
			t.Errorf("%s %s has %d colours, want 3", c.maker, c.model, got.Colours())
		}
	}
	for _, c := range [][2]string{{"Nikon", "ILCE-7M3"}, {"Sony", "NOT-A-CAMERA"}, {"Sony", ""}} {
		if got, ok := librawcolor.Lookup(c[0], c[1]); ok {
			t.Errorf("%s %q is found: %+v", c[0], c[1], got)
		}
	}
}
