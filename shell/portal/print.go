package portal

import (
	"maps"
	"slices"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portalrequest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/internal/vardict"
	"github.com/stubbedev/lys/shell/service/printipc"
)

// printPortal is org.freedesktop.impl.portal.Print over the shell's
// dev.stubbe.lys.Print1: PreparePrint shows the dialog and
// replies the settings and a token, Print spools the document to the
// printer prepared under it.
type printPortal struct{ requests }

func printIface(r requests) dbusx.Interface {
	return dbusx.Interface{
		Name:    "org.freedesktop.impl.portal.Print",
		Methods: printPortal{r},
	}
}

// PreparePrint shows the print dialog, starting from the app's
// settings and page setup, and replies the settings, the page setup
// and the token Print takes.
func (p printPortal) PreparePrint(handle dbus.ObjectPath, appID, parent, title string, settings, pageSetup, sent Vardict) (uint32, Vardict, *dbus.Error) {
	options := readOptions("print", appID, sent)
	client := printipc.NewClient(p.conn)
	c, ok := p.beginOr(handle, appID, parent, client.Dismiss)
	if !ok {
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	defer c.end()
	c.modal(options)
	req := printipc.PrepareRequest{
		Title:         title,
		Settings:      printSettings(settings, readOptions("print settings", appID, settings)),
		PageSetup:     parsePageSetup(readOptions("page setup", appID, pageSetup)),
		AcceptLabel:   vardict.Value[string](options, "accept_label"),
		OutputFormats: vardict.Value[[]string](options, "supported_output_file_formats"),
	}
	req.HasCurrentPage = vardict.Value[bool](options, "has_current_page")
	req.HasSelectedPages = vardict.Value[bool](options, "has_selected_pages")
	granted, chosen, setup, token, err := client.Prepare(c.onShell(), c.caller, req)
	if code := c.response("print prepare", granted, err); code != portalrequest.ResponseSuccess {
		return code, Vardict{}, nil
	}
	dict := Vardict{}
	for _, s := range chosen {
		dict[s.Key] = dbus.MakeVariant(s.Value)
	}
	return portalrequest.ResponseSuccess, Vardict{
		"settings":   dbus.MakeVariant(dict),
		"page-setup": dbus.MakeVariant(pageSetupDict(setup)),
		"token":      dbus.MakeVariant(token),
	}, nil
}

// printSettings are the app's GtkPrintSettings by key, each a string.
func printSettings(sent Vardict, settings *vardict.Dict) []printipc.Setting {
	out := make([]printipc.Setting, 0, len(sent))
	for _, key := range slices.Sorted(maps.Keys(sent)) {
		if value, ok := vardict.Lookup[string](settings, key); ok {
			out = append(out, printipc.Setting{Key: key, Value: value})
		}
	}
	return out
}

// parsePageSetup reads the app's GtkPageSetup; missing keys stay zero.
func parsePageSetup(v *vardict.Dict) printipc.PageSetup {
	num := func(key string) float64 { return vardict.Value[float64](v, key) }
	return printipc.PageSetup{
		PPDName: vardict.Value[string](v, "PPDName"), Name: vardict.Value[string](v, "Name"), DisplayName: vardict.Value[string](v, "DisplayName"),
		Width: num("Width"), Height: num("Height"),
		MarginTop: num("MarginTop"), MarginBottom: num("MarginBottom"), MarginLeft: num("MarginLeft"), MarginRight: num("MarginRight"),
		Orientation: vardict.Value[string](v, "Orientation"),
	}
}

// pageSetupDict is a GtkPageSetup as the portal returns it: the names
// and orientation as strings, the size and margins as doubles in
// millimetres.
func pageSetupDict(s printipc.PageSetup) Vardict {
	return Vardict{
		"PPDName": dbus.MakeVariant(s.PPDName), "Name": dbus.MakeVariant(s.Name), "DisplayName": dbus.MakeVariant(s.DisplayName),
		"Width": dbus.MakeVariant(s.Width), "Height": dbus.MakeVariant(s.Height),
		"MarginTop": dbus.MakeVariant(s.MarginTop), "MarginBottom": dbus.MakeVariant(s.MarginBottom),
		"MarginLeft": dbus.MakeVariant(s.MarginLeft), "MarginRight": dbus.MakeVariant(s.MarginRight),
		"Orientation": dbus.MakeVariant(s.Orientation),
	}
}

// Print spools fd to the printer the app prepared under its token, or,
// without one, through the dialog first; a job not sent is other.
func (p printPortal) Print(handle dbus.ObjectPath, appID, parent, title string, fd dbus.UnixFD, sent Vardict) (uint32, Vardict, *dbus.Error) {
	options := readOptions("print", appID, sent)
	doc, err := dbusx.File(fd, "document")
	if err != nil {
		return portalrequest.ResponseOther, Vardict{}, dbusx.InvalidArgs(err.Error())
	}
	defer func() { _ = doc.Close() }()
	client := printipc.NewClient(p.conn)
	c, ok := p.beginOr(handle, appID, parent, client.Dismiss)
	if !ok {
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	defer c.end()
	c.modal(options)
	token, _ := optU32(options, "token")
	spooled, err := client.Print(c.onShell(), c.caller, title, fd, token)
	switch {
	case c.closed():
		return portalrequest.ResponseCancelled, Vardict{}, nil
	case err != nil:
		warnf("print: spooling failed: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	case !spooled:
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	return portalrequest.ResponseSuccess, Vardict{}, nil
}
