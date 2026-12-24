package search

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/secrets/vault"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// Vault is lys-secrets' Bitwarden vault as the launcher's vault sources
// use it (*vault.Client): Items lists the open vault's items, none while
// it is not running or not open; Field reads one field of an item,
// vault.ErrNoSuchItem for an item gone and vault.ErrWrongPassword for a
// protected item's wrong master password; CreateTextSend creates a Send.
type Vault interface {
	Items(ctx context.Context) ([]vault.Item, error)
	Field(ctx context.Context, id string, f vault.Field, password string) (vault.Value, error)
	CreateTextSend(ctx context.Context, s vault.NewTextSend) (vault.CreatedSend, error)
}

// FileVault is a vault that can send files.
type FileVault interface {
	CreateFileSend(ctx context.Context, s vault.NewFileSend) (vault.CreatedSend, error)
}

// BitwardenDeps is what the vault sources draw on: the vault, the
// secret clipboard their copies go through, the password generator's
// presets, how long a Send lives, and the clock. A nil Vault offers no
// verification codes and no Send; no Presets offers no generator.
type BitwardenDeps struct {
	Vault        Vault
	Secrets      SecretClipboard
	Presets      func() []PasswordPreset
	SendLifetime time.Duration
	Now          func() time.Time
}

// PasswordPreset is one of the generator's configured presets: its name,
// what it draws in a line, its icon, and a fresh value.
type PasswordPreset struct {
	Name, Caption, Icon string
	Generate            func() (string, error)
}

var iconVerificationCode launcher.Icon = launcher.IconName(symbolic.ShieldCheck)

// VerificationCodes offers the vault's items holding a verification code
// from two typed letters: Copy Verification Code copies the code now
// valid as a secret, cleared when it expires, and says how many seconds
// it has left. A protected item asks for the master password first. The
// listing is read once as the panel opens; no code is read until one is
// copied.
type VerificationCodes struct{ d BitwardenDeps }

// NewVerificationCodes offers the codes of d's vault.
func NewVerificationCodes(d BitwardenDeps) *VerificationCodes { return &VerificationCodes{d: d} }

// Spec implements Provider.
func (*VerificationCodes) Spec() Spec { return Spec{Section: SectionVault, MinQuery: 2} }

// Load implements Loader: a vault not open lists nothing; one that
// cannot be asked is logged.
func (v *VerificationCodes) Load(ctx context.Context, publish func([]Entry)) {
	items, err := v.d.Vault.Items(ctx)
	if errors.Is(err, vault.ErrLocked) {
		return
	}
	if err != nil {
		logRead(ctx, "the vault's items", err)
		return
	}
	var entries []Entry
	for _, it := range items {
		if it.Undecryptable || !slices.Contains(it.Fields, vault.FieldTOTP) {
			continue
		}
		id := "vault-code:" + it.ID
		entries = append(entries, Entry{
			ID: id, Learn: id, Title: it.Name, Subtitle: i18n.Detail(shelllocale.T("launcher-vault-code"), it.Username),
			Keywords: "totp otp 2fa code verification authenticator " + strings.Join(it.URIs, " "), Icon: iconVerificationCode, Data: it,
		})
	}
	publish(entries)
}

// Actions implements Provider: Copy Verification Code.
func (v *VerificationCodes) Actions(e Entry) []Action {
	it, ok := e.Data.(vault.Item)
	if !ok {
		return nil
	}
	title := shelllocale.T("launcher-action-copy-code")
	return []Action{{Title: title, Icon: symbolic.Copy, Run: func(ctx context.Context) Outcome {
		if it.Reprompt {
			return Push{Level: v.repromptLevel(it, title, "")}
		}
		return v.copyCode(ctx, it, title, "")
	}}}
}

// repromptLevel asks for the master password before the code of the
// protected item it is copied, message said over the field.
func (v *VerificationCodes) repromptLevel(it vault.Item, title, message string) *Level {
	return &Level{
		Title: it.Name, Placeholder: shelllocale.T("launcher-vault-master-password"), Message: message, Mask: true, SubmitTitle: title,
		Submit: func(ctx context.Context, password string) Outcome {
			if password == "" {
				return Stay{}
			}
			return v.copyCode(ctx, it, title, password)
		},
	}
}

// copyCode reads the item's code now valid and copies it as a secret
// cleared when it expires, saying how long it has left.
func (v *VerificationCodes) copyCode(ctx context.Context, it vault.Item, title, password string) Outcome {
	value, err := v.d.Vault.Field(ctx, it.ID, vault.FieldTOTP, password)
	switch {
	case errors.Is(err, vault.ErrWrongPassword):
		return Replace{Level: v.repromptLevel(it, title, shelllocale.T("launcher-vault-wrong-password"))}
	case errors.Is(err, vault.ErrNoSuchItem):
		return Failed{Summary: shelllocale.T("launcher-vault-item-gone", i18n.Str("item", it.Name)), Err: err}
	case err != nil:
		return failed(title, err)
	}
	left := max(value.Expires.Sub(v.d.Now()), time.Second)
	if _, err := v.d.Secrets.CopySecret(ctx, value.Text, left); err != nil {
		return failed(title, err)
	}
	return Stay{Message: shelllocale.T("launcher-vault-code-copied", i18n.Int("seconds", int64(left/time.Second)))}
}

// PasswordGenerator offers the generator's presets from two typed
// letters: Enter copies a fresh value as a secret. The presets are read
// from the configuration as the panel opens; nothing is drawn until one
// is copied.
type PasswordGenerator struct{ d BitwardenDeps }

// NewPasswordGenerator offers d's presets.
func NewPasswordGenerator(d BitwardenDeps) *PasswordGenerator { return &PasswordGenerator{d: d} }

// Spec implements Provider.
func (*PasswordGenerator) Spec() Spec { return Spec{Section: SectionVault, MinQuery: 2} }

// Immediate implements Immediate.
func (*PasswordGenerator) Immediate() {}

// Load implements Loader.
func (g *PasswordGenerator) Load(_ context.Context, publish func([]Entry)) {
	presets := g.d.Presets()
	entries := make([]Entry, len(presets))
	for i, p := range presets {
		id := "generator:" + p.Name
		entries[i] = Entry{
			ID: id, Learn: id, Title: shelllocale.T("launcher-generate-preset", i18n.Str("preset", p.Name)), Subtitle: p.Caption,
			Keywords: "generate password passphrase random new secret", Icon: launcher.IconName(p.Icon), Data: p,
		}
	}
	publish(entries)
}

// Actions implements Provider: Copy, a fresh value.
func (g *PasswordGenerator) Actions(e Entry) []Action {
	p, ok := e.Data.(PasswordPreset)
	if !ok {
		return nil
	}
	title := shelllocale.T("launcher-action-copy-generated")
	return []Action{{Title: title, Icon: symbolic.Copy, Run: func(ctx context.Context) Outcome {
		value, err := p.Generate()
		if err != nil {
			return failed(title, err)
		}
		return copySecret(ctx, g.d.Secrets, title, value)
	}}}
}

// sendNameRunes bounds a Send's name, its text's first line.
const sendNameRunes = 64

var iconSend launcher.Icon = launcher.IconName(symbolic.Send)

// BitwardenSend offers Send Text with Bitwarden from two typed letters:
// the text typed next, or the query Tab hands it, becomes a Send deleted
// after SendLifetime, and its link, which carries the Send's key, is
// copied as a secret.
type BitwardenSend struct{ d BitwardenDeps }

// NewBitwardenSend sends through d's vault.
func NewBitwardenSend(d BitwardenDeps) *BitwardenSend { return &BitwardenSend{d: d} }

// sendText is the Send row's data.
type sendText struct{}

// Spec implements Provider.
func (*BitwardenSend) Spec() Spec { return Spec{Section: SectionVault, MinQuery: 2} }

// Immediate implements Immediate.
func (*BitwardenSend) Immediate() {}

// Load implements Loader.
func (*BitwardenSend) Load(_ context.Context, publish func([]Entry)) {
	publish([]Entry{{
		ID: "bitwarden-send", Learn: "bitwarden-send", Title: shelllocale.T("launcher-send-text"), Subtitle: shelllocale.T("launcher-send-text-subtitle"),
		Keywords: "bitwarden send share text link secret", Icon: iconSend, Data: sendText{},
	}})
}

// Actions implements Provider: Send Text, which asks for the text.
func (s *BitwardenSend) Actions(e Entry) []Action {
	if _, ok := e.Data.(sendText); !ok {
		return nil
	}
	title := shelllocale.T("launcher-send-text")
	return []Action{{Title: title, Icon: symbolic.Send, Run: func(context.Context) Outcome {
		return Push{Level: s.textLevel("")}
	}}}
}

// TakesQuery implements QueryTaker.
func (*BitwardenSend) TakesQuery(e Entry) bool {
	_, ok := e.Data.(sendText)
	return ok
}

// PassQuery implements QueryTaker: the text to send starts as query.
func (s *BitwardenSend) PassQuery(_ context.Context, _ Entry, query string) Outcome {
	return Push{Level: s.textLevel(query)}
}

// textLevel asks for the text to send, starting with text.
func (s *BitwardenSend) textLevel(text string) *Level {
	title := shelllocale.T("launcher-send-text")
	return &Level{
		Title: title, Placeholder: shelllocale.T("launcher-send-text-placeholder"), SubmitTitle: shelllocale.T("launcher-send-create"), Query: text,
		Submit: func(ctx context.Context, text string) Outcome {
			if strings.TrimSpace(text) == "" {
				return Stay{Message: shelllocale.T("launcher-send-text-required")}
			}
			created, err := s.d.Vault.CreateTextSend(ctx, vault.NewTextSend{Name: sendName(text), Text: text, Deletion: s.d.Now().Add(s.d.SendLifetime)})
			if err != nil {
				return failed(title, err)
			}
			return copySecret(ctx, s.d.Secrets, title, created.URL)
		},
	}
}

// FileSend builds the Send action for the file at path.
type FileSend func(path string) Action

// NewBitwardenFileSend builds a Bitwarden Send action for file rows.
func NewBitwardenFileSend(d BitwardenDeps) FileSend {
	return func(path string) Action {
		title := shelllocale.T("launcher-send-file")
		return Action{Title: title, Icon: symbolic.Send, Run: func(ctx context.Context) Outcome {
			fv, ok := d.Vault.(FileVault)
			if !ok {
				return failed(title, errors.New("the vault cannot send files"))
			}
			created, err := fv.CreateFileSend(ctx, vault.NewFileSend{Name: filepath.Base(path), File: path, Deletion: d.Now().Add(d.SendLifetime)})
			if err != nil {
				return failed(title, err)
			}
			return copySecret(ctx, d.Secrets, title, created.URL)
		}}
	}
}

// FileSend is the action sending a file row.
func (s *BitwardenSend) FileSend() FileSend { return NewBitwardenFileSend(s.d) }

// SendFile sends the file at path.
func (s *BitwardenSend) SendFile(path string) Action { return NewBitwardenFileSend(s.d)(path) }

// FileAction builds the Send action for the file at path.
func (s *BitwardenSend) FileAction(path string) Action { return NewBitwardenFileSend(s.d)(path) }

// sendName is a Send's name: its text's first line, cut to
// sendNameRunes.
func sendName(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if utf8.RuneCountInString(line) <= sendNameRunes {
		return line
	}
	return string([]rune(line)[:sendNameRunes]) + "…"
}
