package body

import (
	"errors"
	"strings"
	"testing"
)

func TestAnswerServesEachKind(t *testing.T) {
	msg := []Message{{[]byte(alternative)}}
	for _, req := range []Request{
		{Kind: KindBody, Messages: msg},
		{Kind: KindExcerpts, Messages: []Message{{[]byte("\r\none")}, {[]byte("\r"), []byte("\nt"), []byte("wo")}}},
		{Kind: KindDisplay, Messages: msg},
		{Kind: KindPart, Messages: msg, Part: "2"},
	} {
		resp, err := Answer(req)
		if err != nil {
			t.Fatalf("%s: %v", req.Kind, err)
		}
		switch {
		case req.Kind == KindBody && resp.Body == nil,
			req.Kind == KindExcerpts && len(resp.Excerpts) != 2,
			req.Kind == KindDisplay && resp.Display == nil,
			req.Kind == KindPart && resp.Part == nil:
			t.Errorf("%s: answer %+v", req.Kind, resp)
		}
	}
}

func TestAnswerRefusesWhatItsKindDoesNotTake(t *testing.T) {
	msg := []Message{{[]byte(alternative)}}
	for name, c := range map[string]struct {
		req  Request
		want string
	}{
		"part on a body":       {Request{Kind: KindBody, Messages: msg, Part: "1"}, `a body request naming part "1"`},
		"part on an unknown":   {Request{Kind: "x", Messages: msg, Part: "1"}, `a x request naming part "1"`},
		"resources on a part":  {Request{Kind: KindPart, Messages: msg, Part: "1", Resources: []Resource{{}}}, "a part request with 1 remote resources"},
		"unknown kind":         {Request{Kind: "x", Messages: msg}, `a request of kind "x"`},
		"two bodies":           {Request{Kind: KindBody, Messages: []Message{nil, nil}}, "a body request of 2 messages, want 1"},
		"no display":           {Request{Kind: KindDisplay}, "a display request of 0 messages, want 1"},
		"too many excerpts":    {Request{Kind: KindExcerpts, Messages: make([]Message, MaxExcerpts+1)}, "an excerpt request of 501 messages"},
		"too large an excerpt": {Request{Kind: KindExcerpts, Messages: []Message{{make([]byte, MaxExcerptInput), []byte("x")}}}, "excerpt 0: "},
	} {
		if _, err := Answer(c.req); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	if _, err := Answer(Request{Kind: KindPart, Messages: []Message{{make([]byte, MaxMessage+1)}}}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a part request past the message size: %v, want ErrTooLarge", err)
	}
}

func TestExitCodesCarryTheKnownErrorsAcross(t *testing.T) {
	for _, known := range []error{ErrTooLarge, ErrDamaged, ErrNoPart} {
		code := ExitCode(known)
		if code == 0 || code == exitFailed || !errors.Is(exitError(code), known) {
			t.Errorf("%v: exit %d reads back as %v", known, code, exitError(code))
		}
	}
	if ExitCode(nil) != 0 || ExitCode(errors.New("other")) != exitFailed || exitError(exitFailed) != nil || exitError(0) != nil {
		t.Error("an unknown error is not exit 1, or exit 0 or 1 reads back as a known error")
	}
}
