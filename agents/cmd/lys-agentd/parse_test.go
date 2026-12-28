package main

import (
	"errors"
	"flag"
	"io"
	"testing"
)

func TestParse(t *testing.T) {
	if err := parse(nil, io.Discard); err != nil {
		t.Error(err)
	}
	if err := parse([]string{"-h"}, io.Discard); !errors.Is(err, flag.ErrHelp) {
		t.Error(err)
	}
	if err := parse([]string{"x"}, io.Discard); err == nil {
		t.Error("an argument was taken")
	}
}
