package portal

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/useraccount"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/portalrequest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/internal/vardict"
)

// The consent dialogs' header icons: glyphs the shell installs
// (resources/icons), so the header never shows an empty square on a
// desktop whose icon theme lacks the freedesktop names.
const (
	screenshotIcon    = symbolic.Camera
	remoteDesktopIcon = symbolic.Mouse
	shortcutsIcon     = symbolic.Keyboard
)

// The interfaces whose whole job is one of the shell's native dialogs
// (dev.stubbe.lys.PortalDialogs1): Access, Account, AppChooser and
// DynamicLauncher. No xdg-desktop-portal-gtk.

// dialogs carries the D-Bus methods of all four; their names do not
// collide, and each interface exports only its own.
type dialogs struct {
	requests
	// account is the user the Account portal offers (useraccount.Current;
	// a fake user database in tests).
	account func() (useraccount.Account, error)
}

func (d dialogs) client() *portaldialogs.Client { return portaldialogs.NewClient(d.conn) }

func dialogIfaces(r requests, cfg *config.Service, account func() (useraccount.Account, error)) []dbusx.Interface {
	d := dialogs{requests: r, account: account}
	// Of the four, only DynamicLauncher's spec has a version.
	launcher := dbusx.Getters{
		"version":                func() any { return uint32(1) },
		"SupportedLauncherTypes": func() any { return launcherApplication | launcherWebApp },
	}
	return []dbusx.Interface{
		{Name: "org.freedesktop.impl.portal.Access", Methods: accessMethods{d}},
		{Name: "org.freedesktop.impl.portal.Account", Methods: accountMethods{d}},
		{Name: "org.freedesktop.impl.portal.AppChooser", Methods: appChooserMethods{d}},
		{Name: "org.freedesktop.impl.portal.DynamicLauncher", Methods: launcherMethods{d, cfg}, Properties: launcher},
	}
}

// accessMethods is org.freedesktop.impl.portal.Access.
type accessMethods struct{ dialogs }

// AccessDialog shows a grant/deny prompt.
func (a accessMethods) AccessDialog(handle dbus.ObjectPath, appID, parent, title, subtitle, body string, sent Vardict) (uint32, Vardict, *dbus.Error) {
	options := readOptions("access", appID, sent)
	client := a.client()
	c, ok := a.beginOr(handle, appID, parent, client.Dismiss)
	if !ok {
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	defer c.end()
	c.modal(options)
	choices, err := optChoices(sent)
	if err != nil {
		warnf("access: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	granted, picked, err := client.Access(c.onShell(), c.caller, portaldialogs.AccessRequest{
		Title: title, Subtitle: subtitle, Body: body,
		GrantLabel: vardict.Or(options, "grant_label", shelllocale.T("portal-allow")),
		DenyLabel:  vardict.Or(options, "deny_label", shelllocale.T("portal-deny")),
		Icon:       vardict.Value[string](options, "icon"),
		Choices:    choices,
	})
	if code := c.response("access", granted, err); code != portalrequest.ResponseSuccess {
		return code, Vardict{}, nil
	}
	results := Vardict{}
	if len(choices) > 0 {
		results["choices"] = dbus.MakeVariant(picked)
	}
	return portalrequest.ResponseSuccess, results, nil
}

// accountMethods is org.freedesktop.impl.portal.Account.
type accountMethods struct{ dialogs }

// GetUserInformation offers the user's login name, real name and
// avatar for sharing; the user may edit the name and the picture
// first. The id is always the passwd login name.
func (a accountMethods) GetUserInformation(handle dbus.ObjectPath, appID, parent string, sent Vardict) (uint32, Vardict, *dbus.Error) {
	options := readOptions("account", appID, sent)
	acct, err := a.account()
	if err != nil {
		warnf("account: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	client := a.client()
	c, ok := a.beginOr(handle, appID, parent, client.Dismiss)
	if !ok {
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	defer c.end()
	shared, info, err := client.Account(c.onShell(), c.caller, vardict.Value[string](options, "reason"), portaldialogs.AccountInfo{Name: acct.RealName, Image: acct.Avatar})
	if code := c.response("account", shared, err); code != portalrequest.ResponseSuccess {
		return code, Vardict{}, nil
	}
	results := Vardict{"id": dbus.MakeVariant(acct.Name), "name": dbus.MakeVariant(info.Name)}
	if info.Image != "" {
		results["image"] = dbus.MakeVariant(fileuri.FromPath(info.Image))
	}
	return portalrequest.ResponseSuccess, results, nil
}

// appChooserMethods is org.freedesktop.impl.portal.AppChooser.
type appChooserMethods struct{ dialogs }

// ChooseApplication lets the user pick the handler: the frontend's
// choices, preselecting its last choice, naming the file or URI opened.
// It stays up when the app that asked leaves the bus, as xdg-open does
// at once: the frontend still opens what the user picks.
// The shell cannot mint an activation token, so the one given is
// handed back for the chosen app.
func (a appChooserMethods) ChooseApplication(handle dbus.ObjectPath, appID, parent string, choices []string, sent Vardict) (uint32, Vardict, *dbus.Error) {
	options := readOptions("appchooser", appID, sent)
	client := a.client()
	c, ok := a.beginOutlivingCaller(handle, appID, parent, client.Dismiss)
	if !ok {
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	defer c.end()
	c.modal(options)
	choice, err := client.ChooseApplication(c.onShell(), c.caller, portaldialogs.ChooserRequest{
		Choices:     choices,
		LastChoice:  vardict.Value[string](options, "last_choice"),
		ContentType: vardict.Value[string](options, "content_type"),
		Target:      vardict.Or(options, "filename", vardict.Value[string](options, "uri")),
	})
	if code := c.response("appchooser", choice != "", err); code != portalrequest.ResponseSuccess {
		return code, Vardict{}, nil
	}
	results := Vardict{"choice": dbus.MakeVariant(choice)}
	if token := vardict.Value[string](options, "activation_token"); token != "" {
		results["activation_token"] = dbus.MakeVariant(token)
	}
	return portalrequest.ResponseSuccess, results, nil
}

// UpdateChoices replaces the choices of the chooser open for handle;
// none open is NotFound.
func (a appChooserMethods) UpdateChoices(handle dbus.ObjectPath, choices []string) *dbus.Error {
	ctx, cancel := context.WithTimeout(context.Background(), shellCallTimeout)
	defer cancel()
	found, err := a.client().UpdateChoices(ctx, string(handle), choices)
	if err != nil {
		return dbus.MakeFailedError(fmt.Errorf("appchooser: update choices for %s: %w", handle, err))
	}
	if !found {
		return dbus.NewError(portalrequest.NameNotFound, []any{"no app chooser open for " + string(handle)})
	}
	return nil
}

// launcherMethods is org.freedesktop.impl.portal.DynamicLauncher.
type launcherMethods struct {
	dialogs
	cfg *config.Service
}

// The launcher types, SupportedLauncherTypes' bits.
const (
	launcherApplication uint32 = 1
	launcherWebApp      uint32 = 2
)

// PrepareInstall confirms installing a launcher, showing its icon and,
// for a web app, the URL it opens; the user may edit the name unless
// editable_name is false. The icon goes back as it came (editing it is
// not supported); the frontend writes the desktop file.
func (l launcherMethods) PrepareInstall(handle dbus.ObjectPath, appID, parent, name string, icon dbus.Variant, sent Vardict) (uint32, Vardict, *dbus.Error) {
	options := readOptions("dynamiclauncher", appID, sent)
	data, err := bytesIcon(icon)
	if err != nil {
		warnf("dynamiclauncher: %s's launcher %q: %v", appID, name, err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	req := portaldialogs.LauncherRequest{Name: name, Icon: data, EditableName: true}
	if editable, ok := vardict.Lookup[bool](options, "editable_name"); ok {
		req.EditableName = editable
	}
	if kind, ok := optU32(options, "launcher_type"); ok && kind == launcherWebApp {
		req.Target = vardict.Value[string](options, "target")
	}
	client := l.client()
	c, ok := l.beginOr(handle, appID, parent, client.Dismiss)
	if !ok {
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	defer c.end()
	c.modal(options)
	yes, chosen, err := client.ConfirmInstall(c.onShell(), c.caller, req)
	if code := c.response("dynamiclauncher", yes, err); code != portalrequest.ResponseSuccess {
		return code, Vardict{}, nil
	}
	if !req.EditableName {
		chosen = name
	}
	return portalrequest.ResponseSuccess, Vardict{"name": dbus.MakeVariant(chosen), "icon": icon}, nil
}

// bytesIcon is the image of a ('bytes', <ay>) icon, the only kind the
// frontend passes.
func bytesIcon(icon dbus.Variant) ([]byte, error) {
	sent, err := dbusx.VariantAs[serialized](icon)
	if err != nil || sent.Kind != "bytes" {
		return nil, fmt.Errorf("icon %v is not a serialized bytes icon", icon)
	}
	data, err := iconBytes(sent)
	if err != nil {
		return nil, err
	}
	if len(data) > maxIconBytes {
		return nil, fmt.Errorf("icon larger than %d bytes", maxIconBytes)
	}
	return data, nil
}

func iconBytes(icon serialized) ([]byte, error) {
	data, ok := icon.Value.Value().([]byte)
	if !ok {
		return nil, errors.New("a bytes icon without bytes")
	}
	return data, nil
}

// RequestInstallToken grants an install token, installing with no
// dialog, only to the apps portal.dynamic-launcher.install-token-apps
// names.
func (l launcherMethods) RequestInstallToken(appID string, _ Vardict) (uint32, *dbus.Error) {
	if appID != "" && slices.Contains(l.cfg.Config().Portal.DynamicLauncher.InstallTokenApps, appID) {
		return portalrequest.ResponseSuccess, nil
	}
	return portalrequest.ResponseOther, nil
}
