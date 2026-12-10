package tables

import (
	"encoding/binary"
	"slices"
	"testing"
)

func lysFvarTable(instanceSize uint16, records ...[]byte) []byte {
	head := make([]byte, 16)
	binary.BigEndian.PutUint16(head[0:], 1)
	binary.BigEndian.PutUint16(head[4:], 16)
	binary.BigEndian.PutUint16(head[6:], 2)
	binary.BigEndian.PutUint16(head[8:], 1)
	binary.BigEndian.PutUint16(head[10:], 20)
	binary.BigEndian.PutUint16(head[12:], uint16(len(records)))
	binary.BigEndian.PutUint16(head[14:], instanceSize)
	axis := []byte{'w', 'g', 'h', 't', 0, 100, 0, 0, 1, 144, 0, 0, 3, 132, 0, 0, 0, 0, 1, 0}
	return slices.Concat(append([][]byte{head, axis}, records...)...)
}

func lysInstance(subfamily uint16, wght int16, postScript ...uint16) []byte {
	r := binary.BigEndian.AppendUint16(nil, subfamily)
	r = append(r, 0, 0)
	r = binary.BigEndian.AppendUint32(r, uint32(int32(wght))<<16)
	for _, id := range postScript {
		r = binary.BigEndian.AppendUint16(r, id)
	}
	return r
}

func TestFvarInstancesAreReadAtTheirRecordSize(t *testing.T) {
	for _, tc := range []struct {
		name    string
		size    uint16
		records [][]byte
		ps      []uint16
	}{
		{"with PostScript names", 10, [][]byte{lysInstance(256, 300, 300), lysInstance(257, 700, 301)}, []uint16{300, 301}},
		{"without PostScript names", 8, [][]byte{lysInstance(256, 300), lysInstance(257, 700)}, []uint16{0, 0}},
	} {
		fvar, _, err := ParseFvar(lysFvarTable(tc.size, tc.records...))
		if err != nil {
			t.Fatalf("%s: ParseFvar: %v", tc.name, err)
		}
		if len(fvar.Instances) != 2 {
			t.Fatalf("%s: %d instances, want 2", tc.name, len(fvar.Instances))
		}
		for i, want := range []struct {
			subfamily uint16
			wght      float32
		}{{256, 300}, {257, 700}} {
			got := fvar.Instances[i]
			if got.SubfamilyNameID != want.subfamily || !slices.Equal(got.Coordinates, []float32{want.wght}) || got.PostScriptNameID != tc.ps[i] {
				t.Errorf("%s: instance %d is name %d at %v, PostScript name %d; want name %d at wght %v, PostScript name %d",
					tc.name, i, got.SubfamilyNameID, got.Coordinates, got.PostScriptNameID, want.subfamily, want.wght, tc.ps[i])
			}
		}
	}
}

func TestFvarRejectsInstancesSmallerThanTheirCoordinates(t *testing.T) {
	if _, _, err := ParseFvar(lysFvarTable(7, lysInstance(256, 300)[:7])); err == nil {
		t.Error("an fvar whose 7-byte instance records cannot hold one axis's coordinates parses")
	}
	if _, _, err := ParseFvar(lysFvarTable(10, lysInstance(256, 300, 300)[:9])); err == nil {
		t.Error("an fvar cut inside its last instance parses")
	}
}
