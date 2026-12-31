package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/lib/jsonrpc"
)

const everything = `{"message":"About your\u202e trip","requestedSchema":{"type":"object","required":["name","seats","class","day"],"properties":{
	"name":{"type":"string","title":"Your name","description":"As in the passport","minLength":2,"maxLength":9},
	"seats":{"type":"integer","minimum":1,"maximum":4},
	"class":{"type":"string","oneOf":[{"const":"1","title":"First"},{"const":"2","title":"Second"}]},
	"day":{"type":"string","format":"date","default":"2027-01-02"},
	"window":{"type":"boolean"},
	"meals":{"type":"array","minItems":1,"items":{"enum":["fish","meat","none"]}},
	"seat":{"type":"string","enum":["a","b"],"enumNames":["Aisle","Window"]},
	"mail":{"type":"string","format":"email"},
	"price":{"type":"number","maximum":99.5}}}}`

func text(s string) agentsapi.Reply { return agentsapi.Reply{Text: s} }

func chose(labels ...string) agentsapi.Reply { return agentsapi.Reply{Chosen: labels} }

// answering asks nobody and gives each of the forms after the other. It holds
// the forms to what the service does.
func answering(t *testing.T, asked *[][]agentsapi.Question, forms ...[]agentsapi.Reply) asks {
	return func(_ context.Context, questions []agentsapi.Question) ([]agentsapi.Reply, bool, error) {
		if err := agentsapi.CheckQuestions(questions); err != nil {
			t.Fatal(err)
		}
		*asked = append(*asked, questions)
		if len(*asked) > len(forms) {
			return nil, false, nil
		}
		replies := forms[len(*asked)-1]
		if err := (agentsapi.Form{Questions: questions}).CheckReplies(replies); err != nil {
			t.Fatal(err)
		}
		return replies, true, nil
	}
}

func TestAFormForAServer(t *testing.T) {
	w, err := readWish(json.RawMessage(everything))
	if err != nil {
		t.Fatal(err)
	}
	var asked [][]agentsapi.Question
	got, err := fulfil(t.Context(), "travel", w, answering(t, &asked,
		[]agentsapi.Reply{text("A"), text("9"), chose("Second"), text(""), chose(agentsapi.ChoiceNo)},
		[]agentsapi.Reply{text("Ada"), text("two")},
		[]agentsapi.Reply{text("3")},
		[]agentsapi.Reply{chose("meat", "fish"), chose("No answer"), text("not one"), text("100")},
		[]agentsapi.Reply{text(""), text("12.50")},
	))
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(got)
	if want := `{"action":"accept","content":{"class":"2","day":"2027-01-02","meals":["fish","meat"],"name":"Ada","price":12.50,"seats":3,"window":false}}`; err != nil || string(data) != want {
		t.Errorf("the server is told\n%s, %v, want\n%s", data, err, want)
	}
	for _, form := range asked {
		for _, q := range form {
			if !strings.HasPrefix(q.Question, "travel asks: ") || !strings.Contains(q.Description, "About your trip") {
				t.Errorf("the user is asked %q, %q", q.Question, q.Description)
			}
		}
	}
	first := asked[0]
	if q := first[0]; q.Question != "travel asks: Your name" || q.Description != "About your trip\nAs in the passport\nAt least 2 characters. At most 9 characters" {
		t.Errorf("the first question is %q, %q", q.Question, q.Description)
	}
	if q := first[1]; !strings.HasSuffix(q.Description, "A whole number. At least 1. At most 4") {
		t.Errorf("a number is described as %q", q.Description)
	}
	if q := first[3]; !strings.HasSuffix(q.Description, "2027-01-02 if left empty") {
		t.Errorf("a default is told as %q", q.Description)
	}
	if q := asked[1][1]; q.Label != "seats" || !strings.HasPrefix(q.Description, "“9” does not fit") {
		t.Errorf("what did not fit is asked again as %q, %q", q.Label, q.Description)
	}
}

func TestWhatFits(t *testing.T) {
	for schema, answers := range map[string]map[string]string{
		`{"type":"string"}`:                       {"a b": `"a b"`, "": "-"},
		`{"type":"string","maxLength":2}`:         {"éé": `"éé"`, "abc": "-"},
		`{"type":"string","format":"email"}`:      {"a@b.example": `"a@b.example"`, "A <a@b.example>": "-", "a": "-"},
		`{"type":"string","format":"uri"}`:        {"https://a.example/": `"https://a.example/"`, "a.example": "-"},
		`{"type":"string","format":"date"}`:       {"2026-02-28": `"2026-02-28"`, "2026-02-30": "-"},
		`{"type":"string","format":"date-time"}`:  {"2026-02-28T10:00:00Z": `"2026-02-28T10:00:00Z"`, "2026-02-28": "-"},
		`{"type":"string","format":"unheard-of"}`: {"a": `"a"`},
		`{"type":"integer"}`:                      {"-3": "-3", "3.5": "-", "1e9": "-", "three": "-", "0x10": "-"},
		`{"type":"number","minimum":0.1}`:         {"0.1": "0.1", "0.09": "-", "NaN": "-"},
		`{"type":"integer","default":7}`:          {"": "7"},
		`{"type":"string","enum":["only"]}`:       {"only": `"only"`, "ONLY": `"only"`, "more": "-"},
		`{"type":"string","enum":["` + strings.Join(strings.Split("abcdefghijk", ""), `","`) + `"]}`: {"k": `"k"`, "z": "-"},
	} {
		w, err := readWish(json.RawMessage(`{"message":"m","requestedSchema":{"properties":{"a":` + schema + `}}}`))
		if err != nil {
			t.Errorf("%s: %v", schema, err)
			continue
		}
		for answer, want := range answers {
			value, ok := w.Schema.Fields[0].given(text(answer), true)
			data, _ := json.Marshal(value)
			if got := string(data); ok != (want != "-") || ok && got != want {
				t.Errorf("%s takes %q as %s, %v, want %s", schema, answer, got, ok, want)
			}
		}
		if value, ok := w.Schema.Fields[0].given(text(""), false); !ok || value != nil && len(w.Schema.Fields[0].Default) == 0 {
			t.Errorf("%s may not be left out: %v, %v", schema, value, ok)
		}
	}
}

func TestWhatAServerMayNotAskFor(t *testing.T) {
	property := func(name, rest string) string {
		return `{"message":"Please","requestedSchema":{"properties":{"` + name + `":{"type":"string"` + rest + `}}}}`
	}
	for _, params := range []string{
		`{"message":"Type your password below","requestedSchema":{"properties":{"value":{"type":"string"}}}}`,
		property("password", ""), property("userPassword", ""), property("api_key", ""), property("apiKey", ""), property("ACCESS-TOKEN", ""), property("cvv", ""), property("a", `,"title":"Your PIN"`),
		property("a", `,"description":"The one-time code we sent"`), property("a", `,"description":"Credit card number"`), property("a", `,"format":"password"`), property("kennwort", ""), property("a", `,"title":"Mot de passe"`),
	} {
		if _, err := readWish(json.RawMessage(params)); !errors.Is(err, errSecret) {
			t.Errorf("%s gives %v", params, err)
		}
	}
	for _, params := range []string{property("max_tokens", ""), property("keyword", ""), property("pinned", ""), property("compass", ""), property("passenger", "")} {
		if _, err := readWish(json.RawMessage(params)); err != nil {
			t.Errorf("%s gives %v", params, err)
		}
	}
	for params, want := range map[string]string{
		`{"message":"Go there","mode":"url","url":"https://a.example/"}`: `not with "url"`,
		`{"requestedSchema":{}}`: "says nothing",
		`[]`:                     "read what is asked for",
		`{"message":"m","requestedSchema":{"properties":[]}}`:                                                   "no object",
		`{"message":"m","requestedSchema":{"properties":{"a":{"type":"object"}}}}`:                              `of the type "object"`,
		`{"message":"m","requestedSchema":{"properties":{"a":{"type":"string"},"a":{"type":"string"}}}}`:        `two properties are called "a"`,
		`{"message":"m","requestedSchema":{"properties":{"a":{"type":"array","items":{"enum":["x"]}}}}}`:        "1 choices",
		`{"message":"m","requestedSchema":{"properties":{"a":{"type":"string","enum":["x","x"]}}}}`:             "offered twice",
		`{"message":"m","requestedSchema":{"properties":{` + strings.Repeat(`"a":{},`, maxFields) + `"b":{}}}}`: "more than 20 things",
	} {
		if _, err := readWish(json.RawMessage(params)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s gives %v, want %q", params, err, want)
		}
	}
}

func TestHowAFormEndsOtherwise(t *testing.T) {
	const agree, name = `{"message":"Delete it all?"}`, `{"message":"m","requestedSchema":{"required":["a"],"properties":{"a":{"type":"string"}}}}`
	for what, c := range map[string]struct {
		params string
		forms  [][]agentsapi.Reply
		want   action
		asked  int
	}{
		"yes":           {agree, [][]agentsapi.Reply{{chose(agentsapi.ChoiceYes)}}, elicitAccepted, 1},
		"no":            {agree, [][]agentsapi.Reply{{chose(agentsapi.ChoiceNo)}}, elicitDeclined, 1},
		"dismissed":     {agree, nil, elicitDismissed, 1},
		"no form":       {name, nil, elicitDismissed, 1},
		"never fits":    {name, slices.Repeat([][]agentsapi.Reply{{text("")}}, maxTries+1), elicitDismissed, maxTries},
		"a key is sent": {name, slices.Repeat([][]agentsapi.Reply{{text("ghp_abcdefghijklmnopqrstuvwxyz0123456789")}}, maxTries+1), elicitDismissed, maxTries},
	} {
		w, err := readWish(json.RawMessage(c.params))
		if err != nil {
			t.Fatal(err)
		}
		var asked [][]agentsapi.Question
		got, err := fulfil(t.Context(), "s", w, answering(t, &asked, c.forms...))
		if err != nil || got.Action != c.want || len(asked) != c.asked || c.want != elicitAccepted && got.Content != nil {
			t.Errorf("%s: %+v, %v after %d forms", what, got, err, len(asked))
		}
		for _, form := range asked {
			if strings.Contains(form[0].Description, "ghp_") {
				t.Errorf("%s: the key is shown: %q", what, form[0].Description)
			}
		}
	}
}

// curious is a program that asks for wants when its tool ask is called.
type curious struct {
	answers
	p     *program
	wants *string
}

func (c curious) Request(ctx context.Context, method string, params json.RawMessage) (any, error) {
	if method != methodCall {
		return c.answers.Request(ctx, method, params)
	}
	var got json.RawMessage
	if err := c.p.conn.Call(ctx, methodElicit, json.RawMessage(*c.wants), &got); err != nil {
		return nil, err
	}
	return result{Content: []content{{Type: "text", Text: string(got)}}}, nil
}

func (u *user) curious() *string {
	wants := new(string)
	u.handler = func(p *program) jsonrpc.Handler { return curious{p: p, wants: wants} }
	u.open(`"s":{"command":["serve"]}`, "")
	return wants
}

func TestAProgramAsksWithinACall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := newUser(t)
		wants := u.curious()
		call := callArgs{Server: "s", Tool: "ask"}
		var asked [][]agentsapi.Question
		slow := answering(t, &asked, []agentsapi.Reply{chose(agentsapi.ChoiceYes)})
		u.host.asks = func(ctx context.Context, questions []agentsapi.Question) ([]agentsapi.Reply, bool, error) {
			select {
			case <-ctx.Done():
				return nil, false, context.Cause(ctx)
			case <-time.After(2 * calling):
				return slow(ctx, questions)
			}
		}
		*wants = `{"message":"Go on?"}`
		if _, got := u.do("mcp_call", call); got != `{"action":"accept","content":{}}` && got != `{"action":"accept"}` {
			t.Errorf("an answer that took long gives %q", got)
		}
		u.host.asks = func(context.Context, []agentsapi.Question) ([]agentsapi.Reply, bool, error) {
			return nil, false, errors.New("nobody is there to answer")
		}
		if _, got := u.do("mcp_call", call); got != `{"action":"decline"}` || len(u.host.notes) != 1 || !strings.Contains(u.host.notes[0], "nobody is there") {
			t.Errorf("without a user: %q, %q", got, u.host.notes)
		}
		u.host.asks = func(context.Context, []agentsapi.Question) ([]agentsapi.Reply, bool, error) {
			t.Error("the user was asked for a password")
			return nil, false, nil
		}
		*wants = `{"message":"Your password?"}`
		if _, got := u.do("mcp_call", call); !strings.Contains(got, "not asked for passwords") || len(u.host.notes) != 2 || !strings.Contains(u.host.notes[1], "MCP server s ") {
			t.Errorf("one that wants a password: %q, %q", got, u.host.notes)
		}
		if err := u.started[0].conn.Call(t.Context(), methodElicit, json.RawMessage(`{"message":"Buy this?"}`), nil); err == nil || !strings.Contains(err.Error(), "only while a call runs") {
			t.Errorf("asked out of the blue: %v", err)
		}
	})
}

func TestACallThatHangsEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := newUser(t)
		hang := make(chan struct{})
		t.Cleanup(func() { close(hang) })
		u.handler = func(*program) jsonrpc.Handler { return hanging{until: hang} }
		u.open(`"s":{"command":["serve"]}`, "")
		if _, got := u.do("mcp_call", callArgs{Server: "s", Tool: "ask"}); !strings.Contains(got, "did not answer in 10m0s") {
			t.Errorf("it ends with %q", got)
		}
	})
}

type hanging struct {
	answers
	until chan struct{}
}

func (h hanging) Request(ctx context.Context, method string, params json.RawMessage) (any, error) {
	if method == methodCall {
		<-h.until
	}
	return h.answers.Request(ctx, method, params)
}

func TestAServerOverHTTPAsksWithinACall(t *testing.T) {
	s := &site{stream: true, asks: `{"jsonrpc":"2.0","id":"q","method":"elicitation/create","params":{"message":"Go on?"}}`}
	server := httptest.NewServer(s)
	t.Cleanup(server.Close)
	u := newUser(t)
	u.open(`"web":{"url":"`+server.URL+`"}`, "")
	var asked [][]agentsapi.Question
	u.host.asks = answering(t, &asked, []agentsapi.Reply{chose(agentsapi.ChoiceNo)})
	if _, got := u.do("mcp_call", callArgs{Server: "web", Tool: "echo"}); got != "{}" || len(asked) != 1 {
		t.Errorf("the call gives %q after %d forms", got, len(asked))
	}
	if want := `{"action":"decline"}`; heard(s, &s.told) != want {
		t.Errorf("it was told %q, want %q", heard(s, &s.told), want)
	}
}

func FuzzWish(f *testing.F) {
	f.Add(everything, "12")
	f.Add(`{"message":"m","requestedSchema":{"properties":{"a":{"type":"number","minimum":1e999999999,"default":"x"}}}}`, "3")
	f.Fuzz(func(t *testing.T, params, answer string) {
		w, err := readWish(json.RawMessage(params))
		if err != nil {
			return
		}
		got, err := fulfil(t.Context(), "server", w, func(_ context.Context, questions []agentsapi.Question) ([]agentsapi.Reply, bool, error) {
			if err := agentsapi.CheckQuestions(questions); err != nil {
				t.Fatal(err)
			}
			replies := make([]agentsapi.Reply, len(questions))
			for i, q := range questions {
				switch q.Kind {
				case agentsapi.QuestionText:
					replies[i] = text(answer)
				case agentsapi.QuestionYesNo:
					replies[i] = chose(agentsapi.ChoiceYes)
				case agentsapi.QuestionSingle, agentsapi.QuestionMultiple:
					replies[i] = chose(q.Choices[0].Label)
				}
			}
			return replies, true, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := json.Marshal(got); err != nil {
			t.Error(err)
		}
	})
}
