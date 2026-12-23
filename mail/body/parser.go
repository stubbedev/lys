package body

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	WorkerRequests = 64
	DefaultTimeout = 30 * time.Second
	waitDelay      = time.Second
	maxStderr      = 4 << 10
)

type Parser struct {
	path    string
	memory  int64
	timeout time.Duration
	idle    chan *worker
}

func Beside(exe string) (string, error) {
	dir := filepath.Dir(exe)
	tried := []string{
		filepath.Join(dir, Program),
		filepath.Join(filepath.Dir(dir), "libexec", filepath.Base(exe), Program),
	}
	errs := make([]error, 0, len(tried))
	for _, path := range tried {
		if _, err := exec.LookPath(path); err != nil {
			errs = append(errs, err)
			continue
		}
		return path, nil
	}
	return "", fmt.Errorf("no %s for %s at %s: %w", Program, exe, strings.Join(tried, " or "), errors.Join(errs...))
}

func NewParser(path string, memory int64, timeout time.Duration) (*Parser, error) {
	if !filepath.IsAbs(path) || filepath.Base(path) != Program {
		return nil, fmt.Errorf("the body parser %q is not an absolute path to %s", path, Program)
	}
	if _, err := exec.LookPath(path); err != nil {
		return nil, fmt.Errorf("the body parser %s: %w", path, err)
	}
	if memory <= 0 || timeout <= 0 {
		return nil, fmt.Errorf("the body parser %s: memory %d and timeout %v must be positive", path, memory, timeout)
	}
	return &Parser{path: path, memory: memory, timeout: timeout, idle: make(chan *worker, 1)}, nil
}

func (p *Parser) Close() {
	select {
	case w := <-p.idle:
		w.stop()
	default:
	}
}

type helperError struct {
	known error
	said  string
}

func (e helperError) Error() string {
	if e.said == "" {
		return fmt.Sprintf("%s: %v", Program, e.known)
	}
	return e.said
}

func (e helperError) Unwrap() error { return e.known }

type capped struct {
	buf   bytes.Buffer
	limit int
	over  bool
}

func (c *capped) Write(p []byte) (int, error) {
	if room := c.limit - c.buf.Len(); len(p) > room {
		c.buf.Write(p[:max(room, 0)])
		c.over = true
		return len(p), nil
	}
	return c.buf.Write(p)
}

type worker struct {
	cmd    *exec.Cmd
	in     io.WriteCloser
	send   *bufio.Writer
	out    *bufio.Reader
	stderr *capped
	served int
}

func (p *Parser) start() (*worker, error) {
	cmd := exec.Command(p.path, "-memory", strconv.FormatInt(p.memory, 10)) //nolint:gosec // lys-mail-body, the one program lys-mail parses message bodies in
	cmd.Env = []string{}
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	cmd.WaitDelay = waitDelay
	w := &worker{cmd: cmd, stderr: &capped{limit: maxStderr}}
	cmd.Stderr = w.stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", Program, err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", Program, err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("%s: %w", Program, err)
	}
	w.in, w.send, w.out = in, bufio.NewWriter(in), bufio.NewReader(out)
	return w, nil
}

func (w *worker) kill() { _ = syscall.Kill(-w.cmd.Process.Pid, syscall.SIGKILL) }

func (w *worker) stop() {
	_ = w.in.Close()
	_ = w.cmd.Wait()
}

func (w *worker) failed(err error) error {
	w.kill()
	_ = w.in.Close()
	werr := w.cmd.Wait()
	said := strings.TrimSpace(w.stderr.buf.String())
	if exit, ok := errors.AsType[*exec.ExitError](werr); ok {
		if known := exitError(exit.ExitCode()); known != nil {
			return helperError{known: known, said: said}
		}
	}
	return fmt.Errorf("%s: %w: %s", Program, errors.Join(err, werr), said)
}

func (p *Parser) worker() (*worker, error) {
	select {
	case w := <-p.idle:
		return w, nil
	default:
		return p.start()
	}
}

func (p *Parser) release(w *worker) {
	w.served++
	if w.served >= WorkerRequests {
		w.stop()
		return
	}
	select {
	case p.idle <- w:
	default:
		w.stop()
	}
}

func (p *Parser) run(ctx context.Context, req Request) (Response, error) {
	if _, err := req.handling(); err != nil {
		return Response{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return Response{}, fmt.Errorf("%s: %w", Program, err)
	}
	w, err := p.worker()
	if err != nil {
		return Response{}, err
	}
	killed := context.AfterFunc(ctx, w.kill)
	err = WriteRequest(w.send, req)
	var resp Response
	if err == nil {
		resp, err = ReadResponse(w.out)
	}
	if !killed() {
		return Response{}, fmt.Errorf("%s: %w", Program, errors.Join(ctx.Err(), w.failed(err)))
	}
	if err != nil {
		return Response{}, w.failed(err)
	}
	p.release(w)
	return resp, nil
}

func (p *Parser) Body(ctx context.Context, raw []byte) (Body, error) {
	resp, err := p.run(ctx, Request{Kind: KindBody, Messages: []Message{{raw}}})
	if err != nil {
		return Body{}, err
	}
	if resp.Body == nil {
		return Body{}, fmt.Errorf("%s: an answer without a body", Program)
	}
	return *resp.Body, nil
}

func (p *Parser) Excerpts(ctx context.Context, raws []Message) ([]string, error) {
	if len(raws) == 0 {
		return nil, nil
	}
	resp, err := p.run(ctx, Request{Kind: KindExcerpts, Messages: raws})
	if err != nil {
		return nil, err
	}
	if len(resp.Excerpts) != len(raws) {
		return nil, fmt.Errorf("%s: %d excerpts for %d messages", Program, len(resp.Excerpts), len(raws))
	}
	return resp.Excerpts, nil
}

func (p *Parser) Display(ctx context.Context, raw []byte, resources []Resource) (Display, error) {
	resp, err := p.run(ctx, Request{Kind: KindDisplay, Messages: []Message{{raw}}, Resources: resources})
	if err != nil {
		return Display{}, err
	}
	if resp.Display == nil {
		return Display{}, fmt.Errorf("%s: an answer without a message to show", Program)
	}
	return *resp.Display, nil
}

func (p *Parser) Part(ctx context.Context, raw []byte, part string) ([]byte, error) {
	resp, err := p.run(ctx, Request{Kind: KindPart, Messages: []Message{{raw}}, Part: part})
	if err != nil {
		return nil, err
	}
	if resp.Part == nil {
		resp.Part = []byte{}
	}
	return resp.Part, nil
}
