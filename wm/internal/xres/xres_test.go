package xres

import (
	"encoding/binary"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/wm/third_party/xgb"
)

func reply(values ...[]uint32) []byte {
	buf := make([]byte, replyHeader)
	buf[0] = 1
	xgb.Put32(buf[8:], uint32(len(values)))
	for _, v := range values {
		for _, w := range v {
			buf = binary.LittleEndian.AppendUint32(buf, w)
		}
	}
	return buf
}

func TestEveryClientIsListedOnceWithTheProcessIdWhereTheServerKnowsIt(t *testing.T) {
	got, err := parseClientIDs(reply(
		[]uint32{0x0, maskClientXID, 0},
		[]uint32{0x200000, maskClientXID, 0},
		[]uint32{0x200000, maskLocalClientPID, 4, 1234},
		[]uint32{0x400000, maskClientXID, 0},
	))
	if err != nil {
		t.Fatal(err)
	}
	if want := []Client{{Base: 0}, {Base: 0x200000, Pid: 1234}, {Base: 0x400000}}; !slices.Equal(got, want) {
		t.Fatalf("clients %+v, want %+v", got, want)
	}
}

func TestAReplyCutShortOrAnsweringWhatWasNotAskedIsAnError(t *testing.T) {
	for name, c := range map[string]struct {
		buf  []byte
		want string
	}{
		"no header":        {[]byte{1, 0, 0, 0}, "want at least 32"},
		"a value cut off":  {reply([]uint32{0x200000, maskLocalClientPID, 4})[:replyHeader+12], "holds 4 value bytes, 0 are left"},
		"one id missing":   {reply([]uint32{0x200000, maskClientXID, 0}, []uint32{})[:replyHeader+12], "client id 2 of 2 is cut off"},
		"a short pid":      {reply([]uint32{0x200000, maskLocalClientPID, 8, 1, 2}), "is 8 bytes, want 4"},
		"an unasked mask":  {reply([]uint32{0x200000, 1 << 4, 0}), "which was not asked"},
		"an uneven length": {reply([]uint32{0x200000, maskClientXID, 3, 0}), "holds 3 value bytes"},
	} {
		if got, err := parseClientIDs(c.buf); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: clients %+v, error %v, want an error saying %q", name, got, err, c.want)
		}
	}
}
