package announce

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/pango"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

const (
	home  = "/home/user"
	one   = agentsapi.SessionID("one")
	other = agentsapi.SessionID("other")
)

type sessions struct {
	*servicetest.Service
	alone bool
}

func (s sessions) Unattended(context.Context, agentsapi.SessionID) (bool, error) {
	return s.alone, nil
}

// user has the notifications before them, and presses their buttons.
type user struct {
	mu    sync.Mutex
	up    []desktopnotify.Question
	press chan string
	posts int
	did   []string
}

func (u *user) AskWhile(ctx context.Context, q desktopnotify.Question) (desktopnotify.Answer, error) {
	u.mu.Lock()
	u.up = append(u.up, q)
	u.posts++
	u.mu.Unlock()
	defer func() {
		u.mu.Lock()
		defer u.mu.Unlock()
		u.up = slices.DeleteFunc(u.up, func(x desktopnotify.Question) bool { return x.Summary == q.Summary && x.Body == q.Body })
	}()
	select {
	case <-ctx.Done():
		return desktopnotify.Answer{}, nil
	case key := <-u.press:
		return desktopnotify.Answer{Pressed: key != "", Key: key, Token: "token"}, nil
	}
}

func (u *user) open(_ context.Context, id agentsapi.SessionID, token string) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.did = append(u.did, fmt.Sprintf("open %s with %s", id, token))
	return nil
}

// stage is the announcer over a service with two sessions.
type stage struct {
	t       *testing.T
	service *servicetest.Service
	user    *user
	failed  []error
}

func on(t *testing.T, tells config.AgentNotifications, alone bool, test func(s *stage)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		s := &stage{t: t, service: servicetest.New(), user: &user{press: make(chan string)}}
		s.service.Has(home+"/lys", one, "Mend the tests", time.Hour)
		s.service.Has(home+"/lys", other, "Write docs", time.Hour)
		ctx, stop := context.WithCancel(t.Context())
		ended := make(chan error)
		go func() {
			ended <- Run(ctx, Config{
				Sessions: sessions{s.service, alone}, Ask: s.user, Open: s.user.open, Home: home, Now: time.Now,
				Tells: func() config.AgentNotifications { return tells }, Failed: func(err error) { s.failed = append(s.failed, err) },
			})
		}()
		synctest.Wait()
		test(s)
		stop()
		if err := <-ended; !errors.Is(err, context.Canceled) {
			t.Errorf("it ended with %v", err)
		}
		if len(s.user.up) > 0 {
			t.Errorf("%d notifications outlive it", len(s.user.up))
		}
		if len(s.failed) > 0 {
			t.Errorf("failed: %v", s.failed)
		}
	})
}

func (s *stage) happens(id agentsapi.SessionID, whats ...agentsapi.What) {
	s.service.Happens(id, whats...)
	synctest.Wait()
}

// shows compares the notifications that are up, in words.
func (s *stage) shows(when string, want ...string) {
	s.t.Helper()
	s.user.mu.Lock()
	defer s.user.mu.Unlock()
	var got []string
	for _, q := range s.user.up {
		var buttons []string
		for _, a := range q.Actions[1:] {
			buttons = append(buttons, a.Label)
		}
		body, _ := pango.PlainText(q.Body)
		got = append(got, q.Summary+": "+strings.ReplaceAll(body, "\n", " | ")+" ["+strings.Join(buttons, ", ")+"]")
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		s.t.Errorf("%s, up are\n%s\nwant\n%s", when, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func (s *stage) presses(key string) {
	s.user.press <- key
	synctest.Wait()
}

func turn(run agentsapi.RunID) agentsapi.What {
	return agentsapi.TurnChanged{Turn: agentsapi.Turn{Run: run, Phase: agentsapi.PhaseAnswering}}
}

func done(text string) agentsapi.What {
	return agentsapi.TurnEnded{Outcome: agentsapi.Outcome{Run: "r", Message: 1, Text: text}}
}

func command(id agentsapi.AskID, line string) agentsapi.What {
	return agentsapi.ApprovalAsked{Approval: agentsapi.Approval{ID: id, Action: "Run it", Detail: agentsapi.Detail{Command: line, Dir: home + "/lys"}}}
}

const (
	finished = "Mend the tests: The tests pass again. [Open]"
	mayTest  = "Mend the tests: Run this command? | go test ./... | In ~/lys [Open, Allow Once, Deny]"
)

func TestTheEndOfATurnIsToldOf(t *testing.T) {
	answer := "## The tests **pass** again.\n\nMore about it."
	for name, tc := range map[string]struct {
		tells config.AgentNotifications
		alone bool
		ends  agentsapi.What
		want  []string
	}{
		"done":                {config.AgentNotificationsAlways, false, done(answer), []string{finished}},
		"without a word":      {config.AgentNotificationsAlways, false, done(""), []string{"Mend the tests: Finished [Open]"}},
		"failed":              {config.AgentNotificationsAlways, false, agentsapi.TurnEnded{Outcome: agentsapi.Outcome{Run: "r", Error: agentsapi.Errorf(agentsapi.CodeModel, "no <key>")}}, []string{"Mend the tests: Failed · no <key> [Open]"}},
		"stopped by the user": {config.AgentNotificationsAlways, false, agentsapi.TurnEnded{Outcome: agentsapi.Outcome{Run: "r", Message: 1, Cancelled: true}}, nil},
		"nothing was said":    {config.AgentNotificationsAlways, false, agentsapi.TurnEnded{Outcome: agentsapi.Outcome{Run: "r"}}, nil},
		"of a script":         {config.AgentNotificationsAlways, true, done(answer), nil},
		"questions alone":     {config.AgentNotificationsQuestions, false, done(answer), nil},
		"never":               {config.AgentNotificationsNever, false, done(answer), nil},
	} {
		t.Run(name, func(t *testing.T) {
			on(t, tc.tells, tc.alone, func(s *stage) {
				s.happens(one, turn("r"), tc.ends)
				s.shows("ended", tc.want...)
			})
		})
	}
}

func TestATurnThatGoesOnIsNotDone(t *testing.T) {
	on(t, config.AgentNotificationsAlways, false, func(s *stage) {
		s.happens(one, turn("r"), done("The tests pass again."), turn("s"))
		s.shows("with the next one running")
		s.happens(one, agentsapi.TurnEnded{Outcome: agentsapi.Outcome{Run: "s", Message: 2, Text: "The tests pass again."}})
		s.shows("done", finished)
		s.happens(one, turn("t"))
		s.shows("at work again")
	})
}

func TestAnAgentThatASessionStartedIsNotToldOf(t *testing.T) {
	on(t, config.AgentNotificationsAlways, false, func(s *stage) {
		s.service.Change(other, func(x *agentsapi.Session) { x.Parent = one })
		s.happens(other, turn("r"), done("Found it."))
		s.shows("its turn ended")
	})
}

func TestWhatTheUserHasBeforeThemIsNotToldOf(t *testing.T) {
	on(t, config.AgentNotificationsAlways, false, func(s *stage) {
		looks := func(id agentsapi.SessionID) (leave func()) {
			ctx, stop := context.WithCancel(s.t.Context())
			go func() { _, _ = s.service.Attend(ctx, id) }()
			synctest.Wait()
			return func() { stop(); synctest.Wait() }
		}
		leave := looks(one)
		s.happens(one, turn("r"), command("a", "go test ./..."))
		s.happens(other, turn("r"), done("Written."))
		s.shows("with one on screen", "Write docs: Written. [Open]")
		leave()
		s.shows("nor once it is left", "Write docs: Written. [Open]")
		s.happens(one, agentsapi.AskClosed{Ask: "a"}, command("b", "go test ./..."))
		s.shows("a question that comes then", mayTest, "Write docs: Written. [Open]")
		leave = looks(one)
		s.shows("looked at", "Write docs: Written. [Open]")
		leave()
	})
}

func TestAQuestionStandsUntilItIsAnswered(t *testing.T) {
	const next = "Mend the tests: Run this command? | go vet ./... | In ~/lys [Open, Allow Once, Deny]"
	on(t, config.AgentNotificationsQuestions, false, func(s *stage) {
		s.happens(one, turn("r"), command("a", "go test ./..."), command("b", "go vet ./..."))
		s.shows("the first", mayTest)
		if q := s.user.up[0]; q.Timeout >= 0 {
			t.Errorf("it goes after %v", q.Timeout)
		}
		s.happens(one, agentsapi.AskClosed{Ask: "a"})
		s.shows("answered elsewhere", next)
		s.happens(one, agentsapi.AskClosed{Ask: "b"})
		s.shows("all answered")
		s.happens(one, agentsapi.FormAsked{Form: agentsapi.Form{ID: "f", Questions: []agentsapi.Question{{Question: "Which port?"}}}})
		s.shows("a form", "Mend the tests: Which port? [Open]")
		s.happens(one, agentsapi.AskClosed{Ask: "f"}, agentsapi.SecretAsked{Secret: agentsapi.Secret{ID: "p", Command: "sudo ls", Dir: "/lys", Prompt: "Password:"}})
		s.shows("a password", "Mend the tests: A program asks for a password | sudo ls | In /lys [Open]")
		s.happens(one, agentsapi.SessionDeleted{})
		s.shows("deleted")
	})
}

func TestTheButtonsDoWhatTheySay(t *testing.T) {
	for key, want := range map[string]struct {
		decided []agentsapi.AnswerApproval
		did     []string
	}{
		allowKey:                    {decided: []agentsapi.AnswerApproval{{Session: one, Ask: "a", Decision: agentsapi.AllowOnce}}},
		denyKey:                     {decided: []agentsapi.AnswerApproval{{Session: one, Ask: "a", Decision: agentsapi.Deny}}},
		openKey:                     {did: []string{"open one with token"}},
		notifymodel.DefaultActionID: {did: []string{"open one with token"}},
		"":                          {},
	} {
		t.Run(key, func(t *testing.T) {
			on(t, config.AgentNotificationsAlways, false, func(s *stage) {
				s.happens(one, turn("r"), command("a", "go test ./..."))
				time.Sleep(desk.SettleTime)
				s.presses(key)
				if !slices.Equal(s.service.Decided, want.decided) || !slices.Equal(s.user.did, want.did) {
					t.Errorf("it decided %+v and did %q", s.service.Decided, s.user.did)
				}
				s.shows("pressed")
			})
		})
	}
}

func TestAnAnswerThatComesAtOnceIsNone(t *testing.T) {
	on(t, config.AgentNotificationsAlways, false, func(s *stage) {
		s.happens(one, turn("r"), command("a", "go test ./..."))
		time.Sleep(desk.SettleTime - time.Millisecond)
		s.presses(allowKey)
		s.shows("asked again", mayTest)
		if len(s.service.Decided) > 0 || s.user.posts != 2 {
			t.Errorf("it decided %+v after %d notifications", s.service.Decided, s.user.posts)
		}
	})
}

func TestOnlyWhatStandsThereWholeIsAnsweredThere(t *testing.T) {
	long := strings.Repeat("x", mostText)
	for name, detail := range map[string]agentsapi.Detail{
		"a long command":     {Command: "echo " + long, Dir: home},
		"many lines":         {Command: strings.Repeat("ls\n", mostLines), Dir: home},
		"hidden signs":       {Command: "ls \u202egnp.x", Dir: home},
		"a long note":        {Command: "ls", Dir: home, Note: long},
		"a change of a file": {Path: home + "/lys/a.go", Diff: "@@"},
	} {
		t.Run(name, func(t *testing.T) {
			on(t, config.AgentNotificationsAlways, false, func(s *stage) {
				s.happens(one, turn("r"), agentsapi.ApprovalAsked{Approval: agentsapi.Approval{ID: "a", Action: "Do it", Detail: detail}})
				if len(s.user.up) != 1 || len(s.user.up[0].Actions) != 2 {
					t.Errorf("up is %+v", s.user.up)
				}
			})
		})
	}
}
