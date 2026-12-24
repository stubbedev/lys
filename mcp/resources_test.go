package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/mail"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/mail/mailapi"
)

// mailTools is the tools of the mail, which answer as results says and add
// what they were called with to ran.
func mailTools(ran *[]string, results map[string]any) []Group {
	groups := NounGroups([]op.Noun{mail.Noun(dial.New())}, os.Getenv)
	for i := range groups[0].Tools() {
		tool := &groups[0].Tools()[i]
		begin, name := tool.begin, tool.Name
		tool.begin = func(args json.RawMessage) (call, error) {
			c, err := begin(args)
			c.run = func(context.Context) (Result, error) {
				*ran = append(*ran, name+" "+string(args))
				answer := results[name]
				if pages, ok := answer.([]any); ok {
					answer, results[name] = pages[0], pages[1:]
				}
				if failure, ok := answer.(error); ok {
					return Result{}, failure
				}
				if image, ok := answer.(Result); ok {
					return image, nil
				}
				return Result{Data: answer}, nil
			}
			return c, err
		}
	}
	return groups
}

func TestAResourceIsReadByTheToolItStandsFor(t *testing.T) {
	picture := Result{Blob: []byte("\x89PNG"), MimeType: mediatype.PNG}
	for _, tc := range []struct {
		uri, ran string
		answer   any
		want     Result
	}{
		{"mail://account/work", `mail_folders {"account":"work"}`, map[string]int{"n": 1}, Result{Text: `{"n":1}`, MimeType: mediatype.JSON}},
		{"mail://folder/work/a%2Fb%20c", `mail_list {"account":"work","folder":"a/b c"}`, []int{1}, Result{Text: `[1]`, MimeType: mediatype.JSON}},
		{"mail://message/7/body", `mail_show {"message":7}`, map[string]int{"n": 1}, Result{Text: `{"n":1}`, MimeType: mediatype.JSON}},
		{"mail://message/7/source", `mail_raw {"message":7}`, op.ContentOf([]byte("From: a")), Result{Text: "From: a", MimeType: mediatype.Mail}},
		{"mail://message/7/source", `mail_raw {"message":7}`, op.ContentOf([]byte("\xff")), Result{Blob: []byte("\xff"), MimeType: mediatype.Bytes}},
		{"mail://attachment/7/1.2", `mail_attachment {"message":7,"part":"1.2"}`, op.ContentOf([]byte("notes")), Result{Text: "notes", MimeType: mediatype.Text}},
		{"mail://attachment/7/2", `mail_attachment {"message":7,"part":"2"}`, picture, picture},
	} {
		var ran []string
		tool, _, _ := strings.Cut(tc.ran, " ")
		got, err := NewRegistry(mailTools(&ran, map[string]any{tool: tc.answer}), confirming(), nil, nil).ReadResource(t.Context(), tc.uri)
		if err != nil || got.Text != tc.want.Text || string(got.Blob) != string(tc.want.Blob) || got.MimeType != tc.want.MimeType {
			t.Errorf("%s: %+v, %v, want %+v", tc.uri, got, err, tc.want)
		}
		if !slices.Equal(ran, []string{tc.ran}) {
			t.Errorf("%s ran %q, want %q", tc.uri, ran, tc.ran)
		}
	}
}

func TestWhatIsNoResourceIsNotFound(t *testing.T) {
	var ran []string
	reg := NewRegistry(mailTools(&ran, nil), confirming(), nil, nil)
	for _, uri := range []string{"", "mail://", "mail://account/", "mail://account/%zz", "mail://account/a/b", "mail://message/a/body", "mail://message/1e/source", "file:///etc/passwd"} {
		if _, err := reg.ReadResource(t.Context(), uri); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v, want it not found", uri, err)
		}
	}
	if len(ran) > 0 {
		t.Errorf("ran %q", ran)
	}
}

// TestAResourceIsUnderTheRulesOfItsTool wants what a call of the tool would be
// refused refused of the resource too, and logged like it.
func TestAResourceIsUnderTheRulesOfItsTool(t *testing.T) {
	const uri = "mail://folder/private/INBOX"
	for name, tc := range map[string]struct {
		settings Settings
		listed   bool
		calls    int
		err      string
	}{
		"a tool that is denied":  {denying(func(s *Settings) { s.Deny.Tools = []string{"mail_list"} }), false, 0, ErrNotFound.Error()},
		"a group that is denied": {denying(func(s *Settings) { s.Deny.Groups = []string{"mail"} }), false, 0, ErrNotFound.Error()},
		"a user who says no":     {confirming("mail_list"), true, 1, "denied by user"},
	} {
		var ran []string
		log, confirmer := &logged{}, &fakeConfirmer{}
		reg := NewRegistry(mailTools(&ran, nil), tc.settings, confirmer, log)
		_, err := reg.ReadResource(WithPolicy(t.Context(), Policy{Settings: tc.settings}), uri)
		if err == nil || !strings.Contains(err.Error(), tc.err) || confirmer.calls != tc.calls || len(ran) > 0 {
			t.Errorf("%s: %v, asked %d times, ran %q", name, err, confirmer.calls, ran)
		}
		if listed := slices.ContainsFunc(reg.Templates(), func(r Resource) bool { return r.URI == folderURI }); listed != tc.listed {
			t.Errorf("%s: listed %t", name, listed)
		}
		if tc.listed && (len(log.lines) != 1 || strings.Contains(log.lines[0], "private")) {
			t.Errorf("%s: logged %q", name, log.lines)
		}
	}
}

func folderPage(next string, folders ...[2]string) Page[map[string]any] {
	page := Page[map[string]any]{NextCursor: next}
	for _, folder := range folders {
		page.Items = append(page.Items, map[string]any{"account": folder[0], "name": folder[1]})
	}
	return page
}

func TestTheAccountsAndFoldersAreListed(t *testing.T) {
	answers := map[string]any{foldersTool: []any{
		folderPage("2", [2]string{"home", mailapi.Inbox}, [2]string{"work", mailapi.Inbox}),
		folderPage("", [2]string{"work", "a/b"}),
	}}
	var ran, uris []string
	reg := NewRegistry(mailTools(&ran, answers), confirming(), nil, nil)
	for _, r := range reg.Resources(t.Context()) {
		if r.Name == "" || r.MimeType != mediatype.JSON {
			t.Errorf("%+v is not described", r)
		}
		uris = append(uris, r.URI)
	}
	want := []string{"mail://account/home", "mail://folder/home/INBOX", "mail://account/work", "mail://folder/work/INBOX", "mail://folder/work/a%2Fb"}
	if !slices.Equal(uris, want) {
		t.Errorf("listed %q, want %q", uris, want)
	}
	if calls := []string{foldersTool + " {}", foldersTool + ` {"cursor":"2"}`}; !slices.Equal(ran, calls) {
		t.Errorf("ran %q, want %q", ran, calls)
	}
}

func TestResourcesAreNotListedWhenThatWouldAskOrFails(t *testing.T) {
	page := folderPage("", [2]string{"work", mailapi.Inbox})
	for name, tc := range map[string]struct {
		settings Settings
		answer   any
		ran      int
	}{
		"it asks":      {confirming("mail_*"), page, 0},
		"it is denied": {denying(func(s *Settings) { s.Deny.Tools = []string{foldersTool} }), page, 0},
		"an old rule":  {denying(func(s *Settings) { s.Deny.Tools = []string{"mail.folders"} }), page, 0},
		"it fails":     {confirming(), errors.New("no mail"), 1},
	} {
		var ran []string
		confirmer := &fakeConfirmer{}
		reg := NewRegistry(mailTools(&ran, map[string]any{foldersTool: tc.answer}), tc.settings, confirmer, nil)
		if found := reg.Resources(t.Context()); len(found) > 0 || confirmer.calls > 0 || len(ran) != tc.ran {
			t.Errorf("%s: %+v, asked %d times, ran %q", name, found, confirmer.calls, ran)
		}
	}
}

func TestTheServerServesResources(t *testing.T) {
	var ran []string
	answers := map[string]any{foldersTool: folderPage("", [2]string{"work", mailapi.Inbox}), "mail_raw": op.ContentOf([]byte("From: a"))}
	srv := NewServer(NewRegistry(mailTools(&ran, answers), confirming(), nil, nil), func(string) Policy { return Policy{Settings: confirming()} })
	for method, want := range map[string]string{
		"resources/list":           `"uri":"mail://folder/work/INBOX"`,
		"resources/templates/list": `"uriTemplate":"mail://attachment/{message}/{part}"`,
		`resources/read","params":{"uri":"mail://message/7/source"},"x":"`: `"text":"From: a"`,
		`resources/read","params":{"uri":"mail://message/7"},"x":"`:        `"code":-32002`,
	} {
		answer, err := json.Marshal(serveOne(t, srv, `{"jsonrpc":"2.0","id":1,"method":"`+method+`"}`))
		if err != nil || !strings.Contains(string(answer), want) {
			t.Errorf("%s: %s, %v, want %s", method, answer, err, want)
		}
	}
}

// TestEveryTemplateIsOfATool holds a template to the arguments that its tool
// takes and to all that it needs.
func TestEveryTemplateIsOfATool(t *testing.T) {
	for _, of := range templates {
		tools := toolsOf(NounGroups([]op.Noun{mail.Noun(dial.New())}, os.Getenv))
		i := slices.IndexFunc(tools, func(tool Tool) bool { return tool.Name == of.tool })
		if i < 0 {
			t.Errorf("%s: no tool is called %s", of.uri, of.tool)
			continue
		}
		values, _ := of.match(of.uri)
		values = maps.Collect(maps.All(values))
		for name := range values {
			values[name] = "1"
		}
		args, err := tools[i].arguments(values)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tools[i].begin(args); err != nil {
			t.Errorf("%s: %s %s: %v", of.uri, of.tool, args, err)
		}
	}
}
