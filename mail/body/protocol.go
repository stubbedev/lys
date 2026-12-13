package body

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"runtime/debug"
	"strconv"

	"github.com/stubbedev/lys/lib/intconv"
	"golang.org/x/sys/unix"
)

const Program = "lys-mail-body"

type Kind string

const (
	KindBody     Kind = "body"
	KindExcerpts Kind = "excerpts"
	KindDisplay  Kind = "display"
	KindPart     Kind = "part"
)

const (
	MaxExcerptInput = 64 << 10
	MaxExcerpts     = 500
	maxRequest      = (MaxMessage+MaxResources)/3*4 + 1<<20
	maxResponse     = MaxDisplay/3*4 + 1<<20
)

type Request struct {
	Kind      Kind       `json:"kind"`
	Messages  [][]byte   `json:"messages"`
	Part      string     `json:"part,omitempty"`
	Resources []Resource `json:"resources,omitempty"`
}

type Response struct {
	Body     *Body    `json:"body,omitempty"`
	Excerpts []string `json:"excerpts,omitempty"`
	Display  *Display `json:"display,omitempty"`
	Part     []byte   `json:"part,omitempty"`
}

func (r Request) one() error {
	if len(r.Messages) != 1 {
		return fmt.Errorf("a %s request of %d messages, want 1", r.Kind, len(r.Messages))
	}
	if len(r.Messages[0]) > MaxMessage {
		return fmt.Errorf("%w: %d bytes, past %d", ErrTooLarge, len(r.Messages[0]), MaxMessage)
	}
	return nil
}

func (r Request) validate() error {
	if r.Kind != KindPart && r.Part != "" {
		return fmt.Errorf("a %s request naming part %q", r.Kind, r.Part)
	}
	if r.Kind != KindDisplay && len(r.Resources) > 0 {
		return fmt.Errorf("a %s request with %d remote resources", r.Kind, len(r.Resources))
	}
	switch r.Kind {
	case KindBody, KindPart:
		return r.one()
	case KindDisplay:
		if err := r.one(); err != nil {
			return err
		}
		return checkResources(r.Resources)
	case KindExcerpts:
		if len(r.Messages) > MaxExcerpts {
			return fmt.Errorf("an excerpt request of %d messages, past %d", len(r.Messages), MaxExcerpts)
		}
		for i, m := range r.Messages {
			if len(m) > MaxExcerptInput {
				return fmt.Errorf("excerpt %d: %w: %d bytes, past %d", i, ErrTooLarge, len(m), MaxExcerptInput)
			}
		}
	default:
		return fmt.Errorf("a request of kind %q, want %q, %q, %q or %q", r.Kind, KindBody, KindExcerpts, KindDisplay, KindPart)
	}
	return nil
}

func Answer(req Request) (Response, error) {
	if err := req.validate(); err != nil {
		return Response{}, err
	}
	switch req.Kind {
	case KindBody:
		b, err := Parse(req.Messages[0])
		if err != nil {
			return Response{}, err
		}
		return Response{Body: &b}, nil
	case KindDisplay:
		d, err := Show(req.Messages[0], req.Resources)
		if err != nil {
			return Response{}, err
		}
		return Response{Display: &d}, nil
	case KindPart:
		p, err := Part(req.Messages[0], req.Part)
		if err != nil {
			return Response{}, err
		}
		return Response{Part: p}, nil
	}
	out := make([]string, len(req.Messages))
	for i, m := range req.Messages {
		out[i] = Excerpt(m)
	}
	return Response{Excerpts: out}, nil
}

func Serve(r io.Reader, w io.Writer) error {
	data, err := io.ReadAll(io.LimitReader(r, maxRequest+1))
	if err != nil {
		return fmt.Errorf("read the request: %w", err)
	}
	if len(data) > maxRequest {
		return fmt.Errorf("%w: a request past %d bytes", ErrTooLarge, maxRequest)
	}
	var req Request
	if err := json.Unmarshal(data, &req); err != nil {
		return fmt.Errorf("read the request: %w", err)
	}
	resp, err := Answer(req)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(resp); err != nil {
		return fmt.Errorf("write the answer: %w", err)
	}
	return nil
}

const (
	exitFailed   = 1
	exitDamaged  = 3
	exitTooLarge = 4
	exitNoPart   = 5
)

func ExitCode(err error) int {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, ErrTooLarge):
		return exitTooLarge
	case errors.Is(err, ErrDamaged):
		return exitDamaged
	case errors.Is(err, ErrNoPart):
		return exitNoPart
	default:
		return exitFailed
	}
}

func exitError(code int) error {
	switch code {
	case exitTooLarge:
		return ErrTooLarge
	case exitDamaged:
		return ErrDamaged
	case exitNoPart:
		return ErrNoPart
	default:
		return nil
	}
}

const DefaultMemory = 512 << 20

var vmData = []byte("VmData:")

func mappedData(status []byte) (uint64, error) {
	for line := range bytes.Lines(status) {
		rest, ok := bytes.CutPrefix(line, vmData)
		if !ok {
			continue
		}
		kib, ok := bytes.CutSuffix(bytes.TrimSpace(rest), []byte(" kB"))
		if !ok {
			return 0, fmt.Errorf("the VmData line %q is no size in kB", bytes.TrimSpace(line))
		}
		n, err := strconv.ParseUint(string(bytes.TrimSpace(kib)), 10, 64)
		if err != nil || n > math.MaxUint64>>10 {
			return 0, fmt.Errorf("the VmData line %q is no size in kB", bytes.TrimSpace(line))
		}
		return n << 10, nil
	}
	return 0, errors.New("no VmData line")
}

func LimitMemory(limit int64) error {
	extra, err := intconv.Exact[uint64](limit)
	if err != nil || extra == 0 {
		return fmt.Errorf("%s: a memory limit of %d bytes is not positive", Program, limit)
	}
	status, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return fmt.Errorf("%s: read the data it maps: %w", Program, err)
	}
	mapped, err := mappedData(status)
	if err != nil {
		return fmt.Errorf("%s: %w", Program, err)
	}
	if extra > math.MaxUint64-mapped {
		return fmt.Errorf("%s: a memory limit of %d bytes past the %d it maps overflows", Program, limit, mapped)
	}
	lim := mapped + extra
	if err := unix.Setrlimit(unix.RLIMIT_DATA, &unix.Rlimit{Cur: lim, Max: lim}); err != nil {
		return fmt.Errorf("%s: limit its memory to %d bytes past the %d it maps: %w", Program, limit, mapped, err)
	}
	debug.SetMemoryLimit(limit / 2)
	return nil
}
