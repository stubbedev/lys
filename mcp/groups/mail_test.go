package groups

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

type fakeMail struct {
	accounts   []mailapi.Account
	folders    map[string][]mailapi.Folder
	msgs       map[string][]mailapi.Summary
	env        map[int64]mailapi.Envelope
	body       map[int64]mailapi.Body
	sent       []mailapi.Draft
	sentFiles  [][]string
	drafts     []mailapi.Draft
	lastLimit  uint32
	lastCursor mailapi.Cursor
}

func newFakeMail() *fakeMail {
	return &fakeMail{
		accounts: []mailapi.Account{{ID: "work", Name: "Work", Address: "me@example.org"}, {ID: "private", Name: "Private"}},
		folders: map[string][]mailapi.Folder{
			"work":    {{Name: "INBOX", Role: mailapi.RoleInbox, Unread: 2}, {Name: "[Gmail]/Spam", Role: mailapi.RoleJunk, Unread: 1}},
			"private": {{Name: "INBOX", Role: mailapi.RoleInbox, Unread: 5}},
		},
		msgs: map[string][]mailapi.Summary{
			"work/INBOX":        {{ID: 7, Thread: 3, Date: 100, Account: "work", Subject: "Hi", FromAddr: "a@b"}},
			"work/[Gmail]/Spam": {{ID: 8, Account: "work", Subject: "Spam"}},
			"private/INBOX":     {{ID: 9, Account: "private", Subject: "Secret"}},
		},
		env: map[int64]mailapi.Envelope{
			7: {ID: 7, Account: "work", Folder: "INBOX", Subject: "Hi", From: mailapi.Address{Addr: "a@b"}},
			8: {ID: 8, Account: "work", Folder: "[Gmail]/Spam", Subject: "Spam"},
		},
		body: map[int64]mailapi.Body{7: {Text: "hello"}},
	}
}

func (f *fakeMail) Accounts(context.Context) ([]mailapi.Account, error) { return f.accounts, nil }
func (f *fakeMail) Folders(_ context.Context, a string) ([]mailapi.Folder, error) {
	return f.folders[a], nil
}

func (f *fakeMail) Page(_ context.Context, a, folder string, _ mailapi.Cursor, limit uint32) ([]mailapi.Summary, error) {
	f.lastLimit = limit
	m := f.msgs[a+"/"+folder]
	out := make([]mailapi.Summary, 0, min(len(m), int(limit)+5))
	for i := 0; i < int(limit)+5 && i < len(m)+5; i++ {
		out = append(out, mailapi.Summary{ID: int64(i + 1), Date: int64(100 - i), Account: a, Subject: "msg"})
	}
	return out, nil
}

func (f *fakeMail) Inboxes(_ context.Context, cursor mailapi.Cursor, limit uint32) ([]mailapi.Summary, error) {
	f.lastCursor = cursor
	return f.Page(context.Background(), "work", "INBOX", cursor, limit)
}

func (f *fakeMail) NewestUnread(ctx context.Context, a, folder string, limit uint32) ([]mailapi.Summary, error) {
	return f.Page(ctx, a, folder, mailapi.Cursor{}, limit)
}

func (f *fakeMail) Envelope(_ context.Context, id int64) (mailapi.Envelope, error) {
	return f.env[id], nil
}

func (f *fakeMail) Body(_ context.Context, id int64) (mailapi.Body, error) { return f.body[id], nil }

func (f *fakeMail) Display(_ context.Context, id int64, _ bool) ([]byte, error) {
	return []byte("display"), nil
}

func (f *fakeMail) Thread(ctx context.Context, _ int64, limit uint32) ([]mailapi.Summary, error) {
	return f.Page(ctx, "work", "INBOX", mailapi.Cursor{}, limit)
}

func (f *fakeMail) Search(ctx context.Context, _ string, _ int64, limit uint32) ([]mailapi.Summary, error) {
	return f.Page(ctx, "work", "INBOX", mailapi.Cursor{}, limit)
}
func (f *fakeMail) Source(context.Context, int64) ([]byte, error) { return []byte("source"), nil }
func (f *fakeMail) Attachment(context.Context, int64, string) ([]byte, error) {
	return []byte("att"), nil
}
func (f *fakeMail) MarkRead(context.Context, []int64, bool) error                  { return nil }
func (f *fakeMail) Flag(context.Context, []int64, bool) error                      { return nil }
func (f *fakeMail) Archive(context.Context, []int64) error                         { return nil }
func (f *fakeMail) Move(context.Context, []int64, string) ([]mailapi.Moved, error) { return nil, nil }

func (f *fakeMail) MoveTo(context.Context, []int64, mailapi.Role) ([]mailapi.Moved, error) {
	return nil, nil
}
func (f *fakeMail) Delete(context.Context, []int64) error { return nil }
func (f *fakeMail) Sync(context.Context, string) error    { return nil }
func (f *fakeMail) Identities(context.Context) ([]mailapi.Identity, error) {
	return []mailapi.Identity{{Account: "work", Address: "me@example.org"}}, nil
}

func (f *fakeMail) SaveDraft(_ context.Context, d mailapi.Draft, files []string) (mailapi.Saved, error) {
	f.drafts = append(f.drafts, d)
	return mailapi.Saved{ID: 42}, nil
}

func (f *fakeMail) Draft(context.Context, int64) (mailapi.Resumed, error) {
	return mailapi.Resumed{}, nil
}

func (f *fakeMail) Send(_ context.Context, d mailapi.Draft, files []string) ([]string, error) {
	f.sent = append(f.sent, d)
	f.sentFiles = append(f.sentFiles, files)
	return nil, nil
}
func (f *fakeMail) Open(context.Context, int64) error                         { return nil }
func (f *fakeMail) Compose(context.Context, []string, []string, string) error { return nil }

type allowConfirmer struct {
	calls int
	act   string
}

func (a *allowConfirmer) Confirm(_ context.Context, _, action string) (dialogqueueipc.Decision, error) {
	a.calls++
	a.act = action
	return dialogqueueipc.AllowOnce, nil
}

func TestMailEndToEndOverStdio(t *testing.T) {
	backend := newFakeMail()
	settings := mcp.DefaultSettings()
	settings.Deny.Groups = []string{"secrets"}
	settings.Deny.Tools = []string{"mail.delete"}
	confirmed := &allowConfirmer{}
	reg := mcp.NewRegistry([]mcp.Group{NewMailGroup(backend)}, settings, confirmed, nil)
	settings.Mail.Accounts.Deny = []string{"private"}
	settings.Mail.Folders.Deny = []string{"[Gmail]/Spam"}
	policy := func(string) mcp.Policy {
		return mcp.Policy{Settings: settings, Home: t.TempDir()}
	}
	srv := mcp.NewServer(reg, policy)
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"mail.accounts","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"mail.search","arguments":{"terms":"hi","limit":200}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"mail.body","arguments":{"id":7}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"mail.save_draft","arguments":{"account":"work","to":["a@b"],"subject":"Draft","text":"body"}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"mail.send","arguments":{"account":"work","to":["a@b"],"subject":"Hello","text":"secret body"}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"mail.delete","arguments":{"ids":[7]}}}`,
		`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"mail.folders","arguments":{"account":"private"}}}`,
		`{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"mail.list","arguments":{"account":"work","folder":"[Gmail]/Spam"}}}`,
	}, "\n") + "\n"
	var out bytes.Buffer
	if err := srv.Serve(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	byID := map[int]string{}
	for line := range strings.SplitSeq(strings.TrimSpace(out.String()), "\n") {
		var resp struct {
			ID int `json:"id"`
		}
		if err := json.Unmarshal([]byte(line), &resp); err != nil {
			t.Fatalf("decode %s: %v", line, err)
		}
		byID[resp.ID] = line
	}
	if len(byID) != 10 {
		t.Fatalf("responses = %d: %s", len(byID), out.String())
	}
	lines := make([]string, 10)
	for i := range lines {
		lines[i] = byID[i+1]
	}
	var initResp map[string]any
	_ = json.Unmarshal([]byte(lines[0]), &initResp)
	if initResp["result"] == nil {
		t.Fatalf("initialize failed: %s", lines[0])
	}
	if !strings.Contains(lines[1], "mail.send") || strings.Contains(lines[1], "mail.delete") {
		t.Fatalf("tools/list wrong: %s", lines[1])
	}
	if strings.Contains(lines[2], "private") || !strings.Contains(lines[2], "work") {
		t.Fatalf("denied account leaked or work missing: %s", lines[2])
	}
	if !strings.Contains(lines[3], "msg") || backend.lastLimit > mailMaxLimit {
		t.Fatalf("over-cap page or search wrong limit=%d: %s", backend.lastLimit, lines[3])
	}
	if !strings.Contains(lines[4], "hello") {
		t.Fatalf("body missing: %s", lines[4])
	}
	if len(backend.drafts) != 1 {
		t.Fatalf("draft not saved")
	}
	if len(backend.sent) != 1 || confirmed.calls != 1 || !strings.Contains(confirmed.act, "Hello") || !strings.Contains(confirmed.act, "a@b") {
		t.Fatalf("send confirmation wrong calls=%d act=%q sent=%d", confirmed.calls, confirmed.act, len(backend.sent))
	}
	if !strings.Contains(lines[7], `"code":-32602`) || !strings.Contains(lines[7], "unknown tool") {
		t.Fatalf("denied tool not unknown: %s", lines[7])
	}
	if !strings.Contains(lines[8], "isError") {
		t.Fatalf("denied account not refused: %s", lines[8])
	}
	if !strings.Contains(lines[9], "isError") {
		t.Fatalf("denied folder not refused: %s", lines[9])
	}
	if !strings.Contains(lines[2], "lys.untrusted") {
		t.Fatalf("result not marked untrusted: %s", lines[2])
	}
	srv.NotifyToolsChanged()
}

func TestMailInboxesPagesWithTheCursorItReturns(t *testing.T) {
	backend := newFakeMail()
	g := NewMailGroup(backend)
	res, err := callTool(t, g, mcp.DefaultSettings(), nil, "mail.inboxes", `{"limit":3}`)
	if err != nil {
		t.Fatal(err)
	}
	page := res.Data.(mcp.Page[mailapi.Summary])
	if len(page.Items) != 3 || page.NextCursor != "98:3" {
		t.Fatalf("first page = %d items, cursor %q; want 3 and 98:3", len(page.Items), page.NextCursor)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "mail.inboxes", `{"limit":3,"cursor":"`+page.NextCursor+`"}`); err != nil {
		t.Fatal(err)
	}
	if backend.lastCursor != (mailapi.Cursor{Date: 98, ID: 3}) {
		t.Fatalf("backend cursor = %+v, want the returned one", backend.lastCursor)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "mail.inboxes", `{"cursor":"bogus"}`); err == nil {
		t.Fatal("bogus cursor accepted")
	}
}
