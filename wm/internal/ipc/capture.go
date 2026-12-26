package ipc

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/wmipc"
)

const captureBacklog = 4096

func checkBarrier(b wmipc.Barrier) error {
	switch {
	case b.ID == 0:
		return fmt.Errorf("%w: barrier %+v has id 0", wmipc.ErrInvalid, b)
	case b.X1 == b.X2 && b.Y1 == b.Y2:
		return fmt.Errorf("%w: barrier %d is a single point, neither horizontal nor vertical", wmipc.ErrInvalid, b.ID)
	case b.X1 != b.X2 && b.Y1 != b.Y2:
		return fmt.Errorf("%w: barrier %d from %d,%d to %d,%d is diagonal", wmipc.ErrInvalid, b.ID, b.X1, b.Y1, b.X2, b.Y2)
	}
	return nil
}

func ordered(b wmipc.Barrier) wmipc.Barrier {
	b.X1, b.X2 = min(b.X1, b.X2), max(b.X1, b.X2)
	b.Y1, b.Y2 = min(b.Y1, b.Y2), max(b.Y1, b.Y2)
	return b
}

type CaptureCommand interface {
	captureCommand()
}

type (
	SetBarriers    struct{ Barriers []wmipc.Barrier }
	EnableCapture  struct{}
	DisableCapture struct{}
	ReleaseCapture struct{ At *wmipc.CapturePoint }
)

func (SetBarriers) captureCommand()    {}
func (EnableCapture) captureCommand()  {}
func (DisableCapture) captureCommand() {}
func (ReleaseCapture) captureCommand() {}

func parseCaptureCommand(line []byte) (CaptureCommand, error) {
	var raw wmipc.CaptureCommand
	if err := decodeStrictly(line, &raw); err != nil {
		return nil, fmt.Errorf("%w: %w", wmipc.ErrInvalid, err)
	}
	if (raw.Command == wmipc.CommandBarriers) != (raw.Barriers != nil) {
		return nil, fmt.Errorf("%w: only the barriers command takes barriers, and it needs them", wmipc.ErrInvalid)
	}
	if raw.Command != wmipc.CommandRelease && raw.At != nil {
		return nil, fmt.Errorf("%w: only the release command takes a point", wmipc.ErrInvalid)
	}
	switch raw.Command {
	case wmipc.CommandBarriers:
		return parseBarriers(*raw.Barriers)
	case wmipc.CommandEnable:
		return EnableCapture{}, nil
	case wmipc.CommandDisable:
		return DisableCapture{}, nil
	case wmipc.CommandRelease:
		if raw.At != nil && !finite(*raw.At) {
			return nil, fmt.Errorf("%w: release at %v, not a finite point", wmipc.ErrInvalid, *raw.At)
		}
		return ReleaseCapture{At: raw.At}, nil
	}
	return nil, fmt.Errorf("%w: unknown capture command %q (known: %s, %s, %s, %s)", wmipc.ErrInvalid, raw.Command, wmipc.CommandBarriers, wmipc.CommandEnable, wmipc.CommandDisable, wmipc.CommandRelease)
}

func finite(p wmipc.CapturePoint) bool {
	return !math.IsNaN(p.X) && !math.IsInf(p.X, 0) && !math.IsNaN(p.Y) && !math.IsInf(p.Y, 0)
}

func parseBarriers(in []wmipc.Barrier) (SetBarriers, error) {
	out := make([]wmipc.Barrier, 0, len(in))
	for _, b := range in {
		if err := checkBarrier(b); err != nil {
			return SetBarriers{}, err
		}
		if slices.ContainsFunc(out, func(o wmipc.Barrier) bool { return o.ID == b.ID }) {
			return SetBarriers{}, fmt.Errorf("%w: barrier id %d given twice", wmipc.ErrInvalid, b.ID)
		}
		out = append(out, ordered(b))
	}
	return SetBarriers{Barriers: out}, nil
}

type CaptureSession interface {
	Apply(cmd CaptureCommand) error
	Close() error
}

type captureStream struct {
	lines chan []byte
	full  bool
}

func (s *captureStream) send(report func(error), e wmipc.CaptureEvent) {
	if s.full {
		return
	}
	line, err := wmipc.AppendCaptureEvent(nil, e)
	if err != nil {
		report(err)
		return
	}
	select {
	case s.lines <- line:
	default:
		s.full = true
		close(s.lines)
	}
}

func (s *Server) capture(conn *net.UnixConn, r *bufio.Reader) {
	stream := &captureStream{lines: make(chan []byte, captureBacklog)}
	session, err := onLoop(s, func() (CaptureSession, error) {
		return s.handler.Capture(func(e wmipc.CaptureEvent) { stream.send(s.report, e) })
	})
	if err != nil {
		s.reply(conn, nil, err)
		return
	}
	if err := conn.SetReadDeadline(time.Time{}); err != nil {
		s.endCapture(stream, session)
		s.reply(conn, nil, fmt.Errorf("ipc: keep the capture connection: %w", err))
		return
	}
	s.reply(conn, nil, nil)
	written := make(chan struct{})
	go func() {
		defer close(written)
		defer func() { _ = conn.CloseRead() }()
		for line := range stream.lines {
			if s.write(conn, line) != nil {
				return
			}
		}
	}()
	if err := s.readCapture(r, stream, session); err != nil {
		s.post(func() { stream.send(s.report, wmipc.CaptureErrorEvent{Error: err.Error()}) })
	}
	s.endCapture(stream, session)
	select {
	case <-written:
	case <-s.done:
	}
}

func (s *Server) readCapture(r *bufio.Reader, stream *captureStream, session CaptureSession) error {
	for {
		line, err := readLine(r)
		switch {
		case errors.Is(err, wmipc.ErrInvalid):
			return fmt.Errorf("a capture command: %w", err)
		case errors.Is(err, io.EOF), errors.Is(err, net.ErrClosed):
			return nil
		case err != nil:
			return fmt.Errorf("ipc: read a capture command: %w", err)
		}
		cmd, err := parseCaptureCommand(line)
		if err != nil {
			return err
		}
		if _, err := onLoop(s, func() (struct{}, error) { return struct{}{}, s.applyCapture(stream, session, cmd) }); err != nil {
			if errors.Is(err, ErrShutdown) {
				return nil
			}
			return err
		}
	}
}

func (s *Server) endCapture(stream *captureStream, session CaptureSession) {
	s.post(func() {
		if err := session.Close(); err != nil {
			s.report(fmt.Errorf("ipc: end an input capture: %w", err))
		}
		if !stream.full {
			stream.full = true
			close(stream.lines)
		}
	})
}

func (s *Server) applyCapture(stream *captureStream, session CaptureSession, cmd CaptureCommand) error {
	if err := session.Apply(cmd); err != nil {
		return err
	}
	stream.send(s.report, wmipc.CaptureAppliedEvent{})
	return nil
}
