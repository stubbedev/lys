package wire

import (
	"encoding/binary"
	"testing"
)

func TestArgWalkResolvesAnUntypedNewIDToTheInterfaceItsRequestNames(t *testing.T) {
	data := make([]byte, headerSize)
	data = binary.NativeEndian.AppendUint32(data, 7)
	data = binary.NativeEndian.AppendUint32(data, uint32(len("wl_seat")+1))
	data = append(data, "wl_seat\x00"...)
	data = binary.NativeEndian.AppendUint32(data, 9)
	data = binary.NativeEndian.AppendUint32(data, 42)
	args := []Arg{{Name: "name", Type: ArgUint}, {Name: "id", Type: ArgNewID}}
	type seen struct {
		arg Arg
		id  ObjectID
	}
	var got []seen
	if err := ArgWalk(data, args, func(a Arg, off int) { got = append(got, seen{a, ObjectAt(data, off)}) }); err != nil {
		t.Fatal(err)
	}
	want := []seen{{Arg{Name: "name", Type: ArgUint}, 7}, {Arg{Name: "id", Type: ArgNewID, Interface: "wl_seat"}, 42}}
	if len(got) != len(want) {
		t.Fatalf("walked %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("argument %d walked as %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestArgWalkKeepsATypedNewIDsOwnInterface(t *testing.T) {
	data := binary.NativeEndian.AppendUint32(make([]byte, headerSize), 5)
	var got []Arg
	if err := ArgWalk(data, []Arg{{Name: "id", Type: ArgNewID, Interface: "wl_surface"}}, func(a Arg, _ int) { got = append(got, a) }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Interface != "wl_surface" {
		t.Fatalf("walked %+v, want one new_id of wl_surface", got)
	}
}
