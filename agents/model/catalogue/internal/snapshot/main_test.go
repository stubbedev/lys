package main

import (
	"strings"
	"testing"
)

// nobody is every provider that has an address of its own, with no models.
var nobody = func() string {
	var out []string
	for name := range addresses {
		out = append(out, `"`+name+`":{"models":{}}`)
	}
	return strings.Join(out, ",")
}()

const text = `"modalities":{"input":["text","image"],"output":["text"]},"limit":{"context":1000,"output":100}`

func TestTheSnapshotHoldsWhatTheAgentsUse(t *testing.T) {
	for name, tc := range map[string]struct{ provider, want string }{
		"a price": {
			`{"api":"https://One.example/v1/","models":{"b":{` + text + `,"tool_call":true,"reasoning":true,"reasoning_options":[{"type":"effort","values":["low","odd",null,"high"]}],"cost":{"input":0.1,"output":2,"cache_read":0.01}}}}`,
			">https://one.example\nb\t1000\t100\tvtr\tlow,high\t0.1/2/0.01/0.1\t\n",
		},
		"long requests": {
			`{"api":"https://one.example","models":{"b":{` + text + `,"cost":{"input":1,"output":2,"tiers":[{"input":5,"output":6,"tier":{"type":"context","size":900}},{"input":3,"output":4,"tier":{"type":"context","size":500}}]}}}}`,
			">https://one.example\nb\t1000\t100\tv\t\t1/2/1/1;500:3/4/3/3;900:5/6/5/5\t\n",
		},
		"thoughts at a price of their own": {
			`{"api":"https://one.example","models":{"b":{` + text + `,"cost":{"input":1,"output":2,"reasoning":3}}}}`,
			">https://one.example\nb\t1000\t100\tv\t\t\t\n",
		},
		"an address of one model": {
			`{"api":"https://one.example","models":{"a":{` + text + `},"b":{` + text + `,"provider":{"api":"https://two.example/v1"}}}}`,
			">https://one.example https://two.example\na\t1000\t100\tv\t\t\t\nb\t1000\t100\tv\t\t\t\n",
		},
		"pictures": {`{"api":"https://one.example","models":{"a":{"modalities":{"output":["image"]}}}}`, ""},
		"a model at an address to be filled in": {
			`{"api":"https://one.example","models":{"a":{` + text + `},"b":{` + text + `,"provider":{"api":"https://two.${REGION}.example/v1"}}}}`,
			">https://one.example\na\t1000\t100\tv\t\t\t\n",
		},
		"an address to be filled in": {`{"api":"https://${ACCOUNT}.example","models":{"a":{` + text + `}}}`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			var out strings.Builder
			if err := run(strings.NewReader(`{`+nobody+`,"one":`+tc.provider+`}`), &out); err != nil || out.String() != tc.want {
				t.Errorf("it is %q, %v", out.String(), err)
			}
		})
	}
}

func TestAProviderIsOfferedAsItIsSetUp(t *testing.T) {
	line := func(id, route string) string { return id + "\t1000\t100\tv\t\t\t" + route + "\n" }
	for name, tc := range map[string]struct{ provider, want string }{
		"a server as OpenAI's": {
			`{"name":"One","npm":"@ai-sdk/openai-compatible","api":"https://one.example/v1/","models":{"a":{` + text + `}}}`,
			">https://one.example\tone\tOne\topenai-compat\thttps://one.example/v1\n" + line("a", ""),
		},
		"a server as Anthropic's": {
			`{"name":"One","npm":"@ai-sdk/anthropic","api":"https://one.example/anthropic/v1","models":{"a":{` + text + `}}}`,
			">https://one.example/anthropic\tone\tOne\tanthropic\thttps://one.example/anthropic\n" + line("a", ""),
		},
		"models in formats of their own": {
			`{"name":"One","npm":"@ai-sdk/openai-compatible","api":"https://one.example/v1","models":{` +
				`"a":{` + text + `,"provider":{"npm":"@ai-sdk/openai"}},` +
				`"b":{` + text + `,"provider":{"npm":"@ai-sdk/anthropic"}},` +
				`"c":{` + text + `,"provider":{"npm":"@ai-sdk/google","api":"https://one.example/v1beta"}},` +
				`"d":{` + text + `,"provider":{"npm":"@ai-sdk/openai","shape":"completions"}},` +
				`"e":{` + text + `,"provider":{"npm":"@ai-sdk/unheard-of"},"status":"deprecated"}}}`,
			">https://one.example https://one.example/v1beta\tone\tOne\topenai-compat\thttps://one.example/v1\n" +
				line("a", "responses") + line("b", "messages https://one.example") + line("c", "generate https://one.example/v1beta") + line("d", "") +
				"e\t1000\t100\tvx\t\t\t\n",
		},
		"a model at another host": {
			`{"name":"One","npm":"@ai-sdk/openai-compatible","api":"https://one.example/v1","models":{"a":{` + text + `,"provider":{"npm":"@ai-sdk/openai","api":"https://two.example/v1"}}}}`,
			">https://one.example https://two.example\tone\tOne\topenai-compat\thttps://one.example/v1\n" + line("a", ""),
		},
		"an address to be filled in": {
			`{"name":"One","npm":"@ai-sdk/openai-compatible","api":"https://${ACCOUNT}.example/v1","models":{"a":{` + text + `}}}`,
			">\tone\tOne\topenai-compat\thttps://${ACCOUNT}.example/v1\n" + line("a", ""),
		},
		"a package nobody knows": {
			`{"name":"One","npm":"one-sdk","api":"https://one.example/v1","models":{"a":{` + text + `}}}`,
			">https://one.example\n" + line("a", ""),
		},
	} {
		t.Run(name, func(t *testing.T) {
			var out strings.Builder
			if err := run(strings.NewReader(`{`+nobody+`,"one":`+tc.provider+`}`), &out); err != nil || out.String() != tc.want {
				t.Errorf("it is %q, %v, want %q", out.String(), err, tc.want)
			}
		})
	}
}

func TestACatalogueThatChangedItsShapeIsRefused(t *testing.T) {
	for name, in := range map[string]string{
		"no JSON":         `<html>`,
		"a provider gone": `{"anthropic":{"models":{}}}`,
		"another tier":    `{` + nobody + `,"one":{"api":"https://one.example","models":{"b":{` + text + `,"cost":{"input":1,"output":2,"tiers":[{"tier":{"type":"hour"}}]}}}}}`,
		"an odd name":     `{` + nobody + `,"one":{"name":"a\tb","npm":"@ai-sdk/openai-compatible","api":"https://one.example","models":{"b":{` + text + `}}}}`,
		"an odd id":       `{` + nobody + `,"one":{"api":"https://one.example","models":{">b":{` + text + `}}}}`,
	} {
		if err := run(strings.NewReader(in), &strings.Builder{}); err == nil {
			t.Errorf("%s is taken", name)
		}
	}
}
