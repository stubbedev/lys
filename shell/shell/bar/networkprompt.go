package bar

import (
	"context"
	"log"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/network/secrets"
	"github.com/stubbedev/lys/desktop/shell/layers"
	"github.com/stubbedev/lys/desktop/shell/reveal"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// netPromptAnswer is the key of the notification's button that opens
// the standalone prompt.
const netPromptAnswer = "answer"

// netPromptNotifier posts the notification a request raises when no
// bar can show it (desktopnotify.Sender).
type netPromptNotifier interface {
	AskWhile(ctx context.Context, q desktopnotify.Question) (desktopnotify.Answer, error)
}

// netPrompts brings NetworkManager's secret requests to the user, who
// would otherwise see one only by opening the network dropdown while
// it waits. A new request opens the network dropdown on the output of a
// bar showing the network module, its prompt holding the keyboard;
// with no such bar, or while a fullscreen window holds the focus, it
// raises a notification whose button opens the prompt standing alone
// (netPromptSurface). Nothing opens while the session is locked: the
// request waits for the unlock. A dropdown the user opened already
// shows the request itself. What was opened for a request goes once it
// is answered, cancelled or withdrawn; a dropdown the user closed or
// opened again meanwhile is theirs and stays as they left it.
//
// Its fields are the loop's; check, answer and unlocked run there.
type netPrompts struct {
	reg *dropdownRegistry
	// ctx is the module context the standalone prompt is built from.
	ctx func() ModuleContext
	// locked reports the session locked; fullscreen a fullscreen
	// window holding the focus; focused the output the user works on.
	locked     func() bool
	fullscreen func() bool
	focused    func() (string, bool)
	// notifier is nil without a session bus.
	notifier netPromptNotifier
	// invoke runs on the loop; life ends the following and the
	// notifications with the shell.
	invoke func(func())
	life   context.Context

	agent    secretAgent
	unfollow context.CancelFunc
	// pending is the request standing (secretRequestKey), "" with
	// none; held is it waiting for the unlock.
	pending string
	held    bool
	// opened is the dropdown opened for the request, withdraw ends its
	// notification and surface is its standalone prompt; each nil
	// without one.
	opened   *app.Popover
	withdraw context.CancelFunc
	surface  *netPromptSurface
}

// follow has the prompts follow agent's requests, nil following none.
func (p *netPrompts) follow(svc *network.Service) {
	var agent *network.Agent
	if svc != nil {
		agent = svc.Agent
	}
	if agent == nil {
		if p.unfollow != nil {
			p.unfollow()
			p.unfollow = nil
		}
		p.agent = nil
		p.check()
		return
	}
	if p.agent == secretAgent(agent) {
		return
	}
	if p.unfollow != nil {
		p.unfollow()
	}
	following, unfollow := context.WithCancel(p.life)
	p.agent, p.unfollow = agent, unfollow
	ticks := agent.Changes(following)
	go func() {
		for range ticks {
			p.invoke(p.check)
		}
	}()
	p.check()
}

// check follows the agent's request: a new one is brought to the user,
// and once none stands, what was opened for it goes. A request that
// follows another while the dropdown or the standalone prompt opened
// for that one still shows takes its place there.
func (p *netPrompts) check() {
	var req secrets.Request
	asking := false
	if p.agent != nil {
		req, asking = p.agent.Request()
	}
	key := ""
	if asking {
		key = secretRequestKey(req)
	}
	if key == p.pending {
		return
	}
	p.pending, p.held = key, false
	p.endNotice()
	switch {
	case !asking:
		p.takeDown()
	case p.surface != nil:
		p.surface.show(req)
	case p.opened != nil && p.reg.holds(p.opened):
	default:
		p.opened = nil
		p.raise(req)
	}
}

// raise brings req to the user, or holds it while the session is
// locked.
func (p *netPrompts) raise(req secrets.Request) {
	switch {
	case p.locked():
		p.held = true
	case p.reg.shown(config.DropdownNetwork):
	case p.fullscreen():
		p.notice(req)
	default:
		if !p.openDropdown() {
			p.notice(req)
		}
	}
}

// unlocked raises the request held while the session was locked.
func (p *netPrompts) unlocked() {
	if !p.held || p.agent == nil {
		return
	}
	p.held = false
	if req, asking := p.agent.Request(); asking && secretRequestKey(req) == p.pending {
		p.raise(req)
	}
}

// openDropdown opens the network dropdown at the network module of the
// focused output's bar, else of the first bar showing it; false when no
// bar shows it or it cannot open.
func (p *netPrompts) openDropdown() bool {
	preferred, _ := p.focused()
	connector, anchor, ok := p.reg.anchor(config.ModuleNetwork, "", preferred)
	if !ok {
		return false
	}
	pop, err := p.reg.popup(connector, config.DropdownNetwork, anchor, openedByRequest)
	if err != nil || pop == nil {
		log.Printf("bar: network prompt: cannot open the network dropdown on %s, so a notification asks instead: %v", connector, err)
		return false
	}
	p.opened = pop
	return true
}

// notice raises the notification whose button opens the standalone
// prompt for req; it is withdrawn with the request.
func (p *netPrompts) notice(req secrets.Request) {
	if p.notifier == nil {
		log.Printf("bar: network prompt: no session bus to ask for %q through a notification", req.Name)
		return
	}
	asking, withdraw := context.WithCancel(p.life)
	p.withdraw = withdraw
	key := p.pending
	actions := []desktopnotify.Action{{Key: netPromptAnswer, Label: shelllocale.T("dropdown-network-notify-answer")}}
	go func() {
		defer withdraw()
		answer, err := p.notifier.AskWhile(asking, desktopnotify.Question{
			AppName: shelllocale.T("notification-source-network"), Summary: shelllocale.T("dropdown-network-secret-title"),
			Body: shelllocale.T("dropdown-network-notify-body", i18n.Str("name", req.Name)), Icon: symbolic.Lock,
			Actions: actions,
		})
		if err != nil {
			log.Printf("bar: network prompt: notification for %q: %v", req.Name, err)
			return
		}
		if answer.Pressed && answer.Key == netPromptAnswer {
			p.invoke(func() { p.answer(key) })
		}
	}()
}

// answer opens the standalone prompt for the request key names, the
// user having asked for it from its notification: not once that
// request is gone, nor while the session is locked.
func (p *netPrompts) answer(key string) {
	if key != p.pending || p.surface != nil || p.agent == nil || p.locked() {
		return
	}
	req, asking := p.agent.Request()
	if !asking || secretRequestKey(req) != key {
		return
	}
	var s *netPromptSurface
	s, err := openNetPromptSurface(p.ctx(), p.agent, req, func() {
		if p.surface == s {
			p.surface = nil
		}
	})
	if err != nil {
		log.Printf("bar: network prompt: cannot show the prompt for %q: %v", req.Name, err)
		return
	}
	p.surface = s
}

func (p *netPrompts) endNotice() {
	if p.withdraw != nil {
		p.withdraw()
		p.withdraw = nil
	}
}

// takeDown closes the dropdown and the standalone prompt opened for
// the request that ended.
func (p *netPrompts) takeDown() {
	if p.opened != nil {
		p.reg.dismiss(p.opened)
		p.opened = nil
	}
	if p.surface != nil {
		p.surface.close()
	}
}

// netPromptSurface is NetworkManager's prompt standing alone, for a
// request the user chose to answer from its notification: the network
// dropdown's form in the dropdown's card, on an overlay of its own that
// holds the keyboard. Escape cancels the request; once the request is
// answered, cancelled or withdrawn the surface closes.
type netPromptSurface struct {
	win    *app.LayerWindow
	rev    *widget.Revealer
	anims  config.AnimationsConfig
	form   *netSecretForm
	typing widget.Widget
	gone   bool
	closed func()
}

var netPromptEscape, _ = app.ParseAccel("Escape")

// openNetPromptSurface maps the prompt for req, answered through agent;
// closed runs once it closes.
func openNetPromptSurface(ctx ModuleContext, agent secretAgent, req secrets.Request, closed func()) (*netPromptSurface, error) {
	s := &netPromptSurface{anims: ctx.Config.Animations, closed: closed}
	font, px := dropdownFont(ctx)
	s.form = newNetSecretForm(font, px, agent, s)
	content := dropdownContent("network-content")
	content.Append(s.form, false)
	card := widget.NewBox(widget.Column, 0, 0)
	card.AddClass("dropdown", "network-dropdown", "network-prompt")
	card.Append(content, true)
	s.rev = dropdownTree(dropdownPanel(config.DropdownNetwork, ctx.Config, card).content, ctx.Config)
	root := widget.NewBox(widget.Column, 0, 0)
	if ctx.Theme != nil {
		ctx.Theme.Attach(root)
	}
	root.Append(s.rev, true)
	s.form.apply(&req)
	reveal.Show(s.rev, s.anims, config.AnimDropdown)
	win, err := ctx.App.NewLayer(app.LayerConfig{
		Layer:          app.LayerOverlay,
		Keyboard:       app.KeyboardExclusive,
		Namespace:      layers.NetworkPrompt.Name(),
		Title:          layers.NetworkPrompt.Title(),
		Root:           root,
		OwnMotion:      true,
		BackgroundBlur: ctx.Config.Styling.SurfaceOpacity(ctx.Config.Bar.DropdownOpacity) < 100,
		KeyCapture: func(a app.Accel) bool {
			if a.Sym != netPromptEscape.Sym {
				return false
			}
			s.form.cancel()
			return true
		},
		OnClosed: s.end,
	})
	if err != nil {
		return nil, err
	}
	s.win = win
	s.takeKeys(s.typing)
	return s, nil
}

// show puts a request that followed the one showing in its place.
func (s *netPromptSurface) show(req secrets.Request) { s.form.apply(&req) }

// takeKeys implements formKeys: the box just shown holds the keyboard
// the surface took.
func (s *netPromptSurface) takeKeys(input widget.Widget) {
	s.typing = input
	if s.win == nil || input == nil {
		return
	}
	if err := s.win.SetFocus(input); err != nil {
		log.Printf("bar: network prompt: cannot focus %T: %v", input, err)
	}
}

// settleKeys implements formKeys: the form went, so the surface does.
func (s *netPromptSurface) settleKeys() { s.close() }

// close plays the card's exit and closes the surface.
func (s *netPromptSurface) close() {
	if s.gone {
		return
	}
	s.end()
	win := s.win
	reveal.Hide(s.rev, s.anims, config.AnimDropdown, func() {
		if win != nil {
			win.Close()
		}
	})
}

// end marks the surface gone, once, closed or about to close.
func (s *netPromptSurface) end() {
	if s.gone {
		return
	}
	s.gone = true
	s.closed()
}
