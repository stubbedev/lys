package vp6head_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/media/vp6/vp6head"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

var (
	simple   = []byte{0x47, 0x30, 0, 10, 15, 20, 15, 20, 1, 2, 3, 4}
	advanced = []byte{0x78, 0x46, 9, 11, 9, 11, 1, 2}
	inter    = []byte{0xf8, 1, 2}
)

func withAlpha(size int, frame []byte) []byte {
	return append([]byte{byte(size >> 16), byte(size >> 8), byte(size)}, frame...)
}

func TestKeyframeStart(t *testing.T) {
	for _, c := range []struct {
		name    string
		flavour vp6head.Flavour
		packet  []byte
		want    vp6head.Key
	}{
		{"simple", vp6head.BottomUp, simple, vp6head.Key{Version: vp6head.VP60, Profile: vp6head.Simple, Width: 320, Height: 240}},
		{"advanced", vp6head.Flash, advanced, vp6head.Key{Version: vp6head.VP62, Profile: vp6head.Advanced, Width: 176, Height: 144}},
		{"alpha", vp6head.FlashAlpha, append(withAlpha(len(advanced), advanced), 9, 9), vp6head.Key{Version: vp6head.VP62, Profile: vp6head.Advanced, Width: 176, Height: 144}},
		{"a cut simple", vp6head.BottomUp, simple[:8], vp6head.Key{Version: vp6head.VP60, Profile: vp6head.Simple, Width: 320, Height: 240}},
		{"a cut alpha", vp6head.FlashAlpha, withAlpha(1000, advanced[:6]), vp6head.Key{Version: vp6head.VP62, Profile: vp6head.Advanced, Width: 176, Height: 144}},
	} {
		if got, err := c.flavour.KeyframeStart(c.packet); err != nil || got != c.want {
			t.Errorf("%s: %+v, %v, want %+v", c.name, got, err, c.want)
		}
		if !c.flavour.IsKeyframeStart(c.packet) {
			t.Errorf("%s is no keyframe", c.name)
		}
	}
}

func change(b []byte, at int, v byte) []byte {
	b = append([]byte(nil), b...)
	b[at] = v
	return b
}

func TestKeyframeStartOfWhatIsNone(t *testing.T) {
	for _, c := range []struct {
		name    string
		flavour vp6head.Flavour
		packet  []byte
		// key is set for a packet that is a keyframe, but a broken one.
		key bool
	}{
		{"nothing", vp6head.Flash, nil, false},
		{"an inter frame", vp6head.Flash, inter, false},
		{"a cut head", vp6head.Flash, advanced[:5], true},
		{"a cut head with an offset", vp6head.Flash, simple[:7], true},
		{"version 5", vp6head.Flash, change(advanced, 1, 0x2e), true},
		{"version 9", vp6head.Flash, change(advanced, 1, 0x4e), true},
		{"profile 1", vp6head.Flash, change(advanced, 1, 0x42), true},
		{"no columns", vp6head.Flash, change(advanced, 3, 0), true},
		{"no rows", vp6head.Flash, change(advanced, 2, 0), true},
		{"a partition in the head", vp6head.Flash, change(simple, 3, 7), true},
		{"a cut size of the colour", vp6head.FlashAlpha, []byte{0, 0}, false},
		{"a head past its colour", vp6head.FlashAlpha, withAlpha(5, advanced), true},
		{"no colour", vp6head.FlashAlpha, withAlpha(0, advanced), false},
	} {
		if got, err := c.flavour.KeyframeStart(c.packet); !errors.Is(err, vp6head.ErrInvalid) || got != (vp6head.Key{}) {
			t.Errorf("%s: %+v, %v", c.name, got, err)
		}
		if got := c.flavour.IsKeyframeStart(c.packet); got != c.key {
			t.Errorf("%s: a keyframe is %v", c.name, got)
		}
	}
}

func TestParseSplitsTheFrame(t *testing.T) {
	key := vp6head.Key{Version: vp6head.VP62, Profile: vp6head.Advanced, Width: 176, Height: 144}
	for _, c := range []struct {
		name          string
		frame         []byte
		before        vp6head.Key
		quantizer     uint8
		first, second int
	}{
		{"simple keyframe", simple, vp6head.Key{}, 0x23, 2, 2},
		{"advanced keyframe", advanced, key, 60, 2, -1},
		{"inter frame", inter, key, 60, 2, -1},
		{"inter frame of two partitions", []byte{0xf9, 0, 5, 1, 2, 3}, key, 60, 2, 1},
		{"simple inter frame", []byte{0xf8, 0, 4, 1, 2, 3}, vp6head.Key{Profile: vp6head.Simple}, 60, 1, 2},
	} {
		h, err := vp6head.Parse(c.frame, c.before)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		second := len(h.Second)
		if h.Second == nil {
			second = -1
		}
		if h.Quantizer != c.quantizer || len(h.First) != c.first || second != c.second {
			t.Errorf("%s: %+v", c.name, h)
		}
		if !h.Keyframe && h.Key != c.before {
			t.Errorf("%s: key %+v, not that before", c.name, h.Key)
		}
	}
	for _, frame := range [][]byte{nil, {0xf9}, {0xf9, 0}, {0xf9, 0, 2, 1}} {
		if _, err := vp6head.Parse(frame, key); !errors.Is(err, vp6head.ErrInvalid) {
			t.Errorf("%x: %v", frame, err)
		}
	}
}

func TestParseNeedsTheWholeFrame(t *testing.T) {
	if _, err := vp6head.Parse(change(simple, 3, 13), vp6head.Key{}); !errors.Is(err, vp6head.ErrInvalid) {
		t.Errorf("a second partition past the end: %v", err)
	}
}

func TestFrameIsTheColour(t *testing.T) {
	for _, c := range []struct {
		name    string
		flavour vp6head.Flavour
		packet  []byte
		want    []byte
		err     error
	}{
		{"flash", vp6head.Flash, inter, inter, nil},
		{"alpha", vp6head.FlashAlpha, append(withAlpha(len(inter), inter), 9), inter, nil},
		{"an empty packet", vp6head.FlashAlpha, nil, nil, nil},
		{"a cut size", vp6head.FlashAlpha, []byte{0, 0}, nil, vp6head.ErrInvalid},
		{"colour past the end", vp6head.FlashAlpha, withAlpha(len(inter)+1, inter), nil, vp6head.ErrInvalid},
	} {
		if got, err := c.flavour.Frame(c.packet); !errors.Is(err, c.err) || !bytes.Equal(got, c.want) {
			t.Errorf("%s: %x, %v", c.name, got, err)
		}
	}
}

func TestFlavourOfAFourCC(t *testing.T) {
	for code, want := range map[string]vp6head.Flavour{
		"VP60": vp6head.BottomUp, "VP61": vp6head.BottomUp, "VP62": vp6head.BottomUp,
		"VP6F": vp6head.Flash, "FLV4": vp6head.Flash, "VP6A": vp6head.FlashAlpha,
	} {
		if got, ok := vp6head.FlavourOf(code); !ok || got != want {
			t.Errorf("%s: %d, %v", code, got, ok)
		}
	}
	for _, code := range []string{"", "VP50", "VP63", "vp62", "VP80"} {
		if got, ok := vp6head.FlavourOf(code); ok {
			t.Errorf("%q: %d", code, got)
		}
	}
	for flavour, want := range map[vp6head.Flavour]string{vp6head.BottomUp: "VP62", vp6head.Flash: "VP6F", vp6head.FlashAlpha: "VP6A"} {
		if got := flavour.FourCC(); got != want {
			t.Errorf("flavour %d: %s, want %s", flavour, got, want)
		}
	}
}

func TestReadingAHeadAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	if n := testbuild.AllocsPerRun(10, func() {
		if _, err := vp6head.Flash.KeyframeStart(simple); err != nil || !vp6head.Flash.IsKeyframeStart(advanced) {
			t.Error(err)
		}
	}); n != 0 {
		t.Errorf("%v allocations", n)
	}
}
