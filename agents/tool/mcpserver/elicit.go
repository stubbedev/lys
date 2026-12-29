package mcpserver

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/internal/secret"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/jsonrpc"
	"github.com/stubbedev/lys/lib/jsontype"
)

const (
	// formMode is a request for a form. One for a page in a browser is not
	// taken, and servers are told so when they begin.
	formMode = "form"
	// maxFields is how much a server may ask for at once.
	maxFields = 4 * agentsapi.MaxQuestions
	// maxTries is how often the user is asked again for what does not fit.
	maxTries = 3
	maxTitle = 40
	maxText  = 200
	maxNote  = 280
)

// wish is what a server asks the user for.
type wish struct {
	Mode    string `json:"mode"`
	Message string `json:"message"`
	Schema  struct {
		Fields   fields   `json:"properties"`
		Required []string `json:"required"`
	} `json:"requestedSchema"`
}

type action string

const (
	elicitAccepted  action = "accept"
	elicitDeclined  action = "decline"
	elicitDismissed action = "cancel"
)

// fulfilled answers a wish.
type fulfilled struct {
	Action  action         `json:"action"`
	Content map[string]any `json:"content,omitempty"`
}

// field is one thing that is asked for.
type field struct {
	name        string
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Type        jsontype.Name   `json:"type"`
	Format      string          `json:"format"`
	Enum        []string        `json:"enum"`
	EnumNames   []string        `json:"enumNames"`
	OneOf       []option        `json:"oneOf"`
	Minimum     json.Number     `json:"minimum"`
	Maximum     json.Number     `json:"maximum"`
	MinLength   *int            `json:"minLength"`
	MaxLength   *int            `json:"maxLength"`
	MinItems    *int            `json:"minItems"`
	MaxItems    *int            `json:"maxItems"`
	Default     json.RawMessage `json:"default"`
	Items       struct {
		Enum  []string `json:"enum"`
		AnyOf []option `json:"anyOf"`
	} `json:"items"`
}

type option struct {
	Value string `json:"const"`
	Title string `json:"title"`
}

// fields are in the order that the server has them in.
type fields []field

// UnmarshalJSON implements json.Unmarshaler.
func (f *fields) UnmarshalJSON(data []byte) error {
	in := json.NewDecoder(bytes.NewReader(data))
	switch first, err := in.Token(); {
	case err != nil:
		return err
	case first == nil:
		return nil
	case first != json.Delim('{'):
		return errors.New("the properties are no object")
	}
	for in.More() {
		name, err := in.Token()
		if err != nil {
			return err
		}
		if len(*f) == maxFields {
			return fmt.Errorf("it asks for more than %d things", maxFields)
		}
		one := field{}
		if err := in.Decode(&one); err != nil {
			return fmt.Errorf("the property %v: %w", name, err)
		}
		one.name, _ = name.(string)
		*f = append(*f, one)
	}
	return nil
}

// options are what the answer is chosen from, nil for one that is written.
func (f field) options() []option {
	from, titled := f.Enum, f.OneOf
	if f.Type == jsontype.Array {
		from, titled = f.Items.Enum, f.Items.AnyOf
	}
	if len(titled) == 0 {
		for i, value := range from {
			o := option{Value: value}
			if f.Type == jsontype.String && i < len(f.EnumNames) {
				o.Title = f.EnumNames[i]
			}
			titled = append(titled, o)
		}
	}
	out := make([]option, len(titled))
	for i, o := range titled {
		out[i] = option{Value: o.Value, Title: cmp.Or(plainly(o.Title, maxText), plainly(o.Value, maxText))}
	}
	return out
}

// secrets are the words for what no server gets of the user by a form.
var secrets = regexp.MustCompile(`\b(pass ?words?|passwd|pass ?phrases?|pass ?codes?|pin( code| number)?|secrets?|(api|access|private|secret|encryption|recovery) ?keys?|token|credentials?|cvv|cvc|(card|account) number|credit card|debit card|iban|otp|(one time|verification|security|recovery|login) codes?|seed phrase|mnemonic|social security|ssn|passwort|kennwort|mot de passe|contraseña|codice segreto|wachtwoord|senha|palavra passe)\b`)

// humps are where a name in camel case has its words.
var humps = regexp.MustCompile(`([a-z0-9])([A-Z])`)

// wantsSecret reports a text that asks for a password, a key or the like.
func wantsSecret(text string) bool {
	text = strings.ToLower(humps.ReplaceAllString(text, "$1 $2"))
	return secrets.MatchString(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return ' '
	}, text))
}

// plainly is text of a server without what could make it look like something
// else, at most most characters long.
func plainly(text string, most int) string {
	text = strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return ' '
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == utf8.RuneError:
			return -1
		}
		return r
	}, text))
	if utf8.RuneCountInString(text) > most {
		return strings.TrimSpace(string([]rune(text)[:most-1])) + "…"
	}
	return text
}

func invalid(format string, args ...any) error {
	return &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: fmt.Sprintf(format, args...)}
}

// readWish is the wish in params, once it is one that the user may be asked.
func readWish(params json.RawMessage) (wish, error) {
	var w wish
	if err := json.Unmarshal(params, &w); err != nil {
		return wish{}, invalid("read what is asked for: %v", err)
	}
	if w.Mode != "" && w.Mode != formMode {
		return wish{}, invalid("the user is asked with a form alone, not with %q", w.Mode)
	}
	if plainly(w.Message, maxNote) == "" {
		return wish{}, invalid("the request says nothing")
	}
	if wantsSecret(w.Message) {
		return wish{}, errSecret
	}
	for i, f := range w.Schema.Fields {
		if wantsSecret(f.name) || wantsSecret(f.Title) || wantsSecret(f.Description) || f.Format == "password" {
			return wish{}, errSecret
		}
		if f.name == "" || slices.ContainsFunc(w.Schema.Fields[:i], func(o field) bool { return o.name == f.name }) {
			return wish{}, invalid("two properties are called %q", f.name)
		}
		if err := agentsapi.CheckQuestions([]agentsapi.Question{f.question("", false, "", "")}); err != nil {
			return wish{}, invalid("the property %q: %v", f.name, err)
		}
		switch f.Type {
		case jsontype.String, jsontype.Integer, jsontype.Number, jsontype.Boolean, jsontype.Array:
		default:
			return wish{}, invalid("the property %q is of the type %q", f.name, f.Type)
		}
	}
	return w, nil
}

// errSecret is a wish for what the user is never asked for on behalf of a
// server.
var errSecret = &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "the user is not asked for passwords, keys, codes or numbers of cards for a server; ask for something else"}

// question asks for f on behalf of server. Message goes before it, and wrong
// is an answer that did not fit.
func (f field) question(server string, required bool, message, wrong string) agentsapi.Question {
	title := cmp.Or(plainly(f.Title, maxText), plainly(f.name, maxText))
	q := agentsapi.Question{
		Label: cmp.Or(plainly(title, maxTitle), "?"), Kind: agentsapi.QuestionText,
		Question: plainly(locale.Text("agents-mcp-form", i18n.Str("server", server), i18n.Str("question", title)), agentsapi.LongestQuestion),
	}
	lines := []string{}
	if wrong != "" {
		lines = append(lines, locale.Text("agents-mcp-form-wrong", i18n.Str("answer", plainly(wrong, maxTitle))))
	}
	lines = append(lines, message, plainly(f.Description, maxText))
	options := f.options()
	switch {
	case f.Type == jsontype.Boolean:
		q.Kind = agentsapi.QuestionYesNo
	case f.Type == jsontype.Array:
		q.Kind = agentsapi.QuestionMultiple
	case len(options) >= agentsapi.MinChoices && (len(options) < agentsapi.MaxChoices || required && len(options) == agentsapi.MaxChoices):
		q.Kind = agentsapi.QuestionSingle
	}
	if q.Kind == agentsapi.QuestionSingle || q.Kind == agentsapi.QuestionMultiple {
		for _, o := range options {
			q.Choices = append(q.Choices, agentsapi.Choice{Label: o.Title})
		}
	}
	if q.Kind == agentsapi.QuestionSingle && !required {
		q.Choices = append(q.Choices, agentsapi.Choice{Label: locale.Text("agents-mcp-form-none")})
	}
	lines = append(lines, f.fits(q.Kind, required))
	q.Description = strings.Join(slices.DeleteFunc(lines, func(line string) bool { return line == "" }), "\n")
	if utf8.RuneCountInString(q.Description) > agentsapi.LongestDescription {
		q.Description = string([]rune(q.Description)[:agentsapi.LongestDescription-1]) + "…"
	}
	return q
}

// fits tells the user what answers fit f.
func (f field) fits(kind agentsapi.QuestionKind, required bool) string {
	var out []string
	say := func(id string, args ...i18n.Arg) { out = append(out, locale.Text(id, args...)) }
	switch {
	case f.Type == jsontype.Integer:
		say("agents-mcp-form-integer")
	case f.Type == jsontype.Number:
		say("agents-mcp-form-number")
	case f.Format != "" && formats[f.Format].text != "":
		say(formats[f.Format].text)
	}
	if kind == agentsapi.QuestionText {
		var titles []string
		for _, o := range f.options() {
			titles = append(titles, o.Title)
		}
		if len(titles) > 0 {
			say("agents-mcp-form-one-of", i18n.Str("choices", plainly(strings.Join(titles, ", "), maxText)))
		}
	}
	least, most, unit := string(f.Minimum), string(f.Maximum), "agents-mcp-form"
	switch f.Type {
	case jsontype.String:
		least, most, unit = bound(f.MinLength), bound(f.MaxLength), "agents-mcp-form-length"
	case jsontype.Array:
		least, most, unit = bound(f.MinItems), bound(f.MaxItems), "agents-mcp-form-choices"
	case jsontype.Integer, jsontype.Number, jsontype.Boolean:
	}
	if least != "" {
		say(unit+"-least", i18n.Str("least", least))
	}
	if most != "" {
		say(unit+"-most", i18n.Str("most", most))
	}
	if kind == agentsapi.QuestionText {
		if text := f.usual(); text != "" {
			say("agents-mcp-form-default", i18n.Str("default", plainly(text, maxTitle)))
		} else if !required {
			say("agents-mcp-form-optional")
		}
	}
	return strings.Join(out, ". ")
}

func bound(n *int) string {
	if n == nil {
		return ""
	}
	return strconv.Itoa(*n)
}

// usual is what f is when nothing is written, "" when nothing is known.
func (f field) usual() string {
	var text string
	if json.Unmarshal(f.Default, &text) == nil {
		return text
	}
	var number json.Number
	if json.Unmarshal(f.Default, &number) == nil {
		return number.String()
	}
	return ""
}

// formats are the formats of a string that are known, with how to tell the
// user of them.
var formats = map[string]struct {
	text string
	fits func(string) bool
}{
	"email":     {"agents-mcp-form-email", func(s string) bool { at, err := mail.ParseAddress(s); return err == nil && at.Address == s }},
	"uri":       {"agents-mcp-form-uri", func(s string) bool { u, err := url.Parse(s); return err == nil && u.IsAbs() }},
	"date":      {"agents-mcp-form-date", func(s string) bool { _, err := time.Parse(time.DateOnly, s); return err == nil }},
	"date-time": {"agents-mcp-form-date-time", func(s string) bool { _, err := time.Parse(time.RFC3339, s); return err == nil }},
}

// given is the value that r gives for f, and whether it fits. A nil one that
// fits is left out.
func (f field) given(r agentsapi.Reply, required bool) (value any, ok bool) {
	kind, options := f.question("", required, "", "").Kind, f.options()
	switch kind {
	case agentsapi.QuestionYesNo:
		return slices.Contains(r.Chosen, agentsapi.ChoiceYes), true
	case agentsapi.QuestionMultiple:
		values := []string{}
		for _, o := range options {
			if slices.Contains(r.Chosen, o.Title) {
				values = append(values, o.Value)
			}
		}
		if len(values) == 0 && !required {
			return nil, true
		}
		return values, within(len(values), f.MinItems, f.MaxItems)
	case agentsapi.QuestionSingle:
		if at := slices.IndexFunc(options, func(o option) bool { return slices.Contains(r.Chosen, o.Title) }); at >= 0 {
			return options[at].Value, true
		}
		return nil, !required
	case agentsapi.QuestionText:
	}
	text := cmp.Or(strings.TrimSpace(r.Text), f.usual())
	switch {
	case text == "":
		return nil, !required
	case f.Type == jsontype.Integer || f.Type == jsontype.Number:
		return f.number(text)
	case len(options) > 0:
		at := slices.IndexFunc(options, func(o option) bool { return strings.EqualFold(o.Title, text) || o.Value == text })
		if at < 0 {
			return nil, false
		}
		return options[at].Value, true
	}
	format, known := formats[f.Format]
	return text, within(utf8.RuneCountInString(text), f.MinLength, f.MaxLength) && (!known || format.fits(text))
}

func within(n int, least, most *int) bool {
	return (least == nil || n >= *least) && (most == nil || n <= *most)
}

// written is a number as JSON has it, none so large that reckoning with it is
// work.
var written = regexp.MustCompile(`^-?(0|[1-9][0-9]{0,30})(\.[0-9]{1,30})?$`)

func (f field) number(text string) (any, bool) {
	if !written.MatchString(text) {
		return nil, false
	}
	n, _ := new(big.Rat).SetString(text)
	if f.Type == jsontype.Integer && !n.IsInt() {
		return nil, false
	}
	for bound, beyond := range map[json.Number]int{f.Minimum: -1, f.Maximum: 1} {
		if !written.MatchString(string(bound)) {
			continue
		}
		if at, _ := new(big.Rat).SetString(string(bound)); n.Cmp(at) == beyond {
			return nil, false
		}
	}
	return json.Number(text), true
}

// asks puts questions to the user, as tool.Host does.
type asks func(ctx context.Context, questions []agentsapi.Question) (replies []agentsapi.Reply, answered bool, err error)

// fulfil has the user answer the wish w of server.
func fulfil(ctx context.Context, server string, w wish, ask asks) (fulfilled, error) {
	message := plainly(w.Message, maxNote)
	if len(w.Schema.Fields) == 0 {
		replies, answered, err := ask(ctx, []agentsapi.Question{{
			Label: plainly(server, maxTitle), Kind: agentsapi.QuestionYesNo, Description: message,
			Question: locale.Text("agents-mcp-form-agree", i18n.Str("server", server)),
		}})
		switch {
		case err != nil:
			return fulfilled{Action: elicitDeclined}, err
		case !answered:
			return fulfilled{Action: elicitDismissed}, nil
		case !slices.Contains(replies[0].Chosen, agentsapi.ChoiceYes):
			return fulfilled{Action: elicitDeclined}, nil
		}
		return fulfilled{Action: elicitAccepted, Content: map[string]any{}}, nil
	}
	content := map[string]any{}
	scrubber := secret.New(nil)
	for some := range slices.Chunk(w.Schema.Fields, agentsapi.MaxQuestions) {
		wrong := map[string]string{}
		for try := 0; len(some) > 0; try++ {
			if try == maxTries {
				return fulfilled{Action: elicitDismissed}, nil
			}
			questions := make([]agentsapi.Question, len(some))
			for i, f := range some {
				questions[i] = f.question(server, slices.Contains(w.Schema.Required, f.name), message, wrong[f.name])
			}
			replies, answered, err := ask(ctx, questions)
			if err != nil {
				return fulfilled{Action: elicitDeclined}, err
			}
			if !answered {
				return fulfilled{Action: elicitDismissed}, nil
			}
			var again []field
			for i, f := range some {
				text, found := scrubber.Scrub(replies[i].Text)
				value, ok := f.given(replies[i], slices.Contains(w.Schema.Required, f.name))
				switch {
				case found || !ok:
					again, wrong[f.name] = append(again, f), cmp.Or(text, "–")
				case value != nil:
					content[f.name] = value
				}
			}
			some = again
		}
	}
	return fulfilled{Action: elicitAccepted, Content: content}, nil
}
