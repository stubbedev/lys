package groups

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/clipboardipc"
)

type fakeClipboard struct {
	contents map[string]string
	did      []string
	err      error
}

var remembered = []clipboardipc.Entry{
	{ID: "5", Mime: "text/plain", Kind: clipboardipc.Text, Size: 5, Preview: "hello"},
	{ID: "4", Mime: "image/png", Kind: clipboardipc.Image, Size: 4},
	{ID: "3", Mime: "text/plain", Kind: clipboardipc.Text, Size: 3, Preview: "old"},
	{ID: "2", Mime: "application/pdf", Kind: clipboardipc.Other, Size: 4},
	{ID: "1", Mime: "text/latin", Kind: clipboardipc.Text, Size: 1},
}

func (f *fakeClipboard) Copy(_ context.Context, text string) error {
	f.did = append(f.did, "copy "+text)
	return f.err
}

func (f *fakeClipboard) List(_ context.Context, limit uint32) ([]clipboardipc.Entry, error) {
	return slices.Clone(remembered[:min(len(remembered), int(limit))]), f.err
}

func (f *fakeClipboard) Read(_ context.Context, id string) ([]byte, error) {
	return []byte(f.contents[id]), f.err
}

func (f *fakeClipboard) CopyEntry(_ context.Context, id string) error {
	f.did = append(f.did, "copy entry "+id)
	return f.err
}

func clipboardTool(t *testing.T, svc ClipboardService, tool, args string) (mcp.Result, error) {
	t.Helper()
	return callTool(t, NewClipboardGroup(svc), mcp.DefaultSettings(), nil, tool, args)
}

func TestClipboardHistoryIsLimitedAndFiltered(t *testing.T) {
	for args, want := range map[string]string{
		`{}`:                        "5 4 3 2 1",
		`{"limit":2}`:               "5 4",
		`{"kind":"text"}`:           "5 3 1",
		`{"kind":"text","limit":2}`: "5 3",
		`{"kind":"files"}`:          "",
	} {
		res, err := clipboardTool(t, &fakeClipboard{}, "clipboard.history", args)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, e := range res.Data.([]clipboardipc.Entry) {
			ids = append(ids, e.ID)
		}
		if got := strings.Join(ids, " "); got != want {
			t.Errorf("history of %s = %q, want %q", args, got, want)
		}
	}
}

func TestClipboardReadGivesTextAndImages(t *testing.T) {
	svc := &fakeClipboard{contents: map[string]string{"5": "hello", "4": "\x89PNG", "2": "%PDF", "1": "\xe9"}}
	if res, err := clipboardTool(t, svc, "clipboard.read", `{"id":"5"}`); err != nil || res.Text != "hello" {
		t.Errorf("a text reads as %+v, %v", res, err)
	}
	if res, err := clipboardTool(t, svc, "clipboard.read", `{"id":"4"}`); err != nil || string(res.Blob) != "\x89PNG" || res.MimeType != "image/png" {
		t.Errorf("an image reads as %+v, %v", res, err)
	}
	for id, want := range map[string]string{"2": "neither text nor an image", "1": "not UTF-8", "9": dbusx.ErrNotFound.Error()} {
		if res, err := clipboardTool(t, svc, "clipboard.read", `{"id":"`+id+`"}`); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("entry %s reads as %+v, %v, want it refused as %s", id, res, err, want)
		}
	}
}

func TestClipboardCopiesAndTellsFailures(t *testing.T) {
	svc := &fakeClipboard{}
	calls := map[string]string{"clipboard.copy_text": `{"text":"hi"}`, "clipboard.copy_entry": `{"id":"4"}`, "clipboard.history": `{}`, "clipboard.read": `{"id":"5"}`}
	for tool, args := range calls {
		if _, err := clipboardTool(t, svc, tool, args); err != nil {
			t.Errorf("%s: %v", tool, err)
		}
	}
	slices.Sort(svc.did)
	if !slices.Equal(svc.did, []string{"copy entry 4", "copy hi"}) {
		t.Errorf("did %q", svc.did)
	}
	svc.err = dbusx.ErrUnavailable
	for tool, args := range calls {
		if _, err := clipboardTool(t, svc, tool, args); !errors.Is(err, dbusx.ErrUnavailable) {
			t.Errorf("%s without a history: %v", tool, err)
		}
	}
}
