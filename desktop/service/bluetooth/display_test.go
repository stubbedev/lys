package bluetooth

import (
	"testing"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
)

func classOf(major, minor uint32) *uint32 {
	c := major<<8 | minor<<2
	return &c
}

func TestDeviceIconFromHintAndClass(t *testing.T) {
	for _, c := range []struct {
		hint  *string
		class *uint32
		want  string
	}{
		{new("audio-headphones"), nil, symbolic.Headphones},
		{new("audio-headset"), nil, symbolic.Headphones},
		{new("audio-speakers"), nil, symbolic.Speaker},
		{new("input-keyboard"), nil, symbolic.Keyboard},
		{new("input-mouse"), nil, symbolic.Mouse},
		{new("input-gaming"), nil, symbolic.Gamepad2},
		{new("video-display"), nil, symbolic.Monitor},
		{new("phone"), nil, symbolic.Smartphone},
		{nil, classOf(MajorComputer, 0), symbolic.Monitor},
		{nil, classOf(MajorComputer, 0x03), symbolic.Laptop},
		{nil, classOf(MajorPhone, 0), symbolic.Smartphone},
		{nil, classOf(MajorAV, 0x06), symbolic.Headphones},
		{nil, classOf(MajorAV, 0x09), symbolic.TV},
		{nil, classOf(MajorAV, 0x05), symbolic.Speaker},
		{nil, classOf(MajorAV, 0x04), symbolic.Mic},
		{nil, classOf(MajorPeripheral, 0x01<<4), symbolic.Keyboard},
		{nil, classOf(MajorPeripheral, 0x02<<4), symbolic.Mouse},
		{nil, classOf(MajorPeripheral, 0x02), symbolic.Gamepad2},
		{nil, classOf(MajorWearable, 0), symbolic.Watch},
		// The hint wins over the class; an unknown hint falls through.
		{new("phone"), classOf(MajorComputer, 0), symbolic.Smartphone},
		{new("unknown-device"), classOf(MajorPhone, 0), symbolic.Smartphone},
		{nil, nil, symbolic.Bluetooth},
		{new("alien-device"), new(uint32(0xFF00)), symbolic.Bluetooth},
	} {
		if got := DeviceIcon(c.hint, c.class); got != c.want {
			t.Errorf("DeviceIcon(%v, %v) = %q, want %q", c.hint, c.class, got, c.want)
		}
	}
}

func TestFormatPasskeyPads(t *testing.T) {
	if FormatPasskey(42) != "000042" || FormatPasskey(999999) != "999999" {
		t.Error("passkeys are six zero-padded digits")
	}
}

func TestAnAudioDeviceIsKnownByItsHintOrClass(t *testing.T) {
	headset, keyboard := "audio-headset", "input-keyboard"
	av, phone := uint32(MajorAV<<8), uint32(MajorPhone<<8)
	for _, c := range []struct {
		hint  *string
		class *uint32
		want  bool
	}{
		{&headset, nil, true}, {&keyboard, &av, false}, {nil, &av, true}, {nil, &phone, false}, {nil, nil, false},
	} {
		if got := IsAudio(c.hint, c.class); got != c.want {
			t.Errorf("IsAudio(%v, %v) = %v, want %v", c.hint, c.class, got, c.want)
		}
	}
}
