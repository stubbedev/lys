package mailheader

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestSplitReadsEveryRFC5322FieldName(t *testing.T) {
	raw := "From: a@x\r\nX-CopenhostA/S-Class: ham\r\nX-Foo[1]: x\r\nX-A@B: y\r\nSubject: hi\r\n\r\nbody\r\n"
	h, body, err := Split([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"From": "a@x", "X-CopenhostA/S-Class": "ham", "X-Foo[1]": "x", "X-A@B": "y", "Subject": "hi"} {
		if got := h.Fields.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if string(body) != "body\r\n" || len(h.Skipped) != 0 {
		t.Errorf("body %q, skipped %q, want body\\r\\n and none", body, h.Skipped)
	}
}

func TestSplitUnfoldsAndTakesBareLineFeeds(t *testing.T) {
	raw := "Subject: one\n\ttwo\r\n  three\nTo:\n b@x\nSubject: again\n\nbody"
	h, body, err := Split([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if got := h.Fields["Subject"]; !reflect.DeepEqual(got, []string{"one two three", "again"}) {
		t.Errorf("Subject = %q, want one two three and again", got)
	}
	if got := h.Fields.Get("To"); got != "b@x" {
		t.Errorf("To = %q, want b@x", got)
	}
	if string(body) != "body" {
		t.Errorf("body %q, want body", body)
	}
}

func TestSplitSkipsAndReportsLinesThatAreNoField(t *testing.T) {
	raw := " stray fold\r\nFrom: a@x\r\nno colon here\r\nBad\x01Name: v\r\nSpaced Name: v\r\nSubject: hi\r\n\r\nbody"
	h, body, err := Split([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{" stray fold", "no colon here", "Bad\x01Name: v", "Spaced Name: v"}; !reflect.DeepEqual(h.Skipped, want) {
		t.Errorf("skipped %q, want %q", h.Skipped, want)
	}
	if h.Fields.Get("From") != "a@x" || h.Fields.Get("Subject") != "hi" || string(body) != "body" {
		t.Errorf("fields %v, body %q, want From, Subject and the body", h.Fields, body)
	}
	if len(h.Fields) != 2 {
		t.Errorf("fields %v, want only From and Subject", h.Fields)
	}
}

func TestSplitWithoutABlankLineIsAllHeader(t *testing.T) {
	h, body, err := Split([]byte("Subject: hi\r\n folded"))
	if err != nil || body != nil || h.Fields.Get("Subject") != "hi folded" {
		t.Errorf("Split = %v, %q, %v, want Subject hi folded and no body", h.Fields, body, err)
	}
	h, body, err = Split([]byte("\r\nbody"))
	if err != nil || len(h.Fields) != 0 || string(body) != "body" {
		t.Errorf("Split of no header = %v, %q, %v, want no fields and the body", h.Fields, body, err)
	}
}

func TestSplitRefusesAHeaderPastMax(t *testing.T) {
	line := "X: " + strings.Repeat("a", Max-len("X: \r\n\r\n")) + "\r\n"
	if _, _, err := Split([]byte(line + "\r\nbody")); err != nil {
		t.Errorf("a header of exactly %d bytes: %v, want it read", Max, err)
	}
	if _, _, err := Split([]byte("Y" + line + "\r\nbody")); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a header of %d bytes: %v, want ErrTooLarge", Max+1, err)
	}
	if _, _, err := Split([]byte(strings.Repeat("a", Max+1))); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a header without an end past %d bytes: %v, want ErrTooLarge", Max, err)
	}
}

func TestIsName(t *testing.T) {
	for name, want := range map[string]bool{"X-A/B": true, "~!": true, "": false, "A B": false, "A:B": false, "é": false, "A\x7f": false} {
		if got := IsName([]byte(name)); got != want {
			t.Errorf("IsName(%q) = %v, want %v", name, got, want)
		}
	}
}
