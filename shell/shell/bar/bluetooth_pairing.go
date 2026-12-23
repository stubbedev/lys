package bar

import (
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/bluetooth"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// pairingVariant is which prompt the card shows.
type pairingVariant uint8

const (
	variantNone pairingVariant = iota
	variantDisplayPin
	variantRequestPasskey
	variantDisplayPasskey
	variantRequestConfirmation
	variantRequestAuthorization
	variantRequestServiceAuthorization
	variantRequestPinCode
)

// pairingOutput is one answer from the card: what it tells the agent,
// nil for a cancel, and whether it is consent BlueZ should keep as the
// device's trust.
type pairingOutput struct {
	answer func(bluetooth.Source) error
	trusts bool
}

// pairingPrompt is how the card asks a variant: the message keys of its
// left and right actions; for a yes/no prompt the agent call its answer
// goes to; for a prompt the user types into, the answer the typed text
// gives, false while incomplete; whether an allow is consent to trust
// the device; and whether a notification shows the request's code.
type pairingPrompt struct {
	left, right string
	yesNo       func(bluetooth.Source) func(bool) error
	entered     func(c *btPairingCard) (func(bluetooth.Source) error, bool)
	trusts      bool
	notifyCode  bool
}

// pairingPrompts holds every variant's prompt; the display variants and
// none have no confirm action, only a cancel.
var pairingPrompts = [...]pairingPrompt{
	variantNone:           {left: "dropdown-bluetooth-cancel", right: "dropdown-bluetooth-confirm"},
	variantDisplayPin:     {left: "dropdown-bluetooth-cancel", right: "dropdown-bluetooth-confirm"},
	variantDisplayPasskey: {left: "dropdown-bluetooth-cancel", right: "dropdown-bluetooth-confirm"},
	variantRequestPasskey: {left: "dropdown-bluetooth-reject", right: "dropdown-bluetooth-pair", entered: (*btPairingCard).enteredPasskey},
	variantRequestPinCode: {left: "dropdown-bluetooth-cancel", right: "dropdown-bluetooth-pair", entered: (*btPairingCard).enteredPin},
	variantRequestConfirmation: {
		left: "dropdown-bluetooth-reject", right: "dropdown-bluetooth-confirm", notifyCode: true,
		yesNo: func(src bluetooth.Source) func(bool) error { return src.ProvideConfirmation },
	},
	variantRequestAuthorization: {
		left: "dropdown-bluetooth-deny", right: "dropdown-bluetooth-allow",
		yesNo: func(src bluetooth.Source) func(bool) error { return src.ProvideAuthorization },
	},
	variantRequestServiceAuthorization: {
		left: "dropdown-bluetooth-deny", right: "dropdown-bluetooth-allow", trusts: true,
		yesNo: func(src bluetooth.Source) func(bool) error { return src.ProvideServiceAuthorization },
	},
}

// pairingAsked is what a request asks: the card's variant, the code it
// shows (the PIN or the passkey, "" for none), the passkey digits
// entered on the device so far, and the service a service authorization
// names.
type pairingAsked struct {
	variant pairingVariant
	code    string
	entered uint16
	service string
}

// pairingAskedBy is req's ask; every variant of the sealed request type
// is matched here and nowhere else.
func pairingAskedBy(req bluetooth.PairingRequest) pairingAsked {
	switch r := req.(type) {
	case bluetooth.DisplayPinCode:
		return pairingAsked{variant: variantDisplayPin, code: r.PinCode}
	case bluetooth.RequestPasskey:
		return pairingAsked{variant: variantRequestPasskey}
	case bluetooth.DisplayPasskey:
		return pairingAsked{variant: variantDisplayPasskey, code: bluetooth.FormatPasskey(r.Passkey), entered: r.Entered}
	case bluetooth.RequestConfirmation:
		return pairingAsked{variant: variantRequestConfirmation, code: bluetooth.FormatPasskey(r.Passkey)}
	case bluetooth.RequestAuthorization:
		return pairingAsked{variant: variantRequestAuthorization}
	case bluetooth.RequestServiceAuthorization:
		return pairingAsked{variant: variantRequestServiceAuthorization, service: r.UUID}
	case bluetooth.RequestPinCode:
		return pairingAsked{variant: variantRequestPinCode}
	}
	return pairingAsked{variant: variantNone}
}

// passkeyTotal is the passkey's digit count.
const passkeyTotal = 6

// btPairingCard is the prompt for the pending agent
// request, above the device lists.
type btPairingCard struct {
	root    *widget.Box
	variant pairingVariant
	// onOutput receives the user's answer; the dropdown clears the
	// card and forwards it to the service.
	onOutput func(pairingOutput)

	device *widget.Item
	icon   *widget.Icon

	// sections holds each variant-scoped widget with the variants it
	// shows under.
	sections []cardSection

	pinCode        []*widget.Label
	passkey        *widget.InputOTP
	progress       *widget.Label
	serviceName    *widget.Label
	legacyPinEntry *widget.Entry

	leftLabel, rightLabel *widget.Label
	right                 *widget.Button
}

type cardSection struct {
	w        widget.Widget
	variants []pairingVariant
}

// newBtPairingCard builds the card on lys-ui's parts: the form card with
// the device as its subject, the passkey as an InputOTP, and the dim,
// title and monospace classes for the text.
func newBtPairingCard(ctx ModuleContext) *btPairingCard {
	font, px := dropdownFont(ctx)
	c := &btPairingCard{}
	th := widget.Current()
	card := newFormCard(font, px, config.IconChoice{Name: symbolic.Bluetooth}, cardAction{label: btText("dropdown-bluetooth-cancel"), run: func() { c.emit(pairingOutput{}) }}, "bluetooth-pairing-card")
	c.device, c.icon = card.head, card.icon
	c.icon.AddClass("bluetooth-icon")
	col := card.body

	message := func(key string) *widget.Label {
		l := widget.NewLabel(widget.TextFace{Font: font, Px: px}, btText(key), 0)
		l.SetWrap(true)
		l.AddClass("bluetooth-pairing-message", css.DimLabel)
		return l
	}
	codeBlock := func(labelKey string) *widget.Box {
		box := widget.NewBox(widget.Column, th.Spacing/2, 0)
		box.AddClass("bluetooth-pin-display")
		if labelKey != "" {
			box.Append(message(labelKey), false)
		}
		code := widget.NewLabel(widget.TextFace{Font: font, Px: px * styling.Display.Ratio()}, "", 0)
		code.AddClass("bluetooth-pin-code", css.Title1, css.Monospace)
		box.Append(code, false)
		c.pinCode = append(c.pinCode, code)
		return box
	}
	add := func(w widget.Widget, variants ...pairingVariant) {
		c.sections = append(c.sections, cardSection{w: w, variants: variants})
		col.Append(w, false)
	}

	displayPin := codeBlock("dropdown-bluetooth-pairing-enter-pin")
	add(displayPin, variantDisplayPin)
	add(message("dropdown-bluetooth-pairing-type-on-device"), variantDisplayPin)
	add(message("dropdown-bluetooth-pairing-allow-pairing"), variantRequestAuthorization)
	add(message("dropdown-bluetooth-pairing-enter-shown-pin"), variantRequestPasskey)

	// The passkey prompt: lys-ui's code input, six digit slots.
	c.passkey = widget.NewInputOTP(font, widget.OTPDigits, passkeyTotal)
	c.passkey.SetHAlign(widget.AlignCenter)
	add(c.passkey, variantRequestPasskey)

	add(message("dropdown-bluetooth-pairing-confirm-code"), variantRequestConfirmation)
	confirmPin := codeBlock("")
	add(confirmPin, variantRequestConfirmation)

	displayPasskey := codeBlock("dropdown-bluetooth-pairing-enter-pin")
	add(displayPasskey, variantDisplayPasskey)
	c.progress = message("dropdown-bluetooth-pairing-entering")
	add(c.progress, variantDisplayPasskey)

	c.serviceName = widget.NewLabel(widget.TextFace{Font: font, Px: px}, "", 0)
	c.serviceName.AddClass("bluetooth-service-name", css.Heading)
	add(c.serviceName, variantRequestServiceAuthorization)
	add(message("dropdown-bluetooth-pairing-service-allow"), variantRequestServiceAuthorization)

	add(message("dropdown-bluetooth-pairing-enter-legacy-pin"), variantRequestPinCode)
	c.legacyPinEntry = widget.NewEntry(widget.TextFace{Font: font, Px: px}, 0)
	c.legacyPinEntry.AddClass("bluetooth-legacy-pin-input")
	c.legacyPinEntry.SetPlaceholder(btText("dropdown-bluetooth-pairing-pin-placeholder"))
	c.legacyPinEntry.OnChanged = limitEntry(c.legacyPinEntry, 16, func(rune) bool { return true })
	add(c.legacyPinEntry, variantRequestPinCode)
	hint := widget.NewLabel(widget.TextFace{Font: font, Px: px}, btText("dropdown-bluetooth-pairing-common-pins"), 0)
	hint.SetWrap(true)
	hint.AddClass("bluetooth-pin-hint", css.Caption, css.DimLabel)
	add(hint, variantRequestPinCode)

	// The actions: reject or cancel, then the confirm.
	c.leftLabel = widget.NewLabel(widget.TextFace{Font: font, Px: px}, "", 0)
	left := dropdownButton(c.leftLabel, func() { c.emit(c.rejectOutput()) }, css.Outline)
	c.rightLabel = widget.NewLabel(widget.TextFace{Font: font, Px: px}, "", 0)
	c.right = dropdownButton(c.rightLabel, func() {
		if out, ok := c.confirmOutput(); ok {
			c.emit(out)
		}
	}, css.SuggestedAction)
	col.Append(formActions(left, c.right), false)

	c.root = card.Box
	c.apply()
	return c
}

// limitEntry keeps an entry to max runes that pass keep.
func limitEntry(e *widget.Entry, maxRunes int, keep func(rune) bool) func(string) {
	return func(text string) {
		var b strings.Builder
		n := 0
		for _, r := range text {
			if n == maxRunes {
				break
			}
			if keep(r) {
				b.WriteRune(r)
				n++
			}
		}
		if filtered := b.String(); filtered != text {
			e.SetText(filtered)
		}
	}
}

func (c *btPairingCard) emit(out pairingOutput) {
	if c.onOutput != nil {
		c.onOutput(out)
	}
}

// set shows req for the device.
func (c *btPairingCard) set(req bluetooth.PairingRequest, display deviceDisplay) {
	c.device.SetTitle(display.name)
	c.device.SetDescription(btText(display.typeKey))
	c.icon.SetThemeName(display.icon)
	c.passkey.SetCode("")
	c.legacyPinEntry.SetText("")
	asked := pairingAskedBy(req)
	c.variant = asked.variant
	c.progress.SetText(btText("dropdown-bluetooth-pairing-entering", "entered", asked.entered, "total", passkeyTotal))
	c.serviceName.SetText(btText(serviceNameKey(asked.service)))
	for _, l := range c.pinCode {
		l.SetText(asked.code)
	}
	c.apply()
}

// clear hides the card.
func (c *btPairingCard) clear() {
	c.variant = variantNone
	c.apply()
}

// apply syncs visibility and the action labels to the variant.
func (c *btPairingCard) apply() {
	c.root.SetVisible(c.variant != variantNone)
	for _, s := range c.sections {
		shown := false
		for _, v := range s.variants {
			if v == c.variant {
				shown = true
			}
		}
		if setter, ok := s.w.(interface{ SetVisible(bool) }); ok {
			setter.SetVisible(shown)
		}
	}
	c.leftLabel.SetText(btText(c.prompt().left))
	c.rightLabel.SetText(btText(c.prompt().right))
	c.right.SetVisible(c.hasConfirmAction())
}

func (c *btPairingCard) prompt() pairingPrompt { return pairingPrompts[c.variant] }

// hasConfirmAction is false for the display requests, which only have
// a cancel.
func (c *btPairingCard) hasConfirmAction() bool {
	p := c.prompt()
	return p.yesNo != nil || p.entered != nil
}

// confirmOutput is the card's answer: a yes/no prompt's yes, or what was
// typed; an incomplete passkey has nothing to send.
func (c *btPairingCard) confirmOutput() (pairingOutput, bool) {
	p := c.prompt()
	if p.yesNo != nil {
		return pairingOutput{answer: func(src bluetooth.Source) error { return p.yesNo(src)(true) }, trusts: p.trusts}, true
	}
	if p.entered == nil {
		return pairingOutput{}, false
	}
	answer, ok := p.entered(c)
	return pairingOutput{answer: answer}, ok
}

// enteredPasskey answers RequestPasskey with the number the code input
// spells.
func (c *btPairingCard) enteredPasskey() (func(bluetooth.Source) error, bool) {
	passkey, err := strconv.ParseUint(c.passkey.Code(), 10, 32)
	if err != nil {
		return nil, false
	}
	key := uint32(passkey)
	return func(src bluetooth.Source) error { return src.ProvidePasskey(key) }, true
}

// enteredPin answers RequestPinCode with the legacy PIN typed.
func (c *btPairingCard) enteredPin() (func(bluetooth.Source) error, bool) {
	pin := c.legacyPinEntry.Text()
	return func(src bluetooth.Source) error { return src.ProvidePin(pin) }, true
}

// rejectOutput is the yes/no prompts' no; the rest cancel.
func (c *btPairingCard) rejectOutput() pairingOutput {
	p := c.prompt()
	if p.yesNo == nil {
		return pairingOutput{}
	}
	return pairingOutput{answer: func(src bluetooth.Source) error { return p.yesNo(src)(false) }}
}
