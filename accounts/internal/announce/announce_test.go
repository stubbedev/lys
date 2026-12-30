package announce

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

type user struct {
	asked  desktopnotify.Question
	answer desktopnotify.Answer
	err    error
}

func (u *user) AskWhile(_ context.Context, q desktopnotify.Question) (desktopnotify.Answer, error) {
	u.asked = q
	return u.answer, u.err
}

func TestTheButtonLeadsToWhereTheAccountSignsIn(t *testing.T) {
	const page = "https://accounts.example/sign-in"
	pressed := desktopnotify.Answer{Pressed: true, Key: press, Token: "token"}
	broken := errors.New("broken")
	for name, c := range map[string]struct {
		provider string
		user     user
		begin    error
		want     []string
		err      error
	}{
		"a browser":           {provider: "google", user: user{answer: pressed}, want: []string{"token", page}},
		"a password":          {user: user{answer: pressed}, want: []string{"token", settingspage.Program, "--setting", settingspage.AccountsPath}},
		"closed":              {provider: "google"},
		"no notifications":    {user: user{err: broken}, err: broken},
		"no sign-in to begin": {provider: "google", user: user{answer: pressed}, begin: broken, err: broken},
	} {
		var opened []string
		err := Announcer{
			Table: provider.Known, Ask: &c.user,
			Begin: func(_ context.Context, id accountsapi.ID) (string, error) {
				if id != "work" {
					t.Errorf("%s: a sign-in of %s", name, id)
				}
				return page, c.begin
			},
			Open: func(uri, token string) error { opened = []string{token, uri}; return nil },
			Run:  func(argv []string, token string) error { opened = append([]string{token}, argv...); return nil },
		}.SignInEnded(t.Context(), accountsapi.Account{ID: "work", Name: "My Work", Provider: c.provider})
		if !errors.Is(err, c.err) || !slices.Equal(opened, c.want) {
			t.Errorf("%s: opened %q, %v, want %q, %v", name, opened, err, c.want, c.err)
		}
		if !strings.Contains(c.user.asked.Summary, "My Work") || strings.Contains(c.user.asked.Body, "Google") != (c.provider == "google") {
			t.Errorf("%s: asked %+v", name, c.user.asked)
		}
		if c.user.asked.AppName != "Accounts" || c.user.asked.DesktopEntry != settingspage.AppID {
			t.Errorf("%s: it is from %q, %q", name, c.user.asked.AppName, c.user.asked.DesktopEntry)
		}
	}
}
