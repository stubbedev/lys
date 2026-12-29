package web

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/op"
)

const contents = `{"results":[{"title":"One &amp; two","url":"https://a.example/1","content":"Some\n words"},{"title":"Three","url":"https://a.example/3","content":""}]}`

func TestSearching(t *testing.T) {
	const listed = "1. One & two\n   https://a.example/1\n   Some words\n2. Three\n   https://a.example/3\n"
	for name, tc := range map[string]struct {
		file   string
		args   searchArgs
		answer string
		// sent is the request, and want what the model gets.
		sent, want, rule string
	}{
		"with Brave": {
			`{"providers":[{"type":"brave"},{"type":"tavily"}]}`,
			searchArgs{Query: " a  b&c "},
			`{"web":{"results":[{"title":"One &amp; two","url":"https://a.example/1","description":"Some\n words"},{"title":"Three","url":"https://a.example/3"}]}}`,
			"GET /res/v1/web/search?count=10&q=a+b%26c&text_decorations=false [dev.stubbe.lys.Agents.Search/brave] [] ", listed, "web_search_api.search.brave.com",
		},
		"with Tavily, by name": {
			`{"providers":[{"type":"brave"},{"type":"tavily","name":"t"}]}`,
			searchArgs{Query: "a", Most: 5, Provider: "t"},
			contents,
			`POST /search [] [Bearer dev.stubbe.lys.Agents.Search/t] {"max_results":5,"query":"a"}`, listed, "web_search_api.tavily.com",
		},
		"with a service at home": {
			`{"providers":[{"type":"searxng","url":"https://search.example/web/"}]}`,
			searchArgs{Query: "a", Most: 1},
			contents,
			"GET /web/search?format=json&q=a [] [] ", "1. One & two\n   https://a.example/1\n   Some words\n", "web_search_search.example",
		},
		"for nothing there is": {`{"providers":[{"type":"brave"}]}`, searchArgs{Query: "a", Most: 1}, `{}`, "GET /res/v1/web/search?count=1&q=a&text_decorations=false [dev.stubbe.lys.Agents.Search/brave] [] ", "Nothing was found.", "web_search_api.search.brave.com"},
	} {
		t.Run(name, func(t *testing.T) {
			sent := ""
			b := searching(t, tc.file, false, func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				sent = fmt.Sprintf("%s %s %v %v %s", r.Method, r.URL, r.Header["X-Subscription-Token"], r.Header["Authorization"], body)
				fmt.Fprint(w, tc.answer)
			})
			plan, err := b.planned("web_search", tc.args)
			if err != nil {
				t.Fatal(err)
			}
			if c := plan.Claims; len(c) != 1 || c[0].Rule != tc.rule || c[0].Effect != op.Destructive || !strings.Contains(plan.Action, strings.TrimPrefix(tc.rule, ruleSearch+"_")) {
				t.Errorf("it asks %q for %+v", plan.Action, c)
			}
			if len(b.asked) > 0 {
				t.Error("it is asked before the user is")
			}
			out, err := plan.Run(t.Context(), nil)
			if err != nil || out.Text != tc.want || sent != tc.sent {
				t.Errorf("%s gives %q, %v", sent, out.Text, err)
			}
		})
	}
}

func TestWhatIsNotSearched(t *testing.T) {
	reached := func(http.ResponseWriter, *http.Request) { t.Error("it was reached") }
	b := searching(t, `{"providers":[{"type":"brave","name":"poor"}]}`, false, reached)
	for want, args := range map[string]searchArgs{
		"is empty": {Query: " "}, "characters long": {Query: strings.Repeat("a", maxQuery+1)}, "from 1 to 20": {Query: "a", Most: 21}, `no search provider "x"`: {Query: "a", Provider: "x"},
	} {
		if _, err := b.planned("web_search", args); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%.50q: %v, want %q", args.Query, err, want)
		}
	}
	plan, err := b.planned("web_search", searchArgs{Query: "a"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Run(t.Context(), nil); err == nil || !strings.Contains(err.Error(), "the API key of the search provider poor") {
		t.Errorf("without a key: %v", err)
	}

	b = searching(t, `{"providers":[{"type":"brave"}]}`, false, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "<html>") })
	if plan, err = b.planned("web_search", searchArgs{Query: "a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Run(t.Context(), nil); err == nil || !strings.Contains(err.Error(), "read the answer of api.search.brave.com") {
		t.Errorf("an answer that is none: %v", err)
	}
	b.write(`{}`)
	if _, err := b.planned("web_search", searchArgs{Query: "a"}); err == nil {
		t.Error("a provider that is gone is asked")
	}
}

func TestProvidersThatCannotBeUsed(t *testing.T) {
	for file, want := range map[string]string{
		"": "", `{}`: "", `{"providers":[]}`: "",
		`{`:                                  "search.json",
		`{"provider":[]}`:                    "unknown field",
		`{"providers":[{"type":"none"}]}`:    `no type "none"`,
		`{"providers":[{"type":"searxng"}]}`: "needs the url",
		`{"providers":[{"type":"brave","url":"https://x.example"}]}`:  "no url of its own",
		`{"providers":[{"type":"searxng","url":"http://x.example"}]}`: "needs https",
		`{"providers":[{"type":"searxng","url":"ftp://x.example"}]}`:  "no http or https",
		`{"providers":[{"type":"brave"},{"type":"brave"}]}`:           "has its name",
	} {
		b := searching(t, file, false, nil)
		if len(b.tools.Tools) != 1 {
			t.Errorf("%s has the web searched", file)
		}
		if notes := strings.Join(b.notes, ""); (want == "") != (notes == "") || !strings.Contains(notes, want) {
			t.Errorf("%s is told of as %q", file, notes)
		}
	}
	if b := searching(t, `{"providers":[{"type":"searxng","url":"http://localhost:8080"}]}`, false, nil); len(b.tools.Tools) != 2 || len(b.notes) > 0 {
		t.Errorf("a service on the user's machine is not used: %v", b.notes)
	}
}

func FuzzAnswers(f *testing.F) {
	f.Add([]byte(contents))
	f.Add([]byte(`{"web":{"results":[{"title":"&#0;","url":"\n2. x","description":null}]}}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		for name, speaks := range kinds {
			found, err := speaks.read(data)
			if err != nil {
				continue
			}
			if lines := strings.Count(listed(found), "\n"); lines > 3*len(found) {
				t.Errorf("%s: %d results take %d lines", name, len(found), lines)
			}
		}
	})
}
