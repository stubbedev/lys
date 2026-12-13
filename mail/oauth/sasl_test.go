package oauth_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/emersion/go-sasl"

	"github.com/stubbedev/lys/mail/oauth"
)

func TestTheSASLInitialResponsesAreTheMechanismsOwn(t *testing.T) {
	for _, c := range []struct {
		mech oauth.Mechanism
		user string
		want string
	}{
		{oauth.XOAuth2, "ada@gmail.example", "user=ada@gmail.example\x01auth=Bearer tok\x01\x01"},
		{oauth.OAuthBearer, "a=b,c@example", "n,a=a=3Db=2Cc@example,\x01auth=Bearer tok\x01\x01"},
	} {
		sc, err := oauth.NewSASLClient(c.mech, c.user, "tok")
		if err != nil {
			t.Fatal(err)
		}
		mech, ir, err := sc.Start()
		if err != nil || mech != string(c.mech) || string(ir) != c.want {
			t.Errorf("%s: %s %q %v, want %q", c.mech, mech, ir, err, c.want)
		}
		if _, err := sc.Next([]byte("{}")); err != nil {
			t.Errorf("%s: the first challenge, the server's refusal, went unanswered: %v", c.mech, err)
		}
		if _, err := sc.Next(nil); !errors.Is(err, sasl.ErrUnexpectedServerChallenge) {
			t.Errorf("%s: a second challenge: %v", c.mech, err)
		}
	}
	if _, err := oauth.NewSASLClient(oauth.XOAuth2, "ada", "to\x01ken"); err == nil {
		t.Error("a token with a separator was sent")
	}
	if _, err := oauth.NewSASLClient(oauth.Mechanism("PLAIN"), "ada", "tok"); err == nil {
		t.Error("an unknown mechanism made a client")
	}
}

type fakeTokens struct {
	access, refreshed string
	refreshErr        error
	refreshes         int
}

func (t *fakeTokens) Access(context.Context) (string, error) { return t.access, nil }

func (t *fakeTokens) Refresh(context.Context) (string, error) {
	t.refreshes++
	return t.refreshed, t.refreshErr
}

var errRefused = errors.New("refused")

type server struct {
	valid string
	tried []string
	other error
}

func (s *server) authenticate(sc sasl.Client) error {
	_, ir, err := sc.Start()
	if err != nil {
		return err
	}
	s.tried = append(s.tried, string(ir))
	if s.other != nil {
		return s.other
	}
	if string(ir) != "user=ada\x01auth=Bearer "+s.valid+"\x01\x01" {
		return errRefused
	}
	return nil
}

func refused(err error) bool { return errors.Is(err, errRefused) }

func TestAuthenticatingRefreshesARefusedTokenOnceAndNothingElse(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name      string
		toks      fakeTokens
		srv       server
		wantErr   error
		tries     int
		refreshes int
	}{
		{"valid", fakeTokens{access: "a", refreshed: "b"}, server{valid: "a"}, nil, 1, 0},
		{"refreshed", fakeTokens{access: "a", refreshed: "b"}, server{valid: "b"}, nil, 2, 1},
		{"refused twice", fakeTokens{access: "a", refreshed: "b"}, server{valid: "c"}, errRefused, 2, 1},
		{"refresh fails", fakeTokens{access: "a", refreshErr: oauth.ErrSignIn}, server{valid: "b"}, oauth.ErrSignIn, 1, 1},
		{"other failure", fakeTokens{access: "a", refreshed: "b"}, server{other: context.DeadlineExceeded}, context.DeadlineExceeded, 1, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := oauth.SASL{Mechanism: oauth.XOAuth2, Tokens: &c.toks}
			err := s.Authenticate(ctx, "ada", c.srv.authenticate, refused)
			if !errors.Is(err, c.wantErr) || (c.wantErr == nil) != (err == nil) {
				t.Fatalf("authenticate: %v, want %v", err, c.wantErr)
			}
			if len(c.srv.tried) != c.tries || c.toks.refreshes != c.refreshes {
				t.Fatalf("%d tries %q and %d refreshes, want %d and %d", len(c.srv.tried), c.srv.tried, c.toks.refreshes, c.tries, c.refreshes)
			}
			if c.tries == 2 && !slices.Contains(c.srv.tried, "user=ada\x01auth=Bearer b\x01\x01") {
				t.Fatalf("the retry did not carry the refreshed token: %q", c.srv.tried)
			}
		})
	}
}
