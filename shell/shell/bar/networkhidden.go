package bar

import (
	"errors"
	"log"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/ui/widget"
)

var hiddenSecurities = []network.SecurityType{network.SecurityWPA2, network.SecurityWPA3, network.SecurityEnterprise, network.SecurityWEP, network.SecurityNone}

const hiddenNetworkIcon = symbolic.Wifi

type netHiddenForm struct {
	*formCard
	v             *networkView
	name          *widget.Entry
	security      *widget.DropdownOf[network.SecurityType]
	passwordField *widget.Field
	password      *secretEntry
	errLabel      *widget.Label
}

func newNetHiddenForm(v *networkView) *netHiddenForm {
	f := &netHiddenForm{v: v}
	f.formCard = newFormCard(v.font, v.px, config.IconChoice{Name: hiddenNetworkIcon}, cardAction{label: shelllocale.T("dropdown-network-cancel"), run: f.cancel}, "network-password-card", "network-hidden-card")
	f.head.SetTitle(shelllocale.T("dropdown-network-hidden-title"))
	f.name = widget.NewEntry(widget.TextFace{Font: v.font, Px: v.px}, 0)
	f.name.AddClass("network-hidden-name")
	f.name.OnActivate = func(string) { f.join() }
	f.body.Append(widget.NewField(v.font, shelllocale.T("dropdown-network-hidden-name"), f.name), false)
	items := make([]widget.DropdownItem[network.SecurityType], len(hiddenSecurities))
	for i, s := range hiddenSecurities {
		items[i] = widget.DropdownItem[network.SecurityType]{Label: securityLabel(s), Value: s}
	}
	f.security = widget.NewDropdownOf(widget.TextFace{Font: v.font, Px: v.px}, items, 0)
	f.security.OnSelect = func(int, network.SecurityType) { f.syncPassword() }
	f.body.Append(widget.NewField(v.font, shelllocale.T("dropdown-network-hidden-security"), f.security), false)
	f.password = newSecretEntry(v.font, v.px)
	f.password.entry.AddClass("network-password-input")
	f.password.entry.OnActivate = func(string) { f.join() }
	f.passwordField = widget.NewField(v.font, shelllocale.T("dropdown-network-hidden-password"), f.password.entry)
	f.body.Append(f.passwordField, false)
	f.errLabel = v.errorLabel()
	f.body.Append(f.errLabel, false)
	f.body.Append(formActions(
		v.outlineText(shelllocale.T("dropdown-network-cancel"), "network-hidden-cancel", f.cancel),
		v.primaryText(shelllocale.T("dropdown-network-connect"), "network-hidden-connect", f.join),
	), false)
	f.SetVisible(false)
	return f
}

func (f *netHiddenForm) show() {
	f.name.SetText("")
	f.security.SetSelected(0)
	f.password.reset()
	f.showError("")
	f.syncPassword()
	f.SetVisible(true)
	f.v.takeKeys(f.name)
}

func (f *netHiddenForm) syncPassword() {
	f.passwordField.SetVisible(f.security.Value().RequiresPassword())
}

func (f *netHiddenForm) showError(text string) {
	f.errLabel.SetText(text)
	f.errLabel.SetVisible(text != "")
}

func (f *netHiddenForm) join() {
	net, err := network.NewHiddenNetwork(f.name.Text(), f.security.Value())
	if err != nil {
		f.showError(hiddenNetworkError(err))
		return
	}
	if net.Security() == network.SecurityEnterprise && !f.v.cur.known[net.Name()] {
		f.password.reset()
		f.v.askSignIn(hiddenEAP{net}, "")
		return
	}
	password := ""
	if net.Security().RequiresPassword() {
		password = f.password.entry.Text()
		if password == "" && !f.v.cur.known[net.Name()] {
			f.showError(shelllocale.T("dropdown-network-hidden-error-password"))
			return
		}
	}
	f.password.reset()
	f.v.joinHidden(net, password)
}

func (f *netHiddenForm) cancel() {
	f.password.reset()
	f.v.state = netNormal
	f.v.rebuildList()
}

func hiddenNetworkError(err error) string {
	switch {
	case errors.Is(err, network.ErrHiddenNameEmpty):
		return shelllocale.T("dropdown-network-hidden-error-name-empty")
	case errors.Is(err, network.ErrHiddenNameTooLong):
		return shelllocale.T("dropdown-network-hidden-error-name-too-long")
	}
	log.Printf("network: hidden network: %v", err)
	return shelllocale.T("dropdown-network-error-generic")
}
