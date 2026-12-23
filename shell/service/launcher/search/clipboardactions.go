package search

import (
	"context"
	netmail "net/mail"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/mail"
)

// clipActionMaxBytes bounds the clipboard text a row is offered for: a
// link, an address or a number is short.
const clipActionMaxBytes = 2048

// The bounds of a phone number's digits (E.164 allows fifteen).
const (
	phoneMinDigits = 7
	phoneMaxDigits = 15
)

// ClipboardActionsDeps is what the clipboard's rows read and act
// through: the newest entry's text, the home a `~/` path is under, mail
// to write to an address (nil opens a mailto: link), and the answers a
// copied value is converted by.
type ClipboardActionsDeps struct {
	Newest   ClipboardText
	Home     string
	Env      Env
	Mail     *Mail
	Converts []Answerer
}

// ClipboardActions offers the obvious action on the clipboard's newest
// entry when it is a link, an email address, a phone number, a path, or
// a value an answer converts (a color, a date, a timestamp): Open, Write
// To, Call, Open and Reveal, Convert. Suggested before anything is typed
// and found from two typed letters; the entry is read once, as the panel
// opens.
type ClipboardActions struct{ d ClipboardActionsDeps }

// NewClipboardActions reads and acts through d.
func NewClipboardActions(d ClipboardActionsDeps) *ClipboardActions {
	return &ClipboardActions{d: d}
}

// Spec implements Provider.
func (*ClipboardActions) Spec() Spec { return Spec{Section: SectionClipboard, MinQuery: 2} }

// Immediate implements Immediate: the history is in memory.
func (*ClipboardActions) Immediate() {}

// Suggests implements Suggester: the row the newest entry offers.
func (*ClipboardActions) Suggests(e *Entry) bool {
	_, ok := e.Data.(clipTarget)
	return ok
}

// clipKind is one kind of value the newest entry may be: how it is
// recognised, the row it shows as, and what the row does.
type clipKind struct {
	name string
	// match reads text as this kind, its target what the actions act on.
	match func(c *ClipboardActions, text string) (target string, ok bool)
	// title is the row's title for target.
	title   func(target string) string
	icon    string
	actions func(c *ClipboardActions, target string) []Action
}

// clipTarget is a row's data: its kind and what it acts on.
type clipTarget struct {
	kind   *clipKind
	target string
}

// clipKinds are the kinds, in the order they are tried: the first that
// matches is the row, so a Unix time is converted rather than called.
var clipKinds = []*clipKind{
	{
		name: "link", match: matchLink, icon: "ld-external-link-symbolic",
		title: func(string) string { return i18n.T("launcher-clip-open-link") },
		actions: func(c *ClipboardActions, link string) []Action {
			title := i18n.T("launcher-clip-open-link")
			return []Action{
				{Title: title, Icon: "ld-external-link-symbolic", Run: func(context.Context) Outcome { return c.d.Env.open(title, link) }},
				copyAction(i18n.T("launcher-action-copy-url"), link),
			}
		},
	},
	{
		name: "address", match: matchAddress, icon: "ld-send-symbolic",
		title: func(addr string) string { return i18n.T("launcher-clip-write-to", i18n.Str("address", addr)) },
		actions: func(c *ClipboardActions, addr string) []Action {
			return []Action{writeToAction(c.d.Env, c.d.Mail, addr)}
		},
	},
	{
		name: "path", match: func(c *ClipboardActions, text string) (string, bool) { return matchPath(c.d.Home, text) }, icon: "ld-folder-open-symbolic",
		title: func(path string) string {
			return i18n.T("launcher-clip-open-path", i18n.Str("name", filepath.Base(path)))
		},
		actions: func(c *ClipboardActions, path string) []Action { return pathActions(c.d.Env, path) },
	},
	{
		name: "convert", match: (*ClipboardActions).matchConverted, icon: "ld-arrow-left-right-symbolic",
		title: func(string) string { return i18n.T("launcher-clip-convert") },
		actions: func(_ *ClipboardActions, value string) []Action {
			return []Action{{Title: i18n.T("launcher-clip-convert"), Icon: "ld-arrow-left-right-symbolic", Run: func(context.Context) Outcome {
				return SetQuery{Text: value}
			}}}
		},
	},
	{
		name: "phone", match: matchPhone, icon: "ld-smartphone-symbolic",
		title: func(number string) string { return i18n.T("launcher-clip-call", i18n.Str("number", number)) },
		actions: func(c *ClipboardActions, number string) []Action {
			title := i18n.T("launcher-clip-call", i18n.Str("number", number))
			return []Action{
				{Title: title, Icon: "ld-smartphone-symbolic", Run: func(context.Context) Outcome { return c.d.Env.open(title, urischeme.Tel+number) }},
				copyAction(i18n.T("launcher-action-copy-number"), number),
			}
		},
	},
}

// Concealed implements Concealed.
func (*ClipboardActions) Concealed() {}

// Load implements Loader: the newest entry's row, none for an entry that
// is no text, too long, or of no kind.
func (c *ClipboardActions) Load(_ context.Context, publish func([]Entry)) {
	text, ok := c.d.Newest()
	if !ok || len(text) > clipActionMaxBytes {
		return
	}
	text = strings.TrimSpace(text)
	if text == "" || strings.ContainsAny(text, "\n\r") {
		return
	}
	for _, k := range clipKinds {
		target, ok := k.match(c, text)
		if !ok {
			continue
		}
		key := "clipboard-action:" + k.name
		publish([]Entry{{
			ID: key, Learn: key, Title: k.title(target), Subtitle: text, Keywords: i18n.T("launcher-clip-keywords"),
			Icon: launcher.IconName(k.icon), Data: clipTarget{kind: k, target: target},
		}})
		return
	}
}

// Actions implements Provider.
func (c *ClipboardActions) Actions(e Entry) []Action {
	d, ok := e.Data.(clipTarget)
	if !ok {
		return nil
	}
	return d.kind.actions(c, d.target)
}

// matchLink reads text as a web link: http or https, with a host.
func matchLink(_ *ClipboardActions, text string) (string, bool) {
	if strings.ContainsAny(text, " \t") {
		return "", false
	}
	u, err := url.Parse(text)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", false
	}
	return text, true
}

// matchAddress reads text as a bare email address.
func matchAddress(_ *ClipboardActions, text string) (string, bool) {
	addr, err := netmail.ParseAddress(text)
	if err != nil || addr.Address != text || addr.Name != "" {
		return "", false
	}
	return text, true
}

// matchPhone reads text as a phone number: digits, a leading +, and the
// spaces, dots, dashes and brackets numbers are written with, but for a
// date; its target is the number dialled, digits with the + kept.
func matchPhone(_ *ClipboardActions, text string) (string, bool) {
	if _, err := time.Parse(time.DateOnly, text); err == nil {
		return "", false
	}
	var dial strings.Builder
	for i, r := range text {
		switch {
		case r >= '0' && r <= '9':
			dial.WriteRune(r)
		case r == '+' && i == 0:
			dial.WriteRune(r)
		case strings.ContainsRune(" .-()/", r):
		default:
			return "", false
		}
	}
	digits := len(strings.TrimPrefix(dial.String(), "+"))
	return dial.String(), digits >= phoneMinDigits && digits <= phoneMaxDigits
}

// matchPath reads text as an absolute path, or one under home, that is
// on the disk as the panel opens.
func matchPath(home, text string) (string, bool) {
	if !strings.HasPrefix(text, "/") && !strings.HasPrefix(text, "~/") {
		return "", false
	}
	path := filepath.Clean(xdg.ExpandHome(text, home))
	if _, err := os.Stat(path); err != nil {
		return "", false
	}
	return path, true
}

// matchConverted reads text as a value one of the converting answers
// answers.
func (c *ClipboardActions) matchConverted(text string) (string, bool) {
	for _, a := range c.d.Converts {
		if len(a.Answer(text)) > 0 {
			return text, true
		}
	}
	return "", false
}

// writeToAction writes to addr in lys-mail-client, or through the
// mailto: handler without mail.
func writeToAction(env Env, m *Mail, addr string) Action {
	title := i18n.T("launcher-clip-write-to", i18n.Str("address", addr))
	if m != nil {
		return composeAction(*m, title, mail.NewMessage{To: []string{addr}})
	}
	return Action{Title: title, Icon: "ld-send-symbolic", Run: func(context.Context) Outcome {
		return env.open(title, (&url.URL{Scheme: "mailto", Opaque: addr}).String())
	}}
}

// pathActions open the file or folder at path, and reveal it in Files.
func pathActions(env Env, path string) []Action {
	open := env.openPathAction(i18n.T("launcher-clip-open-path", i18n.Str("name", filepath.Base(path))), path)
	open.Icon = "ld-folder-open-symbolic"
	return append([]Action{open}, env.revealAction(path)...)
}
