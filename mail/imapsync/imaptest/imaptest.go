package imaptest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mail/imapsync/greeting"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailtest"
	"github.com/stubbedev/lys/mail/third_party/goimap"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapclient"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapserver"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapserver/imapmemserver"
)

type Server struct {
	t        testing.TB
	user     *imapmemserver.User
	ln       net.Listener
	offer    offer
	mu       sync.Mutex
	conns    []net.Conn
	down     bool
	dials    int
	idling   map[*serverConn]bool
	open     map[*serverConn]bool
	served   int
	commands []Command
	tokens   func(user, token string) bool

	refuseStores atomic.Bool
}

func (s *Server) idles(c *serverConn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.idling[c] = true
}

func (s *Server) wakes(c *serverConn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.idling, c)
}

func (s *Server) gone(c *serverConn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.idling, c)
	delete(s.open, c)
}

func (s *Server) record(cmd Command) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.commands = append(s.commands, cmd)
}

func (s *Server) Commands() []Command {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.commands)
}

type listener struct {
	net.Listener
	s *Server
}

func (l listener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	l.s.mu.Lock()
	defer l.s.mu.Unlock()
	l.s.served++
	sc := newServerConn(c, l.s, l.s.served, l.s.offer.connection())
	l.s.open[sc] = true
	return sc, nil
}

func Start(t testing.TB, folders ...string) *Server {
	t.Helper()
	return start(t, func(*imapmemserver.User) offer { return plain{} }, folders)
}

func StartCondStore(t testing.TB, folders ...string) *Server {
	t.Helper()
	return start(t, func(u *imapmemserver.User) offer { return newCondStore(u) }, folders)
}

func StartQResync(t testing.TB, folders ...string) *Server {
	t.Helper()
	return start(t, func(u *imapmemserver.User) offer { return newQResync(u) }, folders)
}

func start(t testing.TB, offered func(*imapmemserver.User) offer, folders []string) *Server {
	t.Helper()
	var s *Server
	mem := imapmemserver.New()
	changed := newChanges()
	u := imapmemserver.NewUser(mailtest.User, mailtest.Password)
	mem.AddUser(u)
	for _, f := range append([]string{mailapi.Inbox}, folders...) {
		if err := u.Create(f, nil); err != nil {
			t.Fatal(err)
		}
	}
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(conn *imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			sc, err := served(conn)
			if err != nil {
				return nil, nil, err
			}
			sess, ok := mem.NewSession().(imapserver.SessionIMAP4rev2)
			if !ok {
				return nil, nil, errors.New("imapmemserver's session lost its IMAP4rev2 methods")
			}
			return &tokenSession{SessionIMAP4rev2: &idleSession{SessionIMAP4rev2: sc.ext.session(sess), changes: changed, s: s}, s: s}, nil, nil
		},
		Caps:         imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapUIDPlus: {}, imap.CapMove: {}},
		InsecureAuth: true,
		Logger:       log.New(io.Discard, "", 0),
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s = &Server{t: t, user: u, ln: ln, offer: offered(u), idling: map[*serverConn]bool{}, open: map[*serverConn]bool{}}
	go func() { _ = srv.Serve(listener{Listener: ln, s: s}) }()
	t.Cleanup(func() { _ = srv.Close() })
	return s
}

func (s *Server) User() *imapmemserver.User { return s.user }

func (s *Server) RefuseStores(on bool) { s.refuseStores.Store(on) }

func (s *Server) Port() uint16 {
	addr, ok := s.ln.Addr().(*net.TCPAddr)
	if !ok {
		s.t.Fatalf("the server listens on %v, not TCP", s.ln.Addr())
	}
	port, err := intconv.Exact[uint16](addr.Port)
	if err != nil {
		s.t.Fatal(err)
	}
	return port
}

func (s *Server) Dial(_ context.Context, opts *imapclient.Options) (*imapclient.Client, *greeting.Conn, error) {
	s.mu.Lock()
	s.dials++
	down := s.down
	s.mu.Unlock()
	if down {
		return nil, nil, errors.New("connection refused")
	}
	c, err := net.Dial("tcp", s.ln.Addr().String())
	if err != nil {
		return nil, nil, err
	}
	s.mu.Lock()
	s.conns = append(s.conns, c)
	s.mu.Unlock()
	g := greeting.Watch(c)
	return imapclient.New(g, opts), g, nil
}

func (s *Server) DialCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dials
}

func (s *Server) Accepted() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.served
}

func (s *Server) Open() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.open)
}

func (s *Server) SetDown(down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.down = down
}

func (s *Server) Drop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.conns {
		_ = c.Close()
	}
	s.conns = nil
}

func (s *Server) DropFirst() {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.conns[0].Close()
	s.conns = s.conns[1:]
}

func (s *Server) WaitIdling(t testing.TB, n int) { s.WaitIdlingSince(t, n, 0) }

func (s *Server) WaitIdlingSince(t testing.TB, n, since int) {
	t.Helper()
	waittest.Until(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		idle := 0
		for c := range s.idling {
			if c.n > since {
				idle++
			}
		}
		return idle >= n
	}, fmt.Sprintf("%d connections to idle", n))
}

func (s *Server) WaitOpen(t testing.TB, n int) {
	t.Helper()
	waittest.Until(t, func() bool { return s.Open() == n }, fmt.Sprintf("%d open connections", n))
}

func (s *Server) Admin() *imapclient.Client {
	s.t.Helper()
	c, err := imapclient.DialInsecure(s.ln.Addr().String(), nil)
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { _ = c.Close() })
	if err := c.Login(mailtest.User, mailtest.Password).Wait(); err != nil {
		s.t.Fatal(err)
	}
	return c
}

var sent atomic.Int64

func RFC822(subject, id, refs, text string) []byte {
	var b strings.Builder
	date := time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC).Add(time.Duration(sent.Add(1)) * time.Minute)
	fmt.Fprintf(&b, "From: Grace <grace@navy.example>\r\nTo: Ada <ada@example.org>\r\nSubject: %s\r\nMessage-ID: <%s>\r\n", subject, id)
	fmt.Fprintf(&b, "Date: %s\r\n", date.Format(time.RFC1123Z))
	if refs != "" {
		fmt.Fprintf(&b, "References: %s\r\nIn-Reply-To: %s\r\n", refs, refs)
	}
	fmt.Fprintf(&b, "Content-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n", text)
	return []byte(b.String())
}

func Append(t testing.TB, c *imapclient.Client, folder string, raw []byte, flags ...imap.Flag) {
	t.Helper()
	cmd := c.Append(folder, int64(len(raw)), &imap.AppendOptions{Flags: flags})
	if _, err := cmd.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
}

func Newsletter() []byte {
	var b strings.Builder
	b.WriteString("From: Grace <grace@navy.example>\r\nTo: Ada <ada@example.org>\r\nSubject: weekly\r\nMessage-ID: <weekly@navy.example>\r\n")
	b.WriteString("Date: Mon, 2 Mar 2026 10:00:00 +0000\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<html><body>\r\n")
	for i := range 1024 {
		fmt.Fprintf(&b, `<p>item %d of a <a href="https://example.org/%d">long</a> newsletter <img src="https://track.example/%d.gif"> as one arrives every week</p>`+"\r\n", i, i, i)
	}
	b.WriteString("</body></html>\r\n")
	return []byte(b.String())
}
