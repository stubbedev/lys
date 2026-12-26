package pipewire

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/pipewire/remote"
	"github.com/stubbedev/lys/lib/sockdir"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
)

// fakeServer is the server end of one connection, scripted by a test:
// it reads what the client sends with the production framing and
// answers with hand-written events.
type fakeServer struct {
	t   *testing.T
	c   *conn
	act []byte
	abi activationABI
	// clientProps and nodeProps are the properties the client named
	// itself and its node with.
	clientProps, nodeProps []dictItem
}

// serveFake listens and returns the server end of the first
// connection, accepted while start runs, told the environment that
// names where it listens.
func serveFake(t *testing.T, start func(env xdg.Env)) *fakeServer {
	t.Helper()
	dir := sockdir.Dir(t)
	env := map[string]string{remote.RuntimeDirEnv: dir, remote.Env: remote.Default}
	ln, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(ln)
	if err := unix.Bind(ln, &unix.SockaddrUnix{Name: filepath.Join(dir, remote.Default)}); err != nil {
		t.Fatal(err)
	}
	if err := unix.Listen(ln, 1); err != nil {
		t.Fatal(err)
	}
	timeout := unix.NsecToTimeval((5 * time.Second).Nanoseconds())
	if err := unix.SetsockoptTimeval(ln, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &timeout); err != nil {
		t.Fatal(err)
	}
	go start(func(name string) string { return env[name] })
	fd, _, err := unix.Accept4(ln, unix.SOCK_CLOEXEC)
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	if err := unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &timeout); err != nil {
		t.Fatal(err)
	}
	s := &fakeServer{t: t, c: newConn(fd)}
	t.Cleanup(s.c.close)
	return s
}

// expect reads the next message, which must go to object id with
// opcode op.
func (s *fakeServer) expect(id uint32, op uint8) message {
	s.t.Helper()
	m, err := s.c.recv()
	if err != nil {
		s.t.Fatalf("waiting for message %d to object %d: %v", op, id, err)
	}
	if m.id != id || m.opcode != op {
		s.t.Fatalf("message %d to object %d, want %d to %d", m.opcode, m.id, op, id)
	}
	s.t.Cleanup(m.closeFds)
	return m
}

// event sends the client a message and returns its sequence number.
func (s *fakeServer) event(id uint32, op uint8, body pod, fds ...int) uint32 {
	s.t.Helper()
	seq := s.c.seq
	if err := s.c.send(id, op, body.bytes(), fds); err != nil {
		s.t.Fatal(err)
	}
	return seq
}

// handshake answers the hello: the server's info with version, then
// the client's sync.
func (s *fakeServer) handshake(version string) {
	s.t.Helper()
	s.expect(coreID, coreMethodHello)
	props := structFields(s.expect(clientID, clientMethodUpdateProperties).body)
	if s.clientProps = props.dict(); props.err != nil {
		s.t.Fatalf("client update_properties: %v", props.err)
	}
	seq := s.syncSeq()
	s.info(version)
	s.done(seq)
	var err error
	if s.abi, err = abiFor(version); err != nil {
		s.t.Fatal(err)
	}
}

// info is the server's core info, with its version.
func (s *fakeServer) info(version string) {
	s.event(coreID, coreEventInfo, podStruct(podInt(0), podInt(1), podString("user"), podString("host"),
		podString(version), podString(remote.Default), podLong(0), podDict(nil)))
}

// syncSeq waits for a sync and returns its seq.
func (s *fakeServer) syncSeq() int32 {
	s.t.Helper()
	f := structFields(s.expect(coreID, coreMethodSync).body)
	f.int()
	return f.int()
}

func (s *fakeServer) done(seq int32) {
	s.event(coreID, coreEventDone, podStruct(podInt(coreID), podInt(seq)))
}

// fakeNodeID is the global id the fake server gives the node.
const fakeNodeID = 42

// fakeNodeSerial is the object.serial the fake server gives the node.
const fakeNodeSerial = 4242

// createNode takes the node's creation and its first updates.
func (s *fakeServer) createNode() {
	s.t.Helper()
	m := s.expect(coreID, coreMethodCreateObject)
	f := structFields(m.body)
	if factory, iface, version := f.string(), f.string(), f.int(); f.err != nil || factory != clientNodeFactory || iface != clientNodeIface || uint32(version) != s.abi.clientNode {
		s.t.Fatalf("create_object %q %q %d: %v", factory, iface, version, f.err)
	}
	if s.nodeProps = f.dict(); f.err != nil {
		s.t.Fatalf("create_object properties: %v", f.err)
	}
	s.nodeUpdate()
	s.portUpdate()
}

// infoUpdate is the info a node or port update carries: what it marks
// changed, its properties and its param ids with their flags.
type infoUpdate struct {
	mask   uint64
	props  []dictItem
	params []portParam
}

// carriesWhatItMarks fails the test unless u marks its properties and
// its params changed exactly when it carries some, which libpipewire's
// pw_node_info_merge and pw_port_info_merge rely on.
func (s *fakeServer) carriesWhatItMarks(what string, u infoUpdate, propsBit, paramsBit uint64) {
	s.t.Helper()
	if marked, carried := u.mask&propsBit != 0, len(u.props) > 0; marked != carried {
		s.t.Errorf("%s marks its properties changed %v with %d of them", what, marked, len(u.props))
	}
	if marked, carried := u.mask&paramsBit != 0, len(u.params) > 0; marked != carried {
		s.t.Errorf("%s marks its params changed %v with %d of them", what, marked, len(u.params))
	}
}

// readInfo is an info with change mask, read on from its inline dict
// through the param infos that close it.
func readInfo(info *podIter, mask uint64) infoUpdate {
	u := infoUpdate{mask: mask}
	for range info.int() {
		u.props = append(u.props, dictItem{info.string(), info.string()})
	}
	for range info.int() {
		u.params = append(u.params, portParam{id: info.id(), flags: info.uint()})
	}
	return u
}

// nodeUpdate reads the node's update and checks its info carries what
// it marks changed.
func (s *fakeServer) nodeUpdate() infoUpdate {
	s.t.Helper()
	f := structFields(s.expect(firstObjectID, nodeMethodUpdate).body)
	f.int()
	for range f.int() {
		f.object()
	}
	info := f.strct()
	info.int()
	info.int()
	mask := uint64(info.long())
	info.long()
	u := readInfo(&info, mask)
	if f.err != nil || info.err != nil {
		s.t.Fatalf("update: %v / %v", f.err, info.err)
	}
	s.carriesWhatItMarks("the node's update", u, nodeChangeMaskProps, nodeChangeMaskParams)
	return u
}

// portUpdate reads a port update, its param pods and its info, and
// checks the info carries what it marks changed.
func (s *fakeServer) portUpdate() ([][]byte, infoUpdate) {
	s.t.Helper()
	f := structFields(s.expect(firstObjectID, nodeMethodPortUpdate).body)
	f.int()
	f.int()
	f.int()
	var pods [][]byte
	for range f.int() {
		pods = append(pods, f.object())
	}
	info := f.strct()
	mask := uint64(info.long())
	info.long()
	info.int()
	info.int()
	u := readInfo(&info, mask)
	if f.err != nil || info.err != nil {
		s.t.Fatalf("port_update: %v / %v", f.err, info.err)
	}
	s.carriesWhatItMarks("the port's update", u, 0, portChangeMaskParams)
	return pods, u
}

// exportNode registers the node and hands over its transport: an
// activation in a memfd, marked with the server's activation version,
// and two eventfds.
func (s *fakeServer) exportNode() {
	s.t.Helper()
	s.transport(s.abi.activation)
	s.expect(firstObjectID, nodeMethodSetActive)
	s.done(s.syncSeq())
}

// transport sends the node's transport with an activation claiming
// version.
func (s *fakeServer) transport(version uint32) {
	s.t.Helper()
	fd, mapped, err := memfd(testNode, os.Getpagesize())
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { _ = mapped.Close() })
	mem := mapped.Bytes()
	s.act = mem
	binary.LittleEndian.PutUint32(mem[0:], activationInactive)
	binary.LittleEndian.PutUint32(mem[544:], version)
	binary.LittleEndian.PutUint32(mem[556:], activationFlagAsync)
	rd, err := unix.Eventfd(0, unix.EFD_CLOEXEC|unix.EFD_NONBLOCK)
	if err != nil {
		s.t.Fatal(err)
	}
	wr, err := unix.Eventfd(0, unix.EFD_CLOEXEC|unix.EFD_NONBLOCK)
	if err != nil {
		s.t.Fatal(err)
	}
	s.event(coreID, coreEventAddMem, podStruct(podInt(0), podID(dataMemFd), podFd(0), podInt(memFlagReadable|memFlagWritable)), fd)
	s.event(coreID, coreEventBoundProps, podStruct(podInt(firstObjectID), podInt(fakeNodeID), podDict([]dictItem{{"object.serial", strconv.Itoa(fakeNodeSerial)}})))
	s.event(firstObjectID, nodeEventTransport, podStruct(podFd(0), podFd(1), podInt(0), podInt(0), podInt(2312)), rd, wr)
	for _, f := range []int{fd, rd, wr} {
		_ = unix.Close(f)
	}
}

// started is a Start running against the fake server.
type started struct {
	p   *Producer
	err error
}

func startAgainst(t *testing.T, script func(*fakeServer)) (*fakeServer, started) {
	t.Helper()
	result := make(chan started, 1)
	s := serveFake(t, func(env xdg.Env) {
		p, err := Start(env, time.Now, Config{Application: testApplication, Name: testNode, Width: 64, Height: 32, Stride: 256, Format: VideoBGRx, FPS: 30, Source: solid{1}})
		result <- started{p, err}
	})
	script(s)
	r := waittest.For(t, result, "Start to return")
	if r.p != nil {
		t.Cleanup(r.p.Close)
	}
	return s, r
}

// A server that registers the node starts the stream on its id; one
// that refuses the node's params fails Start with its own error.
func TestStartReportsTheServerRefusingTheNode(t *testing.T) {
	_, ok := startAgainst(t, func(s *fakeServer) {
		s.handshake("1.6.9")
		s.createNode()
		s.exportNode()
	})
	if ok.err != nil || ok.p.NodeID() != fakeNodeID || ok.p.Serial() != fakeNodeSerial {
		t.Fatalf("an accepting server: %v", ok.err)
	}

	_, refused := startAgainst(t, func(s *fakeServer) {
		s.handshake("1.6.9")
		s.createNode()
		s.event(coreID, coreEventError, podStruct(podInt(firstObjectID), podInt(0), podInt(-int32(unix.EINVAL)), podString("no format matched")))
	})
	var serverErr *ServerError
	if refused.p != nil || !errors.As(refused.err, &serverErr) || serverErr.Object != firstObjectID || serverErr.Errno != unix.EINVAL {
		t.Fatalf("a refusing server: %v", refused.err)
	}
	if want := "pipewire: export the stream node: pipewire: server error on object 2: no format matched (invalid argument)"; refused.err.Error() != want {
		t.Errorf("error %q, want %q", refused.err, want)
	}
}

// A server older than 1.0.0 is refused before the client creates
// anything on it, with both versions named; Start fails with that.
func TestStartRefusesAServerOlderThanTheActivationItSpeaks(t *testing.T) {
	s, r := startAgainst(t, func(s *fakeServer) {
		s.expect(coreID, coreMethodHello)
		s.expect(clientID, clientMethodUpdateProperties)
		s.syncSeq()
		s.info("0.3.85")
	})
	if want := "pipewire: server 0.3.85 is older than 1.0.0, the oldest whose node activation this client speaks"; r.p != nil || r.err == nil || r.err.Error() != want {
		t.Fatalf("Start = %v, want %q", r.err, want)
	}
	if m, err := s.c.recv(); !errors.Is(err, errServerClosed) {
		t.Errorf("after the refusal the client sent %d to %d (%v)", m.opcode, m.id, err)
	}
}

// A format the stream did not offer is refused back to the server on
// the event it came in, and the stream runs on; an offered one is taken
// and the port then carries it, writable and readable.
func TestAFormatNotOfferedIsRefusedOnTheWire(t *testing.T) {
	s, r := startAgainst(t, func(s *fakeServer) {
		s.handshake("1.6.9")
		s.createNode()
		s.exportNode()
	})
	if r.err != nil {
		t.Fatal(r.err)
	}
	setFormat := func(format []byte) uint32 {
		return s.event(firstObjectID, nodeEventPortSetParam, podStruct(podInt(directionOutput), podInt(0), podID(paramFormat), podInt(0), podRaw(format)))
	}

	seq := setFormat(formatObject(paramFormat, 64, 32, 30, VideoRGBA, nil))
	f := structFields(s.expect(coreID, coreMethodError).body)
	id, errSeq, res, msg := f.uint(), f.uint(), f.int(), f.string()
	if f.err != nil || id != firstObjectID || errSeq != seq || res != -int32(unix.EINVAL) || msg != "port_set_param(Format): video format 11 is not the offered 8" {
		t.Errorf("refusal = %d %d %d %q (%v)", id, errSeq, res, msg, f.err)
	}
	select {
	case <-r.p.Done():
		t.Fatalf("a refused format ended the stream: %v", r.p.Err())
	default:
	}

	offered := formatObject(paramFormat, 64, 32, 30, VideoBGRx, nil)
	setFormat(offered)
	params, info := s.portUpdate()
	flags := map[uint32]uint32{}
	for _, p := range info.params {
		flags[p.id] = p.flags
	}
	var carried bool
	for _, p := range params {
		carried = carried || string(p) == string(offered)
	}
	if !carried || flags[paramFormat]&(paramInfoRead|paramInfoWrite) != paramInfoRead|paramInfoWrite || flags[paramBuffers]&paramInfoRead == 0 {
		t.Errorf("the port does not carry the taken format: format %v, flags %v", carried, flags)
	}
}

// Every info update the node sends, its own and its port's before and
// after a format is taken, marks its properties and its params changed
// only with some of them in it: a params change with none makes
// libpipewire free a client's params twice.
func TestEveryInfoUpdateMarksChangedOnlyWhatItCarries(t *testing.T) {
	s, r := startAgainst(t, func(s *fakeServer) {
		s.handshake("1.6.9")
		s.createNode()
		s.exportNode()
	})
	if r.err != nil {
		t.Fatal(r.err)
	}
	s.event(firstObjectID, nodeEventPortSetParam, podStruct(podInt(directionOutput), podInt(0), podID(paramFormat), podInt(0), podRaw(formatObject(paramFormat, 64, 32, 30, VideoBGRx, nil))))
	if _, info := s.portUpdate(); len(info.params) == 0 {
		t.Error("the port's update after the format carries no params")
	}
}

// An error the server reports on the node mid-stream ends the stream
// with that error.
func TestAServerErrorMidStreamEndsTheStream(t *testing.T) {
	s, r := startAgainst(t, func(s *fakeServer) {
		s.handshake("1.6.9")
		s.createNode()
		s.exportNode()
	})
	if r.err != nil {
		t.Fatal(r.err)
	}
	s.event(coreID, coreEventError, podStruct(podInt(firstObjectID), podInt(0), podInt(-int32(unix.EIO)), podString("node broke")))
	waittest.For(t, r.p.Done(), "the stream to end on the server's error")
	var serverErr *ServerError
	if !errors.As(r.p.Err(), &serverErr) || serverErr.Errno != unix.EIO || !strings.Contains(serverErr.Error(), "node broke") {
		t.Errorf("Err = %v", r.p.Err())
	}
}

// A 1.0 server gets the client-node v5 interface and an activation the
// client leaves its version fields alone in, as they are padding there;
// a 1.2 or later server whose activation claims no version is refused,
// since its memory is not what its version promises.
func TestAServerBefore12GetsTheVersion0Activation(t *testing.T) {
	s, r := startAgainst(t, func(s *fakeServer) {
		s.handshake("1.0.5")
		s.createNode()
		s.exportNode()
	})
	if r.err != nil {
		t.Fatalf("a 1.0.5 server: %v", r.err)
	}
	if v := binary.LittleEndian.Uint32(s.act[540:]); v != 0 {
		t.Errorf("the client wrote %d into a 1.0 activation's padding", v)
	}

	_, bad := startAgainst(t, func(s *fakeServer) {
		s.handshake("1.6.9")
		s.createNode()
		s.transport(0)
	})
	if want := "pipewire: transport: activation version 0 from a server whose version promises 1"; bad.p != nil || bad.err == nil || !strings.Contains(bad.err.Error(), want) {
		t.Errorf("a 1.6.9 server with a version 0 activation: %v", bad.err)
	}
}

// dictValue is the value of key in props, and whether it is there.
func dictValue(props []dictItem, key string) (string, bool) {
	for _, p := range props {
		if p.key == key {
			return p.value, true
		}
	}
	return "", false
}

// The client introduces itself under the configured application name,
// and its node carries the configured stream name.
func TestStartNamesTheClientAndNodeFromItsConfig(t *testing.T) {
	s, r := startAgainst(t, func(s *fakeServer) {
		s.handshake("1.6.9")
		s.createNode()
		s.exportNode()
	})
	if r.err != nil {
		t.Fatal(r.err)
	}
	if v, ok := dictValue(s.clientProps, "application.name"); v != testApplication {
		t.Errorf("application.name %q (present %v), want %q", v, ok, testApplication)
	}
	for _, key := range []string{"node.name", "media.name"} {
		if v, ok := dictValue(s.nodeProps, key); v != testNode {
			t.Errorf("%s %q (present %v), want %q", key, v, ok, testNode)
		}
	}
}

// A node bound without an object.serial fails Start: its consumers
// would have only the reusable id to target.
func TestStartRefusesANodeBoundWithoutASerial(t *testing.T) {
	_, r := startAgainst(t, func(s *fakeServer) {
		s.handshake("1.6.9")
		s.createNode()
		s.event(coreID, coreEventBoundProps, podStruct(podInt(firstObjectID), podInt(fakeNodeID), podDict([]dictItem{{"object.id", "42"}})))
	})
	if want := "pipewire: export the stream node: pipewire: node 2 bound to global 42: the bound properties carry no object.serial"; r.p != nil || r.err == nil || r.err.Error() != want {
		t.Fatalf("Start = %v, want %q", r.err, want)
	}
}
