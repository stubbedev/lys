package app

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestAnAppPastTheLimitsIsNotThere(t *testing.T) {
	const (
		browserJSON = `{"id":"browser","name":"Browser","comment":"Browse the web","icon":"web","actions":[{"id":"private","name":"New Private Window"}],"hidden":false}`
		unknown     = "the fake service: unknown app: org.example.Viewer"
	)
	denied := opstest.Denied{op.App: {viewer.ID}, op.Path: {"/home/ann/.ssh"}}
	for _, tc := range []struct {
		opstest.Case
		did []string
	}{
		{Verb: "list", Want: "[" + browserJSON + "]"},
		{Verb: "show", Args: `{"app":"org.example.Viewer"}`, Fails: unknown},
		{Verb: "openers", Args: `{"type":".png"}`, Want: "[" + browserJSON + "]"},
		{Verb: "default", Args: `{"type":".png"}`, Want: `{"type":"image/png","app":null}`},
		{Verb: "default", Args: `{"type":".png","app":"org.example.Viewer"}`, Fails: unknown},
		{Verb: "reset-default", Args: `{"type":".png"}`, Want: `{"type":"image/png","app":null}`},
		{Verb: "start", Args: `{"app":"org.example.Viewer"}`, Fails: unknown},
		{Verb: "start", Args: `{"app":"org.example.Viewer","action":"private"}`, Fails: unknown},
		{Verb: "start", Args: `{"app":"browser","target":["/home/ann/.ssh/id"]}`, Fails: "the fake service: unknown path: /home/ann/.ssh/id"},
		{Verb: "start", Args: `{"app":"browser","target":["file://localhost/home/ann/%2essh/id"]}`, Fails: "the fake service: unknown path: /home/ann/.ssh/id"},
		{Verb: "start", Args: `{"app":"browser","target":["https://example.org"]}`, Want: browserJSON, did: []string{`start browser ["https://example.org"]`}},
		{Verb: "start", Args: `{"app":"browser","action":"private"}`, Want: browserJSON, did: []string{"start browser to private"}},
	} {
		fake := &fakeApps{usual: viewer.ID}
		tc.Denied = denied
		tc.Run(t, noun(clitest.Service[apps](fake)))
		if !slices.Equal(fake.did, tc.did) {
			t.Errorf("%s %s did %q, want %q", tc.Verb, tc.Args, fake.did, tc.did)
		}
	}
}
