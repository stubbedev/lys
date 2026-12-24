// Package icon is the operations on the icons that lys draws in its bar
// and menus: those a user installs beside the ones it ships.
package icon

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/icons"
	"github.com/stubbedev/lys/desktop/icons/iconsearch"
)

func Noun(c *dial.Connections) op.Noun { return noun(onDirectory(c)) }

func noun(on op.Service[library]) op.Noun {
	return op.Noun{
		Name:    "icon",
		Area:    op.Shell,
		Summary: "The icons of the bar and the menus",
		Declare: func() []op.Operation {
			return []op.Operation{
				list(on), install(on), importFile(on), remove(on), export(on), sets(on),
				missing(on), sync(on), setup(on), open(on),
			}
		},
	}
}

type fetched string

func (fetched) Values() []string {
	names := make([]string, len(icons.Sources))
	for i, s := range icons.Sources {
		names[i] = s.CLIName
	}
	return names
}

type set string

func (set) Values() []string { return icons.Origins() }

type Icon struct {
	Name string `json:"name"`
	Set  string `json:"set"`
}

var iconFields = op.Fields[Icon]{
	{Label: "Icon", Value: func(i Icon) op.Value { return op.Text(i.Name) }},
	{Label: "Set", Value: func(i Icon) op.Value { return op.Text(i.Set).In(op.Muted) }},
}

type listParams struct {
	Query string
	Set   *set
}

func list(on op.Service[library]) op.Operation {
	return op.New(on, op.Spec[library, listParams, []Icon]{
		Verb: "list", Effect: op.Read,
		Summary: "List the installed icons",
		Help:    "The icons that match QUERY come best match first.",
		Examples: []op.Example{
			{Args: "power", Does: "find an icon to turn things off with"},
			{Args: "--set imported", Does: "list the icons that were imported"},
		},
		Params: func(p *listParams) []op.Param {
			return []op.Param{
				op.OptionalArg("query", &p.Query, "Only those whose name matches this, as in the launcher"),
				op.Flag("set", &p.Set, "Only those of this set").Short('s'),
			}
		},
		Run: func(_ context.Context, l library, p listParams) ([]Icon, error) {
			names, err := l.List()
			if err != nil {
				return nil, err
			}
			if p.Query != "" {
				names = iconsearch.New(names).Search(p.Query)
			}
			var found []Icon
			for _, name := range names {
				of := icons.Origin(name)
				if p.Set == nil || of == string(*p.Set) {
					found = append(found, Icon{Name: name, Set: of})
				}
			}
			return found, nil
		},
		View: iconFields.Table("No such icons are installed.", nil),
	})
}

type Failure struct {
	Icon  string `json:"icon"`
	Error string `json:"error"`
}

type Installed struct {
	Icons   []string  `json:"icons"`
	Failed  []Failure `json:"failed"`
	Skipped []string  `json:"skipped,omitempty"`
}

func (i Installed) orFailure() (Installed, error) {
	if len(i.Icons) > 0 || len(i.Failed) == 0 {
		return i, nil
	}
	reasons := make([]string, len(i.Failed))
	for n, f := range i.Failed {
		reasons[n] = f.Icon + ": " + f.Error
	}
	return Installed{}, errors.New("no icon was installed: " + strings.Join(reasons, "; "))
}

func installedFrom(result icons.InstallResult) Installed {
	installed := Installed{Icons: result.Installed}
	for _, f := range result.Failed {
		installed.Failed = append(installed.Failed, Failure{Icon: f.Slug, Error: f.Error})
	}
	return installed
}

func installedView(none string) func(Installed) op.Document {
	type outcome struct {
		icon   string
		result op.Value
	}
	table := op.Fields[outcome]{
		{Label: "Icon", Value: func(o outcome) op.Value { return op.Text(o.icon) }},
		{Label: "Result", Value: func(o outcome) op.Value { return o.result }},
	}.Table(none, nil)
	return func(i Installed) op.Document {
		var outcomes []outcome
		for _, name := range i.Icons {
			outcomes = append(outcomes, outcome{name, op.Text("installed").In(op.Good)})
		}
		for _, f := range i.Failed {
			outcomes = append(outcomes, outcome{f.Icon, op.Text(f.Error).In(op.Bad)})
		}
		for _, name := range i.Skipped {
			outcomes = append(outcomes, outcome{name, op.Text("import it by hand").In(op.Warn)})
		}
		return table(outcomes)
	}
}

type installParams struct {
	Set   fetched
	Slugs []string
}

func install(on op.Service[library]) op.Operation {
	return op.New(on, op.Spec[library, installParams, Installed]{
		Verb: "install", Effect: op.Write, WaitsForUser: true,
		Summary:  "Fetch icons of a set",
		Help:     "icon sets lists the sets, with the sites that show their icons.",
		Examples: []op.Example{{Args: "tabler home settings", Does: "install tb-home-symbolic and tb-settings-symbolic"}},
		Params: func(p *installParams) []op.Param {
			return []op.Param{
				op.Arg("set", &p.Set, "The set to fetch them from"),
				op.Arg("slug", &p.Slugs, "What the set calls the icon"),
			}
		},
		Run: func(ctx context.Context, l library, p installParams) (Installed, error) {
			from, err := icons.SourceByCLIName(string(p.Set))
			if err != nil {
				return Installed{}, err
			}
			result, err := l.Install(ctx, from, p.Slugs)
			if err != nil {
				return Installed{}, err
			}
			return installedFrom(result).orFailure()
		},
		View: installedView(""),
	})
}

type importParams struct {
	Path op.File
	Name string
}

func importFile(on op.Service[library]) op.Operation {
	return op.New(on, op.Spec[library, importParams, Installed]{
		Verb: "import", Effect: op.Write,
		Summary: "Install icons from SVG files of your own",
		Help:    "An icon is called cm-NAME-symbolic. Those of a directory are named after their files, and keep the prefix of a set.",
		Examples: []op.Example{
			{Args: "logo.svg logo", Does: "install cm-logo-symbolic"},
			{Args: "exported-icons", Does: "install every icon in a directory"},
		},
		Params: func(p *importParams) []op.Param {
			return []op.Param{
				op.Arg("path", &p.Path, "The SVG file or a directory of them"),
				op.OptionalArg("name", &p.Name, "What to call the icon of a single file"),
			}
		},
		Run: func(_ context.Context, l library, p importParams) (Installed, error) {
			result, err := l.Import(string(p.Path), p.Name)
			if errors.Is(err, icons.ErrNameRequired) {
				return Installed{}, op.Errorf(op.Misused, "%s is a single file, whose icon needs a name", p.Path)
			}
			if err != nil {
				return Installed{}, err
			}
			return installedFrom(result).orFailure()
		},
		View: installedView("There are no SVG files in it."),
	})
}

type removeParams struct{ Names []string }

type Removed struct {
	Icons []string `json:"icons"`
}

func remove(on op.Service[library]) op.Operation {
	return op.New(on, op.Spec[library, removeParams, Removed]{
		Verb: "remove", Effect: op.Destructive,
		Summary: "Remove installed icons",
		Help:    "Only those in your own directory: what lys ships stays.",
		Params: func(p *removeParams) []op.Param {
			return []op.Param{op.Arg("name", &p.Names, "The icon, as list shows it").
				Completing(op.CompletingFrom(on, removable))}
		},
		Confirm: func(p removeParams) string { return fmt.Sprintf("Remove %s?", strings.Join(p.Names, ", ")) },
		Run: func(_ context.Context, l library, p removeParams) (Removed, error) {
			var failures []error
			for _, name := range p.Names {
				if err := l.Remove(name); err != nil {
					failures = append(failures, err)
				}
			}
			if err := errors.Join(failures...); err != nil {
				return Removed{}, err
			}
			return Removed{Icons: p.Names}, nil
		},
		View: func(r Removed) op.Document {
			return op.Answer(op.Text(strings.Join(r.Icons, ", ")), op.Text("removed"))
		},
	})
}

func removable(_ context.Context, l library) ([]op.Candidate, error) {
	names, err := l.List()
	if err != nil {
		return nil, err
	}
	names = slices.DeleteFunc(names, func(name string) bool { return !l.IsInstalled(name) })
	candidates := make([]op.Candidate, len(names))
	for i, name := range names {
		candidates[i] = op.Candidate{Value: name, Help: icons.Origin(name)}
	}
	return candidates, nil
}

type Copied struct {
	Directory string   `json:"directory"`
	Icons     []string `json:"icons"`
}

func copiedView(c Copied) op.Document {
	return op.Answer(op.Count(len(c.Icons)), op.Text("icons in "+c.Directory))
}

type exportParams struct{ Directory op.File }

func export(on op.Service[library]) op.Operation {
	return op.New(on, op.Spec[library, exportParams, Copied]{
		Verb: "export", Effect: op.Write,
		Summary: "Copy every installed icon to a directory",
		Help:    "On another machine, icon import takes them from it.",
		Params: func(p *exportParams) []op.Param {
			return []op.Param{op.Arg("directory", &p.Directory, "Where to copy them, made when it is not there")}
		},
		Run: func(_ context.Context, l library, p exportParams) (Copied, error) {
			names, err := l.Export(string(p.Directory))
			return Copied{Directory: string(p.Directory), Icons: names}, err
		},
		View: copiedView,
	})
}

func setup(on op.Service[library]) op.Operation {
	return op.New(on, op.Spec[library, op.None, Copied]{
		Verb: "setup", Effect: op.Write,
		Summary: "Install the icons that lys ships",
		Run: func(_ context.Context, l library, _ op.None) (Copied, error) {
			names, err := l.InstallBundle()
			return Copied{Directory: l.Registry().IconsDir(), Icons: names}, err
		},
		View: copiedView,
	})
}

type Set struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Prefix      string `json:"prefix"`
	Description string `json:"description"`
	Website     string `json:"website"`
}

func sets(on op.Service[library]) op.Operation {
	fields := op.Fields[Set]{
		{Label: "Set", Value: func(s Set) op.Value { return op.Text(s.Name) }},
		{Label: "Prefix", Value: func(s Set) op.Value { return op.Text(s.Prefix) }},
		{Label: "What it has", Value: func(s Set) op.Value { return op.Text(s.Description) }},
		{Label: "Its icons", Value: func(s Set) op.Value { return op.Text(s.Website).In(op.Muted) }},
	}
	return op.New(on, op.Spec[library, op.None, []Set]{
		Verb: "sets", Effect: op.Read,
		Summary: "List the icon sets to install from",
		Run: func(context.Context, library, op.None) ([]Set, error) {
			known := make([]Set, len(icons.Sources))
			for i, s := range icons.Sources {
				known[i] = Set{Name: s.CLIName, Title: s.DisplayName, Prefix: s.Prefix, Description: s.Description, Website: s.Website}
			}
			return known, nil
		},
		View: fields.Table("There are no icon sets.", nil),
	})
}

const everyIconThere = "Every icon that the config names is installed."

type Missing struct {
	Icon
	From string `json:"from"`
}

func missing(on op.Service[library]) op.Operation {
	fields := op.Fields[Missing]{
		{Label: "Icon", Value: func(m Missing) op.Value { return op.Text(m.Name) }},
		{Label: "Set", Value: func(m Missing) op.Value { return op.Text(m.Set) }},
		{Label: "Installed by", Value: func(m Missing) op.Value {
			if m.From == icons.FromImport.String() {
				return op.Text("icon import").In(op.Warn)
			}
			return op.Text("icon sync")
		}},
	}
	return op.New(on, op.Spec[library, op.None, []Missing]{
		Verb: "missing", Effect: op.Read,
		Summary: "List the icons that the config names and nobody installed",
		Run: func(_ context.Context, l library, _ op.None) ([]Missing, error) {
			wanted, err := l.Wanted()
			if err != nil {
				return nil, err
			}
			missing := make([]Missing, len(wanted))
			for i, w := range wanted {
				missing[i] = Missing{Name: w.Name, Set: icons.Origin(w.Name), From: w.From.String()}
			}
			return missing, nil
		},
		View: fields.Table(everyIconThere, nil),
	})
}

func sync(on op.Service[library]) op.Operation {
	return op.New(on, op.Spec[library, op.None, Installed]{
		Verb: "sync", Effect: op.Write, WaitsForUser: true,
		Summary: "Install the icons that the config names and nobody installed",
		Help:    "For a config that is shared between machines. Imported icons are nowhere to be fetched from; it names those.",
		Run: func(ctx context.Context, l library, _ op.None) (Installed, error) {
			wanted, err := l.Wanted()
			if err != nil {
				return Installed{}, err
			}
			summary := l.InstallMissing(ctx, wanted)
			installed := Installed{Icons: summary.Installed, Skipped: summary.Skipped}
			for _, f := range summary.Failed {
				installed.Failed = append(installed.Failed, Failure{Icon: f.Name, Error: f.Error})
			}
			return installed.orFailure()
		},
		View: installedView(everyIconThere),
	})
}

type Opened struct {
	Directory string `json:"directory"`
}

func open(on op.Service[library]) op.Operation {
	return op.New(on, op.Spec[library, op.None, Opened]{
		Verb: "open", Effect: op.Write,
		Summary: "Open the directory of your icons in the file manager",
		Run: func(_ context.Context, l library, _ op.None) (Opened, error) {
			return Opened{Directory: l.Registry().BasePath()}, l.Open()
		},
		View: func(o Opened) op.Document { return op.Answer(op.Text(o.Directory), op.Text("opened")) },
	})
}
