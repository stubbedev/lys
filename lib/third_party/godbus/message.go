package dbus

import (
	"encoding/binary"
	"errors"
	"io"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

const protoVersion byte = 1

// Flags represents the possible flags of a D-Bus message.
type Flags byte

const (
	// FlagNoReplyExpected signals that the message is not expected to generate
	// a reply. If this flag is set on outgoing messages, any possible reply
	// will be discarded.
	FlagNoReplyExpected Flags = 1 << iota
	// FlagNoAutoStart signals that the message bus should not automatically
	// start an application when handling this message.
	FlagNoAutoStart
	// FlagAllowInteractiveAuthorization may be set on a method call
	// message to inform the receiving side that the caller is prepared
	// to wait for interactive authorization, which might take a
	// considerable time to complete. For instance, if this flag is set,
	// it would be appropriate to query the user for passwords or
	// confirmation via Polkit or a similar framework.
	FlagAllowInteractiveAuthorization
)

// Type represents the possible types of a D-Bus message.
type Type byte

const (
	TypeMethodCall Type = 1 + iota
	TypeMethodReply
	TypeError
	TypeSignal
	typeMax
)

func (t Type) String() string {
	switch t {
	case TypeMethodCall:
		return "method call"
	case TypeMethodReply:
		return "reply"
	case TypeError:
		return "error"
	case TypeSignal:
		return "signal"
	}
	return "invalid"
}

// HeaderField represents the possible byte codes for the headers
// of a D-Bus message.
type HeaderField byte

const (
	FieldPath HeaderField = 1 + iota
	FieldInterface
	FieldMember
	FieldErrorName
	FieldReplySerial
	FieldDestination
	FieldSender
	FieldSignature
	FieldUnixFDs
	fieldMax
)

// An InvalidMessageError describes the reason why a D-Bus message is regarded as
// invalid.
type InvalidMessageError string

func (e InvalidMessageError) Error() string {
	return "dbus: invalid message: " + string(e)
}

// fieldType is the type of a header field, nil for one that has none
// (lys-lib patch: a switch, where upstream filled a table when the
// package was imported).
func fieldType(field HeaderField) reflect.Type {
	switch field {
	case FieldPath:
		return reflect.TypeFor[ObjectPath]()
	case FieldInterface:
		return reflect.TypeFor[string]()
	case FieldMember:
		return reflect.TypeFor[string]()
	case FieldErrorName:
		return reflect.TypeFor[string]()
	case FieldReplySerial:
		return reflect.TypeFor[uint32]()
	case FieldDestination:
		return reflect.TypeFor[string]()
	case FieldSender:
		return reflect.TypeFor[string]()
	case FieldSignature:
		return reflect.TypeFor[Signature]()
	case FieldUnixFDs:
		return reflect.TypeFor[uint32]()
	}
	return nil
}

// requiredFields lists the header fields that are required by the different
// message types.
var requiredFields = [typeMax][]HeaderField{
	TypeMethodCall:  {FieldPath, FieldMember},
	TypeMethodReply: {FieldReplySerial},
	TypeError:       {FieldErrorName, FieldReplySerial},
	TypeSignal:      {FieldPath, FieldInterface, FieldMember},
}

// Message represents a single D-Bus message.
type Message struct {
	Type
	Flags
	Headers map[HeaderField]Variant
	Body    []any

	serial uint32
}

// messageHead is what the fixed fields of a message say.
type messageHead struct {
	order  byteOrder
	kind   Type
	flags  Flags
	serial uint32
	// headerLen is the length of all that comes before the body, with its
	// padding, and bodyLen that of the body.
	headerLen, bodyLen int
}

func (h messageHead) size() int { return h.headerLen + h.bodyLen }

// parseHead parses the first fixedHeaderLen bytes of a message, and refuses
// lengths past the protocol's before any memory is reserved for them.
func parseHead(b []byte) (messageHead, error) {
	order, err := markedOrder(b[0])
	if err != nil {
		return messageHead{}, err
	}
	bodyLen, fieldsLen := order.Uint32(b[bodyLenOffset:]), order.Uint32(b[fieldsLenOffset:])
	// lys-lib patch: in 64 bits, as a length near 2^32 wrapped past the
	// limit below and had 4 GiB read into memory.
	headerLen := fixedHeaderLen + uint64(fieldsLen)
	headerLen += uint64(padding(int(headerLen), 8))
	if headerLen+uint64(bodyLen) > maxMessageLen {
		return messageHead{}, InvalidMessageError("message is too long")
	}
	if fieldsLen > maxArrayLen {
		return messageHead{}, FormatError("input exceeds array size limitation")
	}
	return messageHead{
		order:     order,
		kind:      Type(b[1]),
		flags:     Flags(b[2]),
		serial:    order.Uint32(b[serialOffset:]),
		headerLen: int(headerLen),
		bodyLen:   int(bodyLen),
	}, nil
}

// decodeHeader is the message whose bytes are frame, still without its
// body. The header holds no descriptor, so it is decoded without the
// message's, which the body alone takes.
func (dec *decoder) decodeHeader(head messageHead, frame []byte) (msg *Message, err error) {
	defer func() {
		if v := recover(); v != nil {
			msg, err = nil, headerError(decodeFailure(Signature{"a(yv)"}, v))
		}
	}()
	dec.Reset(frame[:head.headerLen], head.order, nil)
	dec.pos = fieldsLenOffset
	msg = &Message{Type: head.kind, Flags: head.flags, serial: head.serial, Headers: make(map[HeaderField]Variant)}
	for end := dec.arrayEnd(8); dec.pos < end; {
		dec.align(8)
		field := HeaderField(dec.next(1)[0])
		sig := dec.variantSignature()
		msg.Headers[field] = Variant{sig: sig, value: dec.decodeHeaderValue(sig.str)}
	}
	return msg, nil
}

// decodeHeaderValue decodes the value of a header field: a name is likely
// one the connection has met.
func (dec *decoder) decodeHeaderValue(sig string) any {
	switch sig {
	case "s":
		return cachedName[string](dec.names, dec.stringBytes())
	case "o":
		return cachedName[ObjectPath](dec.names, dec.stringBytes())
	}
	return dec.decode(sig, headerValueDepth)
}

// headerValueDepth is the depth of a header field's value: in a variant, in
// a struct, in the array of fields.
const headerValueDepth = 3

// decodeBody decodes the body of msg, which decodeHeader made of frame,
// with the descriptors that came with it.
func (dec *decoder) decodeBody(msg *Message, head messageHead, frame []byte, fds []int) error {
	dec.Reset(frame[head.headerLen:], head.order, fds)
	if err := msg.validateHeader(); err != nil {
		return err
	}
	sig, _ := msg.Headers[FieldSignature].value.(Signature)
	if sig.str == "" {
		return nil
	}
	var err error
	msg.Body, err = dec.Decode(sig)
	return err
}

// readChunk is the least a buffer for a message larger than it grows to.
const readChunk = 64 << 10

// frameCapacity is the capacity of a buffer for a message of size bytes of
// which have are here: it doubles as they arrive, so that a length alone
// reserves no more than readChunk.
func frameCapacity(have, size int) int {
	return min(size, max(readChunk, 2*have))
}

// readTo reads from r until buf, which it grows, holds n bytes.
func readTo(r io.Reader, buf []byte, n int) ([]byte, error) {
	for len(buf) < n {
		if len(buf) == cap(buf) {
			grown := make([]byte, len(buf), frameCapacity(len(buf), n))
			copy(grown, buf)
			buf = grown
		}
		k, err := io.ReadFull(r, buf[len(buf):min(cap(buf), n)])
		buf = buf[:len(buf)+k]
		if err == io.EOF && len(buf) > 0 {
			err = io.ErrUnexpectedEOF
		}
		if err != nil {
			return buf, err
		}
	}
	return buf, nil
}

// DecodeMessageWithFDs is DecodeMessage for a message that came with the
// descriptors fds, which its body names by their index. It reads no byte
// past the message.
func DecodeMessageWithFDs(rd io.Reader, fds []int) (msg *Message, err error) {
	frame, err := readTo(rd, make([]byte, 0, fixedHeaderLen), fixedHeaderLen)
	if err != nil {
		return nil, err
	}
	head, err := parseHead(frame)
	if err != nil {
		return nil, err
	}
	if frame, err = readTo(rd, frame, head.size()); err != nil {
		return nil, err
	}
	dec := new(decoder)
	if msg, err = dec.decodeHeader(head, frame); err != nil {
		return nil, err
	}
	if err := dec.decodeBody(msg, head, frame, fds); err != nil {
		return nil, err
	}
	return msg, nil
}

// DecodeMessage tries to decode a single message in the D-Bus wire format
// from the given reader. The byte order is figured out from the first byte.
// The possibly returned error can be an error of the underlying reader, an
// InvalidMessageError or a FormatError.
func DecodeMessage(rd io.Reader) (msg *Message, err error) {
	return DecodeMessageWithFDs(rd, nil)
}

// The first byte of a message says its byte order.
const (
	littleEndianMark = 'l'
	bigEndianMark    = 'B'
)

// orderMark is the byte a message in the given order starts with.
func orderMark(order binary.ByteOrder) (byte, error) {
	switch order {
	case binary.LittleEndian:
		return littleEndianMark, nil
	case binary.BigEndian:
		return bigEndianMark, nil
	}
	return 0, errors.New("dbus: invalid byte order")
}

// markedOrder is the byte order of a message that starts with mark.
func markedOrder(mark byte) (byteOrder, error) {
	switch mark {
	case littleEndianMark:
		return binary.LittleEndian, nil
	case bigEndianMark:
		return binary.BigEndian, nil
	}
	return nil, InvalidMessageError("invalid byte order")
}

const (
	// maxMessageLen is the maximum length of a message in bytes, header
	// included, as defined by the D-Bus specification.
	maxMessageLen = 1 << 27
	// fixedHeaderLen is the length of what every message starts with: the
	// fixed fields and the length of the array of the others.
	fixedHeaderLen = 16
	// Where in it the length of the body, the serial and the length of
	// the array are.
	bodyLenOffset   = 4
	serialOffset    = 8
	fieldsLenOffset = 12
)

// encode makes msg the contents of enc, in one pass (lys-lib patch:
// upstream encoded the body once to count its descriptors and again to
// send it).
//
// The number of descriptors is known once the body is encoded and belongs
// in the header before it. Its field is last among the header's, starts
// where the body would without it, and is as long as the alignment both
// have, so putting it in moves the body and changes no padding.
func (msg *Message) encode(enc *encoder) (err error) {
	defer encodeFailure(&err)
	if err := msg.validateHeader(); err != nil {
		return err
	}
	mark, err := orderMark(enc.order)
	if err != nil {
		return err
	}
	enc.reset()
	enc.buf = append(enc.buf, mark, byte(msg.Type), byte(msg.Flags), protoVersion)
	enc.putUint32(0)
	enc.putUint32(msg.serial)
	fields := enc.openArray(8)
	for field := range FieldUnixFDs {
		if value, ok := msg.Headers[field]; ok {
			enc.align(8)
			enc.buf = append(enc.buf, byte(field))
			enc.putVariant(value, 0)
		}
	}
	fieldsEnd := len(enc.buf)
	enc.align(8)
	body := len(enc.buf)
	enc.encodeAll(msg.Body)
	bodyLen := len(enc.buf) - body
	declared, declares := msg.Headers[FieldUnixFDs].value.(uint32)
	if len(enc.fds) != 0 {
		declared, declares = uint32(len(enc.fds)), true
	}
	if declares {
		field := enc.order.AppendUint32([]byte{byte(FieldUnixFDs), 1, 'u', 0}, declared)
		enc.buf = slices.Insert(enc.buf, body, field...)
		fieldsEnd = body + len(field)
	}
	if fieldsEnd-fields.elements > maxArrayLen || len(enc.buf) > maxMessageLen {
		return InvalidMessageError("message is too long")
	}
	enc.order.PutUint32(enc.buf[fields.length:], uint32(fieldsEnd-fields.elements))
	enc.order.PutUint32(enc.buf[bodyLenOffset:], uint32(bodyLen))
	return nil
}

// EncodeToWithFDs is EncodeTo for a message whose body holds descriptors,
// which it returns in the order the message names them, for the caller to
// pass along with it. The message declares as many of them as its body
// holds, whatever its headers say.
func (msg *Message) EncodeToWithFDs(out io.Writer, order binary.ByteOrder) (fds []int, err error) {
	wire, ok := order.(byteOrder)
	if !ok {
		return nil, errors.New("dbus: invalid byte order")
	}
	enc := newEncoder(wire)
	if err := msg.encode(enc); err != nil {
		return nil, err
	}
	if _, err := out.Write(enc.buf); err != nil {
		return nil, err
	}
	return enc.fds, nil
}

// EncodeTo encodes and sends a message to the given writer. The byte order must
// be either binary.LittleEndian or binary.BigEndian. If the message is not
// valid or an error occurs when writing, an error is returned.
func (msg *Message) EncodeTo(out io.Writer, order binary.ByteOrder) (err error) {
	_, err = msg.EncodeToWithFDs(out, order)
	return err
}

// IsValid checks whether msg is a valid message and returns an
// InvalidMessageError or FormatError if it is not.
func (msg *Message) IsValid() error {
	return msg.encode(newEncoder(nativeEndian()))
}

func (msg *Message) validateHeader() error {
	if msg.Flags & ^(FlagNoAutoStart|FlagNoReplyExpected|FlagAllowInteractiveAuthorization) != 0 {
		return InvalidMessageError("invalid flags")
	}
	if msg.Type == 0 || msg.Type >= typeMax {
		return InvalidMessageError("invalid message type")
	}
	for k, v := range msg.Headers {
		if k == 0 || k >= fieldMax {
			return InvalidMessageError("invalid header")
		}
		if reflect.TypeOf(v.value) != fieldType(k) {
			return InvalidMessageError("invalid type of header field")
		}
	}
	for _, v := range requiredFields[msg.Type] {
		if _, ok := msg.Headers[v]; !ok {
			return InvalidMessageError("missing required header")
		}
	}
	if path, ok := msg.Headers[FieldPath]; ok {
		if !path.value.(ObjectPath).IsValid() {
			return InvalidMessageError("invalid path name")
		}
	}
	if iface, ok := msg.Headers[FieldInterface]; ok {
		if !isValidInterface(iface.value.(string)) {
			return InvalidMessageError("invalid interface name")
		}
	}
	if member, ok := msg.Headers[FieldMember]; ok {
		if !isValidMember(member.value.(string)) {
			return InvalidMessageError("invalid member name")
		}
	}
	if errname, ok := msg.Headers[FieldErrorName]; ok {
		if !isValidInterface(errname.value.(string)) {
			return InvalidMessageError("invalid error name")
		}
	}
	if len(msg.Body) != 0 {
		if _, ok := msg.Headers[FieldSignature]; !ok {
			return InvalidMessageError("missing signature")
		}
	}

	return nil
}

// Serial returns the message's serial number. The returned value is only valid
// for messages received by eavesdropping.
func (msg *Message) Serial() uint32 {
	return msg.serial
}

// String returns a string representation of a message similar to the format of
// dbus-monitor.
func (msg *Message) String() string {
	if err := msg.IsValid(); err != nil {
		return "<invalid>"
	}
	var s strings.Builder
	s.WriteString(msg.Type.String())
	if v, ok := msg.Headers[FieldSender]; ok {
		s.WriteString(" from " + v.value.(string))
	}
	if v, ok := msg.Headers[FieldDestination]; ok {
		s.WriteString(" to " + v.value.(string))
	}
	s.WriteString(" serial " + strconv.FormatUint(uint64(msg.serial), 10))
	if v, ok := msg.Headers[FieldReplySerial]; ok {
		s.WriteString(" reply_serial " + strconv.FormatUint(uint64(v.value.(uint32)), 10))
	}
	if v, ok := msg.Headers[FieldUnixFDs]; ok {
		s.WriteString(" unixfds " + strconv.FormatUint(uint64(v.value.(uint32)), 10))
	}
	if v, ok := msg.Headers[FieldPath]; ok {
		s.WriteString(" path " + string(v.value.(ObjectPath)))
	}
	if v, ok := msg.Headers[FieldInterface]; ok {
		s.WriteString(" interface " + v.value.(string))
	}
	if v, ok := msg.Headers[FieldErrorName]; ok {
		s.WriteString(" error " + v.value.(string))
	}
	if v, ok := msg.Headers[FieldMember]; ok {
		s.WriteString(" member " + v.value.(string))
	}
	if len(msg.Body) != 0 {
		s.WriteString("\n")
	}
	for i, v := range msg.Body {
		s.WriteString("  " + MakeVariant(v).String())
		if i != len(msg.Body)-1 {
			s.WriteString("\n")
		}
	}
	return s.String()
}
