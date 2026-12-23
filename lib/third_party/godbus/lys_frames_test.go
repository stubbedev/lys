package dbus

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
	"golang.org/x/sys/unix"
)

func wireBytes(t testing.TB, msg *Message) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := msg.EncodeTo(&buf, nativeEndian()); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// smallReads is a socket read at most limit bytes at a time, and counts
// the reads.
type smallReads struct {
	*net.UnixConn
	limit, reads int
}

func (r *smallReads) ReadMsgUnix(b, oob []byte) (n, oobn, flags int, addr *net.UnixAddr, err error) {
	r.reads++
	return r.UnixConn.ReadMsgUnix(b[:min(len(b), r.limit)], oob)
}

// arrival is what one read returns.
type arrival struct {
	data  []byte
	fds   []int
	flags int
}

// arrivals are reads made up by a test, then the end of the stream.
type arrivals struct{ left []arrival }

func (r *arrivals) ReadMsgUnix(b, oob []byte) (n, oobn, flags int, addr *net.UnixAddr, err error) {
	if len(r.left) == 0 {
		return 0, 0, 0, nil, io.EOF
	}
	a := &r.left[0]
	n = copy(b, a.data)
	a.data = a.data[n:]
	if len(a.fds) != 0 {
		oobn = copy(oob, syscall.UnixRights(a.fds...))
	}
	a.fds, flags, a.flags = nil, a.flags, 0
	if len(a.data) == 0 {
		r.left = r.left[1:]
	}
	return n, oobn, flags, nil, nil
}

func transportOver(conn messageReader) *unixTransport {
	transport := newUnixTransportOn(nil)
	transport.frames = newFrameReader(conn)
	transport.hasUnixFDs = true
	return transport
}

func arriving(as ...arrival) *unixTransport { return transportOver(&arrivals{left: as}) }

// newFDs are n descriptors of their own, for a made up read to pass.
func newFDs(t testing.TB, n int) []int {
	t.Helper()
	fds := make([]int, n)
	for i := range fds {
		fd, err := unix.Open("/dev/null", unix.O_RDONLY|unix.O_CLOEXEC, 0)
		if err != nil {
			t.Fatal(err)
		}
		fds[i] = fd
	}
	return fds
}

func requireOpen(t testing.TB, want int, when string) {
	t.Helper()
	if got := openDescriptors(t); got != want {
		t.Errorf("%d descriptors open %s, want %d", got, when, want)
	}
}

func textSignal(text string) *Message {
	msg := propertiesChanged()
	msg.Body = []any{text}
	msg.Headers[FieldSignature] = MakeVariant(SignatureOf(text))
	return msg
}

// mixedMessages are messages of every size a buffer meets: several to a
// buffer, one that crosses its end, and one far larger than it.
func mixedMessages() []*Message {
	sized := func(n int) *Message {
		return textSignal(strings.Repeat("a", n))
	}
	return []*Message{
		propertiesChanged(), boolReply(), sized(3 << 10), propertiesChanged(), sized(receiveBufferLen),
		boolReply(), sized(300 << 10), boolReply(), propertiesChanged(),
	}
}

func requireMessages(t *testing.T, transport *unixTransport, want []*Message) {
	t.Helper()
	for i, w := range want {
		got, err := transport.ReadMessage()
		if err != nil {
			t.Fatalf("message %d: %v", i, err)
		}
		if !reflect.DeepEqual(got, w) {
			t.Fatalf("message %d is %.300s, want %.300s", i, fmt.Sprintf("%#v", got), fmt.Sprintf("%#v", w))
		}
	}
	if msg, err := transport.ReadMessage(); err != io.EOF {
		t.Fatalf("after the last message: %#v, %v; want the end", msg, err)
	}
}

// A connection's messages are the same wherever its reads end.
func TestMessagesDecodeTheSameWhereverReadsEnd(t *testing.T) {
	short := []*Message{boolReply(), propertiesChanged(), boolReply()}
	var stream []byte
	for _, msg := range short {
		stream = append(stream, wireBytes(t, msg)...)
	}
	for cut := range len(stream) + 1 {
		as := []arrival{{data: stream[:cut]}, {data: stream[cut:]}}
		requireMessages(t, arriving(slices.DeleteFunc(as, func(a arrival) bool { return len(a.data) == 0 })...), short)
	}
	mixed := mixedMessages()
	stream = nil
	for _, msg := range mixed {
		stream = append(stream, wireBytes(t, msg)...)
	}
	for _, length := range []int{500, receiveBufferLen - 1, receiveBufferLen, receiveBufferLen + 1, readChunk, len(stream)} {
		var as []arrival
		for chunk := range slices.Chunk(stream, length) {
			as = append(as, arrival{data: chunk})
		}
		requireMessages(t, arriving(as...), mixed)
	}
}

func TestABurstOfMessagesTakesFewReads(t *testing.T) {
	transport, peer := transportPair(t)
	reads := &smallReads{UnixConn: transport.UnixConn, limit: 1 << 30}
	transport.frames = newFrameReader(reads)
	const messages = 200
	burst := bytes.Repeat(wireBytes(t, boolReply()), messages)
	if _, err := peer.Write(burst); err != nil {
		t.Fatal(err)
	}
	for i := range messages {
		if msg, err := transport.ReadMessage(); err != nil || !reflect.DeepEqual(msg, boolReply()) {
			t.Fatalf("message %d: %#v, %v", i, msg, err)
		}
	}
	if most := len(burst)/(receiveBufferLen-fixedHeaderLen) + 1; reads.reads > most {
		t.Errorf("%d messages in %d bytes took %d reads, want at most %d", messages, len(burst), reads.reads, most)
	}
}

// sentMessage is a message a peer writes: its bytes and the descriptors
// attached to the write.
type sentMessage struct {
	data []byte
	fds  []int
}

func noteOf(i int) string { return fmt.Sprint("message ", i) }

// TestDescriptorsStayWithTheirMessage writes messages with descriptors back
// to back with ones without, each cut in two at every point, with the
// descriptors on either part, and reads them in pieces of every size, all
// of them queued so that the kernel glues what it can.
func TestDescriptorsStayWithTheirMessage(t *testing.T) {
	counts := []int{0, 2, 0, 0, 1, 1, 0, 3, 0}
	total := 0
	for _, n := range counts {
		total += n
	}
	pipe := pipes(t, total)
	var sent []sentMessage
	next := 0
	for i, n := range counts {
		fds := pipe[next : next+n]
		next += n
		named := make([]UnixFDIndex, n)
		for j := range named {
			named[j] = UnixFDIndex(j)
		}
		sent = append(sent, sentMessage{data: frame(t, uint32(n), "sah", noteOf(i), named), fds: fds})
	}
	exchange := func(t *testing.T, cut, limit int, withLast bool) {
		t.Helper()
		transport, peer := transportPair(t)
		transport.frames = newFrameReader(&smallReads{UnixConn: transport.UnixConn, limit: limit})
		before := openDescriptors(t)
		for _, msg := range sent {
			parts := []sentMessage{{data: msg.data[:cut]}, {data: msg.data[cut:]}}
			if withLast || cut == 0 {
				parts[1].fds = msg.fds
			} else {
				parts[0].fds = msg.fds
			}
			for _, part := range parts {
				var oob []byte
				if len(part.fds) != 0 {
					oob = syscall.UnixRights(part.fds...)
				}
				if len(part.data) == 0 {
					continue
				}
				if n, _, err := peer.WriteMsgUnix(part.data, oob, nil); err != nil || n != len(part.data) {
					t.Fatalf("write %d bytes: %d, %v", len(part.data), n, err)
				}
			}
		}
		next := 0
		for i, n := range counts {
			msg, err := transport.ReadMessage()
			if err != nil {
				t.Fatalf("message %d: %v", i, err)
			}
			if msg.Body[0] != noteOf(i) {
				t.Fatalf("message %d says it is %v", i, msg.Body[0])
			}
			var got []UnixFD
			if n != 0 {
				got = msg.Body[1].([]UnixFD)
			}
			if len(got) != n {
				t.Fatalf("message %d came with %v, want %d descriptors", i, got, n)
			}
			for j, fd := range got {
				if !samePipe(t, int(fd), pipe[next+j]) {
					t.Errorf("descriptor %d of message %d is another message's", j, i)
				}
			}
			next += n
			if err := CloseFDs(msg.Body); err != nil {
				t.Error(err)
			}
		}
		requireOpen(t, before, "once every message's are closed")
		if err := errors.Join(peer.Close(), transport.Close()); err != nil {
			t.Error(err)
		}
	}
	length := len(sent[0].data)
	for cut := range length {
		for _, withLast := range []bool{false, true} {
			exchange(t, cut, receiveBufferLen, withLast)
		}
		exchange(t, 0, cut+1, false)
		exchange(t, length/2, cut+1, true)
	}
}

// What a peer declares and what it attaches may differ. Each message is
// then judged by what came with it, as when every message was read on its
// own: none is handed another's descriptor.
func TestAMessageWithTheWrongDescriptorsTakesNoOthers(t *testing.T) {
	transport, peer := transportPair(t)
	pipe := pipes(t, 2)
	before := openDescriptors(t)
	note := func(declared uint32, note string) []byte { return frame(t, declared, "s", note) }
	naming := func(note string) []byte { return frame(t, 1, "sh", note, UnixFDIndex(0)) }
	for _, msg := range []sentMessage{
		{data: note(0, "first")},
		{data: naming("lacks one")},
		{data: naming("has one"), fds: pipe[:1]},
		{data: naming("lacks one too")},
		{data: note(0, "has one it does not declare"), fds: pipe[1:]},
		{data: note(0, "last")},
		// One write of two messages, the descriptor for the first: where
		// in the write it belongs is not known, so neither has it.
		{data: append(naming("glued before"), note(0, "glued after")...), fds: pipe[:1]},
		{data: append(note(0, "glued in front"), naming("has the write's")...), fds: pipe[1:]},
	} {
		var oob []byte
		if len(msg.fds) != 0 {
			oob = syscall.UnixRights(msg.fds...)
		}
		if _, _, err := peer.WriteMsgUnix(msg.data, oob, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []struct {
		note string
		pipe int
	}{{"first", -1}, {"", -1}, {"has one", 0}, {"", -1}, {"", -1}, {"last", -1}, {"", -1}, {"", -1}, {"glued in front", -1}, {"has the write's", 1}} {
		msg, err := transport.ReadMessage()
		if want.note == "" {
			if _, invalid := err.(InvalidMessageError); !invalid {
				t.Fatalf("a message with the wrong descriptors: %#v, %v; want an InvalidMessageError", msg, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", want.note, err)
		}
		if msg.Body[0] != want.note {
			t.Fatalf("read %v, want %s", msg.Body[0], want.note)
		}
		if want.pipe >= 0 && !samePipe(t, int(msg.Body[1].(UnixFD)), pipe[want.pipe]) {
			t.Errorf("%s: another message's descriptor", want.note)
		}
		if err := CloseFDs(msg.Body); err != nil {
			t.Error(err)
		}
	}
	requireOpen(t, before, "after the messages that lacked some or had too many")
}

// An error that ends the connection closes the descriptors received so
// far, those of messages behind the failing one too, and stays.
func TestAConnectionThatFailsClosesWhatItReceived(t *testing.T) {
	whole := func(fds uint32) []byte { return frame(t, fds, "s", "x") }
	tooLong := []byte{'l', byte(TypeSignal), 0, protoVersion, 0, 0, 0, 8, 1, 0, 0, 0, 0, 0, 0, 0}
	undecodable := frame(t, 1, "b", uint32(7))
	for _, tc := range []struct {
		name      string
		arrivals  func() []arrival
		delivered int
		want      string
	}{
		{"the end within a message", func() []arrival {
			return []arrival{{data: whole(1)[:20], fds: newFDs(t, 1)}}
		}, 0, "EOF"},
		{"two writes with descriptors in one message", func() []arrival {
			return []arrival{{data: whole(2)[:20], fds: newFDs(t, 1)}, {data: whole(2)[20:], fds: newFDs(t, 1)}}
		}, 0, errControlMessages.Error()},
		{"two writes with descriptors in an incomplete message", func() []arrival {
			return []arrival{{data: whole(2)[:20], fds: newFDs(t, 1)}, {data: whole(2)[20:30], fds: newFDs(t, 1)}, {data: whole(2)[30:]}}
		}, 0, errControlMessages.Error()},
		{"descriptors that did not fit", func() []arrival {
			return []arrival{{data: append(whole(0), whole(3)...), fds: newFDs(t, 2), flags: syscall.MSG_CTRUNC}}
		}, 1, "dbus: control data truncated (too many fds received)"},
		{"descriptors that did not fit an incomplete message", func() []arrival {
			return []arrival{{data: whole(3)[:20], fds: newFDs(t, 2), flags: syscall.MSG_CTRUNC}, {data: whole(3)[20:]}}
		}, 0, "dbus: control data truncated (too many fds received)"},
		{"a body that does not decode, another message behind it", func() []arrival {
			return []arrival{{data: undecodable[:20], fds: newFDs(t, 1)}, {data: append(slices.Clone(undecodable[20:]), whole(2)...), fds: newFDs(t, 2)}}
		}, 0, "dbus: wire format error: invalid value for boolean"},
		{"a message that is too long", func() []arrival {
			return []arrival{{data: append(whole(0), tooLong...), fds: newFDs(t, 1)}, {data: whole(0)}}
		}, 1, "dbus: invalid message: message is too long"},
		{"no message", func() []arrival {
			return []arrival{{data: append(whole(0), "GET / HTTP/1.1\r\n\r\n"...), fds: newFDs(t, 1)}, {data: whole(0)}}
		}, 1, "dbus: invalid message: invalid byte order"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := openDescriptors(t)
			transport := arriving(tc.arrivals()...)
			for i := range tc.delivered {
				if _, err := transport.ReadMessage(); err != nil {
					t.Fatalf("message %d, before the one that fails: %v", i, err)
				}
			}
			if msg, err := transport.ReadMessage(); err == nil || err.Error() != tc.want {
				t.Errorf("ReadMessage = %#v, %v; want %s", msg, err, tc.want)
			}
			requireOpen(t, before, "after the connection failed")
			msg, err := transport.ReadMessage()
			if _, skipped := err.(InvalidMessageError); err == nil || skipped {
				t.Errorf("after the connection failed: %#v, %v; want an error the read loop ends on", msg, err)
			}
		})
	}
}

func TestClosingDiscardsWhatWasReceived(t *testing.T) {
	transport, peer := transportPair(t)
	pipe := pipes(t, 1)
	before := openDescriptors(t)
	if _, err := peer.Write(frame(t, 0, "s", "read")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := peer.WriteMsgUnix(frame(t, 1, "h", UnixFDIndex(0)), syscall.UnixRights(pipe...), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := transport.ReadMessage(); err != nil {
		t.Fatal(err)
	}
	requireOpen(t, before+1, "with the second message received")
	if err := transport.Close(); err != nil {
		t.Fatal(err)
	}
	if msg, err := transport.ReadMessage(); !errors.Is(err, net.ErrClosed) {
		t.Errorf("a closed transport read %#v, %v", msg, err)
	}
	requireOpen(t, before-1, "on a closed transport")
}

// The lengths a message declares are held against the protocol's limits
// before anything else, and reserve no more than arrives.
func TestDeclaredLengthsReserveNoMemory(t *testing.T) {
	head := func(order byteOrder, bodyLen, fieldsLen uint32) []byte {
		mark, err := orderMark(order)
		if err != nil {
			t.Fatal(err)
		}
		b := order.AppendUint32([]byte{mark, byte(TypeSignal), 0, protoVersion}, bodyLen)
		return order.AppendUint32(order.AppendUint32(b, 1), fieldsLen)
	}
	const tooLong, tooManyFields = InvalidMessageError("message is too long"), FormatError("input exceeds array size limitation")
	for _, order := range bothOrders() {
		for _, tc := range []struct {
			bodyLen, fieldsLen uint32
			want               error
		}{
			{maxMessageLen - fixedHeaderLen, 0, nil},
			{maxMessageLen - fixedHeaderLen + 1, 0, tooLong},
			{maxMessageLen - fixedHeaderLen - 8, 1, nil},
			{maxMessageLen - fixedHeaderLen - 7, 1, tooLong},
			{1<<32 - 1, 0, tooLong},
			{1<<32 - 1, 1<<32 - 1, tooLong},
			{0, 1<<32 - 1, tooLong},
			{0, 1<<32 - 15, tooLong},
			{0, maxArrayLen, nil},
			{0, maxArrayLen + 1, tooManyFields},
		} {
			got, err := parseHead(head(order, tc.bodyLen, tc.fieldsLen))
			if err != tc.want {
				t.Errorf("a body of %d and fields of %d: %v, want %v", tc.bodyLen, tc.fieldsLen, err, tc.want)
			}
			if err == nil && (got.bodyLen != int(tc.bodyLen) || got.headerLen < fixedHeaderLen+int(tc.fieldsLen) || got.headerLen%8 != 0 || got.size() > maxMessageLen) {
				t.Errorf("a body of %d and fields of %d parsed as %+v", tc.bodyLen, tc.fieldsLen, got)
			}
		}
	}
	reserved := 0
	largest := head(nativeEndian(), maxMessageLen-fixedHeaderLen, 0)
	conn := readerFunc(func(b []byte) (int, error) {
		reserved = max(reserved, len(b))
		n := copy(b, largest)
		largest = largest[n:]
		if n == 0 {
			return 0, io.EOF
		}
		return n, nil
	})
	if _, err := transportOver(conn).ReadMessage(); err != io.EOF {
		t.Errorf("a message cut after its head: %v", err)
	}
	if reserved > readChunk {
		t.Errorf("the head of a 128 MiB message had %d bytes reserved for it, want at most %d", reserved, readChunk)
	}
}

type readerFunc func(b []byte) (int, error)

func (f readerFunc) ReadMsgUnix(b, _ []byte) (n, oobn, flags int, addr *net.UnixAddr, err error) {
	n, err = f(b)
	return n, 0, 0, nil, err
}

// Nothing a message holds is part of the buffer it was read into.
func TestAMessageOutlivesItsBuffer(t *testing.T) {
	body := []any{
		"a string", ObjectPath("/a/path"), Signature{"a{sv}"}, []byte("bytes"), []string{"one", "two"}, []int32{1, 2},
		[]ObjectPath{"/b"}, map[string]Variant{"key": MakeVariant([]byte("value"))}, map[string]string{"k": "v"},
		map[ObjectPath][]string{"/c": {"d"}}, []any{"field", []byte("field")}, [][]byte{[]byte("x")},
	}
	want := &Message{Type: TypeSignal, Headers: map[HeaderField]Variant{
		FieldPath: MakeVariant(ObjectPath("/p")), FieldInterface: MakeVariant("i.f"), FieldMember: MakeVariant("M"),
		FieldSender:      MakeVariant(strings.Repeat("s", 2*maxCachedName)),
		FieldDestination: MakeVariant(":1.1"),
	}, Body: body}
	want.Headers[FieldSignature] = MakeVariant(Signature{"sogayasaiaoa{sv}a{ss}a{oas}(say)aay"})
	want.Body[10] = []any{"field", []byte("field")}
	sent := *want
	sent.Body = slices.Clone(body)
	sent.Body[10] = struct {
		S string
		B []byte
	}{"field", []byte("field")}
	transport := arriving(arrival{data: wireBytes(t, &sent)})
	got, err := transport.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("read %#v, want %#v", got, want)
	}
	for i := range transport.frames.small {
		transport.frames.small[i] = 0xa5
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("a message changed with the buffer it was read into: %#v", got)
	}
}

func TestReceivingAMessageStaysInItsAllocationBudget(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	for name, tc := range map[string]struct {
		msg  *Message
		most uint64
	}{
		"PropertiesChanged": {propertiesChanged(), 18},
		"a boolean reply":   {boolReply(), 4},
	} {
		transport, peer := transportPair(t)
		data := wireBytes(t, tc.msg)
		receive := func() {
			if _, err := peer.Write(data); err != nil {
				t.Error(err)
			}
			if _, err := transport.ReadMessage(); err != nil {
				t.Error(err)
			}
		}
		got := testbuild.AllocatedAfter(func() {
			for range 100 {
				receive()
			}
		}, receive)
		if got.Mallocs > tc.most {
			t.Errorf("receiving %s allocated %d times, %d bytes; want at most %d times", name, got.Mallocs, got.Bytes, tc.most)
		}
	}
}

// A string kept from a message keeps only itself: they were cut from
// chunks of 4 KiB, which one of them held.
func TestAKeptStringKeepsNoOther(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	transport, peer := transportPair(t)
	data := wireBytes(t, propertiesChanged())
	const messages = 1000
	kept := make([]string, 0, messages)
	live := func() uint64 {
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return m.HeapAlloc
	}
	before := live()
	for range messages {
		if _, err := peer.Write(data); err != nil {
			t.Fatal(err)
		}
		msg, err := transport.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		kept = append(kept, msg.Body[1].(map[string]Variant)["PlaybackStatus"].value.(string))
	}
	if after := live(); after > before+32*messages {
		t.Errorf("%d kept strings of 7 bytes hold %d bytes, want at most %d", messages, after-before, 32*messages)
	}
	runtime.KeepAlive(kept)
}

func TestTheReceiveBufferOfALargeMessageIsGivenBack(t *testing.T) {
	large := textSignal(strings.Repeat("a", 1<<20))
	transport := arriving(arrival{data: append(wireBytes(t, large), wireBytes(t, boolReply())...)})
	if _, err := transport.ReadMessage(); err != nil {
		t.Fatal(err)
	}
	if kept := cap(transport.frames.buf); kept != receiveBufferLen || transport.dec.in != nil {
		t.Errorf("the transport keeps a buffer of %d bytes after a 1 MiB message, and its decoder one of %d", kept, cap(transport.dec.in))
	}
	requireMessages(t, transport, []*Message{boolReply()})
}

func TestTheNameCacheKeepsKindsApartAndLittle(t *testing.T) {
	cache := new(nameCache)
	for range 2 {
		for _, name := range []string{"", "s", "as", "/a", strings.Repeat("n", maxCachedName), strings.Repeat("n", maxCachedName+1)} {
			if got := cachedName[string](cache, []byte(name)); got != any(name) {
				t.Errorf("the string %q came back as %#v", name, got)
			}
			if got := cachedName[ObjectPath](cache, []byte(name)); got != any(ObjectPath(name)) {
				t.Errorf("the path %q came back as %#v", name, got)
			}
			if _, err := ParseSignature(name); err != nil {
				continue
			}
			if got := cache.signature([]byte(name)); got != any(Signature{name}) {
				t.Errorf("the signature %q came back as %#v", name, got)
			}
		}
	}
	for i := range 10 * nameBuckets * nameBucketLen {
		name := fmt.Sprint("name", i)
		if got := cachedName[string](cache, []byte(name)); got != any(name) {
			t.Errorf("%q came back as %#v", name, got)
		}
	}
	for _, bucket := range cache.buckets {
		for _, name := range bucket {
			if s, ok := name.(string); ok && len(s) > maxCachedName {
				t.Errorf("a name of %d bytes is kept, want none above %d", len(s), maxCachedName)
			}
		}
	}
	var none *nameCache
	if got := none.signature([]byte("as")); got != any(Signature{"as"}) {
		t.Errorf("without a cache the signature is %#v", got)
	}
	for range 2 {
		dec := newDecoder([]byte{2, 'a', '(', 0}, binary.LittleEndian, nil)
		dec.names = cache
		if vs, err := dec.Decode(Signature{"g"}); err == nil {
			t.Errorf("an invalid signature decoded as %#v", vs)
		}
	}
}

// readAll reads messages until the connection ends, closes the descriptors
// of each, and describes what it read: an error by its type, as which of
// several defects one names is up to the order of a map.
func readAll(t *testing.T, transport *unixTransport) (seen []string) {
	t.Helper()
	for range 1 << 20 {
		msg, err := transport.ReadMessage()
		if err != nil {
			seen = append(seen, fmt.Sprintf("%T", err))
			if _, skipped := err.(InvalidMessageError); skipped {
				continue
			}
			return seen
		}
		seen = append(seen, fmt.Sprintf("%#v", msg))
		if err := CloseFDs(msg.Body); err != nil {
			t.Errorf("closing the descriptors of %#v: %v", msg, err)
		}
	}
	t.Fatal("the messages never end")
	return nil
}

// FuzzReceive reads a stream a peer chose, in reads that end where cuts
// says, some of them with descriptors. Without descriptors the messages
// are the same as when the whole stream arrives at once; with them every
// one is closed.
func FuzzReceive(f *testing.F) {
	var stream []byte
	for _, msg := range []*Message{boolReply(), propertiesChanged(), boolReply()} {
		stream = append(stream, wireBytes(f, msg)...)
	}
	withFDs := &Message{Type: TypeSignal, Headers: map[HeaderField]Variant{
		FieldPath: MakeVariant(ObjectPath("/x")), FieldInterface: MakeVariant("a.b"), FieldMember: MakeVariant("M"),
		FieldSignature: MakeVariant(Signature{"ah"}), FieldUnixFDs: MakeVariant(uint32(2)),
	}, Body: []any{[]UnixFDIndex{0, 1, 1}}}
	marked := append(wireBytes(f, withFDs), stream...)
	f.Add(stream, []byte{0})
	f.Add(stream, []byte{3, 60, 1})
	f.Add(marked, []byte{63 | 2<<6, 63, 63, 63 | 1<<6})
	f.Add(marked, []byte{10 | 1<<6, 10 | 1<<6})
	var big bytes.Buffer
	if err := propertiesChanged().EncodeTo(&big, binary.BigEndian); err != nil {
		f.Fatal(err)
	}
	f.Add(append(big.Bytes(), stream...), []byte{15})
	f.Add([]byte{'l', 4, 0, 1, 0, 0, 0, 7, 1, 0, 0, 0, 0, 0, 0, 0, 1, 2, 3}, []byte{0})

	f.Fuzz(func(t *testing.T, stream, cuts []byte) {
		before := openDescriptors(t)
		var as []arrival
		attached := false
		for rest, i := stream, 0; len(rest) != 0 && len(cuts) != 0; i++ {
			cut := cuts[i%len(cuts)]
			n := min(int(cut&63)+1, len(rest))
			a := arrival{data: rest[:n]}
			if count := int(cut >> 6); count != 0 && i < 64 {
				a.fds, attached = newFDs(t, count), true
			}
			as, rest = append(as, a), rest[n:]
		}
		passed := &arrivals{left: as}
		got := readAll(t, transportOver(passed))
		if len(cuts) != 0 && !attached {
			var whole []arrival
			if len(stream) != 0 {
				whole = []arrival{{data: stream}}
			}
			if want := readAll(t, arriving(whole...)); !slices.Equal(got, want) {
				t.Errorf("read in pieces: %q, at once: %q", got, want)
			}
		}
		for _, a := range passed.left {
			closeAll(a.fds)
		}
		requireOpen(t, before, "after the stream")
	})
}
