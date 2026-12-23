package launcher

import (
	"context"
	"errors"
	"log"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/shell/internal/launcheripc"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

// RunSession is a session that runs the row id names, as a hotkey or a
// link asks: the shell opens it itself, under its own id.
func RunSession(sessionID uint64, id rowid.ID) *launcheripc.Session {
	row := string(id)
	sess, _ := launcheripc.NewSession(sessionID, launcheripc.SessionOptions{Run: &row}, false, nil)
	return sess
}

// runRow runs the row sess names, off the loop, asking only its source,
// then ends sess as its action ended, or opens the panel on what the
// action asks for next. A surface without the search panel runs none.
func (s *Surface) runRow(sess *launcheripc.Session) {
	id, err := rowid.Parse(*sess.Options.Run)
	if err != nil {
		log.Printf("launcher: run: %v", err)
		sess.Reply(launcheripc.NoRow(launcheripc.NoRowMalformed))
		return
	}
	if s.d.Search == nil {
		sess.Reply(launcheripc.NoRow(launcheripc.NoRowSourceOff))
		return
	}
	cfg := s.d.Config()
	root := s.searchRoot(cfg)
	s.work.Go(func() {
		o, err := search.RunRow(context.Background(), root, id)
		s.d.Invoke(func() { s.ranRow(sess, cfg, o, err) })
	})
}

// ranRow ends sess as the row's action asked, or shows the panel on what
// it asks for next, in place of whatever session was showing.
func (s *Surface) ranRow(sess *launcheripc.Session, cfg *config.Config, o search.Outcome, err error) {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		sess.Reply(launcheripc.Cancelled())
		return
	}
	if err != nil {
		r, ok := noRowReason(err)
		if !ok {
			log.Panicf("launcher: run: %v is none of RunRow's errors", err)
		}
		log.Printf("launcher: run: %v", err)
		sess.Reply(launcheripc.NoRow(r.reason))
		return
	}
	switch o := o.(type) {
	case nil:
		sess.Reply(launcheripc.Cancelled())
	case search.Ending:
		e := &panelEnding{s: s, frame: launcheripc.Result(0, nil, "")}
		o.End(e)
		if e.afterClose != nil {
			e.afterClose()
		}
		sess.Reply(e.frame)
	default:
		s.clearScreen()
		s.showPanel(sess, cfg, s.searchRoot(cfg), o)
	}
}

// notRun is why a row does not run: RunRow's error, and what the launcher
// socket and the bus answer with.
type notRun struct {
	err     error
	reason  launcheripc.NoRowReason
	refusal *dbusx.NamedError
}

var noRowReasons = []notRun{
	{search.ErrSourceOff, launcheripc.NoRowSourceOff, dbusx.ErrNotFound},
	{search.ErrRowGone, launcheripc.NoRowGone, dbusx.ErrNotFound},
	{search.ErrNothingToRun, launcheripc.NoRowNothingToRun, dbusx.ErrUnavailable},
}

// noRowReason is why err says a row did not run, false for an error of
// another kind: a run cut short.
func noRowReason(err error) (notRun, bool) {
	for _, r := range noRowReasons {
		if errors.Is(err, r.err) {
			return r, true
		}
	}
	return notRun{}, false
}

// clearScreen ends every session showing, cancelled.
func (s *Surface) clearScreen() {
	for _, v := range s.liveViews() {
		v.dismiss()
	}
	if s.cur != nil {
		s.end(launcheripc.Cancelled())
	}
}
