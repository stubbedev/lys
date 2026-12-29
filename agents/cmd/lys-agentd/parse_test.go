package main

import (
	"errors"
	"flag"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	var out strings.Builder
	if version, err := parse(nil, &out); err != nil || version {
		t.Error(version, err)
	}
	if version, err := parse([]string{"--version"}, &out); err != nil || !version || out.Len() > 0 {
		t.Error(version, err, out.String())
	}
	if _, err := parse([]string{"-h"}, &out); !errors.Is(err, flag.ErrHelp) || out.String() != usage {
		t.Error(err, out.String())
	}
	if _, err := parse([]string{"x"}, &out); err == nil {
		t.Error("an argument was taken")
	}
}
