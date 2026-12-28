package mcp

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/jsontype"
	own "github.com/stubbedev/lys/mcp/identity"
)

// NounGroups is the operations of the nouns as tools, a group for each noun
// that has any.
// The environment tells where the files are that hold the policy.
// The questions are in the language of the desktop session.
func NounGroups(nouns []op.Noun, getenv func(string) string) []Group {
	return nounGroups(nouns, getenv, locale.Desktop)
}

// nounGroups is NounGroups whose questions are in the language of words.
func nounGroups(nouns []op.Noun, getenv func(string) string, words func() *i18n.Loader) []Group {
	groups := make([]Group, 0, len(nouns))
	for _, noun := range nouns {
		if tools := operationTools(noun, getenv, words); len(tools) > 0 {
			groups = append(groups, Group{Name: noun.Name, Summary: locale.In(noun.Summary, locale.English()), Tools: tools})
		}
	}
	return groups
}

func operationTools(noun op.Noun, getenv func(string) string, words func() *i18n.Loader) []Tool {
	var tools []Tool
	for _, operation := range noun.Operations() {
		if !operation.Streams && !isLeftOut(toolName(operation)) {
			tools = append(tools, operationTool(operation, getenv, words))
		}
	}
	return tools
}

// toolName is of the characters that every client takes in a name.
func toolName(operation op.Operation) string {
	return strings.ReplaceAll(strings.Join(operation.Path(), config.MCPNounSeparator), "-", "_")
}

func operationTool(operation op.Operation, getenv func(string) string, words func() *i18n.Loader) Tool {
	declared := begin(operation)
	t := Tool{
		Name: toolName(operation), Description: locale.In(operation.Summary, locale.English()) + ".", Effect: operation.Effect,
		InputSchema: declared.Schema(), ScopeArgs: map[string]op.Scope{}, Public: Public{Result: operation.Public},
	}
	if operation.Help != nil {
		t.Description += " " + operation.Help.In(locale.English())
	}
	var unhidden Public
	for i := range declared.Params {
		p := &declared.Params[i]
		name := p.Property()
		if p.Files {
			t.ScopeArgs[name] = op.Path
		}
		if p.Type == jsontype.Integer && !p.Repeats {
			t.integers = append(t.integers, name)
		}
		if p.Secret {
			continue
		}
		unhidden.Arguments = append(unhidden.Arguments, name)
	}
	if t.Name == rowTool {
		t.ScopeArgs[rowArg] = op.LauncherRow
	}
	if operation.Public {
		t.Public.Arguments = unhidden.Arguments
	}
	t.begin = func(args json.RawMessage) (call, error) {
		c := begin(operation)
		if err := c.Decode(args); err != nil {
			return call{}, err
		}
		if err := c.Check(); err != nil {
			return call{}, err
		}
		route, err := routeOf(t.Name, args)
		if err != nil {
			return call{}, c.Misuse(err)
		}
		say := sayIn(words)
		question := say(c.Question())
		details := t.Name + " " + string(unhidden.hide(args))
		reach := func(ctx context.Context) (extent, error) {
			if outlastsChat(t.Name, args) {
				return extent{eachTime: true}, nil
			}
			ctx = c.within(ctx, PolicyOf(ctx))
			consent, err := c.Consent(ctx)
			if err != nil || consent != nil {
				return extent{eachTime: true, question: say(consent)}, err
			}
			files, err := c.Files(ctx)
			return extentOf(files, getenv), err
		}
		subject := func(ctx context.Context) (string, error) {
			subject, err := c.Subject(c.within(ctx, PolicyOf(ctx)))
			return say(subject), err
		}
		return call{question: question, action: cmp.Or(question, details), details: details, extent: reach, subject: subject, route: route, run: c.run, say: say}, nil
	}
	return t
}

// sayIn puts what a question says in the words of the loader words gives,
// cleaned, empty for nothing.
func sayIn(words func() *i18n.Loader) func(locale.Text) string {
	return func(said locale.Text) string { return op.Clean(locale.In(said, words())) }
}

// operationCall is one call of an operation, whose list comes in pages.
type operationCall struct {
	*op.Call

	tool  string
	paged bool
	// limited says that the limits hold even while no rule keeps anything off.
	limited bool
	cursor  cursor
}

const (
	pageSize    = 100
	cursorParam = "cursor"
)

// cursor is how many items of a list come before the page.
type cursor int

func (c *cursor) UnmarshalText(text []byte) error {
	n, err := strconv.Atoi(string(text))
	if err != nil || n < 0 {
		return fmt.Errorf("%q is not the next_cursor of a page", text)
	}
	*c = cursor(n)
	return nil
}

// begin is a call of the operation. A list that is only read comes in pages:
// the next one reads it again, which for any other would do it all again.
func begin(operation op.Operation) *operationCall {
	c := &operationCall{Call: operation.Call(), tool: toolName(operation), limited: operation.Path()[0] == launcherNoun, paged: operation.Effect == op.Read && isList(operation.Returns)}
	if c.paged {
		c.Params = append(c.Params, op.Flag(cursorParam, &c.cursor, locale.Verbatim("The next_cursor of the page before; leave it out for the first page")))
	}
	return c
}

func isList(t reflect.Type) bool {
	return t.Kind() == reflect.Slice && t.Elem().Kind() != reflect.Uint8
}

// within is ctx with the limits of the policy, if there are any for the call.
func (c *operationCall) within(ctx context.Context, policy Policy) context.Context {
	if c.limited || policy.keepsOff() {
		return op.WithLimits(ctx, policy.Limits())
	}
	return ctx
}

func (c *operationCall) run(ctx context.Context) (Result, error) {
	policy := PolicyOf(ctx)
	ctx = op.ForClient(ctx, cmp.Or(policy.Client, own.Name))
	result, err := c.Run(c.within(ctx, policy))
	if err != nil {
		return Result{}, err
	}
	data := result.Data
	var shown Result
	if pictured, ok := data.(op.Pictured); ok {
		image, beside, err := pictured.Picture()
		if err != nil {
			return Result{}, err
		}
		if kind := http.DetectContentType(image); strings.HasPrefix(kind, "image/") {
			if len(image) > maxResultBytes {
				if image, kind, shown.Note, err = smaller(image); err != nil {
					return Result{}, tooLong(c.tool, fmt.Errorf("the picture cannot be made to fit into an answer: %w", err))
				}
			}
			shown.Blob, shown.MimeType, data = image, kind, beside
		}
	}
	if data == nil {
		return shown, nil
	}
	if held, ok := data.(interface{ Binary() []byte }); ok && len(held.Binary()) > maxDataBytes {
		return Result{}, tooLong(c.tool, fmt.Errorf("an answer has at most %d bytes of data that is no text, and this is %d", maxDataBytes, len(held.Binary())))
	}
	if isList(reflect.TypeOf(data)) {
		data = c.page(reflect.ValueOf(data))
	}
	shown.Data, err = op.JSON(data)
	return shown, err
}

func (c *operationCall) page(list reflect.Value) Page[any] {
	start, end := 0, list.Len()
	if c.paged {
		start = min(int(c.cursor), end)
		end = min(start+pageSize, end)
	}
	page := Page[any]{Items: make([]any, 0, end-start)}
	for i := start; i < end; i++ {
		page.Items = append(page.Items, list.Index(i).Interface())
	}
	if end < list.Len() {
		page.NextCursor = strconv.Itoa(end)
	}
	return page
}
