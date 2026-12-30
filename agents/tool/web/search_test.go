package web

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/config"
)

const contents = `{"results":[{"title":"One &amp; two","url":"https://a.example/1","content":"Some\n words"},{"title":"Three","url":"https://a.example/3","content":""}]}`

func by(p config.AgentSearchProvider, at string) config.AgentSearchConfig {
	url, err := config.ParseServiceURL(at)
	if err != nil {
		panic(err)
	}
	return config.AgentSearchConfig{Provider: p, URL: url}
}

func TestSearching(t *testing.T) {
	const listed = "1. One & two\n   https://a.example/1\n   Some words\n2. Three\n   https://a.example/3\n"
	for name, tc := range map[string]struct {
		by     config.AgentSearchConfig
		args   searchArgs
		answer string
		// sent is the request, and want what the model gets.
		sent, want, rule string
	}{
		"with Brave": {
			by(config.AgentSearchBrave, ""),
			searchArgs{Query: " a  b&c "},
			`{"web":{"results":[{"title":"One &amp; two","url":"https://a.example/1","description":"Some\n words"},{"title":"Three","url":"https://a.example/3"}]}}`,
			"GET /res/v1/web/search?count=10&q=a+b%26c&text_decorations=false [dev.stubbe.lys.Agents.Search/brave] [] ", listed, "web_search_api.search.brave.com",
		},
		"with Tavily": {
			by(config.AgentSearchTavily, "https://unused.example"),
			searchArgs{Query: "a", Most: 5},
			contents,
			`POST /search [] [Bearer dev.stubbe.lys.Agents.Search/tavily] {"max_results":5,"query":"a"}`, listed, "web_search_api.tavily.com",
		},
		"with a service at home": {
			by(config.AgentSearchSearXNG, "https://search.example/web/"),
			searchArgs{Query: "a", Most: 1},
			contents,
			"GET /web/search?format=json&q=a [] [] ", "1. One & two\n   https://a.example/1\n   Some words\n", "web_search_search.example",
		},
		"for nothing there is": {by(config.AgentSearchBrave, ""), searchArgs{Query: "a", Most: 1}, `{}`, "GET /res/v1/web/search?count=1&q=a&text_decorations=false [dev.stubbe.lys.Agents.Search/brave] [] ", "Nothing was found.", "web_search_api.search.brave.com"},
	} {
		t.Run(name, func(t *testing.T) {
			sent := ""
			b := searching(t, tc.by, false, func(w http.ResponseWriter, r *http.Request) {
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
	b := searching(t, by(config.AgentSearchBrave, ""), false, reached)
	b.poor = true
	for want, args := range map[string]searchArgs{
		"is empty": {Query: " "}, "characters long": {Query: strings.Repeat("a", maxQuery+1)}, "from 1 to 20": {Query: "a", Most: 21},
	} {
		if _, err := b.planned("web_search", args); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%.50q: %v, want %q", args.Query, err, want)
		}
	}
	plan, err := b.planned("web_search", searchArgs{Query: "a"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Run(t.Context(), nil); err == nil || !strings.Contains(err.Error(), "the API key of Brave Search") {
		t.Errorf("without a key: %v", err)
	}

	b = searching(t, by(config.AgentSearchBrave, ""), false, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "<html>") })
	if plan, err = b.planned("web_search", searchArgs{Query: "a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Run(t.Context(), nil); err == nil || !strings.Contains(err.Error(), "read the answer of api.search.brave.com") {
		t.Errorf("an answer that is none: %v", err)
	}
	b.by = config.DefaultsAgents().Search
	if _, err := b.planned("web_search", searchArgs{Query: "a"}); err == nil {
		t.Error("a provider that is gone is asked")
	}
}

func TestTheWebIsSearchedByWhomTheUserChose(t *testing.T) {
	for name, tc := range map[string]struct {
		by    config.AgentSearchConfig
		tools int
		note  string
	}{
		"nobody":                 {config.DefaultsAgents().Search, 1, ""},
		"SearXNG without where":  {by(config.AgentSearchSearXNG, ""), 1, "the address of your SearXNG is missing"},
		"SearXNG on the machine": {by(config.AgentSearchSearXNG, "http://localhost:8080"), 2, ""},
		"an unknown one":         {by("none", ""), 1, `no search provider "none"`},
	} {
		b := searching(t, tc.by, false, nil)
		if notes := strings.Join(b.notes, ""); len(b.tools.Tools) != tc.tools || (tc.note == "") != (notes == "") || !strings.Contains(notes, tc.note) {
			t.Errorf("%s: %d tools, told %q", name, len(b.tools.Tools), notes)
		}
	}
}

func TestEveryProviderIsSpoken(t *testing.T) {
	for _, p := range []config.AgentSearchProvider{config.AgentSearchBrave, config.AgentSearchTavily, config.AgentSearchSearXNG} {
		speaks, ok := kinds[p]
		if !ok || speaks.name == "" || (speaks.at == "") != p.NeedsURL() {
			t.Errorf("%s is spoken as %+v", p, speaks)
		}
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
