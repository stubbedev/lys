package ipc

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/wm"
)

const (
	maxRequest    = 64 << 10
	requestBuffer = 512
	ioTimeout     = 5 * time.Second
	acceptBackoff = 100 * time.Millisecond
	watchBacklog  = 256
)

var ErrShutdown = errors.New("ipc: lys-wm is shutting down")

func SocketPath(runtimeDir, display string) (string, error) {
	if !filepath.IsAbs(runtimeDir) {
		return "", fmt.Errorf("ipc: XDG_RUNTIME_DIR %q is not an absolute path", runtimeDir)
	}
	return filepath.Join(runtimeDir, wmipc.Program, display+".sock"), nil
}

type Handler interface {
	Snapshot() Snapshot
	DispatchPrepared(a wm.Action, loaded func() error) error
	PrepareDispatch(a wm.Action) func() error
	Icon(w wm.WindowID, size int) (*image.RGBA, int, error)
	CreateOutput(spec OutputSpec) (wmipc.CreatedOutput, error)
	RemoveOutput(name string) error
	OutputModes() []wmipc.OutputModes
	SetOutput(change OutputChange) error
	Capture(send func(wmipc.CaptureEvent)) (CaptureSession, error)
	PickWindow(answer func(*wm.WindowID, error)) (cancel func(), err error)
	WorkspaceLayouts() []wm.WorkspaceLayout
}

type Upgrader func(params wmipc.UpgradeParams, conn *os.File, done func(wmipc.UpgradeResult, error))

type watcher struct {
	Watch
	lines chan []byte
}

// Watch is what a watch stream is besides its connection. A stream that
// an lys-wm from before StreamID handed over has none.
type Watch struct {
	Stream wmipc.StreamID
	Kinds  wmipc.Kinds
}

// WatchFile is a watch stream to hand over: its connection, which the
// receiver closes.
type WatchFile struct {
	Watch
	File *os.File
}

type streamedLine struct {
	kind wmipc.EventKind
	end  int
}

type Server struct {
	loop    *loop.Loop
	handler Handler
	report  func(error)
	ln      *net.UnixListener
	timeout time.Duration
	done    chan struct{}
	closing sync.Once
	wg      sync.WaitGroup

	mu       sync.Mutex
	conns    map[*net.UnixConn]struct{}
	watching map[*net.UnixConn]*watcher

	upgrade  Upgrader
	resume   chan struct{}
	follower *Follower
	watchers []*watcher
	pending  []wmipc.Event
	scratch  []byte
	lines    []streamedLine
	changed  bool
}

func Listen(l *loop.Loop, path string, h Handler, report func(error)) (*Server, error) {
	return listen(path, &Server{loop: l, handler: h, report: report, timeout: ioTimeout})
}

func listen(path string, s *Server) (*Server, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("ipc: create the socket directory: %w", err)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("ipc: remove the stale socket: %w", err)
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("ipc: listen: %w", err)
	}
	s.listening(ln)
	s.Start()
	return s, nil
}

func (s *Server) listening(ln *net.UnixListener) *Server {
	ln.SetUnlinkOnClose(true)
	s.ln, s.done, s.conns, s.watching = ln, make(chan struct{}), map[*net.UnixConn]struct{}{}, map[*net.UnixConn]*watcher{}
	s.loop.BeforeWait(s.publish)
	return s
}

func (s *Server) Close() error {
	var err error
	s.closing.Do(func() {
		close(s.done)
		err = s.ln.Close()
		s.mu.Lock()
		for c := range s.conns {
			_ = c.CloseRead()
		}
		s.mu.Unlock()
		s.wg.Wait()
	})
	if err != nil {
		return fmt.Errorf("ipc: close the listener: %w", err)
	}
	return nil
}

func (s *Server) shut() bool {
	select {
	case <-s.done:
		return true
	default:
		return false
	}
}

func (s *Server) post(f func()) {
	s.loop.Hand("ipc connection work", func() error {
		f()
		return nil
	})
}

func (s *Server) accept() {
	for {
		conn, err := s.ln.AcceptUnix()
		if err != nil && errors.Is(err, os.ErrDeadlineExceeded) {
			s.waitResume()
			continue
		}
		if s.shut() {
			if conn != nil {
				_ = conn.Close()
			}
			return
		}
		if err != nil {
			s.post(func() { s.report(fmt.Errorf("ipc: accept: %w", err)) })
			time.Sleep(acceptBackoff)
			continue
		}
		s.mu.Lock()
		s.conns[conn] = struct{}{}
		s.mu.Unlock()
		s.wg.Go(func() { s.serve(conn) })
	}
}

func (s *Server) PauseAccept() error {
	s.mu.Lock()
	s.resume = make(chan struct{})
	s.mu.Unlock()
	if err := s.ln.SetDeadline(time.Now()); err != nil {
		return fmt.Errorf("ipc: stop accepting: %w", err)
	}
	return nil
}

func (s *Server) ResumeAccept() error {
	err := s.ln.SetDeadline(time.Time{})
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.resume != nil {
		close(s.resume)
		s.resume = nil
	}
	if err != nil {
		return fmt.Errorf("ipc: accept again: %w", err)
	}
	return nil
}

func (s *Server) waitResume() {
	s.mu.Lock()
	resume := s.resume
	s.mu.Unlock()
	if resume == nil {
		return
	}
	select {
	case <-resume:
	case <-s.done:
	}
}

func (s *Server) OnUpgrade(u Upgrader) {
	s.upgrade = u
}

func (s *Server) OnWatch(source Watched) {
	s.follower = NewFollower(source)
}

func (s *Server) runUpgrade(conn *net.UnixConn, params wmipc.UpgradeParams) {
	file, err := conn.File()
	if err != nil {
		s.reply(conn, nil, fmt.Errorf("ipc: keep the upgrade's connection: %w", err))
		return
	}
	defer file.Close()
	type outcome struct {
		result wmipc.UpgradeResult
		err    error
	}
	ch := make(chan outcome, 1)
	if _, err := onLoop(s, func() (struct{}, error) {
		if s.upgrade == nil {
			return struct{}{}, errors.New("this lys-wm cannot upgrade")
		}
		s.upgrade(params, file, func(r wmipc.UpgradeResult, err error) { ch <- outcome{r, err} })
		return struct{}{}, nil
	}); err != nil {
		s.reply(conn, nil, err)
		return
	}
	select {
	case o := <-ch:
		s.reply(conn, o.result, o.err)
	case <-s.done:
	}
}

func ReplyUpgrade(file *os.File, version int, result wmipc.UpgradeResult) error {
	line, err := answerLine(version, result, nil)
	if err != nil {
		return err
	}
	_, err = file.Write(line)
	return err
}

func (s *Server) ListenerFD() (*os.File, error) {
	return s.ln.File()
}

func (s *Server) Path() string {
	return s.ln.Addr().String()
}

func Adopt(l *loop.Loop, file *os.File, h Handler, report func(error)) (*Server, error) {
	fl, err := net.FileListener(file)
	if err != nil {
		return nil, fmt.Errorf("ipc: adopt the listener: %w", err)
	}
	ln, ok := fl.(*net.UnixListener)
	if !ok {
		return nil, errors.Join(fmt.Errorf("ipc: adopted a %T listener", fl), fl.Close())
	}
	return (&Server{loop: l, handler: h, report: report, timeout: ioTimeout}).listening(ln), nil
}

func (s *Server) Start() {
	s.wg.Go(s.accept)
}

func (s *Server) forget(conn *net.UnixConn) {
	s.mu.Lock()
	delete(s.conns, conn)
	s.mu.Unlock()
	_ = conn.Close()
}

func readRequest(conn *net.UnixConn, r *bufio.Reader, timeout time.Duration) ([]byte, error) {
	if err := conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return nil, err
	}
	line, err := readLine(r)
	if errors.Is(err, io.EOF) && len(line) > 0 {
		return line, nil
	}
	return line, err
}

func readLine(r *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		frag, err := r.ReadSlice('\n')
		if len(line)+len(frag) > maxRequest {
			return nil, fmt.Errorf("%w: longer than %d bytes", wmipc.ErrInvalid, maxRequest)
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			if line == nil {
				return frag, err
			}
			return append(line, frag...), err
		}
		line = append(line, frag...)
	}
}

func (s *Server) write(conn *net.UnixConn, line []byte) error {
	if err := conn.SetWriteDeadline(time.Now().Add(s.timeout)); err != nil {
		return err
	}
	_, err := conn.Write(line)
	return err
}

func answerLine(version int, result any, failure error) ([]byte, error) {
	resp := wmipc.Response[any]{Version: version}
	if failure != nil {
		resp.Error = wmipc.Refusal(failure)
	} else if result != nil {
		resp.Result = &result
	}
	line, err := json.Marshal(resp)
	if err != nil {
		return nil, fmt.Errorf("ipc: encode the answer: %w", err)
	}
	return append(line, '\n'), nil
}

func (s *Server) reply(conn *net.UnixConn, result any, failure error) {
	line, err := answerLine(wmipc.Version, result, failure)
	if err != nil {
		s.post(func() { s.report(err) })
		s.reply(conn, nil, err)
		return
	}
	if err := s.write(conn, line); errors.Is(err, os.ErrDeadlineExceeded) {
		s.post(func() { s.report(fmt.Errorf("ipc: a client left an answer of %d bytes unread: %w", len(line), err)) })
	}
}

func onLoop[T any](s *Server, f func() (T, error)) (T, error) {
	type outcome struct {
		v   T
		err error
	}
	ch := make(chan outcome, 1)
	var zero T
	err := s.loop.Post(func() error {
		v, err := f()
		ch <- outcome{v, err}
		return nil
	})
	if errors.Is(err, loop.ErrClosed) {
		return zero, ErrShutdown
	}
	if err != nil {
		return zero, fmt.Errorf("ipc: hand a request to the loop: %w", err)
	}
	select {
	case o := <-ch:
		return o.v, o.err
	case <-s.done:
	}
	select {
	case o := <-ch:
		return o.v, o.err
	default:
		return zero, ErrShutdown
	}
}

func (s *Server) serve(conn *net.UnixConn) {
	defer s.forget(conn)
	r := bufio.NewReaderSize(conn, requestBuffer)
	line, err := readRequest(conn, r, s.timeout)
	if err != nil {
		if !errors.Is(err, io.EOF) {
			s.reply(conn, nil, err)
		}
		return
	}
	req, err := parseRequest(line)
	if err != nil {
		s.reply(conn, nil, err)
		return
	}
	req.serve(s, conn, r)
}

func (q queryRequest) serve(s *Server, conn *net.UnixConn, _ *bufio.Reader) {
	result, err := onLoop(s, func() (any, error) { return q.answer(s.handler.Snapshot()) })
	s.reply(conn, result, err)
}

func (w watchRequest) serve(s *Server, conn *net.UnixConn, _ *bufio.Reader) {
	s.watch(conn, wmipc.WatchParams(w))
}

func (k watchKindsRequest) serve(s *Server, conn *net.UnixConn, _ *bufio.Reader) {
	_, err := onLoop(s, func() (any, error) { return nil, s.setWatchKinds(k.Stream, k.Kinds) })
	s.reply(conn, nil, err)
}

func (pickRequest) serve(s *Server, conn *net.UnixConn, r *bufio.Reader) {
	s.pickWindow(conn, r)
}

func (i iconRequest) serve(s *Server, conn *net.UnixConn, _ *bufio.Reader) {
	result, err := s.icon(i)
	s.reply(conn, result, err)
}

func (u upgradeRequest) serve(s *Server, conn *net.UnixConn, _ *bufio.Reader) {
	s.runUpgrade(conn, wmipc.UpgradeParams(u))
}

func (captureRequest) serve(s *Server, conn *net.UnixConn, r *bufio.Reader) {
	s.capture(conn, r)
}

func (binaryRequest) serve(s *Server, conn *net.UnixConn, _ *bufio.Reader) {
	path, err := runningBinary()
	s.reply(conn, path, err)
}

func (d dispatchRequest) serve(s *Server, conn *net.UnixConn, _ *bufio.Reader) {
	loaded := make([]func() error, len(d.actions))
	for i, a := range d.actions {
		loaded[i] = s.handler.PrepareDispatch(a)
	}
	_, err := onLoop(s, func() (any, error) { return nil, s.dispatch(d.actions, loaded) })
	s.reply(conn, nil, err)
}

func gone(err error) error {
	if errors.Is(err, wm.ErrUnknownWindow) {
		return wmipc.NotFound("%s", err)
	}
	return err
}

func (c createOutputRequest) serve(s *Server, conn *net.UnixConn, _ *bufio.Reader) {
	result, err := onLoop(s, func() (wmipc.CreatedOutput, error) { return s.handler.CreateOutput(c.spec) })
	s.reply(conn, result, err)
}

func (o removeOutputRequest) serve(s *Server, conn *net.UnixConn, _ *bufio.Reader) {
	_, err := onLoop(s, func() (any, error) { return nil, s.handler.RemoveOutput(o.Name) })
	s.reply(conn, nil, err)
}

func (outputModesRequest) serve(s *Server, conn *net.UnixConn, _ *bufio.Reader) {
	result, err := onLoop(s, func() ([]wmipc.OutputModes, error) { return s.handler.OutputModes(), nil })
	s.reply(conn, nonNil(result), err)
}

func (o setOutputRequest) serve(s *Server, conn *net.UnixConn, _ *bufio.Reader) {
	_, err := onLoop(s, func() (any, error) { return nil, s.handler.SetOutput(o.change) })
	s.reply(conn, nil, err)
}

func runningBinary() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("ipc: find the binary this lys-wm runs: %w", err)
	}
	return path, nil
}

type iconPixels struct {
	img   *image.RGBA
	scale int
}

func (s *Server) icon(req iconRequest) (any, error) {
	px, err := onLoop(s, func() (iconPixels, error) {
		img, scale, err := s.handler.Icon(req.Window, req.Size)
		return iconPixels{img, scale}, err
	})
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, px.img); err != nil {
		return nil, fmt.Errorf("ipc: encode the icon of window %d: %w", req.Window, err)
	}
	return wmipc.IconImage{Size: px.img.Bounds().Dx(), Scale: px.scale, PNG: buf.Bytes()}, nil
}

func (s *Server) WatchFiles() ([]WatchFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	files := make([]WatchFile, 0, len(s.watching))
	for conn, w := range s.watching {
		f, err := conn.File()
		if err != nil {
			return nil, fmt.Errorf("ipc: keep a watcher: %w", err)
		}
		files = append(files, WatchFile{Watch: w.Watch, File: f})
	}
	return files, nil
}

func (s *Server) AdoptWatcher(file *os.File, watch Watch) error {
	fc, err := net.FileConn(file)
	if err != nil {
		return fmt.Errorf("ipc: adopt a watcher: %w", err)
	}
	conn, ok := fc.(*net.UnixConn)
	if !ok {
		return errors.Join(fmt.Errorf("ipc: adopted a %T watcher", fc), fc.Close())
	}
	w, err := s.addWatcher(conn, watch)
	if err != nil {
		return errors.Join(fmt.Errorf("ipc: adopt a watcher: %w", err), conn.Close())
	}
	s.mu.Lock()
	s.conns[conn] = struct{}{}
	s.mu.Unlock()
	s.wg.Go(func() {
		defer s.forget(conn)
		s.stream(conn, w, nil)
	})
	return nil
}

func (s *Server) watch(conn *net.UnixConn, params wmipc.WatchParams) {
	type opened struct {
		w     *watcher
		state []byte
	}
	o, err := onLoop(s, func() (opened, error) {
		w, err := s.addWatcher(conn, Watch{Stream: wmipc.StreamID(rand.Text()), Kinds: params.Kinds})
		if err != nil || !params.Snapshot {
			return opened{w: w}, err
		}
		return opened{w, s.stateOf(params.Kinds)}, nil
	})
	if err != nil {
		s.reply(conn, nil, err)
		return
	}
	s.reply(conn, wmipc.WatchResult{Stream: o.w.Stream}, nil)
	s.stream(conn, o.w, o.state)
}

func (s *Server) stateOf(kinds wmipc.Kinds) []byte {
	var state []byte
	for _, e := range s.follower.State() {
		if kinds.Include(wmipc.KindOf(e)) {
			state = s.encode(state, e)
		}
	}
	return state
}

func (s *Server) setWatchKinds(id wmipc.StreamID, kinds wmipc.Kinds) error {
	i := slices.IndexFunc(s.watchers, func(w *watcher) bool { return w.Stream == id })
	if i < 0 {
		return wmipc.NotFound("no watch stream is called %q", id)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.watchers[i].Kinds = kinds
	return nil
}

func (s *Server) addWatcher(conn *net.UnixConn, watch Watch) (*watcher, error) {
	if s.follower == nil {
		return nil, errors.New("this lys-wm has no state to watch")
	}
	if len(s.watchers) == 0 {
		s.follower.CatchUp()
		s.pending, s.changed = emptied(s.pending), false
	}
	w := &watcher{Watch: watch, lines: make(chan []byte, watchBacklog)}
	s.watchers = append(s.watchers, w)
	s.mu.Lock()
	s.watching[conn] = w
	s.mu.Unlock()
	return w, nil
}

func (s *Server) stream(conn *net.UnixConn, w *watcher, state []byte) {
	defer s.post(func() { s.drop(w) })
	defer func() {
		s.mu.Lock()
		delete(s.watching, conn)
		s.mu.Unlock()
	}()
	if len(state) > 0 && s.write(conn, state) != nil {
		return
	}
	for {
		select {
		case line, ok := <-w.lines:
			if !ok || s.write(conn, line) != nil {
				return
			}
		case <-s.done:
			return
		}
	}
}

func (s *Server) drop(w *watcher) {
	if i := slices.Index(s.watchers, w); i >= 0 {
		s.watchers = slices.Delete(s.watchers, i, i+1)
		close(w.lines)
	}
}

func (s *Server) wanted(kind wmipc.EventKind) bool {
	return slices.ContainsFunc(s.watchers, func(w *watcher) bool { return w.Kinds.Include(kind) })
}

func (s *Server) Dispatched(a wm.Action) {
	if s.wanted(wmipc.EventDispatch) {
		s.Announce(wmipc.DispatchEvent{Action: a.String()})
	}
}

func (s *Server) Announce(e wmipc.Event) {
	if s.wanted(wmipc.KindOf(e)) {
		s.pending = append(s.pending, e)
	}
}

func (s *Server) Changed() {
	s.changed = true
}

func (s *Server) publish() error {
	if len(s.watchers) == 0 || !s.changed && len(s.pending) == 0 || s.shut() {
		return nil
	}
	s.changed = false
	s.pending = s.follower.AppendChanges(s.pending)
	s.scratch, s.lines = s.scratch[:0], s.lines[:0]
	for _, e := range s.pending {
		kind := wmipc.KindOf(e)
		if !s.wanted(kind) {
			continue
		}
		s.scratch = s.encode(s.scratch, e)
		s.lines = append(s.lines, streamedLine{kind, len(s.scratch)})
	}
	s.pending = emptied(s.pending)
	if len(s.scratch) == 0 {
		return nil
	}
	text, start := bytes.Clone(s.scratch), 0
	for _, line := range s.lines {
		if line.end > start {
			s.send(line.kind, text[start:line.end:line.end])
		}
		start = line.end
	}
	return nil
}

func (s *Server) send(kind wmipc.EventKind, line []byte) {
	s.watchers = slices.DeleteFunc(s.watchers, func(w *watcher) bool {
		if !w.Kinds.Include(kind) {
			return false
		}
		select {
		case w.lines <- line:
			return false
		default:
			close(w.lines)
			return true
		}
	})
}

func (s *Server) encode(buf []byte, e wmipc.Event) []byte {
	buf, err := wmipc.AppendEvent(buf, e)
	if err != nil {
		s.report(err)
	}
	return buf
}

func (s *Server) dispatch(actions []wm.Action, loaded []func() error) error {
	for i, a := range actions {
		if err := s.handler.DispatchPrepared(a, loaded[i]); err != nil {
			return batchError(len(actions), i, a.String(), gone(err))
		}
	}
	return nil
}

func (s *Server) pickWindow(conn *net.UnixConn, r *bufio.Reader) {
	type outcome struct {
		id  *wm.WindowID
		err error
	}
	picked := make(chan outcome, 1)
	cancel, err := onLoop(s, func() (func(), error) {
		return s.handler.PickWindow(func(id *wm.WindowID, err error) { picked <- outcome{id, err} })
	})
	if err != nil {
		s.reply(conn, nil, err)
		return
	}
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		if conn.SetReadDeadline(time.Time{}) == nil {
			_, _ = r.ReadByte()
		}
	}()
	select {
	case o := <-picked:
		switch {
		case o.err != nil:
			s.reply(conn, nil, o.err)
		case o.id == nil:
			s.reply(conn, nil, wmipc.NotFound("no window is under the click"))
		default:
			s.reply(conn, *o.id, nil)
		}
	case <-gone:
		s.post(cancel)
	case <-s.done:
	}
}
