package xdamage

import (
	"image"
	"testing"

	"github.com/stubbedev/lys/wm/third_party/xgb"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

func TestADamageNotifyDecodesWhatItEncodes(t *testing.T) {
	want := Notify{Sequence: 7, Drawable: xproto.Drawable(0x600001), Damage: 0x200009, Geometry: image.Rect(3, -4, 35, 28)}
	got, ok := xgb.NewExtEventFuncs[extension][0](want.Bytes()).(Notify)
	if !ok || got != want {
		t.Fatalf("decoded %+v, want %+v", got, want)
	}
}

func TestABadDamageErrorNamesTheDamage(t *testing.T) {
	buf := make([]byte, 32)
	xgb.Put16(buf[2:], 9)
	xgb.Put32(buf[4:], 0x200009)
	err, ok := xgb.NewExtErrorFuncs[extension][0](buf).(Error)
	if !ok || err.SequenceId() != 9 || err.BadId() != 0x200009 || err.Error() != "bad DAMAGE 0x200009" {
		t.Fatalf("decoded %#v", err)
	}
}
