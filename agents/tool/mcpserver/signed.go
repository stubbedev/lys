package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/internal/signin"
	"github.com/stubbedev/lys/desktop/i18n"
)

// maxSignIns is how often the user is asked to sign in for one call: once
// because they have not, and once more because the call needs more than that
// allows.
const maxSignIns = 2

// signed is the sign-in of the user with one server.
type signed struct {
	signer *signin.Signer
	server signin.Server

	mu    sync.Mutex
	token string
}

func (s *signed) held() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.token
}

func (s *signed) set(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token = token
}

// renew is a token in place of refused, "" when the user has to sign in.
func (s *signed) renew(ctx context.Context, refused string) (string, error) {
	token, err := s.signer.Token(ctx, s.server, refused)
	s.set(token)
	return token, err
}

// unsigned is a request that the server does not take until the user signs in.
type unsigned struct {
	with *signed
	said signin.Challenge
}

func (u *unsigned) Error() string {
	if u.said.More {
		return "the server wants the user to allow it more"
	}
	return "the server wants the user to sign in"
}

// use does do with the server w. When the server wants a sign-in, the user is
// asked for it and do is done again.
func (s *servers) use(ctx context.Context, w wanted, do func(ctx context.Context, c *client) error) error {
	for asked := 0; ; asked++ {
		c, err := s.client(ctx, w)
		if err == nil {
			err = do(ctx, c)
		}
		no, ok := errors.AsType[*unsigned](err)
		if !ok || asked == maxSignIns {
			return err
		}
		s.stands(w.name, c, agentsapi.ServerSignsIn, err.Error())
		token, err := no.with.signer.SignIn(ctx, no.with.server, no.said, s.show(w.name))
		if err != nil {
			err = fmt.Errorf("sign in with the MCP server %s: %w", w.name, err)
			s.stands(w.name, c, afterSignIn(c), err.Error())
			return err
		}
		no.with.set(token)
		s.stands(w.name, c, afterSignIn(c), "")
	}
}

// afterSignIn is how a server stands that the user was asked to sign in with:
// c, which runs, or none, as the server did not let it.
func afterSignIn(c *client) agentsapi.ServerState {
	if c == nil {
		return agentsapi.ServerSignsIn
	}
	return agentsapi.ServerReady
}

// show asks the user to sign in with server on a page.
func (s *servers) show(server string) signin.Show {
	return func(ctx context.Context, p signin.Page) error {
		replies, answered, err := s.place.Host.Ask(ctx, []agentsapi.Question{{
			Label: plainly(server, maxTitle), Kind: agentsapi.QuestionYesNo, Link: p.Address,
			Question:    plainly(locale.Text("agents-mcp-sign-in", i18n.Str("server", server), i18n.Str("host", p.Host)), agentsapi.LongestQuestion),
			Description: locale.Text("agents-mcp-sign-in-how"),
		}})
		if err != nil {
			return err
		}
		if !answered || !slices.Contains(replies[0].Chosen, agentsapi.ChoiceYes) {
			return errors.New("the user does not want to")
		}
		return nil
	}
}
