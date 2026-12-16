package groups

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/mail"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mcp"
)

const (
	mailDefaultLimit = 50
	mailMaxLimit     = 100
)

type MailBackend interface {
	Accounts(context.Context) ([]mailapi.Account, error)
	Folders(context.Context, string) ([]mailapi.Folder, error)
	Page(context.Context, string, string, mailapi.Cursor, uint32) ([]mailapi.Summary, error)
	Inboxes(context.Context, mailapi.Cursor, uint32) ([]mailapi.Summary, error)
	NewestUnread(context.Context, string, string, uint32) ([]mailapi.Summary, error)
	Envelope(context.Context, int64) (mailapi.Envelope, error)
	Body(context.Context, int64) (mailapi.Body, error)
	Display(context.Context, int64, bool) ([]byte, error)
	Thread(context.Context, int64, uint32) ([]mailapi.Summary, error)
	Search(context.Context, string, int64, uint32) ([]mailapi.Summary, error)
	Source(context.Context, int64) ([]byte, error)
	Attachment(context.Context, int64, string) ([]byte, error)
	MarkRead(context.Context, []int64, bool) error
	Flag(context.Context, []int64, bool) error
	Archive(context.Context, []int64) error
	Move(context.Context, []int64, string) ([]mailapi.Moved, error)
	MoveTo(context.Context, []int64, mailapi.Role) ([]mailapi.Moved, error)
	Delete(context.Context, []int64) error
	Sync(context.Context, string) error
	Identities(context.Context) ([]mailapi.Identity, error)
	SaveDraft(context.Context, mailapi.Draft, []string) (mailapi.Saved, error)
	Draft(context.Context, int64) (mailapi.Resumed, error)
	Send(context.Context, mailapi.Draft, []string) ([]string, error)
	Open(context.Context, int64) error
	Compose(context.Context, []string, []string, string) error
}

type MailGroup struct {
	backend MailBackend
}

func NewMailGroup(backend MailBackend) *MailGroup { return &MailGroup{backend: backend} }

func (g *MailGroup) Name() string { return "mail" }

func (g *MailGroup) Resources() []mcp.Resource { return nil }

func (g *MailGroup) ListResources(ctx context.Context) ([]mcp.Resource, error) {
	policy := mcp.PolicyOf(ctx)
	accounts, err := g.backend.Accounts(ctx)
	if err != nil {
		return nil, err
	}
	var out []mcp.Resource
	for _, a := range accounts {
		if !policy.AccountAllowed(a.ID) {
			continue
		}
		account := a.ID
		out = append(out, mcp.Resource{
			URI:      "mail://account/" + url.PathEscape(account),
			Name:     "mail account " + account,
			MimeType: "application/json",
			Account:  account,
			Read: func(ctx context.Context) (mcp.Result, error) {
				folders, err := g.backend.Folders(ctx, account)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: filterFolders(mcp.PolicyOf(ctx), folders), MimeType: "application/json"}, nil
			},
		})
		folders, err := g.backend.Folders(ctx, account)
		if err != nil {
			continue
		}
		for _, f := range folders {
			if !policy.FolderAllowed(f.Name) {
				continue
			}
			folder := f.Name
			accountCopy := account
			out = append(out, mcp.Resource{
				URI:      mailFolderURI(accountCopy, folder),
				Name:     "mail folder " + accountCopy + "/" + folder,
				MimeType: "application/json",
				Account:  accountCopy,
				Folder:   folder,
				Read: func(ctx context.Context) (mcp.Result, error) {
					msgs, err := g.backend.Page(ctx, accountCopy, folder, mailapi.Cursor{}, mailDefaultLimit)
					if err != nil {
						return mcp.Result{}, err
					}
					return mcp.Result{Data: filterSummaries(mcp.PolicyOf(ctx), msgs), MimeType: "application/json"}, nil
				},
			})
		}
	}
	return out, nil
}

func mailFolderURI(account, folder string) string {
	return "mail://folder/" + url.PathEscape(account) + "/" + url.PathEscape(folder)
}

func filterFolders(p mcp.Policy, folders []mailapi.Folder) []mailapi.Folder {
	out := make([]mailapi.Folder, 0, len(folders))
	for _, f := range folders {
		if p.FolderAllowed(f.Name) {
			out = append(out, f)
		}
	}
	return out
}

func filterSummaries(p mcp.Policy, msgs []mailapi.Summary) []mailapi.Summary {
	out := make([]mailapi.Summary, 0, len(msgs))
	for _, s := range msgs {
		if p.AccountAllowed(s.Account) {
			out = append(out, s)
		}
	}
	return out
}

func (g *MailGroup) checkEnvelope(ctx context.Context, id int64) (mailapi.Envelope, error) {
	env, err := g.backend.Envelope(ctx, id)
	if err != nil {
		return env, err
	}
	p := mcp.PolicyOf(ctx)
	if !p.AccountAllowed(env.Account) {
		return env, mcp.Unknown("account", env.Account)
	}
	if !p.FolderAllowed(env.Folder) {
		return env, mcp.Unknown("folder", env.Folder)
	}
	return env, nil
}

func (g *MailGroup) checkPaths(ctx context.Context, paths []string) error {
	p := mcp.PolicyOf(ctx)
	for _, path := range paths {
		if !p.PathAllowed(path) {
			return mcp.Unknown("path", path)
		}
	}
	return nil
}

func parseAddresses(list []string) ([]mailapi.Address, error) {
	out := make([]mailapi.Address, 0, len(list))
	for _, raw := range list {
		a, err := mail.ParseAddress(raw)
		if err != nil {
			return nil, fmt.Errorf("address %q: %w", raw, err)
		}
		out = append(out, mailapi.Address{Name: a.Name, Addr: a.Address})
	}
	return out, nil
}

type mailDraftArgs struct {
	Account     string   `json:"account"`
	From        string   `json:"from"`
	To          []string `json:"to"`
	Cc          []string `json:"cc"`
	Bcc         []string `json:"bcc"`
	Subject     string   `json:"subject"`
	Text        string   `json:"text"`
	HTML        string   `json:"html"`
	Reply       int64    `json:"reply"`
	Replaces    int64    `json:"replaces"`
	Attachments []string `json:"attachments"`
}

func (a mailDraftArgs) draft() (mailapi.Draft, error) {
	to, err := parseAddresses(a.To)
	if err != nil {
		return mailapi.Draft{}, err
	}
	cc, err := parseAddresses(a.Cc)
	if err != nil {
		return mailapi.Draft{}, err
	}
	bcc, err := parseAddresses(a.Bcc)
	if err != nil {
		return mailapi.Draft{}, err
	}
	return mailapi.Draft{
		Account: a.Account, From: a.From, To: to, Cc: cc, Bcc: bcc,
		Subject: a.Subject, Text: a.Text, HTML: a.HTML, Reply: a.Reply, Replaces: a.Replaces,
	}, nil
}

func summarizeDraft(a mailDraftArgs) string {
	parts := []string{"send mail"}
	if a.From != "" {
		parts = append(parts, "from="+a.From)
	}
	if len(a.To) > 0 {
		parts = append(parts, "to="+strings.Join(a.To, ", "))
	}
	if len(a.Cc) > 0 {
		parts = append(parts, "cc="+strings.Join(a.Cc, ", "))
	}
	if len(a.Bcc) > 0 {
		parts = append(parts, "bcc="+strings.Join(a.Bcc, ", "))
	}
	if a.Subject != "" {
		parts = append(parts, "subject="+a.Subject)
	}
	if len(a.Attachments) > 0 {
		names := make([]string, len(a.Attachments))
		for i, p := range a.Attachments {
			names[i] = filepath.Base(p)
		}
		parts = append(parts, "attachments="+strings.Join(names, ", "))
	}
	return strings.Join(parts, " ")
}

func (g *MailGroup) draftIdentity(ctx context.Context, account, from string) (string, error) {
	if from != "" {
		return from, nil
	}
	ids, err := g.backend.Identities(ctx)
	if err != nil {
		return "", err
	}
	for _, id := range ids {
		if account == "" || id.Account == account {
			return id.Address, nil
		}
	}
	if len(ids) > 0 {
		return ids[0].Address, nil
	}
	return "", nil
}

func (g *MailGroup) sendDraft(ctx context.Context, a mailDraftArgs) (mcp.Result, error) {
	d, err := a.draft()
	if err != nil {
		return mcp.Result{}, err
	}
	if d.From == "" {
		d.From, err = g.draftIdentity(ctx, d.Account, d.From)
		if err != nil {
			return mcp.Result{}, err
		}
	}
	if err := g.checkPaths(ctx, a.Attachments); err != nil {
		return mcp.Result{}, err
	}
	problems, err := g.backend.Send(ctx, d, a.Attachments)
	if err != nil {
		return mcp.Result{}, err
	}
	return mcp.Result{Data: map[string]any{"sent": true, "problems": problems}}, nil
}

func (g *MailGroup) saveDraft(ctx context.Context, a mailDraftArgs) (mcp.Result, error) {
	d, err := a.draft()
	if err != nil {
		return mcp.Result{}, err
	}
	if d.From == "" {
		d.From, err = g.draftIdentity(ctx, d.Account, d.From)
		if err != nil {
			return mcp.Result{}, err
		}
	}
	if err := g.checkPaths(ctx, a.Attachments); err != nil {
		return mcp.Result{}, err
	}
	saved, err := g.backend.SaveDraft(ctx, d, a.Attachments)
	if err != nil {
		return mcp.Result{}, err
	}
	return mcp.Result{Data: saved}, nil
}

func (g *MailGroup) replyDraft(ctx context.Context, raw json.RawMessage, all, forward bool) (mcp.Result, error) {
	var a struct {
		ID          int64    `json:"id"`
		Account     string   `json:"account"`
		To          []string `json:"to"`
		Text        string   `json:"text"`
		HTML        string   `json:"html"`
		Attachments []string `json:"attachments"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return mcp.Result{}, err
	}
	env, err := g.checkEnvelope(ctx, a.ID)
	if err != nil {
		return mcp.Result{}, err
	}
	body, err := g.backend.Body(ctx, a.ID)
	if err != nil {
		return mcp.Result{}, err
	}
	ids, err := g.backend.Identities(ctx)
	if err != nil {
		return mcp.Result{}, err
	}
	var selfAddresses []string
	for _, id := range ids {
		if env.Account == "" || id.Account == env.Account {
			selfAddresses = append(selfAddresses, id.Address)
		}
	}
	account := a.Account
	if account == "" {
		account = env.Account
	}
	from, err := g.draftIdentity(ctx, account, "")
	if err != nil {
		return mcp.Result{}, err
	}
	d := mailapi.Draft{Account: account, From: from, Text: a.Text, HTML: a.HTML}
	switch {
	case forward:
		to, perr := parseAddresses(a.To)
		if perr != nil {
			return mcp.Result{}, perr
		}
		d.To = to
		sub := env.Subject
		if !strings.HasPrefix(strings.ToLower(sub), "fwd:") && !strings.HasPrefix(strings.ToLower(sub), "fw:") {
			sub = "Fwd: " + sub
		}
		d.Subject = sub
		d.Text = strings.TrimSpace(d.Text + "\n\n---------- Forwarded message ----------\nFrom: " + env.From.Addr + "\nSubject: " + env.Subject + "\n\n" + body.Text)
	default:
		replyTo := env.ReplyTo
		if len(replyTo) == 0 {
			replyTo = []mailapi.Address{env.From}
		}
		if all {
			seen := map[string]bool{}
			add := func(list []mailapi.Address) {
				for _, addr := range list {
					if addr.Addr == "" || seen[strings.ToLower(addr.Addr)] || slices.Contains(selfAddresses, addr.Addr) {
						continue
					}
					seen[strings.ToLower(addr.Addr)] = true
					d.To = append(d.To, addr)
				}
			}
			add(replyTo)
			add(env.To)
			add(env.Cc)
		} else {
			d.To = append(d.To, replyTo...)
		}
		sub := env.Subject
		if !strings.HasPrefix(strings.ToLower(sub), "re:") {
			sub = "Re: " + sub
		}
		d.Subject = sub
		d.Reply = env.ID
		d.Text = strings.TrimSpace(d.Text + "\n\nOn " + env.From.Addr + " wrote:\n" + body.Text)
	}
	target := mailDraftArgs{
		Account: d.Account, From: d.From, To: addressStrings(d.To), Cc: addressStrings(d.Cc),
		Bcc: addressStrings(d.Bcc), Subject: d.Subject, Text: d.Text, HTML: d.HTML,
		Reply: d.Reply, Attachments: a.Attachments,
	}
	if forward {
		target.To = a.To
		parsed, err := parseAddresses(target.To)
		if err != nil {
			return mcp.Result{}, err
		}
		d.To = parsed
	} else if all {
		target.To = addressStrings(d.To)
	}
	return g.sendDraft(ctx, target)
}

func addressStrings(list []mailapi.Address) []string {
	out := make([]string, 0, len(list))
	for _, a := range list {
		if a.Name != "" {
			out = append(out, (&mail.Address{Name: a.Name, Address: a.Addr}).String())
		} else if a.Addr != "" {
			out = append(out, a.Addr)
		}
	}
	return out
}

func (g *MailGroup) Tools() []mcp.Tool {
	return []mcp.Tool{
		{
			Name: "mail.accounts", Description: "List mail accounts with unread counts.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				p := mcp.PolicyOf(ctx)
				accounts, err := g.backend.Accounts(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				type row struct {
					mailapi.Account
					Unread uint32 `json:"unread"`
				}
				var out []row
				for _, a := range accounts {
					if !p.AccountAllowed(a.ID) {
						continue
					}
					var unread uint32
					if folders, err := g.backend.Folders(ctx, a.ID); err == nil {
						for _, f := range folders {
							if p.FolderAllowed(f.Name) {
								unread += f.Unread
							}
						}
					}
					out = append(out, row{Account: a, Unread: unread})
				}
				return mcp.Result{Data: out}, nil
			},
		},
		{
			Name: "mail.folders", Description: "List folders of a mail account with unread counts.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{"account": mcp.Str("Account id")}, "account"),
			ScopeArgs:   map[string]string{"account": "account"},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Account string `json:"account"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				folders, err := g.backend.Folders(ctx, a.Account)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: filterFolders(mcp.PolicyOf(ctx), folders)}, nil
			},
		},
		{
			Name: "mail.list", Description: "List a page of messages in a folder, keyset by date and id.",
			Effect: mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{
				"account": mcp.Str("Account id"), "folder": mcp.Str("Folder name"),
				"cursor": mcp.Str("nextCursor of the previous page"), "limit": mcp.Int("Page size"),
			}, "account", "folder"),
			ScopeArgs: map[string]string{"account": "account", "folder": "folder"},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Account string `json:"account"`
					Folder  string `json:"folder"`
					Cursor  string `json:"cursor"`
					Limit   uint32 `json:"limit"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				after, err := parseKeyset(a.Cursor)
				if err != nil {
					return mcp.Result{}, err
				}
				limit := capped(a.Limit, mailDefaultLimit, mailMaxLimit)
				msgs, err := g.backend.Page(ctx, a.Account, a.Folder, mailCursor(after), limit)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: summaryPage(mcp.PolicyOf(ctx), msgs, limit)}, nil
			},
		},
		{
			Name: "mail.inboxes", Description: "List a page of messages across every inbox.",
			Effect: mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{
				"cursor": mcp.Str("nextCursor of the previous page"), "limit": mcp.Int("Page size"),
			}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Cursor string `json:"cursor"`
					Limit  uint32 `json:"limit"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				after, err := parseKeyset(a.Cursor)
				if err != nil {
					return mcp.Result{}, err
				}
				limit := capped(a.Limit, mailDefaultLimit, mailMaxLimit)
				msgs, err := g.backend.Inboxes(ctx, mailCursor(after), limit)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: summaryPage(mcp.PolicyOf(ctx), msgs, limit)}, nil
			},
		},
		{
			Name: "mail.unread", Description: "List the newest unread messages of an account folder.",
			Effect: mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{
				"account": mcp.Str("Account id"), "folder": mcp.Str("Folder name, INBOX by default"), "limit": mcp.Int("Count"),
			}, "account"),
			ScopeArgs: map[string]string{"account": "account", "folder": "folder"},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Account string `json:"account"`
					Folder  string `json:"folder"`
					Limit   uint32 `json:"limit"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.Folder == "" {
					a.Folder = mailapi.Inbox
				}
				limit := capped(a.Limit, mailDefaultLimit, mailMaxLimit)
				msgs, err := g.backend.NewestUnread(ctx, a.Account, a.Folder, limit)
				if err != nil {
					return mcp.Result{}, err
				}
				msgs = filterSummaries(mcp.PolicyOf(ctx), msgs)
				if len(msgs) > int(limit) {
					msgs = msgs[:limit]
				}
				return mcp.Result{Data: msgs}, nil
			},
		},
		{
			Name: "mail.search", Description: "Search messages.",
			Effect: mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{
				"terms": mcp.Str("Search terms"), "before": mcp.Int("Only messages before this id"), "limit": mcp.Int("Result count"),
			}, "terms"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Terms  string `json:"terms"`
					Before int64  `json:"before"`
					Limit  uint32 `json:"limit"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				limit := capped(a.Limit, mailDefaultLimit, mailMaxLimit)
				msgs, err := g.backend.Search(ctx, a.Terms, a.Before, limit)
				if err != nil {
					return mcp.Result{}, err
				}
				msgs = filterSummaries(mcp.PolicyOf(ctx), msgs)
				if len(msgs) > int(limit) {
					msgs = msgs[:limit]
				}
				return mcp.Result{Data: msgs}, nil
			},
		},
		{
			Name: "mail.thread", Description: "List messages of a thread.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{"thread": mcp.Int("Thread id"), "limit": mcp.Int("Count")}, "thread"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Thread int64  `json:"thread"`
					Limit  uint32 `json:"limit"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				limit := capped(a.Limit, mailDefaultLimit, mailMaxLimit)
				msgs, err := g.backend.Thread(ctx, a.Thread, limit)
				if err != nil {
					return mcp.Result{}, err
				}
				msgs = filterSummaries(mcp.PolicyOf(ctx), msgs)
				if len(msgs) > int(limit) {
					msgs = msgs[:limit]
				}
				return mcp.Result{Data: msgs}, nil
			},
		},
		{
			Name: "mail.envelope", Description: "Read a message's envelope.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{"id": mcp.Int("Message id")}, "id"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					ID int64 `json:"id"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := mustID(a.ID); err != nil {
					return mcp.Result{}, err
				}
				env, err := g.checkEnvelope(ctx, a.ID)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: env}, nil
			},
		},
		{
			Name: "mail.body", Description: "Read a message's text and HTML bodies and attachment list; remote pictures only with remote=true.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{"id": mcp.Int("Message id"), "remote": mcp.Bool("Fetch remote pictures")}, "id"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					ID     int64 `json:"id"`
					Remote bool  `json:"remote"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if _, err := g.checkEnvelope(ctx, a.ID); err != nil {
					return mcp.Result{}, err
				}
				if a.Remote {
					data, err := g.backend.Display(ctx, a.ID, true)
					if err != nil {
						return mcp.Result{}, err
					}
					return mcp.Result{Blob: data, MimeType: "message/rfc822", Text: string(data)}, nil
				}
				body, err := g.backend.Body(ctx, a.ID)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: body}, nil
			},
		},
		{
			Name: "mail.attachment", Description: "Read an attachment as text or base64 bytes.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{"id": mcp.Int("Message id"), "part": mcp.Str("Part id")}, "id", "part"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					ID   int64  `json:"id"`
					Part string `json:"part"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if _, err := g.checkEnvelope(ctx, a.ID); err != nil {
					return mcp.Result{}, err
				}
				data, err := g.backend.Attachment(ctx, a.ID, a.Part)
				if err != nil {
					return mcp.Result{}, err
				}
				if utf8.Valid(data) {
					return mcp.Result{Text: string(data), MimeType: "text/plain"}, nil
				}
				return mcp.Result{Data: map[string]any{"base64": base64.StdEncoding.EncodeToString(data)}, MimeType: "application/octet-stream"}, nil
			},
		},
		{
			Name: "mail.mark_read", Description: "Mark messages read.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"ids": mcp.Ints("Message ids")}, "ids"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a idsArg
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := g.backend.MarkRead(ctx, a.IDs, true); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"marked_read": a.IDs}}, nil
			},
		},
		{
			Name: "mail.mark_unread", Description: "Mark messages unread.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"ids": mcp.Ints("Message ids")}, "ids"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a idsArg
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := g.backend.MarkRead(ctx, a.IDs, false); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"marked_unread": a.IDs}}, nil
			},
		},
		{
			Name: "mail.flag", Description: "Flag or unflag messages.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"ids": mcp.Ints("Message ids"), "flagged": mcp.Bool("Flagged state")}, "ids", "flagged"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					IDs     []int64 `json:"ids"`
					Flagged bool    `json:"flagged"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := g.backend.Flag(ctx, a.IDs, a.Flagged); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"flagged": a.Flagged}}, nil
			},
		},
		{
			Name: "mail.archive", Description: "Archive messages.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"ids": mcp.Ints("Message ids")}, "ids"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a idsArg
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := g.backend.Archive(ctx, a.IDs); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"archived": a.IDs}}, nil
			},
		},
		{
			Name: "mail.move", Description: "Move messages to a folder.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"ids": mcp.Ints("Message ids"), "folder": mcp.Str("Destination folder")}, "ids", "folder"),
			ScopeArgs:   map[string]string{"folder": "folder"},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					IDs    []int64 `json:"ids"`
					Folder string  `json:"folder"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				moved, err := g.backend.Move(ctx, a.IDs, a.Folder)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: moved}, nil
			},
		},
		{
			Name: "mail.trash", Description: "Move messages to the trash folder.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"ids": mcp.Ints("Message ids")}, "ids"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a idsArg
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				moved, err := g.backend.MoveTo(ctx, a.IDs, mailapi.RoleTrash)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: moved}, nil
			},
		},
		{
			Name: "mail.delete", Description: "Delete messages for good.",
			Effect:      mcp.EffectDestructive,
			InputSchema: mcp.Schema(map[string]any{"ids": mcp.Ints("Message ids")}, "ids"),
			Summary: func(raw json.RawMessage) string {
				return "delete mail messages for good: " + string(raw)
			},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a idsArg
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := g.backend.Delete(ctx, a.IDs); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"deleted": a.IDs}}, nil
			},
		},
		{
			Name: "mail.sync", Description: "Sync an account, or all accounts when none is named.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"account": mcp.Str("Account id")}),
			ScopeArgs:   map[string]string{"account": "account"},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Account string `json:"account"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.Account != "" {
					if err := g.backend.Sync(ctx, a.Account); err != nil {
						return mcp.Result{}, err
					}
					return mcp.Result{Data: map[string]any{"synced": []string{a.Account}}}, nil
				}
				accounts, err := g.backend.Accounts(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				p := mcp.PolicyOf(ctx)
				var done []string
				for _, acc := range accounts {
					if !p.AccountAllowed(acc.ID) {
						continue
					}
					if err := g.backend.Sync(ctx, acc.ID); err != nil {
						return mcp.Result{}, err
					}
					done = append(done, acc.ID)
				}
				return mcp.Result{Data: map[string]any{"synced": done}}, nil
			},
		},
		{
			Name: "mail.identities", Description: "List sending identities.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				ids, err := g.backend.Identities(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				p := mcp.PolicyOf(ctx)
				out := make([]mailapi.Identity, 0, len(ids))
				for _, id := range ids {
					if p.AccountAllowed(id.Account) {
						out = append(out, id)
					}
				}
				return mcp.Result{Data: out}, nil
			},
		},
		{
			Name: "mail.send", Description: "Send a mail draft, with attachments.",
			Effect:      mcp.EffectDestructive,
			InputSchema: draftSchema(true),
			ScopeArgs:   map[string]string{"account": "account"},
			Summary: func(raw json.RawMessage) string {
				a, _ := decode[mailDraftArgs](raw)
				return summarizeDraft(a)
			},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				a, err := decode[mailDraftArgs](raw)
				if err != nil {
					return mcp.Result{}, err
				}
				return g.sendDraft(ctx, a)
			},
		},
		{
			Name: "mail.save_draft", Description: "Save a draft, replacing one when replaces is set.",
			Effect:      mcp.EffectWrite,
			InputSchema: draftSchema(true),
			ScopeArgs:   map[string]string{"account": "account"},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				a, err := decode[mailDraftArgs](raw)
				if err != nil {
					return mcp.Result{}, err
				}
				return g.saveDraft(ctx, a)
			},
		},
		{
			Name: "mail.draft", Description: "Read a stored draft.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{"id": mcp.Int("Draft id")}, "id"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					ID int64 `json:"id"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if _, err := g.checkEnvelope(ctx, a.ID); err != nil {
					return mcp.Result{}, err
				}
				res, err := g.backend.Draft(ctx, a.ID)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: res}, nil
			},
		},
		{
			Name: "mail.resume_draft", Description: "Open a draft in lys-mail-client.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"id": mcp.Int("Draft id")}, "id"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					ID int64 `json:"id"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if _, err := g.checkEnvelope(ctx, a.ID); err != nil {
					return mcp.Result{}, err
				}
				if err := g.backend.Open(ctx, a.ID); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"opened": a.ID}}, nil
			},
		},
		{
			Name: "mail.open", Description: "Open a message in lys-mail-client.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"id": mcp.Int("Message id")}, "id"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					ID int64 `json:"id"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if _, err := g.checkEnvelope(ctx, a.ID); err != nil {
					return mcp.Result{}, err
				}
				if err := g.backend.Open(ctx, a.ID); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"opened": a.ID}}, nil
			},
		},
		{
			Name: "mail.reply", Description: "Reply to a message and send it.",
			Effect:      mcp.EffectDestructive,
			InputSchema: replySchema(false),
			Summary: func(raw json.RawMessage) string {
				return "reply and send mail: " + string(raw)
			},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				return g.replyDraft(ctx, raw, false, false)
			},
		},
		{
			Name: "mail.reply_all", Description: "Reply to all recipients of a message and send it.",
			Effect:      mcp.EffectDestructive,
			InputSchema: replySchema(false),
			Summary: func(raw json.RawMessage) string {
				return "reply all and send mail: " + string(raw)
			},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				return g.replyDraft(ctx, raw, true, false)
			},
		},
		{
			Name: "mail.forward", Description: "Forward a message and send it.",
			Effect:      mcp.EffectDestructive,
			InputSchema: replySchema(true),
			Summary: func(raw json.RawMessage) string {
				return "forward and send mail: " + string(raw)
			},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				return g.replyDraft(ctx, raw, false, true)
			},
		},
		{
			Name: "mail.compose", Description: "Open the mail client's compose window.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"to": mcp.Strings("Recipients"), "attachments": mcp.Strings("File paths")}, "to"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					To          []string `json:"to"`
					Attachments []string `json:"attachments"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := g.checkPaths(ctx, a.Attachments); err != nil {
					return mcp.Result{}, err
				}
				if err := g.backend.Compose(ctx, a.To, a.Attachments, ""); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"composed": true}}, nil
			},
		},
		{
			Name: "mail.drafts", Description: "List drafts across accounts.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{"limit": mcp.Int("Count")}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Limit uint32 `json:"limit"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				limit := capped(a.Limit, mailDefaultLimit, mailMaxLimit)
				accounts, err := g.backend.Accounts(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				p := mcp.PolicyOf(ctx)
				type draftRow struct {
					Account string          `json:"account"`
					Folder  string          `json:"folder"`
					Summary mailapi.Summary `json:"summary"`
				}
				var out []draftRow
				for _, acc := range accounts {
					if !p.AccountAllowed(acc.ID) || len(out) >= int(limit) {
						continue
					}
					folders, err := g.backend.Folders(ctx, acc.ID)
					if err != nil {
						continue
					}
					for _, f := range folders {
						if f.Role != mailapi.RoleDrafts || !p.FolderAllowed(f.Name) {
							continue
						}
						msgs, err := g.backend.Page(ctx, acc.ID, f.Name, mailapi.Cursor{}, limit)
						if err != nil {
							continue
						}
						for _, m := range msgs {
							if len(out) >= int(limit) {
								break
							}
							out = append(out, draftRow{Account: acc.ID, Folder: f.Name, Summary: m})
						}
					}
				}
				return mcp.Result{Data: out}, nil
			},
		},
	}
}

type idsArg struct {
	IDs []int64 `json:"ids"`
}

func decodeInto(raw json.RawMessage, v any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	return nil
}

func mailCursor(k keyset) mailapi.Cursor { return mailapi.Cursor{Date: k.Major, ID: k.Minor} }

func summaryKey(m mailapi.Summary) keyset { return keyset{Major: m.Date, Minor: m.ID} }

// summaryPage pages by the backend's rows, so the cursor still moves past
// a page whose every message the policy hides.
func summaryPage(p mcp.Policy, msgs []mailapi.Summary, limit uint32) mcp.Page[mailapi.Summary] {
	if len(msgs) > int(limit) {
		msgs = msgs[:limit]
	}
	return mcp.Page[mailapi.Summary]{
		Items:      filterSummaries(p, msgs),
		NextCursor: keysetNext(msgs, limit, summaryKey),
	}
}

func draftSchema(withAccount bool) map[string]any {
	props := map[string]any{
		"from": mcp.Str("Sender address"), "to": mcp.Strings("To recipients"),
		"cc": mcp.Strings("Cc recipients"), "bcc": mcp.Strings("Bcc recipients"),
		"subject": mcp.Str("Subject"), "text": mcp.Str("Plain text body"), "html": mcp.Str("HTML body"),
		"reply": mcp.Int("Message id being replied to"), "replaces": mcp.Int("Draft id being replaced"),
		"attachments": mcp.Strings("Attachment file paths"),
	}
	if withAccount {
		props["account"] = mcp.Str("Account id")
	}
	return mcp.Schema(props, "to")
}

func replySchema(forward bool) map[string]any {
	props := map[string]any{
		"id": mcp.Int("Message id"), "account": mcp.Str("Account id"),
		"text": mcp.Str("Plain text body"), "html": mcp.Str("HTML body"),
		"attachments": mcp.Strings("Attachment file paths"),
	}
	if forward {
		props["to"] = mcp.Strings("Recipients")
		return mcp.Schema(props, "id", "to")
	}
	return mcp.Schema(props, "id")
}

func (g *MailGroup) ReadResource(ctx context.Context, uri string) (mcp.Result, error) {
	p := mcp.PolicyOf(ctx)
	if raw, ok := strings.CutPrefix(uri, "mail://folder/"); ok {
		parts := strings.SplitN(raw, "/", 2)
		if len(parts) != 2 {
			return mcp.Result{}, mcp.ErrNotFound
		}
		account, err := url.PathUnescape(parts[0])
		if err != nil {
			return mcp.Result{}, mcp.ErrNotFound
		}
		folder, err := url.PathUnescape(parts[1])
		if err != nil {
			return mcp.Result{}, mcp.ErrNotFound
		}
		if !p.AccountAllowed(account) {
			return mcp.Result{}, mcp.Unknown("account", account)
		}
		if !p.FolderAllowed(folder) {
			return mcp.Result{}, mcp.Unknown("folder", folder)
		}
		msgs, err := g.backend.Page(ctx, account, folder, mailapi.Cursor{}, mailDefaultLimit)
		if err != nil {
			return mcp.Result{}, err
		}
		return mcp.Result{Data: msgs, MimeType: "application/json"}, nil
	}
	if raw, ok := strings.CutPrefix(uri, "mail://account/"); ok {
		account, err := url.PathUnescape(raw)
		if err != nil {
			return mcp.Result{}, mcp.ErrNotFound
		}
		if !p.AccountAllowed(account) {
			return mcp.Result{}, mcp.Unknown("account", account)
		}
		folders, err := g.backend.Folders(ctx, account)
		if err != nil {
			return mcp.Result{}, err
		}
		return mcp.Result{Data: filterFolders(p, folders), MimeType: "application/json"}, nil
	}
	if raw, ok := strings.CutPrefix(uri, "mail://message/"); ok {
		rest := strings.SplitN(raw, "/", 2)
		if len(rest) != 2 {
			return mcp.Result{}, mcp.ErrNotFound
		}
		id, err := strconv.ParseInt(rest[0], 10, 64)
		if err != nil {
			return mcp.Result{}, mcp.ErrNotFound
		}
		if _, err := g.checkEnvelope(ctx, id); err != nil {
			return mcp.Result{}, err
		}
		switch rest[1] {
		case "source":
			data, err := g.backend.Source(ctx, id)
			if err != nil {
				return mcp.Result{}, err
			}
			return mcp.Result{Text: string(data), MimeType: "message/rfc822"}, nil
		case "body":
			body, err := g.backend.Body(ctx, id)
			if err != nil {
				return mcp.Result{}, err
			}
			return mcp.Result{Data: body, MimeType: "application/json"}, nil
		}
		return mcp.Result{}, mcp.ErrNotFound
	}
	if raw, ok := strings.CutPrefix(uri, "mail://attachment/"); ok {
		rest := strings.SplitN(raw, "/", 2)
		if len(rest) != 2 {
			return mcp.Result{}, mcp.ErrNotFound
		}
		id, err := strconv.ParseInt(rest[0], 10, 64)
		if err != nil {
			return mcp.Result{}, mcp.ErrNotFound
		}
		if _, err := g.checkEnvelope(ctx, id); err != nil {
			return mcp.Result{}, err
		}
		data, err := g.backend.Attachment(ctx, id, rest[1])
		if err != nil {
			return mcp.Result{}, err
		}
		if utf8.Valid(data) {
			return mcp.Result{Text: string(data), MimeType: "text/plain"}, nil
		}
		return mcp.Result{Blob: data, MimeType: "application/octet-stream"}, nil
	}
	return mcp.Result{}, mcp.ErrNotFound
}
