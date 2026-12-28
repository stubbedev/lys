package search

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/desktop/config"
)

// slowServer answers with lines, each after pause.
type slowServer struct {
	pause time.Duration
	lines []string
}

func (s slowServer) RoundTrip(req *http.Request) (*http.Response, error) {
	r, w := io.Pipe()
	go func() {
		for _, line := range s.lines {
			select {
			case <-req.Context().Done():
				w.CloseWithError(req.Context().Err())
				return
			case <-time.After(s.pause):
				_, _ = io.WriteString(w, line)
			}
		}
		_ = w.Close()
	}()
	return &http.Response{StatusCode: http.StatusOK, Body: r}, nil
}

func TestOnlySilenceTimesARequestOut(t *testing.T) {
	words := strings.SplitAfter(strings.Repeat("{\"message\":{\"content\":\"a\"}}\n", 10), "\n")[:10]
	for name, c := range map[string]struct {
		pause time.Duration
		want  error
	}{
		"an answer longer than the timeout": {40 * time.Second, nil},
		"a silent provider":                 {61 * time.Second, context.DeadlineExceeded},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				p, err := newHTTPAIProvider(config.LauncherAIProvider{Kind: config.ProviderOllama, Model: "m"}, time.Minute, nil)
				if err != nil {
					t.Fatal(err)
				}
				p.http.Transport = slowServer{pause: c.pause, lines: words}
				got, err := p.stream(t.Context(), []AIMessage{{Role: "user", Content: "go"}}, nil, nil)
				if !errors.Is(err, c.want) || c.want == nil && got.Content != strings.Repeat("a", len(words)) {
					t.Errorf("answers %q, %v; want the error %v", got.Content, err, c.want)
				}
			})
		})
	}
}
