package notify

import (
	"github.com/stubbedev/lys/lib/fdnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/ui/identity"
)

// The wire builders, pure and table-tested: the same Notification
// becomes the portal's vardict or the classic spec's argument tuple.

// portalPriority maps Priority to the portal's priority strings.
var portalPriority = map[Priority]string{
	Low:      "low",
	Normal:   "normal",
	High:     "high",
	Critical: "urgent",
}

// classicUrgency maps Priority to the classic spec's urgency.
var classicUrgency = map[Priority]fdnotify.Urgency{
	Low:      fdnotify.UrgencyLow,
	Normal:   fdnotify.UrgencyNormal,
	High:     fdnotify.UrgencyCritical,
	Critical: fdnotify.UrgencyCritical,
}

// portalDict builds the AddNotification vardict.
func portalDict(nf Notification) map[string]dbus.Variant {
	d := map[string]dbus.Variant{
		"title":    dbus.MakeVariant(nf.Title),
		"body":     dbus.MakeVariant(nf.Body),
		"priority": dbus.MakeVariant(portalPriority[nf.Priority]),
	}
	if nf.Icon != "" {
		d["icon"] = dbus.MakeVariant(dbus.MakeVariant(nf.Icon))
	}
	if nf.Timeout != 0 {
		d["timeout"] = dbus.MakeVariant(fdnotify.ExpireTimeout(nf.Timeout))
	}
	if nf.HasDefault {
		d["default-action"] = dbus.MakeVariant(nf.DefaultAction.Key)
		d["default-action-label"] = dbus.MakeVariant(nf.DefaultAction.Label)
		d["default-action-target"] = dbus.MakeVariant(dbus.MakeVariant(nf.DefaultAction.Key))
	}
	if len(nf.Actions) > 0 {
		buttons := make([]dbus.Variant, 0, len(nf.Actions))
		for _, a := range nf.Actions {
			buttons = append(buttons, dbus.MakeVariant(map[string]dbus.Variant{
				"label":  dbus.MakeVariant(a.Label),
				"action": dbus.MakeVariant(a.Key),
				"target": dbus.MakeVariant(dbus.MakeVariant(a.Key)),
			}))
		}
		d["buttons"] = dbus.MakeVariant(buttons)
	}
	return d
}

// classicMessage is nf as the classic spec's Notify, sent as lys-ui:
// the default action first under the spec's "default" key, the urgency
// hint, and the timeout as the spec maps it.
func classicMessage(nf Notification) fdnotify.Message {
	actions := make([]fdnotify.Action, 0, len(nf.Actions)+1)
	if nf.HasDefault {
		actions = append(actions, fdnotify.Action{Key: "default", Label: nf.DefaultAction.Label})
	}
	for _, a := range nf.Actions {
		actions = append(actions, fdnotify.Action{Key: a.Key, Label: a.Label})
	}
	return fdnotify.Message{
		AppName: identity.Name,
		AppIcon: nf.Icon,
		Summary: nf.Title,
		Body:    nf.Body,
		Actions: actions,
		Hints:   map[string]dbus.Variant{fdnotify.UrgencyHint: dbus.MakeVariant(classicUrgency[nf.Priority].Byte())},
		Timeout: nf.Timeout,
	}
}

// capBody truncates the body to maxBodyRunes runes, marking a cut with
// an ellipsis so nobody mistakes a capped body for a whole one.
func capBody(body string) string {
	if len(body) <= maxBodyRunes {
		return body
	}
	runes := []rune(body)
	if len(runes) <= maxBodyRunes {
		return body
	}
	return string(runes[:maxBodyRunes-1]) + "…"
}
