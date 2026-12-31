package lsp

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/programs"
	"github.com/stubbedev/lys/agents/tool"
)

var _ tool.LanguageServers = (*servers)(nil)

var errUntrusted = errors.New("a language server may run code of the project, and the user has not trusted this one")

// tells is how much a state tells of a server that works in several places:
// the one that tells the most is that of all.
var tells = []agentsapi.ServerState{agentsapi.ServerIdle, agentsapi.ServerReady, agentsapi.ServerStarting, agentsapi.ServerFailed}

// States implements tool.LanguageServers. One that lys knows and that is not
// installed is left out until it was wanted.
func (s *servers) States(context.Context) ([]agentsapi.LanguageServer, error) {
	known, err := load(s.own)
	if err != nil {
		return nil, err
	}
	stood, runs := s.board.All(), s.runs()
	out := make([]agentsapi.LanguageServer, 0, len(known))
	for _, k := range known {
		one := agentsapi.LanguageServer{Name: k.Name, State: agentsapi.ServerIdle}
		wanted := false
		for at, stands := range stood {
			if at.name != k.Name {
				continue
			}
			if !wanted || slices.Index(tells, stands.State) > slices.Index(tells, one.State) {
				one.State, one.Problem, one.Since = stands.State, stands.Problem, stands.Since
			}
			wanted = true
		}
		_, missing := kind{k}.program(s.place.Root, s.place.Environ)
		off := s.place.Off(k.Name)
		switch {
		case off:
			one.State, one.Problem = agentsapi.ServerOff, ""
		case !wanted && !k.Own && missing != nil:
			continue
		case one.State != agentsapi.ServerIdle:
		case missing != nil:
			one.Problem = missing.Error()
		case !s.place.Trusted():
			one.Problem = errUntrusted.Error()
		}
		for at, c := range runs {
			if at.name != k.Name || off {
				continue
			}
			for _, f := range c.diagnostics() {
				one.Errors += f.Errors
				one.Warnings += f.Warnings
				one.Infos += f.Infos
				one.Hints += f.Hints
			}
		}
		out = append(out, one)
	}
	return out, nil
}

// Diagnostics implements tool.LanguageServers.
func (s *servers) Diagnostics() []agentsapi.FileDiagnostics {
	var out []agentsapi.FileDiagnostics
	for at, c := range s.runs() {
		if !s.place.Off(at.name) {
			out = append(out, c.diagnostics()...)
		}
	}
	return out
}

// Restart implements tool.Servers, for each place where the server ran.
func (s *servers) Restart(ctx context.Context, name string, allows tool.Allows) error {
	known, err := load(s.own)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(known, func(k programs.LanguageServer) bool { return k.Name == name })
	if i < 0 {
		return tool.NoServer(name)
	}
	if !s.place.Trusted() {
		return agentsapi.Errorf(agentsapi.CodeInvalid, "%v", errUntrusted)
	}
	var again []wanted
	for at, stands := range s.board.All() {
		if at.name != name || stands.State == agentsapi.ServerIdle {
			continue
		}
		w, err := s.again(ctx, kind{known[i]}, at.root)
		if err != nil {
			return err
		}
		if err := allows(ctx, tool.Plan{Action: fmt.Sprintf("Restart %s in %s", name, at.root), Claims: []tool.Claim{w.claim()}}); err != nil {
			return err
		}
		again = append(again, w)
	}
	if len(again) == 0 {
		return agentsapi.Errorf(agentsapi.CodeInvalid, "%s has not run yet; it starts when the agent needs it", name)
	}
	errs := make([]error, len(again))
	for i, w := range again {
		_, errs[i] = s.server(ctx, w, true)
	}
	return errors.Join(errs...)
}

// again is the server k for the project at root, which the user let start or
// that runs as it would be started.
func (s *servers) again(ctx context.Context, k kind, root string) (wanted, error) {
	w, err := s.wantIn(ctx, k, root)
	if err != nil {
		return w, err
	}
	if c, _, _ := s.look(w.key); c != nil && c.steered == w.start.Digest {
		w.start.Known = true
	}
	if !w.start.Known {
		return w, agentsapi.Errorf(agentsapi.CodeInvalid, "you have not let %s start as it is now; ask the agent to use it", k.Name)
	}
	return w, nil
}

// Switched implements tool.Servers.
func (s *servers) Switched(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.beside.Go(func() {
		s.changing.Lock()
		defer s.changing.Unlock()
		if !s.place.Off(name) {
			return
		}
		for at, c := range s.runs() {
			if at.name == name {
				s.drop(at, c, agentsapi.ServerIdle, "")
			}
		}
	})
}
