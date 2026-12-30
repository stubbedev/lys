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
			">https://one.example\nb\t1000\t100\tvtr\tlow,high\t0.1/2/0.01/0.1\n",
		},
		"long requests": {
			`{"api":"https://one.example","models":{"b":{` + text + `,"cost":{"input":1,"output":2,"tiers":[{"input":5,"output":6,"tier":{"type":"context","size":900}},{"input":3,"output":4,"tier":{"type":"context","size":500}}]}}}}`,
			">https://one.example\nb\t1000\t100\tv\t\t1/2/1/1;500:3/4/3/3;900:5/6/5/5\n",
		},
		"thoughts at a price of their own": {
			`{"api":"https://one.example","models":{"b":{` + text + `,"cost":{"input":1,"output":2,"reasoning":3}}}}`,
			">https://one.example\nb\t1000\t100\tv\t\t\n",
		},
		"an address of one model": {
			`{"api":"https://one.example","models":{"a":{` + text + `},"b":{` + text + `,"provider":{"api":"https://two.example/v1"}}}}`,
			">https://one.example https://two.example\na\t1000\t100\tv\t\t\nb\t1000\t100\tv\t\t\n",
		},
		"pictures": {`{"api":"https://one.example","models":{"a":{"modalities":{"output":["image"]}}}}`, ""},
		"a model at an address to be filled in": {
			`{"api":"https://one.example","models":{"a":{` + text + `},"b":{` + text + `,"provider":{"api":"https://two.${REGION}.example/v1"}}}}`,
			">https://one.example\na\t1000\t100\tv\t\t\n",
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

func TestACatalogueThatChangedItsShapeIsRefused(t *testing.T) {
	for name, in := range map[string]string{
		"no JSON":         `<html>`,
		"a provider gone": `{"anthropic":{"models":{}}}`,
		"another tier":    `{` + nobody + `,"one":{"api":"https://one.example","models":{"b":{` + text + `,"cost":{"input":1,"output":2,"tiers":[{"tier":{"type":"hour"}}]}}}}}`,
		"an odd id":       `{` + nobody + `,"one":{"api":"https://one.example","models":{">b":{` + text + `}}}}`,
	} {
		if err := run(strings.NewReader(in), &strings.Builder{}); err == nil {
			t.Errorf("%s is taken", name)
		}
	}
}
