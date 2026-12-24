package main

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/posixlocale"
	"github.com/stubbedev/lys/login/internal/sessions"
)

var offered = []sessions.Session{
	{ID: "niri", Name: "Niri", Exec: []string{"niri-session"}},
	{ID: "plasma-x11", Kind: sessions.X11, Name: "Plasma (X11)", Exec: []string{"startx", "startplasma-x11"}},
}

func TestAutologinPicksTheNamedTheLastOrTheFirstSession(t *testing.T) {
	for _, tc := range []struct {
		session, last string
		want          []string
	}{
		{"plasma-x11", "niri", []string{"startx", "startplasma-x11"}},
		{"", "plasma-x11", []string{"startx", "startplasma-x11"}},
		{"", "", []string{"niri-session"}},
		{"", "gone", []string{"niri-session"}},
	} {
		a, err := autologinFlags{user: "alice", session: tc.session}.target(offered, tc.last, []string{posixlocale.LangEnv + "=C"})
		if err != nil {
			t.Fatalf("%+v: %v", tc, err)
		}
		if a.User != "alice" || !slices.Equal(a.Session.Cmd, tc.want) || !slices.Contains(a.Session.Env, posixlocale.LangEnv+"=C") {
			t.Errorf("%+v: %+v", tc, a)
		}
	}
	if a, _ := (autologinFlags{user: "alice", session: "plasma-x11"}).target(offered, "", nil); !slices.Contains(a.Session.Env, logind.SessionTypeEnv+"=x11") {
		t.Errorf("an X11 session starts as %v", a.Session.Env)
	}
}

func TestAutologinRefusesWhatItCannotStart(t *testing.T) {
	if _, err := (autologinFlags{user: "alice", session: "sway"}).target(offered, "", nil); err == nil {
		t.Error("a session nobody offers was accepted")
	}
	if _, err := (autologinFlags{session: "niri"}).target(offered, "", nil); err == nil {
		t.Error("a session without a user was accepted")
	}
	if a, err := (autologinFlags{}).target(offered, "", nil); a != nil || err != nil {
		t.Errorf("no autologin: %+v, %v", a, err)
	}
}
