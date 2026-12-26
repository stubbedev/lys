package settings

import (
	"context"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/network/eaptext"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// eapTarget is the network an enterprise sign-in joins: one in range or
// a hidden one named in the hidden form.
type eapTarget interface {
	ssid() string
	// listedAs reports whether the target is the network in range named
	// name, whose row holds the sign-in.
	listedAs(name string) bool
	join(ctx context.Context, ctl netControl, eap network.EAPSettings) error
}

type listedEAP struct{ ap network.AccessPoint }

func (t listedEAP) ssid() string { return t.ap.Name() }

func (t listedEAP) listedAs(name string) bool { return t.ssid() == name }

func (t listedEAP) join(ctx context.Context, ctl netControl, eap network.EAPSettings) error {
	return ctl.connectEnterprise(ctx, t.ap, eap)
}

type hiddenEAP struct{ net network.HiddenNetwork }

func (t hiddenEAP) ssid() string { return t.net.Name() }

func (hiddenEAP) listedAs(string) bool { return false }

func (t hiddenEAP) join(ctx context.Context, ctl netControl, eap network.EAPSettings) error {
	return ctl.joinHiddenEnterprise(ctx, t.net, eap)
}

type eapPhase2 struct {
	method network.EAPMethod
	choice *widget.DropdownOf[network.Phase2Auth]
	field  *widget.Field
}

// eapForm signs in to an enterprise (802.1X) network as the bar's
// network menu does: the EAP method and, for a tunneled one, its inner
// authentication, the identity and the password or, for TLS, the user
// certificate and key, and the CA certificate or server domain the
// server is checked against.
type eapForm struct {
	onBox
	row            *insetRow
	p              *networkPanel
	target         eapTarget
	head           *widget.Label
	method         *widget.DropdownOf[network.EAPMethod]
	phase2s        []eapPhase2
	identity       *widget.Entry
	anonymous      *widget.Entry
	anonymousField *widget.Field
	password       *widget.Entry
	passwordField  *widget.Field
	clientCert     *widget.Entry
	privateKey     *widget.Entry
	keyPassword    *widget.Entry
	tlsFields      []*widget.Field
	caCert         *widget.Entry
	domain         *widget.Entry
	problem        *widget.Label
}

func newEAPForm(p *networkPanel) *eapForm {
	k := p.k
	f := &eapForm{p: p}
	f.root = rootBox{gapBox(widget.Column), owned{f}}
	f.row = newInsetRow(f.widget())
	f.root.AddClass("network-enterprise")
	f.head = wrapped(k.label("", css.Heading))
	f.head.SetMargin(render.Insets{Bottom: widget.Current().Spacing})
	f.root.Append(f.head, false)
	methods := make([]widget.DropdownItem[network.EAPMethod], len(network.EAPMethods))
	for i, m := range network.EAPMethods {
		methods[i] = widget.DropdownItem[network.EAPMethod]{Label: m.String(), Value: m}
	}
	f.method = widget.NewDropdownOf(widget.TextFace{Font: k.face, Px: k.textPx()}, methods, 0)
	f.method.SetAccessibleName(shelllocale.T("dropdown-network-enterprise-method"))
	f.method.OnSelect = func(int, network.EAPMethod) { f.syncMethod() }
	f.root.Append(widget.NewField(k.face, shelllocale.T("dropdown-network-enterprise-method"), f.method), false)
	for _, m := range network.EAPMethods {
		if !m.UsesPassword() {
			continue
		}
		items := make([]widget.DropdownItem[network.Phase2Auth], len(m.Phase2s()))
		for i, a := range m.Phase2s() {
			items[i] = widget.DropdownItem[network.Phase2Auth]{Label: a.String(), Value: a}
		}
		choice := widget.NewDropdownOf(widget.TextFace{Font: k.face, Px: k.textPx()}, items, 0)
		choice.SetAccessibleName(shelllocale.T("dropdown-network-enterprise-phase2"))
		field := widget.NewField(k.face, shelllocale.T("dropdown-network-enterprise-phase2"), choice)
		f.root.Append(field, false)
		f.phase2s = append(f.phase2s, eapPhase2{method: m, choice: choice, field: field})
	}
	var identityField *widget.Field
	f.identity, identityField = f.text("dropdown-network-enterprise-identity", false)
	f.root.Append(identityField, false)
	f.anonymous, f.anonymousField = f.text("dropdown-network-enterprise-anonymous-identity", false)
	f.anonymous.SetPlaceholder(shelllocale.T("dropdown-network-enterprise-optional"))
	f.root.Append(f.anonymousField, false)
	f.password, f.passwordField = f.text("dropdown-network-enterprise-password", true)
	f.root.Append(f.passwordField, false)
	var certField, keyField, keyPasswordField *widget.Field
	f.clientCert, certField = f.path("dropdown-network-enterprise-client-cert")
	f.privateKey, keyField = f.path("dropdown-network-enterprise-private-key")
	f.keyPassword, keyPasswordField = f.text("dropdown-network-enterprise-private-key-password", true)
	f.keyPassword.SetPlaceholder(shelllocale.T("dropdown-network-enterprise-optional"))
	f.tlsFields = []*widget.Field{certField, keyField, keyPasswordField}
	for _, field := range f.tlsFields {
		f.root.Append(field, false)
	}
	var caField, domainField *widget.Field
	f.caCert, caField = f.path("dropdown-network-enterprise-ca-cert")
	f.root.Append(caField, false)
	f.domain, domainField = f.text("dropdown-network-enterprise-domain", false)
	f.root.Append(domainField, false)
	f.problem = k.errorText("")
	f.problem.SetVisible(false)
	f.root.Append(f.problem, false)
	f.root.Append(formButtons(
		k.cancelButton(f.cancel),
		k.primaryButton(shelllocale.T("dropdown-network-connect"), f.connect),
	), false)
	f.syncMethod()
	return f
}

func (f *eapForm) text(labelKey string, secret bool) (*widget.Entry, *widget.Field) {
	e := f.p.k.entry()
	if secret {
		e.SetEcho(widget.EchoPassword)
	}
	e.SetAccessibleName(shelllocale.T(labelKey))
	e.OnActivate = func(string) { f.connect() }
	return e, widget.NewField(f.p.k.face, shelllocale.T(labelKey), e)
}

// path is a certificate or key path box with the file chooser beside
// it.
func (f *eapForm) path(labelKey string) (*widget.Entry, *widget.Field) {
	e := f.p.k.entry()
	e.SetAccessibleName(shelllocale.T(labelKey))
	e.OnActivate = func(string) { f.connect() }
	row := gapBox(widget.Row)
	row.Append(e, true)
	row.AppendAligned(f.p.k.browseButton(e.SetText), false, widget.AlignCenter)
	return e, widget.NewField(f.p.k.face, shelllocale.T(labelKey), row)
}

// open shows the form for target, keeping what was typed for the same
// network but its secrets.
func (f *eapForm) open(target eapTarget) {
	if f.target == nil || f.target.ssid() != target.ssid() {
		f.method.SetSelected(0)
		for _, c := range f.phase2s {
			c.choice.SetSelected(0)
		}
		for _, e := range []*widget.Entry{f.identity, f.anonymous, f.clientCert, f.privateKey, f.caCert, f.domain} {
			e.SetText("")
		}
	}
	f.target = target
	f.head.SetText(locale.T().Get("settings-wifi-enterprise-title", i18n.Str("name", target.ssid())))
	f.forgetSecrets()
	f.say("")
	f.syncMethod()
}

func (f *eapForm) syncMethod() {
	m := f.method.Value()
	for _, c := range f.phase2s {
		c.field.SetVisible(c.method == m)
	}
	f.anonymousField.SetVisible(m.UsesPassword())
	f.passwordField.SetVisible(m.UsesPassword())
	for _, field := range f.tlsFields {
		field.SetVisible(!m.UsesPassword())
	}
}

func (f *eapForm) forgetSecrets() {
	f.password.SetText("")
	f.keyPassword.SetText("")
}

func (f *eapForm) say(text string) {
	f.problem.SetText(text)
	f.problem.SetVisible(text != "")
}

// input is the sign-in as typed, only the fields the method uses.
func (f *eapForm) input() network.EAPInput {
	in := network.EAPInput{Method: f.method.Value(), Identity: f.identity.Text(), CACert: f.caCert.Text(), Domain: f.domain.Text()}
	if !in.Method.UsesPassword() {
		in.ClientCert, in.PrivateKey, in.PrivateKeyPassword = f.clientCert.Text(), f.privateKey.Text(), f.keyPassword.Text()
		return in
	}
	for _, c := range f.phase2s {
		if c.method == in.Method {
			in.Phase2 = c.choice.Value()
		}
	}
	in.AnonymousIdentity, in.Password = f.anonymous.Text(), f.password.Text()
	return in
}

func (f *eapForm) connect() {
	if f.target == nil {
		return
	}
	eap, err := network.NewEAPSettings(f.input())
	if err != nil {
		f.say(eaptext.Problem(err))
		return
	}
	f.forgetSecrets()
	f.p.joinEnterprise(f.target, eap)
}

func (f *eapForm) cancel() {
	f.forgetSecrets()
	f.target = nil
	f.p.show()
}
