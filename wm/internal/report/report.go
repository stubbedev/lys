package report

import (
	"fmt"
	"io"
	"strconv"
	"sync"
	"time"
)

const (
	Queue    = 256
	Interval = 10 * time.Second
	prefix   = "lys-wm: "
)

type Log struct {
	now     func() time.Duration
	w       io.Writer
	lines   chan string
	done    chan error
	mu      sync.Mutex
	last    string
	lastAt  time.Duration
	repeats int
	dropped int
	closed  bool
}

func Start(w io.Writer, now func() time.Duration) *Log {
	l := &Log{now: now, w: w, lines: make(chan string, Queue), done: make(chan error, 1)}
	go l.write()
	return l
}

func (l *Log) Report(err error) {
	msg := err.Error()
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		_, _ = io.WriteString(l.w, line(msg))
		return
	}
	at := l.now()
	if msg == l.last {
		l.repeats++
		if at-l.lastAt >= Interval {
			l.send(l.repeatLine())
			l.repeats, l.lastAt = 0, at
		}
		return
	}
	if l.repeats > 0 {
		l.send(l.repeatLine())
	}
	l.last, l.lastAt, l.repeats = msg, at, 0
	l.send(line(msg))
}

func (l *Log) repeatLine() string {
	return line(l.last + " (" + strconv.Itoa(l.repeats) + " more times)")
}

func (l *Log) droppedLine() string {
	return line(strconv.Itoa(l.dropped) + " reports dropped while stderr took none")
}

func (l *Log) send(line string) {
	if l.dropped > 0 {
		select {
		case l.lines <- l.droppedLine():
			l.dropped = 0
		default:
			l.dropped++
			return
		}
	}
	select {
	case l.lines <- line:
	default:
		l.dropped++
	}
}

func (l *Log) write() {
	var failed error
	buf := make([]byte, 0, 4096)
	for line := range l.lines {
		buf = append(buf[:0], line...)
		buf = l.drain(buf)
		if failed != nil {
			continue
		}
		if _, err := l.w.Write(buf); err != nil {
			failed = fmt.Errorf("report: write the reports: %w", err)
		}
	}
	l.done <- failed
}

func (l *Log) drain(buf []byte) []byte {
	for range len(l.lines) {
		line, ok := <-l.lines
		if !ok {
			return buf
		}
		buf = append(buf, line...)
	}
	return buf
}

func (l *Log) Close() error {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return nil
	}
	if l.repeats > 0 {
		l.lines <- l.repeatLine()
	}
	if l.dropped > 0 {
		l.lines <- l.droppedLine()
	}
	l.closed = true
	close(l.lines)
	l.mu.Unlock()
	return <-l.done
}

func Now(w io.Writer) func(error) {
	return func(err error) { _, _ = io.WriteString(w, line(err.Error())) }
}

func line(msg string) string {
	return prefix + msg + "\n"
}
