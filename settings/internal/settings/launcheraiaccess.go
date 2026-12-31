package settings

import (
	"context"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/model/access"
	"github.com/stubbedev/lys/agents/models"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// kitKeyring is the Secret Service, opened for each thing that is done with it.
type kitKeyring struct{ k *kit }

func (r kitKeyring) with(ctx context.Context, do func(c *client.Client) error) error {
	c, release, err := r.k.keyring(ctx)
	if err != nil {
		return err
	}
	defer release()
	return do(c)
}

// Lookup implements credential.Keyring.
func (r kitKeyring) Lookup(ctx context.Context, attrs map[string]string) (value []byte, found bool, err error) {
	err = r.with(ctx, func(c *client.Client) error {
		value, found, err = c.Lookup(ctx, attrs)
		return err
	})
	return value, found, err
}

// Store implements credential.Keyring.
func (r kitKeyring) Store(ctx context.Context, label string, attrs map[string]string, value []byte) error {
	return r.with(ctx, func(c *client.Client) error { return c.Store(ctx, label, attrs, value) })
}

// Delete implements credential.Keyring.
func (r kitKeyring) Delete(ctx context.Context, attrs map[string]string) error {
	return r.with(ctx, func(c *client.Client) error { return c.Delete(ctx, attrs) })
}

func (k *kit) aiAccess() *access.Access {
	return access.New(access.Effects{Keyring: kitKeyring{k}, Over: k.signInOver, Now: time.Now, Env: k.getenv})
}

// accessTo is what the provider p is asked with, as it is kept for id.
func (k *kit) accessTo(id string, p config.LauncherAIProvider) model.CredentialSource {
	p.Name = id
	return k.aiAccess().Source(p)
}

// changeAccess has do change what is kept for a provider.
func (k *kit) changeAccess(do func(ctx context.Context, to *access.Access) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), aiProviderKeyInputTimeout)
	defer cancel()
	return do(ctx, k.aiAccess())
}

func usableAIProvider(id string, p config.LauncherAIProvider) error {
	p.Name = id
	return models.Usable(p)
}

// readyRow offers the providers that lys knows, which fill in the form.
func (f *aiProviderForm) readyRow() *settingRow {
	t := locale.T()
	const label = "settings-launcher-ai-ready"
	var choose *widget.Button
	choose = f.k.secondaryButton(t.Get("settings-launcher-ai-ready-choose"), func() {
		all := models.Ready()
		offered := make([]choice, len(all))
		for i, p := range all {
			offered[i] = choice{value: p.ID, label: p.Name, group: p.ID}
		}
		openChoicePicker(f.k, choose, offered, func(id string) {
			f.fill(all[slices.IndexFunc(all, func(p agentsapi.ReadyProvider) bool { return p.ID == id })])
		})
	})
	return dialogField(f.k.row(t.Get(label), t.Attr(label, "description")), choose)
}

// fill sets the form up for p.
func (f *aiProviderForm) fill(p agentsapi.ReadyProvider) {
	f.id.SetText(p.ID)
	f.kind.show(slices.Index(f.kinds, p.Settings.Type))
	f.baseURL.SetText(p.Settings.BaseURL)
	f.discover.SetOn(p.Settings.DiscoverModels)
	f.showKind()
	f.showKnown()
}

// keptAs is the id that access is kept under for the provider of the form, ""
// for one that has none yet.
func (f *aiProviderForm) keptAs() string {
	if as := f.signing.as; as != "" && as == strings.TrimSpace(f.id.Text()) {
		return as
	}
	return f.editing
}

// aiSignIn signs in to a provider that has a sign-in other than a key.
type aiSignIn struct {
	f              *aiProviderForm
	row            *settingRow
	begin, takeOne *widget.Button
	// as is the id that the user signed in with, "" for not yet.
	as string
	// leave ends the wait for the user.
	leave context.CancelFunc
}

func newAISignIn(f *aiProviderForm) *aiSignIn {
	t := locale.T()
	s := &aiSignIn{f: f, leave: func() {}}
	s.begin = f.k.secondaryButton(t.Get("settings-launcher-ai-sign-in-begin"), s.start)
	s.takeOne = f.k.secondaryButton(t.Get("settings-launcher-ai-sign-in-import"), s.importCopilot)
	buttons := gapBox(widget.Row)
	buttons.AppendAligned(s.begin, false, widget.AlignCenter)
	buttons.AppendAligned(s.takeOne, false, widget.AlignCenter)
	s.row = dialogField(f.k.row(t.Get("settings-launcher-ai-sign-in"), ""), buttons)
	return s
}

// show offers the ways to sign in to the provider of the form.
func (s *aiSignIn) show() {
	p := s.f.known()
	device, copilot, elsewhere := access.Takes(p, agentsapi.SignInDevice), access.Takes(p, agentsapi.SignInCopilot), access.Takes(p, agentsapi.SignInElsewhere)
	s.row.SetVisible(device || copilot || elsewhere)
	s.begin.SetVisible(device)
	s.takeOne.SetVisible(copilot)
	hint := ""
	if elsewhere {
		hint = locale.T().Get("settings-launcher-ai-sign-in-elsewhere")
	}
	s.row.SetDescription(hint)
}

// provider is that of the form with the id it is to be kept under, false when
// that is missing.
func (s *aiSignIn) provider() (config.LauncherAIProvider, bool) {
	p := s.f.known()
	p.Name = strings.TrimSpace(s.f.id.Text())
	if s.f.busy {
		return p, false
	}
	if p.Name == "" {
		s.f.showProblem("settings-launcher-ai-provider-no-id", nil)
		return p, false
	}
	return p, true
}

func (s *aiSignIn) ended(id string, err error) {
	t := locale.T()
	s.leave()
	s.f.waited()
	if err != nil {
		s.f.messages.Error(t.Get("settings-launcher-ai-sign-in-failed"), err, nil)
		return
	}
	s.as = id
	s.f.key.SetText("")
	s.f.messages.Empty("", t.Get("settings-launcher-ai-sign-in-done"))
}

func (s *aiSignIn) start() {
	p, ok := s.provider()
	if !ok {
		return
	}
	t := locale.T()
	ctx, leave := context.WithCancel(context.Background())
	s.leave = leave
	type begun struct {
		pending *access.Pending
		err     error
	}
	s.f.wait(t.Get("settings-launcher-ai-sign-in-asked"))
	async(s.f.k, func() begun {
		pending, err := s.f.k.aiAccess().Begin(ctx, p)
		return begun{pending, err}
	}, func(b begun) {
		if b.err != nil {
			s.ended(p.Name, b.err)
			return
		}
		s.f.messages.Loading(t.Get("settings-launcher-ai-sign-in-code", i18n.Str("code", b.pending.Code), i18n.Str("address", b.pending.Address)))
		if err := s.f.k.openURI(b.pending.Address); err != nil {
			log.Printf("settings: open the page of the sign-in: %v", err)
		}
		async(s.f.k, func() error { return b.pending.Wait(ctx) }, func(err error) { s.ended(p.Name, err) })
	})
}

func (s *aiSignIn) importCopilot() {
	p, ok := s.provider()
	if !ok {
		return
	}
	s.f.wait(locale.T().Get("settings-launcher-ai-sign-in-asked"))
	async(s.f.k, func() error {
		return s.f.k.changeAccess(func(ctx context.Context, to *access.Access) error { return to.ImportCopilot(ctx, p) })
	}, func(err error) { s.ended(p.Name, err) })
}
