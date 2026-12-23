package mail

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/opstest"
	"github.com/stubbedev/lys/mail/mailapi"
)

type limitedCase struct {
	opstest.Case

	did []string
}

func (c limitedCase) run(t *testing.T) {
	t.Helper()
	f, w := newFakeMail(), &fakeWindow{}
	c.Run(t, on(f, w))
	if did := append(f.did, w.did...); !slices.Equal(did, c.did) {
		t.Errorf("%s %s without %v did %q, want %q", c.Verb, c.Args, c.Denied, did, c.did)
	}
}

func TestAMessagePastTheLimitsIsNotThere(t *testing.T) {
	for verb, args := range map[string]string{
		"thread": `{"message":12}`, "show": `{"message":12}`, "envelope": `{"message":12}`, "display": `{"message":12,"remote":true}`,
		"raw": `{"message":12}`, "attachment": `{"message":12,"part":"2"}`, "save": `{"message":12}`, "draft": `{"message":12}`,
		"list": `{"before":12}`, "drafts": `{"before":12}`,
		"mark": `{"mark":"read","message":[12]}`, "archive": `{"message":[12]}`, "trash": `{"message":[12]}`, "junk": `{"message":[12]}`,
		"move": `{"folder":"Sent","message":[12]}`, "delete": `{"message":[12]}`,
		"send":         `{"to":["bo@example.org"],"from":"ann@home.example","text":"Hi","reply":12}`,
		"save-draft":   `{"text":"Hi","from":"ann@home.example","replaces":12}`,
		"send-reply":   `{"message":12,"text":"Hi"}`,
		"send-forward": `{"message":12,"to":["bo@example.org"]}`,
		"open":         `{"message":12}`, "reply": `{"message":12}`, "forward": `{"message":12}`,
	} {
		for _, denied := range []opstest.Denied{{op.Account: {"work"}}, {op.Folder: {mailapi.Inbox}}} {
			limitedCase{Denied: denied, Verb: verb, Args: args, Fails: "the fake service: find message 12: no such message"}.run(t)
		}
	}
}

func TestOnlyWhatIsWithinTheLimitsIsListed(t *testing.T) {
	const page = " {Read:0 Flagged:false Attachments:false Since:0 Before:0} {Date:0 ID:0} "
	noWork, noDrafts := opstest.Denied{op.Account: {"work"}}, opstest.Denied{op.Folder: {"Drafts"}}
	const gardenJSON = `[{"id":22,"thread":0,"account":"home","date":"2026-03-05T11:30:00Z","from":{"name":"","addr":"ann@home.example"},"subject":"Garden","snippet":"","unread":false,"flagged":false,"attachments":false}]`
	for _, c := range []limitedCase{
		{Denied: noWork, Verb: "accounts", Want: `[{"id":"home","name":"Home","address":"ann@home.example","state":"failed","error":"wrong password"}]`},
		{Denied: noWork, Verb: "folders", Args: `{"account":"work"}`, Fails: `the fake service: no account is called "work"`},
		{Denied: noWork, Verb: "folders", Args: `{"account":"Work"}`, Fails: `the fake service: no account is called "Work"`},
		{Denied: opstest.Denied{op.Folder: {mailapi.Inbox}}, Verb: "folders", Args: `{"account":"home"}`, Want: `[{"account":"home","name":"Unsent","role":"drafts","delim":"","unread":0}]`},
		{Denied: noWork, Verb: "identities", Want: `[{"account":"home","name":"","address":"ann@home.example","signature":""}]`},
		{Denied: noWork, Verb: "sync", Want: `{"accounts":["home"]}`, did: []string{"sync home"}},
		{Denied: noWork, Verb: "sign-in", Args: `{"account":"work"}`, Fails: `the fake service: no account is called "work"`},
		{Denied: noWork, Verb: "list", Want: "[]", did: []string{"page home/INBOX" + page + "20"}},
		{Denied: opstest.Denied{op.Folder: {mailapi.Inbox}}, Verb: "list", Want: "[]"},
		{Denied: opstest.Denied{op.Folder: {mailapi.Inbox}}, Verb: "list", Args: `{"account":"home"}`, Fails: "the fake service: unknown folder: INBOX"},
		{Denied: noDrafts, Verb: "list", Args: `{"account":"work","folder":"drafts"}`, Fails: `the fake service: account work has no folder called "drafts"`},
		{Denied: noDrafts, Verb: "drafts", Want: gardenJSON, did: []string{"page home/Unsent" + page + "20"}},
		{Denied: noWork, Verb: "search", Args: `{"words":["report"]}`, Want: "[]", did: []string{`search "report"` + page[:len(page)-len("{Date:0 ID:0} ")] + "0 20"}},
		{Denied: noDrafts, Verb: "move", Args: `{"folder":"Drafts","message":[12]}`, Fails: "the fake service: unknown folder: Drafts"},
		{Denied: noWork, Verb: "send", Args: `{"to":["bo@example.org"],"from":"ann@work.example"}`, Fails: `the fake service: no account sends from "ann@work.example"`},
	} {
		c.run(t)
	}
}

// manyMails is a mail service with a hundred messages, the odd ones at work.
type manyMails struct {
	fakeMail

	asked int
}

func account(message int64) string { return [...]string{"home", "work"}[message%2] }

func (m *manyMails) Search(_ context.Context, _ string, _ mailapi.Filter, before int64, limit uint32) ([]mailapi.Summary, error) {
	m.asked++
	var page []mailapi.Summary
	for id := int64(100); id > 0 && len(page) < int(limit); id-- {
		if before == 0 || id < before {
			page = append(page, mailapi.Summary{ID: id, Account: account(id), Folder: fmt.Sprint("F", id/10)})
		}
	}
	return page, nil
}

func (m *manyMails) Envelope(_ context.Context, message int64) (mailapi.Envelope, error) {
	return mailapi.Envelope{}, fmt.Errorf("message %d: %w", message, mailapi.ErrNoSuchMessage)
}

// The envelopes are gone by then, which no search asks for.
func TestASearchWithinLimitsFillsItsPage(t *testing.T) {
	limits := func(scope op.Scope, name string) bool {
		return name != "work" && name != "F9"
	}
	for _, tc := range []struct {
		before int64
		limit  uint32
		first  int64
		found  int
		asked  int
	}{
		{limit: 20, first: 100, found: 20, asked: 3},
		{limit: 1, first: 100, found: 1, asked: 1},
		{before: 11, limit: 20, first: 10, found: 5, asked: 1},
		{before: 2, limit: 20, found: 0, asked: 1},
		{before: 1, limit: 20, found: 0, asked: 1},
	} {
		m := &manyMails{}
		found, err := limited{mail: m, limits: limits}.Search(t.Context(), "a", mailapi.Filter{}, tc.before, tc.limit)
		if err != nil || len(found) != tc.found || m.asked != tc.asked || tc.found > 0 && found[0].ID != tc.first {
			t.Errorf("before %d, %d: %d messages of %d pages, %v; want %d of %d", tc.before, tc.limit, len(found), m.asked, err, tc.found, tc.asked)
		}
		for _, s := range found {
			if s.Account == "work" || s.ID/10 == 9 {
				t.Errorf("found message %d", s.ID)
			}
		}
	}
}

func TestOnlyEventsWithinTheLimitsArrive(t *testing.T) {
	m := newFakeMail()
	m.arriving = []mailapi.NewMailEvent{{Account: "work", Folder: mailapi.Inbox}, {Account: "home", Folder: mailapi.Inbox}, {Account: "home", Folder: "Private"}}
	m.counts = []mailapi.CountsEvent{{Account: "home", Folder: "Private"}, {Account: "work", Folder: mailapi.Inbox}, {Account: "home", Folder: mailapi.Inbox}}
	l := limited{mail: m, limits: func(_ op.Scope, name string) bool { return name != "work" && name != "Private" }}
	var arrived, counted []string
	for event := range l.NewMail(t.Context()) {
		arrived = append(arrived, event.Account+"/"+event.Folder)
	}
	for event := range l.Counts(t.Context()) {
		counted = append(counted, event.Account+"/"+event.Folder)
	}
	if want := []string{"home/INBOX"}; !slices.Equal(arrived, want) || !slices.Equal(counted, want) {
		t.Errorf("arrived %q, counted %q, want %q of each", arrived, counted, want)
	}
}
