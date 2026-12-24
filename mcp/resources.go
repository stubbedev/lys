package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/mediatype"
)

// Resource is something a client can attach by its URI.
type Resource struct {
	URI      string
	Name     string
	MimeType string
}

// ErrNotFound is a URI of no resource.
var ErrNotFound = errors.New("not found")

// template is the resources that a tool reads. What stands in braces in the
// URI is the tool's arguments.
type template struct {
	uri, name, tool string
	// text is the type of the text that the tool's op.Content holds, empty for
	// a result that is read as JSON.
	text string
}

const (
	accountURI = "mail://account/{account}"
	folderURI  = "mail://folder/{account}/{folder}"

	foldersTool = "mail_folders"
)

var templates = [...]template{
	{uri: accountURI, name: "The folders of a mail account", tool: foldersTool},
	{uri: folderURI, name: "The newest messages of a mail folder", tool: "mail_list"},
	{uri: "mail://message/{message}/source", name: "A message as it was sent", tool: "mail_raw", text: mediatype.Mail},
	{uri: "mail://message/{message}/body", name: "A message", tool: "mail_show"},
	{uri: "mail://attachment/{message}/{part}", name: "An attachment", tool: "mail_attachment", text: mediatype.Text},
}

func hole(segment string) (name string, ok bool) {
	name, opened := strings.CutPrefix(segment, "{")
	name, closed := strings.CutSuffix(name, "}")
	return name, opened && closed
}

// fill is uri with values in place of its holes, in their order.
func fill(uri string, values ...string) string {
	segments := strings.Split(uri, "/")
	for i, segment := range segments {
		if _, ok := hole(segment); ok {
			segments[i], values = url.PathEscape(values[0]), values[1:]
		}
	}
	return strings.Join(segments, "/")
}

// match is what stands in uri for the holes of the template, false for a URI
// of another one.
func (t template) match(uri string) (map[string]string, bool) {
	pattern, segments := strings.Split(t.uri, "/"), strings.Split(uri, "/")
	if len(pattern) != len(segments) {
		return nil, false
	}
	values := map[string]string{}
	for i, segment := range segments {
		name, ok := hole(pattern[i])
		if !ok {
			if segment != pattern[i] {
				return nil, false
			}
			continue
		}
		value, err := url.PathUnescape(segment)
		if err != nil || value == "" {
			return nil, false
		}
		values[name] = value
	}
	return values, true
}

// arguments is values as the tool takes them: a number as such.
func (t Tool) arguments(values map[string]string) (json.RawMessage, error) {
	properties, _ := t.InputSchema["properties"].(map[string]any)
	args := make(map[string]any, len(values))
	for name, value := range values {
		args[name] = value
		if property, _ := properties[name].(map[string]any); property["type"] == string(op.Integer) {
			args[name] = json.Number(value)
		}
	}
	text, err := json.Marshal(args)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotFound, err)
	}
	return text, nil
}

// read is the result of the tool as the content of a resource.
func (t template) read(result Result) (Result, error) {
	if len(result.Blob) > 0 {
		return result, nil
	}
	data, err := encode(result.Data)
	if err != nil {
		return Result{}, err
	}
	if t.text == "" {
		return Result{Text: string(data), MimeType: mediatype.JSON}, nil
	}
	var held op.Content
	if err := json.Unmarshal(data, &held); err != nil {
		return Result{}, err
	}
	if held.Data != nil {
		return Result{Blob: held.Data, MimeType: mediatype.Bytes}, nil
	}
	return Result{Text: held.Text, MimeType: t.text}, nil
}

func (r *Registry) tool(name string) (Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[name]
	return t, ok
}

// Templates is the resources there can be, as a pattern of their URIs.
func (r *Registry) Templates() []Resource {
	var found []Resource
	for _, t := range templates {
		if _, ok := r.tool(t.tool); ok {
			found = append(found, Resource{URI: t.uri, Name: t.name})
		}
	}
	return found
}

// ReadResource reads a resource by the call of its tool, under the rules for
// that.
func (r *Registry) ReadResource(ctx context.Context, uri string) (Result, error) {
	for _, t := range templates {
		values, ok := t.match(uri)
		if !ok {
			continue
		}
		tool, ok := r.tool(t.tool)
		if !ok {
			break
		}
		args, err := tool.arguments(values)
		if err != nil {
			return Result{}, err
		}
		result, _, err := r.Call(ctx, t.tool, args)
		if err != nil {
			return Result{}, err
		}
		return t.read(result)
	}
	return Result{}, fmt.Errorf("%w: %s", ErrNotFound, uri)
}

// asksAlways reports a tool whose every call asks, or one that there is not.
func (r *Registry) asksAlways(name string) bool {
	t, ok := r.tool(name)
	r.mu.RLock()
	defer r.mu.RUnlock()
	return !ok || r.unheeded != nil || asks(t.Effect) || r.settings.NeedsConfirm(name)
}

// Resources is the accounts and folders of the mail. A client lists them when
// it starts, so the user is not asked for it: when they would be, or when the
// mail cannot be read, which the log tells, there are none.
func (r *Registry) Resources(ctx context.Context) []Resource {
	if r.asksAlways(foldersTool) {
		return nil
	}
	var found []Resource
	var account string
	for args := map[string]string{}; args != nil; {
		raw, err := op.JSON(args)
		if err != nil {
			return nil
		}
		result, _, err := r.Call(ctx, foldersTool, raw)
		if err != nil {
			return nil
		}
		var page Page[struct{ Account, Name string }]
		data, err := encode(result.Data)
		if err != nil || json.Unmarshal(data, &page) != nil {
			return nil
		}
		for _, folder := range page.Items {
			if folder.Account != account {
				account = folder.Account
				found = append(found, Resource{URI: fill(accountURI, account), Name: "mail account " + account, MimeType: mediatype.JSON})
			}
			found = append(found, Resource{URI: fill(folderURI, account, folder.Name), Name: "mail folder " + account + "/" + folder.Name, MimeType: mediatype.JSON})
		}
		args = nil
		if page.NextCursor != "" {
			args = map[string]string{cursorParam: page.NextCursor}
		}
	}
	return found
}
