package dbus

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/testbuild"
)

type wireValue struct {
	value any
	// digest is of what the encoder this one replaced made of value in
	// both byte orders after zero to seven bytes, so at every alignment.
	digest string
}

type wireStruct struct {
	B       byte
	skipped int
	Tagged  string `dbus:"-"`
	T       uint64
	V       Variant
	D       map[string][]int16
}

// wireValues have one encoding each: a dict among them has one entry at
// most, as the entries of a dict have no order.
func wireValues() []wireValue {
	fd, text := UnixFD(5), "pointed at"
	return []wireValue{
		{byte(7), "84d7d31ef3da3e41"},
		{true, "26d7160717bfe2f2"},
		{false, "81c611f35bff7949"},
		{int16(-2), "ae711a183ff918df"},
		{uint16(0x0102), "4dc87257d6d245c2"},
		{int32(-3), "68d8f6f4a55d6f35"},
		{uint32(0x01020304), "c92b58e13f9803d9"},
		{int(-4), "72519bdc5c40cd06"},
		{uint(5), "30bfd510c9cfa70f"},
		{int64(-6), "a8d5461ef89572cb"},
		{uint64(0x0102030405060708), "c7fc420313db8aa6"},
		{1.5, "fc7434f3823aa996"},
		{"", "b393978842a0fa3d"},
		{"grüße", "2941661f4d09c9d6"},
		{ObjectPath("/a/b_1"), "0b719955455352e2"},
		{Signature{}, "10eef285deef7a4b"},
		{Signature{"a{sv}"}, "3cb18fec7b6440ce"},
		{fd, "81c611f35bff7949"},
		{UnixFDIndex(3), "d1c934b17fc238e0"},
		{&text, "830bf8403c319b46"},
		{&fd, "81c611f35bff7949"},
		{[]byte{1, 2, 3}, "b0e8e95b50152fc6"},
		{[]byte{}, "81c611f35bff7949"},
		{[3]byte{1, 2, 3}, "b0e8e95b50152fc6"},
		{[2]uint64{1, 2}, "e9d611f842d07eca"},
		{[]bool{true, false}, "e10f26ba26c9f9c1"},
		{[]int16{1, 2, 3}, "2cb7435ef16b2fbb"},
		{[]uint64{}, "86d2cf5b090f43ee"},
		{[]float64{1.5}, "01a81dee3ee4e1c9"},
		{[]string{"a", "", "bcd"}, "5fb4fb78a4fc1831"},
		{[]string{}, "81c611f35bff7949"},
		{[]ObjectPath{"/", "/a"}, "eaedf738cf8a1908"},
		{[]Signature{{"s"}, {"as"}}, "55420199bb2593be"},
		{[]UnixFD{5, 7}, "7425d1a82c05652a"},
		{[][]byte{{1}, {}, {2, 3}}, "b17b7f8033afd472"},
		{[][]uint64{{}, {1}}, "69a6ce807c9eba95"},
		{[]wireStruct{}, "86d2cf5b090f43ee"},
		{wireStruct{B: 1, Tagged: "left out", T: 2, V: MakeVariant("v"), D: map[string][]int16{"k": {1, 2}}}, "3290a389a11296ea"},
		{[]wireStruct{{V: MakeVariant(byte(1))}, {V: MakeVariant([]uint64{})}}, "ac34705586876e51"},
		{map[string]Variant{}, "86d2cf5b090f43ee"},
		{map[string]Variant{"k": MakeVariant(uint64(1))}, "552a981b4f401d28"},
		{map[byte]uint64{1: 2}, "bd89c06758ff31d8"},
		{map[bool]string{true: "a"}, "b7688a2c00ba9b9c"},
		{map[Signature]ObjectPath{{"s"}: "/a"}, "63a0741751718503"},
		{map[string]map[string]Variant{"i": {"p": MakeVariant([]string{"a"})}}, "978c032a5c73a290"},
		{map[string][]UnixFD{"fds": {5, 7}}, "421532f73ca1d682"},
		{MakeVariant(byte(1)), "8843694fa76df6ba"},
		{MakeVariant(uint64(1)), "8bdd2d9e56e4fb4c"},
		{MakeVariant(MakeVariant(MakeVariant("deep"))), "525f70b938440e58"},
		{MakeVariant(map[string]Variant{"fd": MakeVariant(fd)}), "f7085c5c44d7ed3c"},
		{[]Variant{MakeVariant(byte(1)), MakeVariant(uint64(1)), MakeVariant([]byte{})}, "7ea8a671c917401b"},
		{[]any{byte(1), "s", uint64(2)}, "0b81b1870101ac67"},
		{map[string]any{"k": []string{"a"}}, "9a54cb30e11853ea"},
		{MakeVariantWithSignature([]any{"s", uint64(1)}, Signature{"(st)"}), "5501ebb317ae8eee"},
		{MakeVariantWithSignature([][]any{{byte(1), []any{"s"}}, {byte(2), []any{"t"}}}, Signature{"a(y(s))"}), "61722eaaee035e31"},
		{MakeVariantWithSignature([][]any{}, Signature{"a(ii)"}), "b0f7ceed3f87966f"},
		{MakeVariantWithSignature(map[string][]any{"k": {int32(1), MakeVariant("v")}}, Signature{"a{s(iv)}"}), "0a3ad724bb83c5bf"},
	}
}

func bothOrders() []byteOrder { return []byteOrder{binary.LittleEndian, binary.BigEndian} }

func digestAtEveryAlignment(t *testing.T, value any) string {
	t.Helper()
	sum := sha256.New()
	for _, order := range bothOrders() {
		for offset := range 8 {
			before := make([]any, offset, offset+1)
			for i := range before {
				before[i] = byte(0)
			}
			sum.Write(encodedBody(t, order, append(before, value)...))
		}
	}
	return hex.EncodeToString(sum.Sum(nil)[:8])
}

// TestTheWireFormStaysAsItWas compares every kind of value with what the
// encoder made of it before it appended to one buffer.
func TestTheWireFormStaysAsItWas(t *testing.T) {
	for _, wire := range wireValues() {
		if got := digestAtEveryAlignment(t, wire.value); got != wire.digest {
			t.Errorf("%T %#v encodes differently than it did: digest %s, want %s", wire.value, wire.value, got, wire.digest)
		}
	}
}

// propertiesChanged is the signal a media player sends when a track
// starts.
func propertiesChanged() *Message {
	body := []any{
		"org.mpris.MediaPlayer2.Player",
		map[string]Variant{
			"PlaybackStatus": MakeVariant("Playing"),
			"Volume":         MakeVariant(0.5),
			"Metadata": MakeVariant(map[string]Variant{
				"xesam:title":  MakeVariant("Song"),
				"xesam:artist": MakeVariant([]string{"A"}),
				"mpris:length": MakeVariant(int64(1)),
			}),
		},
		[]string{},
	}
	return &Message{Type: TypeSignal, serial: 7, Headers: map[HeaderField]Variant{
		FieldPath:      MakeVariant(ObjectPath("/org/mpris/MediaPlayer2")),
		FieldInterface: MakeVariant("org.freedesktop.DBus.Properties"),
		FieldMember:    MakeVariant("PropertiesChanged"),
		FieldSender:    MakeVariant(":1.42"),
		FieldSignature: MakeVariant(SignatureOf(body...)),
	}, Body: body}
}

func boolReply() *Message {
	return &Message{Type: TypeMethodReply, serial: 7, Headers: map[HeaderField]Variant{
		FieldReplySerial: MakeVariant(uint32(3)),
		FieldSender:      MakeVariant(":1.42"),
		FieldDestination: MakeVariant(":1.43"),
		FieldSignature:   MakeVariant(SignatureOf(true)),
	}, Body: []any{true}}
}

// fdSignal is a signal whose body is the given descriptors and a string.
func fdSignal(note string, fds ...UnixFD) *Message {
	body := []any{note, fds}
	return &Message{Type: TypeSignal, serial: 9, Headers: map[HeaderField]Variant{
		FieldPath:      MakeVariant(ObjectPath("/x")),
		FieldInterface: MakeVariant("a.b"),
		FieldMember:    MakeVariant("M"),
		FieldSignature: MakeVariant(SignatureOf(body...)),
	}, Body: body}
}

// The header fields are in the order of their codes and the body's
// descriptors are counted in the last of them, without a second encoding
// and whatever the caller's headers say of them, which stay as they were.
func TestAMessageIsLaidOutByTheSpecification(t *testing.T) {
	for _, tc := range []struct {
		name     string
		msg      *Message
		declared []byte
		fds      []int
	}{
		{name: "a reply without descriptors", msg: boolReply()},
		{name: "a signal without descriptors", msg: fdSignal("s"), declared: nil},
		{name: "a signal with two", msg: fdSignal("s", 5, 7), declared: []byte{9, 1, 'u', 0, 2, 0, 0, 0}, fds: []int{5, 7}},
		{name: "a signal with one its headers miscount", msg: func() *Message {
			msg := fdSignal("s", 5)
			msg.Headers[FieldUnixFDs] = MakeVariant(uint32(3))
			return msg
		}(), declared: []byte{9, 1, 'u', 0, 1, 0, 0, 0}, fds: []int{5}},
		{name: "headers declaring one the body lacks", msg: func() *Message {
			msg := boolReply()
			msg.Headers[FieldUnixFDs] = MakeVariant(uint32(1))
			return msg
		}(), declared: []byte{9, 1, 'u', 0, 1, 0, 0, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			headers := maps.Clone(tc.msg.Headers)
			body := encodedBody(t, binary.LittleEndian, tc.msg.Body...)
			var fields []byte
			for _, field := range slices.Sorted(maps.Keys(headers)) {
				if field == FieldUnixFDs {
					continue
				}
				fields = append(fields, make([]byte, padding(len(fields), 8))...)
				fields = append(fields, encodedField(t, field, headers[field])...)
			}
			if tc.declared != nil {
				fields = append(fields, make([]byte, padding(len(fields), 8))...)
				fields = append(fields, tc.declared...)
			}
			want := []byte{'l', byte(tc.msg.Type), 0, protoVersion}
			want = binary.LittleEndian.AppendUint32(want, uint32(len(body)))
			want = binary.LittleEndian.AppendUint32(want, tc.msg.serial)
			want = binary.LittleEndian.AppendUint32(want, uint32(len(fields)))
			want = append(want, fields...)
			want = append(want, make([]byte, padding(len(want), 8))...)
			want = append(want, body...)

			var got bytes.Buffer
			fds, err := tc.msg.EncodeToWithFDs(&got, binary.LittleEndian)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Bytes(), want) {
				t.Errorf("encoded as\n%x, want\n%x", got.Bytes(), want)
			}
			if !slices.Equal(fds, tc.fds) {
				t.Errorf("descriptors %v, want %v", fds, tc.fds)
			}
			if !maps.EqualFunc(tc.msg.Headers, headers, func(a, b Variant) bool { return a == b }) {
				t.Errorf("encoding changed the message's headers to %v, from %v", tc.msg.Headers, headers)
			}
		})
	}
}

// encodedField is one header field on its own, which starts aligned.
func encodedField(t *testing.T, field HeaderField, value Variant) []byte {
	t.Helper()
	return encodedBody(t, binary.LittleEndian, byte(field), value)
}

// drain reads what the transport sends until its end closes.
func drain(r io.Reader) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = io.Copy(io.Discard, r)
	}()
	return done
}

func TestSendingAMessageAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	for name, msg := range map[string]*Message{"PropertiesChanged": propertiesChanged(), "a boolean reply": boolReply()} {
		transport, peer := transportPair(t)
		drained := drain(peer)
		send := func() {
			if err := transport.SendMessage(msg); err != nil {
				t.Error(err)
			}
		}
		if got := testbuild.AllocatedAfter(func() {
			for range 100 {
				send()
			}
		}, send); got.Mallocs != 0 {
			t.Errorf("sending %s allocated %d times, %d bytes; want none", name, got.Mallocs, got.Bytes)
		}
		if err := transport.Close(); err != nil {
			t.Error(err)
		}
		<-drained
	}
}

func TestTheSendBufferOfALargeMessageIsGivenBack(t *testing.T) {
	transport, peer := transportPair(t)
	drained := drain(peer)
	large := boolReply()
	large.Body = []any{make([]byte, 1<<20)}
	large.Headers[FieldSignature] = MakeVariant(SignatureOf(large.Body...))
	for _, msg := range []*Message{boolReply(), large} {
		if err := transport.SendMessage(msg); err != nil {
			t.Fatal(err)
		}
	}
	if kept := cap(transport.enc.buf); kept > encoderKeeps {
		t.Errorf("the transport keeps %d bytes after a 1 MiB message, want at most %d", kept, encoderKeeps)
	}
	if err := transport.Close(); err != nil {
		t.Error(err)
	}
	<-drained
}

// A message that does not encode sends no byte, and the next one is whole.
func TestAMessageThatDoesNotEncodeLeavesTheConnectionUsable(t *testing.T) {
	transport, peer := transportPair(t)
	for name, body := range map[string][]any{
		"a string that is not text":   {"good", "bad\xff"},
		"a string holding a NUL":      {"a\x00b"},
		"an invalid path in a dict":   {map[string]ObjectPath{"k": "nowhere"}},
		"a struct of too few fields":  {MakeVariantWithSignature([]any{"s"}, Signature{"(ss)"})},
		"a struct of too many fields": {MakeVariantWithSignature([]any{"s", "s"}, Signature{"(s)"})},
		"a nil":                       {nil},
		"a channel":                   {make(chan int)},
	} {
		msg := boolReply()
		msg.Body = body
		if err := transport.SendMessage(msg); err == nil {
			t.Errorf("%s was sent", name)
		}
	}
	missing := boolReply()
	delete(missing.Headers, FieldReplySerial)
	if err := transport.SendMessage(missing); err != InvalidMessageError("missing required header") {
		t.Errorf("a reply to no call: %v", err)
	}
	if err := transport.SendMessage(boolReply()); err != nil {
		t.Fatal(err)
	}
	if err := transport.Close(); err != nil {
		t.Fatal(err)
	}
	sent, err := io.ReadAll(peer)
	if err != nil {
		t.Fatal(err)
	}
	var want bytes.Buffer
	if err := boolReply().EncodeTo(&want, nativeEndian()); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(sent, want.Bytes()) {
		t.Errorf("the peer received\n%x, want only the message that encodes\n%x", sent, want.Bytes())
	}
}

func TestAnArrayPastTheLimitIsNotEncoded(t *testing.T) {
	large := strings.Repeat("a", maxArrayLen/2)
	for _, v := range []any{
		make([]byte, maxArrayLen+1),
		[]string{large, large},
		map[string]string{"a": large, "b": large},
	} {
		if err := newEncoder(binary.LittleEndian).Encode(v); err != FormatError("input exceeds array size limitation") {
			t.Errorf("a %T of more than %d bytes encodes with %v", v, maxArrayLen, err)
		}
	}
}

func TestDescriptorsNeedATransportThatPassesThem(t *testing.T) {
	transport, _ := transportPair(t)
	transport.hasUnixFDs = false
	pipe := pipes(t, 1)
	if err := transport.SendMessage(fdSignal("s", UnixFD(pipe[0]))); err == nil {
		t.Error("a descriptor was sent on a connection that did not negotiate passing them")
	}
	if err := (genericTransport{transport}).SendMessage(fdSignal("s", UnixFD(pipe[0]))); err == nil {
		t.Error("a descriptor was sent on a transport that cannot pass one")
	}
}

// A message with descriptors that is larger than the socket's buffer goes
// out whole, its descriptors once: upstream sent the part that fit.
func TestALargeMessageWithDescriptorsGoesOutWhole(t *testing.T) {
	transport, peer := transportPair(t)
	if err := transport.SetWriteBuffer(4 << 10); err != nil {
		t.Fatal(err)
	}
	pipe := pipes(t, 1)
	msg := fdSignal(strings.Repeat("a", 1<<20), UnixFD(pipe[0]))
	var want bytes.Buffer
	if err := msg.EncodeTo(&want, nativeEndian()); err != nil {
		t.Fatal(err)
	}
	sent := make(chan error, 1)
	go func() { sent <- errors.Join(transport.SendMessage(msg), transport.Close()) }()
	if err := peer.SetReadDeadline(time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	var got, oob []byte
	data, control := make([]byte, 64<<10), make([]byte, 256)
	for {
		n, oobn, _, _, err := peer.ReadMsgUnix(data, control)
		got, oob = append(got, data[:n]...), append(oob, control[:oobn]...)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want.Bytes()) {
		t.Errorf("%d bytes arrived, want the message's %d", len(got), want.Len())
	}
	controls, err := syscall.ParseSocketControlMessage(oob)
	if err != nil || len(controls) != 1 {
		t.Fatalf("%d control messages arrived, %v; want one", len(controls), err)
	}
	fds, err := syscall.ParseUnixRights(&controls[0])
	if err != nil || len(fds) != 1 {
		t.Fatalf("descriptors %v arrived, %v; want one", fds, err)
	}
	if !samePipe(t, fds[0], pipe[0]) {
		t.Error("the descriptor that arrived is not the one sent")
	}
	if err := os.NewFile(uintptr(fds[0]), "received").Close(); err != nil {
		t.Error(err)
	}
}
