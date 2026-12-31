package lsp

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/desktop/config/configtest"
)

func (p *project) stands(name string) agentsapi.LanguageServer {
	p.Helper()
	all, err := p.set.LanguageServers(p.Context())
	if err != nil {
		p.Fatal(err)
	}
	for _, one := range all {
		if one.Name == name {
			return one
		}
	}
	return agentsapi.LanguageServer{}
}

func (p *project) restart(name string, rules error) error {
	return p.set.RestartLanguageServer(p.Context(), name, func(_ context.Context, plan tool.Plan) error {
		if len(plan.Claims) != 1 || plan.Claims[0].Rule != "lsp_"+name || plan.Claims[0].EachTime {
			p.Errorf("it claims %+v", plan.Claims)
		}
		return rules
	})
}

func (p *project) switches(name string, off bool) {
	p.off[name] = off
	for _, servers := range p.set.Servers() {
		servers.Switched(name)
	}
	synctest.Wait()
}

func TestHowTheLanguageServersStand(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProject(t, map[string]string{"go.mod": "module a\n", "a.go": "wrong\nwrong\n", "b.go": "wrong", "c.go": ""})
		p.settings = configtest.Main(t, `agents: {language-servers: {mine: {command: [mine-ls], languages: {".mine": mine}}}}`)
		defer p.close()
		p.trusted = false
		if s := p.stands("gopls"); s.State != agentsapi.ServerIdle || !strings.Contains(s.Problem, "not trusted") || !s.Since.IsZero() {
			t.Errorf("in a project that is not trusted it stands as %+v", s)
		}
		p.trusted = true
		if s := p.stands("mine"); s.State != agentsapi.ServerIdle || s.Problem != "mine is not installed" {
			t.Errorf("one of the user that is not installed stands as %+v", s)
		}
		if s := p.stands("zls"); s.Name != "" {
			t.Errorf("one that nobody wants is listed as %+v", s)
		}
		if found := p.set.FileDiagnostics(); len(found) > 0 || len(p.started) > 0 {
			t.Errorf("before one runs there is %+v", found)
		}
		for _, name := range []string{"a.go", "b.go", "c.go"} {
			p.ask(args{Action: actionProblems, Path: name})
		}
		now := p.stands("gopls")
		if want := (agentsapi.LanguageServer{Name: "gopls", State: agentsapi.ServerReady, Errors: 3, Since: now.Since}); now != want || now.Since.IsZero() {
			t.Errorf("one that runs stands as %+v", now)
		}
		if got, want := p.set.FileDiagnostics(), []agentsapi.FileDiagnostics{{Path: p.path("a.go"), Errors: 2}, {Path: p.path("b.go"), Errors: 1}}; !reflect.DeepEqual(got, want) {
			t.Errorf("in the files it finds %+v, want %+v", got, want)
		}
		if p.host.changes.Load() == 0 {
			t.Error("nobody was told")
		}
		time.Sleep(time.Minute)
		if err := p.started[0].Close(); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if s := p.stands("gopls"); s.State != agentsapi.ServerFailed || !strings.Contains(s.Problem, "it was a fake") || s.Errors != 0 || !s.Since.After(now.Since) {
			t.Errorf("one that ended by itself stands as %+v", s)
		}
		p.refuses = errors.New("no such program")
		p.ask(args{Action: actionProblems, Path: "a.go"})
		if s := p.stands("gopls"); s.State != agentsapi.ServerFailed || s.Problem != "no such program" {
			t.Errorf("one that does not start stands as %+v", s)
		}
	})
}

func TestEverySeverityIsCounted(t *testing.T) {
	got := counted("/a", []diagnostic{{Severity: 1}, {Severity: 2}, {Severity: 2}, {Severity: 3}, {Severity: 4}})
	if want := (agentsapi.FileDiagnostics{Path: "/a", Errors: 1, Warnings: 2, Infos: 1, Hints: 1}); got != want {
		t.Errorf("there are %+v", got)
	}
}

func TestALanguageServerIsRestartedByTheUser(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProject(t, goProject)
		defer p.close()
		look := args{Action: actionProblems, Path: "a.go"}
		if err := p.restart("none", nil); !errors.Is(err, agentsapi.ErrNotFound) {
			t.Errorf("one there is not gives %v", err)
		}
		if err := p.restart("gopls", nil); !errors.Is(err, agentsapi.ErrInvalid) || len(p.started) > 0 {
			t.Errorf("one that never ran gives %v", err)
		}
		p.ask(look)
		denied := errors.New("denied")
		if err := p.restart("gopls", denied); !errors.Is(err, denied) || len(p.started) != 1 {
			t.Errorf("one that the rules deny gives %v", err)
		}
		if err := p.restart("gopls", nil); err != nil || len(p.started) != 2 || p.stands("gopls").State != agentsapi.ServerReady {
			t.Errorf("one that ran gives %v, %d started", err, len(p.started))
		}
		clear(p.consents)
		if err := p.restart("gopls", nil); err != nil || len(p.started) != 3 || len(p.consents) > 0 {
			t.Errorf("one that was let run once gives %v, and leaves %v", err, p.consents)
		}
		p.trusted = false
		if err := p.restart("gopls", nil); !errors.Is(err, agentsapi.ErrInvalid) || len(p.started) != 3 {
			t.Errorf("in a project that is not trusted any more it gives %v", err)
		}
		p.trusted = true
		p.write("go.mod", "module b\n")
		if err := p.restart("gopls", nil); !errors.Is(err, agentsapi.ErrInvalid) || len(p.started) != 3 {
			t.Errorf("one that something else steers now gives %v", err)
		}
	})
}

func TestALanguageServerIsSwitchedOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProject(t, map[string]string{"go.mod": "module a\n", "a.go": "wrong"})
		defer p.close()
		look := args{Action: actionProblems, Path: "a.go"}
		p.ask(look)
		p.switches("clangd", true)
		if s := p.stands("gopls"); s.State != agentsapi.ServerReady {
			t.Errorf("with another off it stands as %+v", s)
		}
		p.switches("gopls", true)
		if s := p.stands("gopls"); s.State != agentsapi.ServerOff || s.Errors != 0 || len(p.set.FileDiagnostics()) > 0 {
			t.Errorf("off it stands as %+v", s)
		}
		<-p.started[0].conn.Done()
		if got := p.ask(look); !strings.Contains(got, "switched gopls off") || len(p.started) != 1 {
			t.Errorf("off it answers %q", got)
		}
		if err := p.restart("gopls", nil); !errors.Is(err, agentsapi.ErrInvalid) {
			t.Errorf("off it is restarted: %v", err)
		}
		p.switches("gopls", false)
		if s := p.stands("gopls"); s.State != agentsapi.ServerIdle {
			t.Errorf("on again it stands as %+v", s)
		}
		if got := p.ask(look); !strings.Contains(got, "a.go:1:1: error") {
			t.Errorf("on again it answers %q", got)
		}
	})
}
