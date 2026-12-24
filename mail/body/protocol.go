package body

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"runtime/debug"
	"slices"
	"strconv"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/kernfs"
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
)

type Message [][]byte

func (m Message) size() int {
	n := 0
	for _, piece := range m {
		n += len(piece)
	}
	return n
}

func (m Message) Whole() []byte {
	if len(m) == 1 {
		return m[0]
	}
	return slices.Concat(m...)
}

type Request struct {
	Kind      Kind
	Messages  []Message
	Part      string
	Resources []Resource
}

type Response struct {
	Body     *Body
	Excerpts []string
	Display  *Display
	Part     []byte
}

type handling struct {
	part, resources bool
	check           func(Request) error
	answer          func(Request) (Response, error)
}

var handlings = map[Kind]handling{
	KindBody:     {check: Request.one, answer: answerBody},
	KindExcerpts: {check: Request.excerpts, answer: answerExcerpts},
	KindDisplay:  {resources: true, check: Request.display, answer: answerDisplay},
	KindPart:     {part: true, check: Request.one, answer: answerPart},
}

func (r Request) one() error {
	if len(r.Messages) != 1 {
		return fmt.Errorf("a %s request of %d messages, want 1", r.Kind, len(r.Messages))
	}
	if n := r.Messages[0].size(); n > MaxMessage {
		return fmt.Errorf("%w: %d bytes, past %d", ErrTooLarge, n, MaxMessage)
	}
	return nil
}

func (r Request) display() error {
	if err := r.one(); err != nil {
		return err
	}
	return checkResources(r.Resources)
}

func (r Request) excerpts() error {
	if len(r.Messages) > MaxExcerpts {
		return fmt.Errorf("an excerpt request of %d messages, past %d", len(r.Messages), MaxExcerpts)
	}
	for i, m := range r.Messages {
		if n := m.size(); n > MaxExcerptInput {
			return fmt.Errorf("excerpt %d: %w: %d bytes, past %d", i, ErrTooLarge, n, MaxExcerptInput)
		}
	}
	return nil
}

func (r Request) handling() (handling, error) {
	h, known := handlings[r.Kind]
	if r.Part != "" && !h.part {
		return handling{}, fmt.Errorf("a %s request naming part %q", r.Kind, r.Part)
	}
	if len(r.Resources) > 0 && !h.resources {
		return handling{}, fmt.Errorf("a %s request with %d remote resources", r.Kind, len(r.Resources))
	}
	if !known {
		return handling{}, fmt.Errorf("a request of kind %q, want %q, %q, %q or %q", r.Kind, KindBody, KindExcerpts, KindDisplay, KindPart)
	}
	return h, h.check(r)
}

func answerBody(r Request) (Response, error) {
	b, err := Parse(r.Messages[0].Whole())
	if err != nil {
		return Response{}, err
	}
	return Response{Body: &b}, nil
}

func answerDisplay(r Request) (Response, error) {
	d, err := Show(r.Messages[0].Whole(), r.Resources)
	if err != nil {
		return Response{}, err
	}
	return Response{Display: &d}, nil
}

func answerPart(r Request) (Response, error) {
	p, err := Part(r.Messages[0].Whole(), r.Part)
	if err != nil {
		return Response{}, err
	}
	return Response{Part: p}, nil
}

func answerExcerpts(r Request) (Response, error) {
	out := make([]string, len(r.Messages))
	for i, m := range r.Messages {
		out[i] = Excerpt(m.Whole())
	}
	return Response{Excerpts: out}, nil
}

func Answer(req Request) (Response, error) {
	h, err := req.handling()
	if err != nil {
		return Response{}, err
	}
	return h.answer(req)
}

func Serve(r io.Reader, w io.Writer) error {
	in, out := bufio.NewReader(r), bufio.NewWriter(w)
	for {
		req, err := ReadRequest(in)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		resp, err := Answer(req)
		if err != nil {
			return err
		}
		if err := WriteResponse(out, resp); err != nil {
			return err
		}
	}
}

const (
	exitFailed   = 1
	exitDamaged  = 3
	exitTooLarge = 4
	exitNoPart   = 5
	exitBadFrame = 6
)

var exits = [...]struct {
	code int
	err  error
}{
	{exitTooLarge, ErrTooLarge},
	{exitDamaged, ErrDamaged},
	{exitNoPart, ErrNoPart},
	{exitBadFrame, ErrFrame},
}

func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	for _, e := range exits {
		if errors.Is(err, e.err) {
			return e.code
		}
	}
	return exitFailed
}

func exitError(code int) error {
	for _, e := range exits {
		if e.code == code {
			return e.err
		}
	}
	return nil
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
	status, err := os.ReadFile(kernfs.SelfStatus)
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
