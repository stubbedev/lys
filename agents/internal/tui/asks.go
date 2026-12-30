package tui

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
)

// aroundAsk is how many lines of the page are for something else than what is
// asked about, and fewestAsked how many show of that in the lowest terminal.
const aroundAsk, fewestAsked = 18, 3

// card is one question to the user as it shows.
type card struct {
	c        *Client
	id       agentsapi.AskID
	approval *agentsapi.Approval
	form     *agentsapi.Form
	secret   *agentsapi.Secret
	// settled is that the card has stood long enough to be answered, and
	// sending that it was.
	settled, sending bool
	// sent is that an answer was taken.
	sent bool
	// body is what is asked about, off how many of its lines are over those
	// that show, and shows how many do.
	body       []string
	off, shows int
	// replies are to the questions before the one that shows, chosen what is
	// marked of its choices, and entry where its answer is written, nil for one
	// that is chosen.
	replies []agentsapi.Reply
	chosen  map[int]bool
	entry   *textarea.Model
	// hidden is where a password is written, nil for a question without one.
	// What is typed for it goes nowhere else.
	hidden *textinput.Model
}

// answer is what one key says to a question.
type answer struct {
	label string
	// about tells more under it.
	about []string
	do    func() tea.Cmd
}

// asks shows what waits in the session, one question at a time. One that is
// still asked stays, whatever else is.
func (c *Client) asks() tea.Cmd {
	v := c.seen
	if c.ask != nil && slices.Contains(v.Asked(), c.ask.id) {
		return nil
	}
	former := c.ask
	c.ask = nil
	switch {
	case c.focus != onAsk:
	case former.secret != nil && !former.sending && !former.sent:
		c.focus = onNothing
	default:
		c.focus = onField
	}
	var next *card
	switch {
	case len(v.Approvals) > 0:
		next = &card{c: c, id: v.Approvals[0].ID, approval: &v.Approvals[0]}
	case len(v.Forms) > 0:
		next = &card{c: c, id: v.Forms[0].ID, form: &v.Forms[0]}
		next.turn()
	case len(v.Secrets) > 0:
		next = &card{c: c, id: v.Secrets[0].ID, secret: &v.Secrets[0], hidden: newHidden(c.inside())}
	default:
		return nil
	}
	c.ask = next
	if c.focus == onField && c.field.draft().Empty() {
		c.focus = onAsk
	}
	return tea.Tick(desk.SettleTime, func(time.Time) tea.Msg {
		return happened(func() tea.Cmd {
			next.settled = true
			return nil
		})
	})
}

// question is the one of the form that shows.
func (a *card) question() agentsapi.Question { return a.form.Questions[len(a.replies)] }

// turn begins the question that shows.
func (a *card) turn() {
	a.chosen, a.entry, a.off = map[int]bool{}, nil, 0
	if a.question().Kind == agentsapi.QuestionText {
		entry := newArea(1)
		entry.SetWidth(a.c.inside())
		a.entry = &entry
	}
}

// answers are what the numbers say.
func (a *card) answers() []answer {
	t := locale.T()
	if a.secret != nil {
		return nil
	}
	if a.approval != nil {
		decide := func(d agentsapi.Decision) func() tea.Cmd { return func() tea.Cmd { return a.decide(d) } }
		out := []answer{
			{label: desk.AnswerName(*a.approval, agentsapi.AllowOnce), do: decide(agentsapi.AllowOnce)},
			{label: desk.AnswerName(*a.approval, agentsapi.Deny), do: decide(agentsapi.Deny)},
		}
		if a.approval.Takes(agentsapi.AllowAlways) {
			var about []string
			for _, g := range a.approval.Always {
				about = append(about, g.Says)
			}
			out = append(out, answer{label: desk.AnswerName(*a.approval, agentsapi.AllowAlways), about: append(about, a.approval.Covers), do: decide(agentsapi.AllowAlways)})
		}
		return out
	}
	q := a.question()
	choices := q.Choices
	if q.Kind == agentsapi.QuestionYesNo {
		choices = []agentsapi.Choice{{Label: agentsapi.ChoiceYes}, {Label: agentsapi.ChoiceNo}}
	}
	out := make([]answer, len(choices))
	for i, choice := range choices {
		label := choice.Label
		if q.Kind == agentsapi.QuestionYesNo {
			label = t.Get("agents-" + choice.Label)
		}
		out[i] = answer{label: label, do: func() tea.Cmd {
			if q.Kind == agentsapi.QuestionMultiple {
				a.chosen[i] = !a.chosen[i]
				return nil
			}
			return a.reply(agentsapi.Reply{Chosen: []string{choice.Label}})
		}}
		if choice.Description != "" {
			out[i].about = []string{choice.Description}
		}
	}
	return out
}

func (a *card) decide(d agentsapi.Decision) tea.Cmd {
	req := agentsapi.AnswerApproval{Session: a.c.session, Ask: a.id, Decision: d}
	return a.send(func(ctx context.Context) (agentsapi.None, error) { return a.c.cfg.Service.AnswerApproval(ctx, req) })
}

// reply answers the question that shows, and goes on to the next one or sends
// what was answered.
func (a *card) reply(r agentsapi.Reply) tea.Cmd {
	replies := append(slices.Clone(a.replies), r)
	if len(replies) < len(a.form.Questions) {
		a.replies = replies
		a.turn()
		return nil
	}
	return a.sendForm(agentsapi.AnswerForm{Replies: replies})
}

func (a *card) sendForm(req agentsapi.AnswerForm) tea.Cmd {
	req.Session, req.Ask = a.c.session, a.id
	return a.send(func(ctx context.Context) (agentsapi.None, error) { return a.c.cfg.Service.AnswerForm(ctx, req) })
}

func (a *card) sendSecret(answer agentsapi.SecretAnswer) tea.Cmd {
	req := agentsapi.AnswerSecret{Session: a.c.session, Ask: a.id, Answer: answer}
	return a.send(func(ctx context.Context) (agentsapi.None, error) { return a.c.cfg.Service.AnswerSecret(ctx, req) })
}

// send sends an answer. Somebody else may have been first, whose answer then
// counts.
func (a *card) send(do func(context.Context) (agentsapi.None, error)) tea.Cmd {
	if a.sending {
		return nil
	}
	a.sending = true
	return call(a.c, do, func(_ agentsapi.None, err error) tea.Cmd {
		a.sending = false
		if err != nil && !errors.Is(err, agentsapi.ErrAnswered) {
			return a.c.failed("agents-answer-failed", err)
		}
		a.sent = true
		return nil
	})
}

// write has msg change what is written as an answer.
func (a *card) write(msg tea.Msg) tea.Cmd {
	entry, cmd := a.entry.Update(msg)
	a.entry = &entry
	return cmd
}

// writeHidden has msg change the password that is written.
func (a *card) writeHidden(msg tea.Msg) tea.Cmd {
	entry, cmd := a.hidden.Update(msg)
	a.hidden = &entry
	return cmd
}

// harmlessKey says that a program asks for no password.
const harmlessKey = "ctrl+t"

func (a *card) secretPressed(k tea.KeyPressMsg) tea.Cmd {
	switch pressed := k.String(); {
	case !a.settled || a.sending:
		return nil
	case pressed == "esc":
		return a.sendSecret(agentsapi.SecretAnswer{Reply: agentsapi.SecretSkipped})
	case pressed == "enter":
		return a.sendSecret(agentsapi.SecretAnswer{Reply: agentsapi.SecretGiven, Password: agentsapi.Password(a.hidden.Value())})
	case pressed == harmlessKey && a.secret.Guessed:
		return a.sendSecret(agentsapi.SecretAnswer{Reply: agentsapi.SecretHarmless})
	}
	return a.writeHidden(k)
}

func (c *Client) askPressed(k tea.KeyPressMsg) tea.Cmd {
	a, pressed := c.ask, k.String()
	switch {
	case a.secret != nil:
		return a.secretPressed(k)
	case !a.settled:
		if k.Text != "" && a.entry == nil {
			return c.writes(k)
		}
		return nil
	case pressed == "esc" && a.approval != nil:
		return a.decide(agentsapi.Deny)
	case pressed == "esc":
		return a.sendForm(agentsapi.AnswerForm{Dismissed: true})
	case a.entry != nil && pressed == "enter":
		return a.reply(agentsapi.Reply{Text: a.entry.Value()})
	case a.entry != nil:
		return a.write(k)
	case pressed == "up":
		a.scroll(-1)
		return nil
	case pressed == "down":
		a.scroll(1)
		return nil
	case pressed == "enter" && a.form != nil && a.question().Kind == agentsapi.QuestionMultiple:
		var r agentsapi.Reply
		for i, choice := range a.question().Choices {
			if a.chosen[i] {
				r.Chosen = append(r.Chosen, choice.Label)
			}
		}
		return a.reply(r)
	}
	if n, err := strconv.Atoi(pressed); err == nil && len(pressed) == 1 {
		if n == 0 {
			n = 10
		}
		if all := a.answers(); n <= len(all) {
			return all[n-1].do()
		}
		return nil
	}
	if k.Text != "" {
		return c.writes(k)
	}
	return nil
}

// scroll goes down in what is asked about by lines.
func (a *card) scroll(lines int) { a.off = max(0, min(a.off+lines, len(a.body)-a.shows)) }

// heading is the question, and who asks it.
func (a *card) heading() (question string, by []string) {
	if a.approval != nil {
		return a.c.projects.AskedAbout(a.c.seen.Session, *a.approval, a.c.cfg.Home), desk.AskedBy(a.approval.By, a.approval.Peer)
	}
	if a.secret != nil {
		return locale.T().Get("agents-ask-password"), desk.AskedBy(a.secret.By, nil)
	}
	q, by := a.question(), desk.AskedBy(a.form.By, nil)
	if all := len(a.form.Questions); all > 1 {
		t := locale.T()
		by = append(by, t.Get("agents-question-of", i18n.Int("nth", int64(len(a.replies)+1)), i18n.Int("count", int64(all))))
	}
	return q.Question, by
}

// about are the lines of what is asked about.
func (a *card) about(wide int) []string {
	if a.secret != nil {
		return a.runsIn(a.secret.Command, a.secret.Dir, wide)
	}
	if a.approval == nil {
		q := a.question()
		var out []string
		if q.Description != "" {
			out = painted(quiet, wrapped(plain(q.Description), wide))
		}
		if q.Link != "" {
			out = append(out, wrapped(linked.Render(plain(q.Link)), wide)...)
		}
		return out
	}
	d := a.approval.Detail
	switch {
	case d.Command != "":
		return a.runsIn(d.Command, d.Dir, wide)
	case d.Path != "" && d.Diff != "":
		return patch(d.Diff, wide)
	case d.Path != "":
		return painted(quiet, wrapped(desk.NoDifference(d), wide))
	}
	return wrapped(plain(a.approval.Action), wide)
}

// runsIn is a command with the folder it runs in.
func (a *card) runsIn(command, dir string, wide int) []string {
	out := before("  ", wrapped(plain(command), wide-2))
	out[0] = quiet.Render("$ ") + strings.TrimPrefix(out[0], "  ")
	return append(out, painted(quiet, wrapped(plain(desk.InFolder(dir, a.c.cfg.Home)), wide))...)
}

// view is the card in a frame, with the line in it on which its answer is
// written, -1 for none.
func (a *card) view(c *Client) (text string, entry int) {
	wide, entry := c.inside(), -1
	heading, by := a.heading()
	lines := painted(strong, wrapped(plain(heading), wide))
	for _, line := range by {
		lines = append(lines, painted(quiet, wrapped(plain(line), wide))...)
	}
	a.body = a.about(wide)
	a.shows = max(fewestAsked, c.size.Height-aroundAsk)
	a.scroll(0)
	if len(a.body) > 0 {
		to := min(len(a.body), a.off+a.shows)
		lines = append(append(lines, ""), a.body[a.off:to]...)
		if over := len(a.body) - to; over > 0 {
			lines = append(lines, quiet.Render(locale.T().Get("agents-back-more", i18n.Int("count", int64(over)))))
		}
	}
	if a.approval != nil && a.approval.Detail.Note != "" {
		lines = append(append(lines, ""), wrapped(plain(a.approval.Detail.Note), wide)...)
	}
	lines = append(lines, "")
	if a.entry != nil {
		entry = len(lines)
		lines = append(lines, strings.Split(a.entry.View(), "\n")...)
	}
	if a.secret != nil {
		if a.secret.Prompt != "" {
			lines = append(lines, wrapped(plain(a.secret.Prompt), wide)...)
		}
		entry = len(lines)
		lines = append(lines, a.hidden.View())
		lines = append(lines, painted(quiet, wrapped(locale.T().Get("agents-ask-password-about"), wide))...)
		if a.secret.Guessed {
			lines = append(lines, painted(quiet, wrapped(locale.T().Get("agents-ask-password-guessed"), wide))...)
		}
	}
	for i, one := range a.answers() {
		number := strconv.Itoa((i + 1) % 10)
		look := marked
		if !a.settled || a.sending || c.focus != onAsk {
			look = quiet
		}
		sign := look.Render(number) + "  "
		if a.form != nil && a.question().Kind == agentsapi.QuestionMultiple {
			box := "[ ] "
			if a.chosen[i] {
				box = "[x] "
			}
			sign += box
		}
		label := wrapped(plain(one.label), wide-len(tab))
		lines = append(lines, sign+label[0])
		lines = append(lines, before(tab, label[1:])...)
		for _, says := range one.about {
			lines = append(lines, before(tab, painted(quiet, wrapped(plain(says), wide-len(tab))))...)
		}
	}
	if more := c.seen.Asks() - 1; more > 0 {
		lines = append(lines, "", quiet.Render(locale.T().Get("agents-more-asked", i18n.Int("count", int64(more)))))
	}
	return framed(strings.Join(lines, "\n"), c.focus == onAsk, c.column()), entry
}

func (a *card) hints() []hint {
	var out []hint
	refuse := "agents-deny"
	if a.secret != nil {
		refuse = "agents-no-answer"
		out = append(out, hint{"Enter", "agents-answer"})
	}
	if a.form != nil {
		refuse = "agents-no-answer"
		if kind := a.question().Kind; kind == agentsapi.QuestionText || kind == agentsapi.QuestionMultiple {
			out = append(out, hint{"Enter", "agents-answer"})
		}
	}
	out = append(out, hint{"Esc", refuse})
	if a.secret != nil && a.secret.Guessed {
		out = append(out, hint{"Ctrl+T", "agents-no-password"})
	}
	if len(a.body) > a.shows {
		out = append(out, hint{"Up/Down", "agents-scroll"})
	}
	return out
}

// newHidden is where a password is written.
func newHidden(wide int) *textinput.Model {
	entry := textinput.New()
	entry.Prompt, entry.EchoMode = "", textinput.EchoPassword
	entry.SetWidth(wide - 1)
	entry.SetVirtualCursor(false)
	entry.Focus()
	return &entry
}

// newArea is where text is written, from fewest rows on.
func newArea(fewest int) textarea.Model {
	area := textarea.New()
	area.Prompt, area.ShowLineNumbers, area.CharLimit = "", false, 0
	area.DynamicHeight, area.MinHeight, area.MaxHeight = true, fewest, tallest
	area.MaxContentHeight = 1 << 16
	area.KeyMap.InsertNewline = key.NewBinding(key.WithKeys("shift+enter", "ctrl+j"))
	area.SetVirtualCursor(false)
	plain := textarea.StyleState{Placeholder: quiet, Selection: selected}
	area.SetStyles(textarea.Styles{Focused: plain, Blurred: plain})
	area.Focus()
	return area
}
