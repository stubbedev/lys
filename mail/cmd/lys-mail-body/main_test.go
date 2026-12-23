package main

import (
	"bufio"
	"bytes"
	"strings"
	"testing"

	"github.com/stubbedev/lys/mail/body"
)

func TestRunAnswersEachRequestUntilItsInputEnds(t *testing.T) {
	var in bytes.Buffer
	send := bufio.NewWriter(&in)
	for _, text := range []string{"hello", "again"} {
		if err := body.WriteRequest(send, body.Request{Kind: body.KindExcerpts, Messages: []body.Message{{[]byte("\r\n" + text)}}}); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := run([]string{"-memory", "1073741824"}, &in, &out); err != nil {
		t.Fatal(err)
	}
	answers := bufio.NewReader(&out)
	for _, want := range []string{"hello", "again"} {
		resp, err := body.ReadResponse(answers)
		if err != nil || len(resp.Excerpts) != 1 || resp.Excerpts[0] != want {
			t.Fatalf("answer %+v %v, want %q", resp, err, want)
		}
	}
	if n := answers.Buffered() + out.Len(); n != 0 {
		t.Fatalf("%d bytes past the answers", n)
	}
}

func TestRunRefusesABadCommandLine(t *testing.T) {
	for _, args := range [][]string{{}, {"-memory", "0"}, {"-memory", "1024", "extra"}, {"-bogus"}} {
		if err := run(args, strings.NewReader("{}"), &bytes.Buffer{}); err == nil {
			t.Errorf("%q was accepted", args)
		}
	}
}
