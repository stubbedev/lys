package contentindex

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/desktop/dochelper"
)

func TestReadersPictureReadsThroughTheHelper(t *testing.T) {
	var got string
	r := &Readers{Text: func(_ context.Context, path string) (string, error) { got = path; return "invoice 42", nil }}
	text, err := r.Picture(t.Context(), "/shots/one.png")
	if err != nil || text != "invoice 42" || got != "/shots/one.png" {
		t.Fatalf("Picture = %q, %v by %q", text, err, got)
	}
}

func TestReadersPictureNoTextIsUnreadable(t *testing.T) {
	r := &Readers{Text: func(context.Context, string) (string, error) { return "", dochelper.ErrNotText }}
	_, err := r.Picture(t.Context(), "/shots/one.png")
	if !errors.Is(err, ErrUnreadable) || !errors.Is(err, dochelper.ErrNotText) {
		t.Fatalf("Picture = %v, want unreadable wrapping ErrNotText", err)
	}
}

func TestReadersPictureAFailedHelperIsNotUnreadable(t *testing.T) {
	r := &Readers{Text: func(context.Context, string) (string, error) { return "", dochelper.ErrTimeout }}
	_, err := r.Picture(t.Context(), "/shots/one.png")
	if errors.Is(err, ErrUnreadable) || !errors.Is(err, dochelper.ErrTimeout) {
		t.Fatalf("Picture = %v, want the timeout not unreadable", err)
	}
}
