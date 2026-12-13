package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stubbedev/lys/mail/body"
)

func TestRunAnswersOneRequestWithinItsMemory(t *testing.T) {
	req, err := json.Marshal(body.Request{Kind: body.KindExcerpts, Messages: [][]byte{[]byte("\r\nhello")}})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{"-memory", "1073741824"}, bytes.NewReader(req), &out); err != nil {
		t.Fatal(err)
	}
	var resp body.Response
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil || len(resp.Excerpts) != 1 || resp.Excerpts[0] != "hello" {
		t.Fatalf("answer %q %v", out.String(), err)
	}
}

func TestRunRefusesABadCommandLine(t *testing.T) {
	for _, args := range [][]string{{}, {"-memory", "0"}, {"-memory", "1024", "extra"}, {"-bogus"}} {
		if err := run(args, strings.NewReader("{}"), &bytes.Buffer{}); err == nil {
			t.Errorf("%q was accepted", args)
		}
	}
}
