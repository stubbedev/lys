package nal

import (
	"bytes"
	"testing"
)

func TestAVCRecordLeavesOutWhatItCannotHold(t *testing.T) {
	set := []byte{0x67, 1}
	b, err := AVCRecord(&H264SPS{ProfileIdc: 66, LevelIdc: 30}, append([][]byte{nil}, repeated(set, 40)...), [][]byte{nil, {0x68}, nil})
	if err != nil {
		t.Fatal(err)
	}
	want := append([]byte{1, 66, 0, 30, 0xff, 0xe0 | 31}, bytes.Repeat([]byte{0, 2, 0x67, 1}, 31)...)
	if want = append(want, 1, 0, 1, 0x68); !bytes.Equal(b, want) {
		t.Errorf("record\n got %x\nwant %x", b, want)
	}
}

func TestARecordRefusesAParameterSetPastItsLengthField(t *testing.T) {
	long := make([]byte, MaxParameterSet+1)
	if _, err := AVCRecord(&H264SPS{}, [][]byte{long}, nil); err == nil {
		t.Error("an avcC took an SPS of 65536 bytes")
	}
	if _, err := HEVCRecord(&HEVCSPS{}, make([]byte, 20), nil, nil, [][]byte{long}); err == nil {
		t.Error("an hvcC took a PPS of 65536 bytes")
	}
	for _, short := range [][]byte{nil, {0x42}, {0x42, 1, 1}} {
		if _, err := HEVCRecord(&HEVCSPS{}, short, nil, nil, nil); err == nil {
			t.Errorf("an hvcC took an SPS of %d bytes", len(short))
		}
	}
}

func repeated(set []byte, n int) [][]byte {
	sets := make([][]byte, n)
	for i := range sets {
		sets[i] = set
	}
	return sets
}
