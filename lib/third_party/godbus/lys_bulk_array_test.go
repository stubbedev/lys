package dbus

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"reflect"
	"testing"
)

type pixmap struct {
	W, H int32
	Data []byte
}

func decodeAllocs(t *testing.T, sig string, body []byte) float64 {
	t.Helper()
	parsed := ParseSignatureMust(sig)
	rd := bytes.NewReader(body)
	dec := newDecoder(rd, binary.LittleEndian, nil)
	return testing.AllocsPerRun(20, func() {
		rd.Reset(body)
		dec.Reset(rd, binary.LittleEndian, nil)
		if _, err := dec.Decode(parsed); err != nil {
			t.Fatal(err)
		}
	})
}

func TestByteArraysDecodeInOneAllocation(t *testing.T) {
	data := make([]byte, 256<<10)
	for i := range data {
		data[i] = byte(i * 7)
	}
	body := encodedBody(t, binary.LittleEndian, data)
	vs, err := newDecoder(bytes.NewReader(body), binary.LittleEndian, nil).Decode(ParseSignatureMust("ay"))
	if err != nil {
		t.Fatal(err)
	}
	if got := vs[0].([]byte); !bytes.Equal(got, data) {
		t.Fatal("the decoded byte array differs from the encoded one")
	}
	if allocs := decodeAllocs(t, "ay", body); allocs > 3 {
		t.Errorf("decoding a 256 KiB ay allocated %v times, want at most 3", allocs)
	}
}

func TestATrayPixmapDecodesWithoutAnAllocationPerByte(t *testing.T) {
	px := []pixmap{{W: 256, H: 256, Data: make([]byte, 256*256*4)}}
	body := encodedBody(t, binary.LittleEndian, MakeVariant(px))
	vs, err := newDecoder(bytes.NewReader(body), binary.LittleEndian, nil).Decode(ParseSignatureMust("v"))
	if err != nil {
		t.Fatal(err)
	}
	var got []pixmap
	if err := Store([]any{vs[0].(Variant).Value()}, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, px) {
		t.Fatal("the decoded pixmap differs from the encoded one")
	}
	if allocs := decodeAllocs(t, "v", body); allocs > 14 {
		t.Errorf("decoding a 256x256 pixmap allocated %v times, want at most 14", allocs)
	}
}

func TestFixedSizeArraysRoundTripInBothByteOrders(t *testing.T) {
	values := []any{
		[]int16{math.MinInt16, -1, 0, 1, math.MaxInt16},
		[]uint16{0, 1, 0x0102, math.MaxUint16},
		[]int32{math.MinInt32, -1, 0, 0x01020304, math.MaxInt32},
		[]uint32{0, 1, 0x01020304, math.MaxUint32},
		[]int64{math.MinInt64, -1, 0, 0x0102030405060708, math.MaxInt64},
		[]uint64{0, 1, 0x0102030405060708, math.MaxUint64},
		[]float64{math.Inf(-1), -1.5, 0, math.SmallestNonzeroFloat64, math.Pi},
		[]byte{0, 1, 0xff},
		[]int32{},
	}
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		for _, want := range values {
			body := encodedBody(t, order, uint8(1), want, uint8(2))
			sig := SignatureOf(uint8(1), want, uint8(2))
			vs, err := newDecoder(bytes.NewReader(body), order, nil).Decode(sig)
			if err != nil {
				t.Fatalf("%v %T: %v", order, want, err)
			}
			if !reflect.DeepEqual(vs, []any{uint8(1), want, uint8(2)}) {
				t.Errorf("%v %T: decoded %#v, want %#v", order, want, vs[1], want)
			}
		}
	}
}

func TestATruncatedByteArrayIsAFormatError(t *testing.T) {
	body := encodedBody(t, binary.LittleEndian, make([]byte, 64))
	for _, cut := range []int{len(body) - 1, 5} {
		for _, rd := range []io.Reader{bytes.NewReader(body[:cut]), io.MultiReader(bytes.NewReader(body[:cut]))} {
			_, err := newDecoder(rd, binary.LittleEndian, nil).Decode(ParseSignatureMust("ay"))
			var format FormatError
			if !errors.As(err, &format) {
				t.Errorf("an ay cut to %d bytes from a %T decoded with %v, want a FormatError", cut, rd, err)
			}
		}
	}
}

func TestAnArrayAboveTheLimitIsRefused(t *testing.T) {
	for _, sig := range []string{"ay", "ai", "ad"} {
		body := binary.LittleEndian.AppendUint32(nil, maxArrayLen+8)
		_, err := newDecoder(bytes.NewReader(body), binary.LittleEndian, nil).Decode(ParseSignatureMust(sig))
		if err != FormatError("input exceeds array size limitation") {
			t.Errorf("%s of %d bytes decoded with %v, want the size limitation", sig, maxArrayLen+8, err)
		}
	}
}

func TestAnArrayLengthBetweenElementsIsAFormatError(t *testing.T) {
	body := binary.LittleEndian.AppendUint32(nil, 6)
	body = append(body, make([]byte, 8)...)
	_, err := newDecoder(bytes.NewReader(body), binary.LittleEndian, nil).Decode(ParseSignatureMust("ai"))
	if err != FormatError("array length is not a multiple of its element size") {
		t.Errorf("an ai of 6 bytes decoded with %v", err)
	}
}
