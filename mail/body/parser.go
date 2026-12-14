package body

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	DefaultTimeout = 30 * time.Second
	waitDelay      = time.Second
	maxStderr      = 4 << 10
)

type Parser struct {
	path    string
	memory  int64
	timeout time.Duration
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
	return &Parser{path: path, memory: memory, timeout: timeout}, nil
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

func (p *Parser) run(ctx context.Context, req Request) (Response, error) {
	if _, err := req.handling(); err != nil {
		return Response{}, err
	}
	in, err := json.Marshal(req)
	if err != nil {
		return Response{}, fmt.Errorf("encode the request: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, p.path, "-memory", strconv.FormatInt(p.memory, 10)) //nolint:gosec // lys-mail-body, the one program lys-mail parses message bodies in
	cmd.Env = []string{}
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = waitDelay
	cmd.Stdin = bytes.NewReader(in)
	stdout := &capped{limit: maxResponse}
	stderr := &capped{limit: maxStderr}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err = cmd.Run()
	if ctx.Err() != nil {
		return Response{}, fmt.Errorf("%s: %w", Program, errors.Join(ctx.Err(), err))
	}
	if err != nil {
		said := strings.TrimSpace(stderr.buf.String())
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			if known := exitError(exit.ExitCode()); known != nil {
				return Response{}, helperError{known: known, said: said}
			}
		}
		return Response{}, fmt.Errorf("%s: %w: %s", Program, err, said)
	}
	if stdout.over {
		return Response{}, fmt.Errorf("%s: an answer past %d bytes", Program, maxResponse)
	}
	var resp Response
	if err := json.Unmarshal(stdout.buf.Bytes(), &resp); err != nil {
		return Response{}, fmt.Errorf("%s: read its answer: %w", Program, err)
	}
	return resp, nil
}

func (p *Parser) Body(ctx context.Context, raw []byte) (Body, error) {
	resp, err := p.run(ctx, Request{Kind: KindBody, Messages: [][]byte{raw}})
	if err != nil {
		return Body{}, err
	}
	if resp.Body == nil {
		return Body{}, fmt.Errorf("%s: an answer without a body", Program)
	}
	return *resp.Body, nil
}

func (p *Parser) Excerpts(ctx context.Context, raws [][]byte) ([]string, error) {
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
	resp, err := p.run(ctx, Request{Kind: KindDisplay, Messages: [][]byte{raw}, Resources: resources})
	if err != nil {
		return Display{}, err
	}
	if resp.Display == nil {
		return Display{}, fmt.Errorf("%s: an answer without a message to show", Program)
	}
	return *resp.Display, nil
}

func (p *Parser) Part(ctx context.Context, raw []byte, part string) ([]byte, error) {
	resp, err := p.run(ctx, Request{Kind: KindPart, Messages: [][]byte{raw}, Part: part})
	if err != nil {
		return nil, err
	}
	if resp.Part == nil {
		resp.Part = []byte{}
	}
	return resp.Part, nil
}
