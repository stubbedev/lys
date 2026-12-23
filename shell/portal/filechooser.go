package portal

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/portalrequest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/filechooseripc"
)

// fileChooser is org.freedesktop.impl.portal.FileChooser over the
// shell's dev.stubbe.lys.FileChooser1: OpenFile,
// SaveFile, and SaveFiles as a folder pick.
type fileChooser struct{ requests }

func fileChooserIface(r requests) dbusx.Interface {
	return dbusx.Interface{
		Name:    "org.freedesktop.impl.portal.FileChooser",
		Methods: fileChooser{r},
	}
}

func (f fileChooser) client() *filechooseripc.Client { return filechooseripc.NewClient(f.conn) }

// chooserOpts are the options OpenFile, SaveFile and SaveFiles share:
// the filters and the one to start on, the choices, and the confirm
// button's label.
type chooserOpts struct {
	filters []filechooseripc.Filter
	current int32
	choices []portaldialogs.Choice
	accept  string
}

// chooserOptions reads the shared options. A current_filter that is not
// one of the filters starts on the first; with no filters it is the one
// filter.
func chooserOptions(options Vardict) (chooserOpts, error) {
	o := chooserOpts{filters: fileFilters(options), accept: stringOr(options, "accept_label", "")}
	if v, ok := options["current_filter"]; ok {
		var cf filechooseripc.Filter
		if err := dbus.Store([]any{v.Value()}, &cf); err != nil {
			return chooserOpts{}, fmt.Errorf("malformed current_filter: %w", err)
		}
		switch i := slices.IndexFunc(o.filters, func(f filechooseripc.Filter) bool { return reflect.DeepEqual(f, cf) }); {
		case len(o.filters) == 0:
			o.filters = []filechooseripc.Filter{cf}
		case i >= 0:
			current, err := intconv.Exact[int32](i)
			if err != nil {
				return chooserOpts{}, fmt.Errorf("current_filter index: %w", err)
			}
			o.current = current
		default:
			warnf("filechooser: current_filter %q is not one of the filters", cf.Name)
		}
	}
	choices, err := optChoices(options)
	if err != nil {
		return chooserOpts{}, err
	}
	o.choices = choices
	return o, nil
}

// OpenFile opens existing files or directories.
func (f fileChooser) OpenFile(handle dbus.ObjectPath, appID, parent, title string, options Vardict) (uint32, Vardict, *dbus.Error) {
	opts, err := chooserOptions(options)
	if err != nil {
		warnf("filechooser: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	client := f.client()
	c, ok := f.beginOr(handle, appID, parent, client.Dismiss)
	if !ok {
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	defer c.end()
	c.modal(options)
	multiple, _ := optBool(options, "multiple")
	directory, _ := optBool(options, "directory")
	res, err := client.Open(c.onShell(), c.caller, filechooseripc.OpenRequest{
		Title: title, Multiple: multiple, Directory: directory,
		Filters: opts.filters, CurrentFolder: currentFolder(options),
		AcceptLabel: opts.accept, CurrentFilter: opts.current, Choices: opts.choices,
	})
	return opts.reply(c, "open", res, err)
}

// SaveFile chooses a save destination; current_file, an existing file
// saved again, starts in its folder with its name.
func (f fileChooser) SaveFile(handle dbus.ObjectPath, appID, parent, title string, options Vardict) (uint32, Vardict, *dbus.Error) {
	opts, err := chooserOptions(options)
	if err != nil {
		warnf("filechooser: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	client := f.client()
	c, ok := f.beginOr(handle, appID, parent, client.Dismiss)
	if !ok {
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	defer c.end()
	c.modal(options)
	folder, name := currentFolder(options), stringOr(options, "current_name", "")
	if b, _ := options["current_file"].Value().([]byte); len(b) > 0 {
		file := cString(b)
		folder, name = filepath.Dir(file), filepath.Base(file)
	}
	res, err := client.Save(c.onShell(), c.caller, filechooseripc.SaveRequest{
		Title: title, CurrentName: name, Filters: opts.filters, CurrentFolder: folder,
		AcceptLabel: opts.accept, CurrentFilter: opts.current, Choices: opts.choices,
	})
	return opts.reply(c, "save", res, err)
}

// SaveFiles picks a folder and replies one URI per requested file name
// inside it: a name already taken there, or earlier in the list, is
// numbered ("report (2).pdf") rather than overwritten, as the spec
// allows. A name that is not a plain file name (empty, ".", "..", or
// one with a slash) fails the call.
func (f fileChooser) SaveFiles(handle dbus.ObjectPath, appID, parent, title string, options Vardict) (uint32, Vardict, *dbus.Error) {
	raw, _ := options["files"].Value().([][]byte)
	names := make([]string, len(raw))
	for i, b := range raw {
		names[i] = cString(b)
		if names[i] == "" || names[i] == "." || names[i] == ".." || strings.Contains(names[i], "/") {
			warnf("filechooser: SaveFiles: %q is not a file name", names[i])
			return portalrequest.ResponseOther, Vardict{}, nil
		}
	}
	opts, err := chooserOptions(options)
	if err != nil {
		warnf("filechooser: %v", err)
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	client := f.client()
	c, ok := f.beginOr(handle, appID, parent, client.Dismiss)
	if !ok {
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	defer c.end()
	c.modal(options)
	res, err := client.Open(c.onShell(), c.caller, filechooseripc.OpenRequest{
		Title: title, Directory: true, CurrentFolder: currentFolder(options), AcceptLabel: opts.accept, Choices: opts.choices,
	})
	if err != nil || len(res.URIs) == 0 {
		return chooserOpts{}.reply(c, "folder pick", filechooseripc.Result{}, err)
	}
	folder, ok := fileuri.Path(res.URIs[0])
	if !ok {
		warnf("filechooser: SaveFiles: the shell picked %q", res.URIs[0])
		return portalrequest.ResponseOther, Vardict{}, nil
	}
	taken := map[string]bool{}
	uris := make([]string, 0, len(names))
	for _, name := range names {
		free := freeName(folder, name, taken)
		taken[free] = true
		uris = append(uris, fileuri.FromPath(filepath.Join(folder, free)))
	}
	res.URIs = uris
	return chooserOpts{choices: opts.choices}.reply(c, "save files", res, nil)
}

// freeName is name, or its first numbered form ("name (2).ext") not in
// folder and not taken by an earlier name of the same request.
func freeName(folder, name string, taken map[string]bool) string {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if stem == "" {
		stem, ext = name, ""
	}
	candidate := name
	for n := 2; ; n++ {
		if _, err := os.Lstat(filepath.Join(folder, candidate)); errors.Is(err, fs.ErrNotExist) && !taken[candidate] {
			return candidate
		}
		candidate = fmt.Sprintf("%s (%d)%s", stem, n, ext)
	}
}

// reply is the dialog's answer to a request of o as a reply: no URIs (or
// a closed request) is a cancel, a failed dialog (no shell) other; the
// filter chosen and the choices made ride along when o offered them.
func (o chooserOpts) reply(c *call, what string, res filechooseripc.Result, err error) (uint32, Vardict, *dbus.Error) {
	if code := c.response("filechooser "+what, len(res.URIs) > 0, err); code != portalrequest.ResponseSuccess {
		return code, Vardict{}, nil
	}
	results := Vardict{"uris": dbus.MakeVariant(res.URIs)}
	if len(o.filters) > 0 && len(res.Filter.Rules) > 0 {
		results["current_filter"] = dbus.MakeVariant(res.Filter)
	}
	if len(o.choices) > 0 {
		results["choices"] = dbus.MakeVariant(res.Choices)
	}
	return portalrequest.ResponseSuccess, results, nil
}

// fileFilters reads the filters option, a(sa(us)).
func fileFilters(options Vardict) []filechooseripc.Filter {
	var filters []filechooseripc.Filter
	if v, ok := options["filters"]; ok {
		if err := dbus.Store([]any{v.Value()}, &filters); err != nil {
			warnf("filechooser: malformed filters: %v", err)
			return nil
		}
	}
	return filters
}

// currentFolder reads the current_folder option, a NUL-terminated ay.
func currentFolder(options Vardict) string {
	b, _ := options["current_folder"].Value().([]byte)
	return cString(b)
}

// cString is a portal byte string: trailing NULs dropped, invalid
// UTF-8 replaced as from_utf8_lossy does.
func cString(b []byte) string {
	return strings.ToValidUTF8(strings.TrimRight(string(b), "\x00"), "�")
}
